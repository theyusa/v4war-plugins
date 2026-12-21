package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net"
	"testing"
	"time"

	mierucommon "github.com/enfein/mieru/v3/apis/common"
	"github.com/enfein/mieru/v3/apis/constant"
	"github.com/enfein/mieru/v3/apis/model"
	"github.com/enfein/mieru/v3/pkg/appctl/appctlpb"
	"github.com/theyusa/v4war-plugins/native/common"
	"google.golang.org/protobuf/proto"
)

func TestServerHostnameResolution(t *testing.T) {
	for _, transport := range []string{"TCP", "UDP"} {
		profile, _, err := buildMieruProfile(common.PluginConfig{
			LinkURI: "mierus://alice:secret@localhost?port=9000&protocol=" + transport,
		})
		if err != nil {
			t.Fatal(err)
		}
		cfg := clientConfig(profile)
		if cfg.Resolver == nil {
			t.Fatal("missing endpoint resolver")
		}
		host := cfg.Profile.GetServers()[0].GetDomainName()
		ips, err := cfg.Resolver.LookupIP(context.Background(), "ip", host)
		if err != nil || len(ips) == 0 || !ips[0].IsLoopback() {
			t.Fatalf("%s: localhost resolution: %v %v", transport, ips, err)
		}
	}
}

func TestBuildMieruProfileLinksAndBindings(t *testing.T) {
	tpBytes, err := proto.Marshal(&appctlpb.TrafficPattern{
		Seed: proto.Int32(42),
	})
	if err != nil {
		t.Fatal(err)
	}
	tpB64 := base64.StdEncoding.EncodeToString(tpBytes)

	// 1) mierus:// multi-port + handshake-mode + traffic-pattern
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:0",
		Protocol: "mieru",
		LinkURI:  "mierus://alice:secret@example.com?port=9000&port=8000-8010&protocol=UDP&protocol=TCP&multiplexing=HIGH&handshake-mode=HANDSHAKE_NO_WAIT&mtu=1400&traffic-pattern=" + tpB64 + "#Mieru1",
	}
	prof, _, err := buildMieruProfile(cfg)
	if err != nil {
		t.Fatalf("buildMieruProfile(mierus) error: %v", err)
	}
	if prof.GetUser().GetName() != "alice" || prof.GetUser().GetPassword() != "secret" {
		t.Fatalf("unexpected user: %+v", prof.GetUser())
	}
	if prof.GetHandshakeMode() != appctlpb.HandshakeMode_HANDSHAKE_NO_WAIT {
		t.Fatalf("handshakeMode = %v, want HANDSHAKE_NO_WAIT", prof.GetHandshakeMode())
	}
	if prof.GetTrafficPattern().GetSeed() != 42 {
		t.Fatalf("trafficPattern seed = %d, want 42", prof.GetTrafficPattern().GetSeed())
	}
	bindings := prof.GetServers()[0].GetPortBindings()
	if len(bindings) != 2 || bindings[0].GetPort() != 9000 || bindings[0].GetProtocol() != appctlpb.TransportProtocol_UDP || bindings[1].GetPortRange() != "8000-8010" || bindings[1].GetProtocol() != appctlpb.TransportProtocol_TCP {
		t.Fatalf("unexpected bindings: %+v", bindings)
	}

	// 2) mieru://<base64 protobuf ClientConfig>
	pbCfg := &appctlpb.ClientConfig{
		ActiveProfile: proto.String("p2"),
		Profiles: []*appctlpb.ClientProfile{
			prof,
			{
				ProfileName: proto.String("p2"),
				User:        &appctlpb.User{Name: proto.String("bob"), Password: proto.String("pw2")},
				Servers: []*appctlpb.ServerEndpoint{{
					IpAddress: proto.String("198.51.100.7"),
					PortBindings: []*appctlpb.PortBinding{{
						Port:     proto.Int32(8443),
						Protocol: appctlpb.TransportProtocol_TCP.Enum(),
					}},
				}},
			},
		},
	}
	rawPB, err := proto.Marshal(pbCfg)
	if err != nil {
		t.Fatal(err)
	}
	b64Cfg := base64.RawURLEncoding.EncodeToString(rawPB)
	prof2, host, err := buildMieruProfile(common.PluginConfig{
		LinkURI: "mieru://" + b64Cfg + "#PBProfile",
	})
	if err != nil {
		t.Fatalf("buildMieruProfile(protobuf) error: %v", err)
	}
	if host != "198.51.100.7" || prof2.GetUser().GetName() != "bob" {
		t.Fatalf("unexpected protobuf profile: host=%q user=%+v", host, prof2.GetUser())
	}
}

func TestBuildMieruProfilePortBindingsExtra(t *testing.T) {
	cfg := common.PluginConfig{
		Server:     "203.0.113.10",
		ServerPort: 443,
		ExtraConfig: map[string]interface{}{
			"username":      "u1",
			"password":      "p1",
			"port_bindings": "8964/UDP,9000-9010/TCP",
		},
	}
	prof, _, err := buildMieruProfile(cfg)
	if err != nil {
		t.Fatalf("buildMieruProfile(port_bindings) error: %v", err)
	}
	bindings := prof.GetServers()[0].GetPortBindings()
	if len(bindings) != 3 {
		t.Fatalf("expected 3 bindings (main + 2 port_bindings), got %d", len(bindings))
	}
}

type mockMieruNetService struct {
	dialedNet string
}

func (m *mockMieruNetService) DialContext(_ context.Context, addr net.Addr) (net.Conn, error) {
	m.dialedNet = addr.Network()
	c1, c2 := net.Pipe()
	go func() {
		defer c2.Close()
		if addr.Network() == "udp" {
			t := mierucommon.NewPacketOverStreamTunnel(c2)
			buf := make([]byte, 4096)
			n, err := t.Read(buf)
			if err == nil {
				_, _ = t.Write(buf[:n])
			}
		} else {
			_, _ = io.Copy(c2, c2)
		}
	}()
	return c1, nil
}

func TestHandleSocks5ConnectAndUDPAssociate(t *testing.T) {
	svc := &mockMieruNetService{}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handleSocks5(c, svc)
		}
	}()

	// Verify SOCKS5 UDP ASSOCIATE round-trip over PacketOverStreamTunnel
	ctrl, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.Close()
	_ = ctrl.SetDeadline(time.Now().Add(5 * time.Second))

	if _, err := ctrl.Write([]byte{constant.Socks5Version, 1, constant.Socks5NoAuth}); err != nil {
		t.Fatal(err)
	}
	var authReply [2]byte
	if _, err := io.ReadFull(ctrl, authReply[:]); err != nil || authReply[1] != constant.Socks5NoAuth {
		t.Fatalf("auth reply failed: %v %v", authReply, err)
	}
	if err := model.WriteSocks5Request(ctrl, constant.Socks5UDPAssociateCmd, model.AddrSpec{IP: net.IPv4zero, Port: 0}); err != nil {
		t.Fatal(err)
	}
	resp, err := model.ReadSocks5Response(ctrl)
	if err != nil || resp.Reply != constant.Socks5ReplySuccess {
		t.Fatalf("UDP associate reply failed: resp=%+v err=%v", resp, err)
	}

	udpClient, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: resp.BindAddr.Port})
	if err != nil {
		t.Fatal(err)
	}
	defer udpClient.Close()
	_ = udpClient.SetDeadline(time.Now().Add(3 * time.Second))

	// Valid SOCKS5 UDP datagram targeting 8.8.8.8:53
	pkt := []byte{0x00, 0x00, 0x00, 0x01, 8, 8, 8, 8, 0x00, 0x35, 'p', 'i', 'n', 'g'}
	if _, err := udpClient.Write(pkt); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 128)
	n, err := udpClient.Read(got)
	if err != nil || !bytes.Equal(got[:n], pkt) {
		t.Fatalf("UDP echo mismatch: n=%d err=%v got=%x", n, err, got[:n])
	}
}
