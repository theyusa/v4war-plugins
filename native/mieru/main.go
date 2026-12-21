package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	mieruclient "github.com/enfein/mieru/v3/apis/client"
	mierucommon "github.com/enfein/mieru/v3/apis/common"
	"github.com/enfein/mieru/v3/apis/constant"
	"github.com/enfein/mieru/v3/apis/model"
	"github.com/enfein/mieru/v3/pkg/appctl/appctlpb"
	"github.com/theyusa/v4war-plugins/native/common"
	"google.golang.org/protobuf/proto"
)

func buildMieruProfile(cfg common.PluginConfig) (*appctlpb.ClientProfile, string, error) {
	rawURI := strings.TrimSpace(cfg.LinkURI)

	// 1) mieru://<base64 protobuf ClientConfig> (no '@' before '#')
	if strings.HasPrefix(strings.ToLower(rawURI), "mieru://") {
		beforeHash := rawURI
		if idx := strings.IndexByte(beforeHash, '#'); idx >= 0 {
			beforeHash = beforeHash[:idx]
		}
		if !strings.Contains(beforeHash, "@") {
			prof, target, err := parseMieruProtobufLink(beforeHash[8:])
			if err != nil {
				return nil, "", err
			}
			applyMieruExtraOverrides(cfg, prof)
			return prof, target, nil
		}
	}

	// 2) mierus:// / URL + extra_config
	u := cfg.ParseURI()
	server, port := common.SplitHostPortDefault(cfg.Server, 0)
	if cfg.ServerPort > 0 {
		port = cfg.ServerPort
	}
	username := cfg.ExtraString("username")
	password := cfg.ExtraString("password")
	transport := cfg.ExtraString("transport")
	muxLevel := cfg.ExtraString("multiplexing")
	handshakeMode := cfg.ExtraString("handshake_mode")
	mtuVal := cfg.ExtraInt("mtu", 0)
	trafficPatternB64 := cfg.ExtraString("traffic_pattern")

	var linkBindings []*appctlpb.PortBinding
	if u != nil {
		if h := u.Hostname(); h != "" {
			server = h
		}
		if p, err := strconv.Atoi(u.Port()); err == nil && p > 0 {
			port = p
		}
		if u.User != nil {
			if un := u.User.Username(); un != "" && username == "" {
				username = un
			}
			if pw, ok := u.User.Password(); ok && pw != "" && password == "" {
				password = pw
			}
		}
		q := u.Query()
		if transport == "" {
			if prots := q["protocol"]; len(prots) > 0 && strings.TrimSpace(prots[0]) != "" {
				transport = prots[0]
			} else if t := q.Get("transport"); t != "" {
				transport = t
			}
		}
		if muxLevel == "" {
			muxLevel = q.Get("multiplexing")
		}
		if handshakeMode == "" {
			handshakeMode = q.Get("handshake-mode")
		}
		if mtuVal <= 0 {
			if m, err := strconv.Atoi(q.Get("mtu")); err == nil && m > 0 {
				mtuVal = m
			}
		}
		if trafficPatternB64 == "" {
			trafficPatternB64 = q.Get("traffic-pattern")
		}

		// Multi-port pairs in mierus:// (?port=9000&port=9001-9010&protocol=TCP&protocol=UDP)
		portsQ := q["port"]
		protosQ := q["protocol"]
		defaultProto := parseTransportProtocol(transport)
		for i, rawPort := range portsQ {
			pProto := defaultProto
			if i < len(protosQ) && strings.TrimSpace(protosQ[i]) != "" {
				pProto = parseTransportProtocol(protosQ[i])
			}
			if pb := buildPortBinding(rawPort, pProto); pb != nil {
				linkBindings = append(linkBindings, pb)
			}
		}
	}

	if server == "" {
		return nil, "", errors.New("mieru: missing server address")
	}

	defaultProto := parseTransportProtocol(transport)
	var bindings []*appctlpb.PortBinding
	bindings = append(bindings, linkBindings...)

	if len(bindings) == 0 && port > 0 {
		bindings = append(bindings, &appctlpb.PortBinding{
			Port:     proto.Int32(int32(port)),
			Protocol: defaultProto,
		})
	}
	for _, item := range strings.Split(cfg.ExtraString("server_ports"), ",") {
		if pb := buildPortBinding(item, defaultProto); pb != nil {
			bindings = append(bindings, pb)
		}
	}
	for _, item := range strings.Split(cfg.ExtraString("port_bindings"), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		portPart, protoPart, hasSlash := strings.Cut(item, "/")
		pProto := defaultProto
		if hasSlash && strings.TrimSpace(protoPart) != "" {
			pProto = parseTransportProtocol(protoPart)
		}
		if pb := buildPortBinding(portPart, pProto); pb != nil {
			bindings = append(bindings, pb)
		}
	}
	if len(bindings) == 0 {
		bindings = append(bindings, &appctlpb.PortBinding{
			Port:     proto.Int32(443),
			Protocol: defaultProto,
		})
	}

	ep := &appctlpb.ServerEndpoint{
		PortBindings: bindings,
	}
	if ip := net.ParseIP(server); ip != nil {
		ep.IpAddress = proto.String(ip.String())
	} else {
		ep.DomainName = proto.String(server)
	}

	profile := &appctlpb.ClientProfile{
		ProfileName: proto.String("v4war"),
		User: &appctlpb.User{
			Name:     proto.String(username),
			Password: proto.String(password),
		},
		Servers: []*appctlpb.ServerEndpoint{ep},
	}
	if mtuVal > 0 {
		profile.Mtu = proto.Int32(int32(mtuVal))
	}
	if lvl, ok := parseMux(muxLevel); ok {
		profile.Multiplexing = &appctlpb.MultiplexingConfig{Level: lvl.Enum()}
	}
	if hm, ok := parseHandshakeMode(handshakeMode); ok {
		profile.HandshakeMode = hm.Enum()
	}
	if tp, err := parseTrafficPattern(trafficPatternB64); err == nil && tp != nil {
		profile.TrafficPattern = tp
	}

	targetDesc := server
	if port > 0 {
		targetDesc = net.JoinHostPort(server, strconv.Itoa(port))
	}
	return profile, targetDesc, nil
}

func parseMieruProtobufLink(rawPayload string) (*appctlpb.ClientProfile, string, error) {
	dec, err := common.DecodeBase64Flexible(rawPayload)
	if err != nil {
		return nil, "", fmt.Errorf("mieru: invalid base64 config link: %w", err)
	}
	var clientCfg appctlpb.ClientConfig
	if err := proto.Unmarshal(dec, &clientCfg); err != nil {
		return nil, "", fmt.Errorf("mieru: invalid protobuf ClientConfig: %w", err)
	}
	profiles := clientCfg.GetProfiles()
	if len(profiles) == 0 {
		return nil, "", errors.New("mieru: ClientConfig contains no profiles")
	}
	chosen := profiles[0]
	if active := clientCfg.GetActiveProfile(); active != "" {
		for _, p := range profiles {
			if p.GetProfileName() == active {
				chosen = p
				break
			}
		}
	}
	if len(chosen.GetServers()) == 0 {
		return nil, "", errors.New("mieru: ClientProfile contains no servers")
	}
	srv := chosen.GetServers()[0]
	host := srv.GetDomainName()
	if host == "" {
		host = srv.GetIpAddress()
	}
	return chosen, host, nil
}

func applyMieruExtraOverrides(cfg common.PluginConfig, profile *appctlpb.ClientProfile) {
	if u := cfg.ExtraString("username"); u != "" {
		if profile.User == nil {
			profile.User = &appctlpb.User{}
		}
		profile.User.Name = proto.String(u)
	}
	if pw := cfg.ExtraString("password"); pw != "" {
		if profile.User == nil {
			profile.User = &appctlpb.User{}
		}
		profile.User.Password = proto.String(pw)
	}
	if m := cfg.ExtraInt("mtu", 0); m > 0 {
		profile.Mtu = proto.Int32(int32(m))
	}
	if lvl, ok := parseMux(cfg.ExtraString("multiplexing")); ok {
		profile.Multiplexing = &appctlpb.MultiplexingConfig{Level: lvl.Enum()}
	}
	if hm, ok := parseHandshakeMode(cfg.ExtraString("handshake_mode")); ok {
		profile.HandshakeMode = hm.Enum()
	}
	if tp, err := parseTrafficPattern(cfg.ExtraString("traffic_pattern")); err == nil && tp != nil {
		profile.TrafficPattern = tp
	}
}

func buildPortBinding(raw string, protoEnum *appctlpb.TransportProtocol) *appctlpb.PortBinding {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if strings.Contains(s, "-") {
		return &appctlpb.PortBinding{
			PortRange: proto.String(s),
			Protocol:  protoEnum,
		}
	}
	p, err := strconv.Atoi(s)
	if err != nil || p <= 0 || p > 65535 {
		return nil
	}
	return &appctlpb.PortBinding{
		Port:     proto.Int32(int32(p)),
		Protocol: protoEnum,
	}
}

func parseTransportProtocol(raw string) *appctlpb.TransportProtocol {
	if strings.EqualFold(strings.TrimSpace(raw), "UDP") {
		return appctlpb.TransportProtocol_UDP.Enum()
	}
	return appctlpb.TransportProtocol_TCP.Enum()
}

func parseMux(raw string) (appctlpb.MultiplexingLevel, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "OFF", "MULTIPLEXING_OFF":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_OFF, true
	case "LOW", "MULTIPLEXING_LOW":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_LOW, true
	case "MIDDLE", "MEDIUM", "MULTIPLEXING_MIDDLE":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_MIDDLE, true
	case "HIGH", "MULTIPLEXING_HIGH":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_HIGH, true
	case "MULTIPLEXING_DEFAULT":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_DEFAULT, true
	default:
		return appctlpb.MultiplexingLevel_MULTIPLEXING_LOW, false
	}
}

func parseHandshakeMode(raw string) (appctlpb.HandshakeMode, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "HANDSHAKE_STANDARD", "STANDARD":
		return appctlpb.HandshakeMode_HANDSHAKE_STANDARD, true
	case "HANDSHAKE_NO_WAIT", "NO_WAIT", "NOWAIT":
		return appctlpb.HandshakeMode_HANDSHAKE_NO_WAIT, true
	case "HANDSHAKE_DEFAULT", "DEFAULT":
		return appctlpb.HandshakeMode_HANDSHAKE_DEFAULT, true
	default:
		return appctlpb.HandshakeMode_HANDSHAKE_DEFAULT, false
	}
}

func parseTrafficPattern(raw string) (*appctlpb.TrafficPattern, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	dec, err := common.DecodeBase64Flexible(s)
	if err != nil {
		return nil, err
	}
	var tp appctlpb.TrafficPattern
	if err := proto.Unmarshal(dec, &tp); err != nil {
		return nil, err
	}
	return &tp, nil
}

func handleSocks5(client net.Conn, mc mieruclient.ClientNetworkService) {
	defer client.Close()
	buf := make([]byte, 512)
	if _, err := io.ReadAtLeast(client, buf[:2], 2); err != nil || buf[0] != constant.Socks5Version {
		return
	}
	nMethods := int(buf[1])
	if _, err := io.ReadFull(client, buf[:nMethods]); err != nil {
		return
	}
	if _, err := client.Write([]byte{constant.Socks5Version, constant.Socks5NoAuth}); err != nil {
		return
	}

	req := &model.Request{}
	if err := req.ReadFromSocks5(client); err != nil {
		return
	}

	switch req.Command {
	case constant.Socks5ConnectCmd:
		handleConnect(client, mc, req.DstAddr)
	case constant.Socks5UDPAssociateCmd:
		handleUDPAssociate(client, mc)
	default:
		_ = model.WriteSocks5Response(client, constant.Socks5ReplyCommandNotSupported, model.AddrSpec{IP: net.IPv4zero, Port: 0})
	}
}

func handleConnect(client net.Conn, mc mieruclient.ClientNetworkService, dst model.AddrSpec) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	remote, err := mc.DialContext(ctx, model.NetAddrSpec{Net: "tcp", AddrSpec: dst})
	cancel()
	if err != nil {
		_ = model.WriteSocks5Response(client, constant.Socks5ReplyConnectionRefused, model.AddrSpec{IP: net.IPv4zero, Port: 0})
		return
	}
	defer remote.Close()

	if err := model.WriteSocks5Response(client, constant.Socks5ReplySuccess, model.AddrSpec{IP: net.IPv4zero, Port: 0}); err != nil {
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(remote, client)
		if cw, ok := remote.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(client, remote)
		if cw, ok := client.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	wg.Wait()
}

func handleUDPAssociate(ctrl net.Conn, mc mieruclient.ClientNetworkService) {
	udpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		_ = model.WriteSocks5Response(ctrl, constant.Socks5ReplyServerFailure, model.AddrSpec{IP: net.IPv4zero, Port: 0})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	remote, err := mc.DialContext(ctx, model.NetAddrSpec{
		Net:      "udp",
		AddrSpec: model.AddrSpec{IP: net.IPv4zero, Port: 0},
	})
	cancel()
	if err != nil {
		_ = udpConn.Close()
		_ = model.WriteSocks5Response(ctrl, constant.Socks5ReplyServerFailure, model.AddrSpec{IP: net.IPv4zero, Port: 0})
		return
	}

	localAddr := udpConn.LocalAddr().(*net.UDPAddr)
	if err := model.WriteSocks5Response(ctrl, constant.Socks5ReplySuccess, model.AddrSpec{
		IP:   net.IPv4(127, 0, 0, 1),
		Port: localAddr.Port,
	}); err != nil {
		_ = udpConn.Close()
		_ = remote.Close()
		return
	}

	tunnel := mierucommon.NewPacketOverStreamTunnel(remote)
	var clientAddr atomic.Pointer[net.UDPAddr]
	var closeOnce sync.Once
	closeAll := func() {
		closeOnce.Do(func() {
			_ = udpConn.Close()
			_ = tunnel.Close()
			_ = ctrl.Close()
		})
	}
	defer closeAll()

	var wg sync.WaitGroup
	wg.Add(3)

	// 1) Watch TCP control connection for EOF (ends SOCKS5 UDP association)
	go func() {
		defer wg.Done()
		var scratch [1]byte
		_, _ = ctrl.Read(scratch[:])
		closeAll()
	}()

	// 2) Local UDP client -> mieru PacketOverStreamTunnel
	go func() {
		defer wg.Done()
		buf := make([]byte, 65536)
		for {
			n, src, err := udpConn.ReadFromUDP(buf)
			if err != nil {
				closeAll()
				return
			}
			if src != nil {
				cp := *src
				clientAddr.Store(&cp)
			}
			// Drop fragmented or malformed SOCKS5 UDP headers (RFC 1928: FRAG=0 required)
			if n < 4 || buf[2] != 0x00 {
				continue
			}
			if _, err := tunnel.Write(buf[:n]); err != nil {
				closeAll()
				return
			}
		}
	}()

	// 3) mieru PacketOverStreamTunnel -> Local UDP client
	go func() {
		defer wg.Done()
		buf := make([]byte, 65536)
		for {
			n, err := tunnel.Read(buf)
			if err != nil {
				closeAll()
				return
			}
			dst := clientAddr.Load()
			if dst == nil || n == 0 {
				continue
			}
			if _, err := udpConn.WriteToUDP(buf[:n], dst); err != nil {
				closeAll()
				return
			}
		}
	}()

	wg.Wait()
}

func clientConfig(profile *appctlpb.ClientProfile) *mieruclient.ClientConfig {
	// Mieru installs NilDNSResolver when Resolver is omitted. Domain-based
	// server endpoints then fail before either TCP or UDP can dial.
	return &mieruclient.ClientConfig{Profile: profile, Resolver: net.DefaultResolver}
}

func main() {
	cfg := common.LoadConfig("mieru")
	profile, targetDesc, err := buildMieruProfile(cfg)
	if err != nil {
		log.Fatal(err)
	}

	mc := mieruclient.NewClient()
	if err := mc.Store(clientConfig(profile)); err != nil {
		log.Fatalf("mieru: store config failed: %v", err)
	}
	if err := mc.Start(); err != nil {
		log.Fatalf("mieru: start client failed: %v", err)
	}
	defer func() { _ = mc.Stop() }()

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatalf("mieru: listen %s failed: %v", cfg.Listen, err)
	}
	defer ln.Close()
	log.Printf("v4war-plugin[mieru]: SOCKS5 (TCP+UDP) ready on %s -> %s", ln.Addr().String(), targetDesc)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		_ = ln.Close()
		_ = mc.Stop()
		os.Exit(0)
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go handleSocks5(conn, mc)
	}
}
