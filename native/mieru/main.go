package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	mieruclient "github.com/enfein/mieru/v3/apis/client"
	"github.com/enfein/mieru/v3/pkg/appctl/appctlpb"
	"github.com/theyusa/v4war-plugins/native/common"
	"google.golang.org/protobuf/proto"
)

type tcpTargetAddr struct {
	addr string
}

func (a tcpTargetAddr) Network() string { return "tcp" }
func (a tcpTargetAddr) String() string  { return a.addr }

func main() {
	cfg := common.LoadConfig("mieru")
	u := cfg.ParseURI()

	server := strings.TrimSpace(cfg.Server)
	port := cfg.ServerPort
	username := ""
	password := ""
	transport := cfg.ExtraString("transport")
	muxLevel := cfg.ExtraString("multiplexing")
	mtuVal, _ := strconv.Atoi(cfg.ExtraString("mtu"))

	if u != nil {
		if u.Hostname() != "" {
			server = u.Hostname()
		}
		if p, err := strconv.Atoi(u.Port()); err == nil && p > 0 {
			port = p
		}
		if u.User != nil {
			username = u.User.Username()
			if pw, ok := u.User.Password(); ok {
				password = pw
			}
		}
		q := u.Query()
		if transport == "" {
			transport = q.Get("transport")
		}
		if muxLevel == "" {
			muxLevel = q.Get("multiplexing")
		}
		if mtuVal <= 0 {
			if m, err := strconv.Atoi(q.Get("mtu")); err == nil && m > 0 {
				mtuVal = m
			}
		}
	}
	if port <= 0 {
		port = 443
	}
	if server == "" {
		log.Fatalf("mieru: missing server address")
	}

	protoEnum := appctlpb.TransportProtocol_TCP.Enum()
	if strings.EqualFold(transport, "UDP") {
		protoEnum = appctlpb.TransportProtocol_UDP.Enum()
	}

	ep := &appctlpb.ServerEndpoint{
		PortBindings: []*appctlpb.PortBinding{
			{
				Port:     proto.Int32(int32(port)),
				Protocol: protoEnum,
			},
		},
	}
	if net.ParseIP(server) != nil {
		ep.IpAddress = proto.String(server)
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

	mc := mieruclient.NewClient()
	if err := mc.Store(&mieruclient.ClientConfig{Profile: profile}); err != nil {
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
	log.Printf("v4war-plugin[mieru]: SOCKS5 ready on %s -> %s:%d", ln.Addr().String(), server, port)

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

func parseMux(raw string) (appctlpb.MultiplexingLevel, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "OFF":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_OFF, true
	case "LOW":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_LOW, true
	case "MIDDLE", "MEDIUM":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_MIDDLE, true
	case "HIGH":
		return appctlpb.MultiplexingLevel_MULTIPLEXING_HIGH, true
	default:
		return appctlpb.MultiplexingLevel_MULTIPLEXING_LOW, false
	}
}

func handleSocks5(client net.Conn, mc mieruclient.Client) {
	defer client.Close()
	buf := make([]byte, 512)
	if _, err := io.ReadAtLeast(client, buf[:2], 2); err != nil || buf[0] != 0x05 {
		return
	}
	nMethods := int(buf[1])
	if _, err := io.ReadFull(client, buf[:nMethods]); err != nil {
		return
	}
	if _, err := client.Write([]byte{0x05, 0x00}); err != nil {
		return
	}
	if _, err := io.ReadFull(client, buf[:4]); err != nil {
		return
	}
	if buf[1] != 0x01 {
		_, _ = client.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	var host string
	switch buf[3] {
	case 0x01:
		if _, err := io.ReadFull(client, buf[:4]); err != nil {
			return
		}
		host = net.IP(buf[:4]).String()
	case 0x03:
		if _, err := io.ReadFull(client, buf[:1]); err != nil {
			return
		}
		dLen := int(buf[0])
		if _, err := io.ReadFull(client, buf[:dLen]); err != nil {
			return
		}
		host = string(buf[:dLen])
	case 0x04:
		if _, err := io.ReadFull(client, buf[:16]); err != nil {
			return
		}
		host = net.IP(buf[:16]).String()
	default:
		return
	}
	if _, err := io.ReadFull(client, buf[:2]); err != nil {
		return
	}
	port := int(buf[0])<<8 | int(buf[1])
	target := net.JoinHostPort(host, fmt.Sprintf("%d", port))

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	remote, err := mc.DialContext(ctx, tcpTargetAddr{addr: target})
	cancel()
	if err != nil {
		_, _ = client.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer remote.Close()
	if _, err := client.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}

	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(remote, client); done <- struct{}{} }()
	go func() { _, _ = io.Copy(client, remote); done <- struct{}{} }()
	<-done
}
