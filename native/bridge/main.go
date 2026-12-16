package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

var (
	defaultProtocol = "plugin"
	pluginVersion   = "1.0.0"
)

type pluginConfig struct {
	Listen      string                 `json:"listen"`
	Protocol    string                 `json:"protocol"`
	Server      string                 `json:"server"`
	ServerPort  int                    `json:"server_port"`
	LinkURI     string                 `json:"link_uri"`
	ExtraConfig map[string]interface{} `json:"extra_config"`
}

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:0", "Loopback SOCKS5 listen address")
	uri := flag.String("uri", "", "Protocol URI")
	configPath := flag.String("config", "", "Path to V4War plugin config JSON")
	flag.Parse()

	cfg := pluginConfig{
		Listen:   strings.TrimSpace(*listenAddr),
		Protocol: defaultProtocol,
		LinkURI:  strings.TrimSpace(*uri),
	}
	if *configPath != "" {
		if raw, err := os.ReadFile(*configPath); err == nil {
			_ = json.Unmarshal(raw, &cfg)
		}
	}
	if v := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_PORT")); v != "" && (cfg.Listen == "" || strings.HasSuffix(cfg.Listen, ":0")) {
		cfg.Listen = "127.0.0.1:" + v
	}

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatalf("v4war-plugin[%s v%s]: listen %s failed: %v", cfg.Protocol, pluginVersion, cfg.Listen, err)
	}
	defer ln.Close()

	log.Printf("v4war-plugin[%s v%s]: SOCKS5 listener ready on %s (server=%s:%d)",
		cfg.Protocol, pluginVersion, ln.Addr().String(), cfg.Server, cfg.ServerPort)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		_ = ln.Close()
		os.Exit(0)
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go handleSocks5(conn, cfg)
	}
}

func handleSocks5(client net.Conn, cfg pluginConfig) {
	defer client.Close()
	buf := make([]byte, 512)

	// Method greeting: VER | NMETHODS | METHODS...
	n, err := io.ReadAtLeast(client, buf[:2], 2)
	if err != nil || n < 2 || buf[0] != 0x05 {
		return
	}
	nMethods := int(buf[1])
	if _, err := io.ReadFull(client, buf[:nMethods]); err != nil {
		return
	}
	if _, err := client.Write([]byte{0x05, 0x00}); err != nil {
		return
	}

	// CONNECT request: VER | CMD | RSV | ATYP | DST.ADDR | DST.PORT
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

	_ = cfg
	// Bridge baseline logs request & cleanly reports host unreachable until protocol transport binary/hook binds.
	log.Printf("v4war-plugin[%s]: SOCKS5 CONNECT target=%s", cfg.Protocol, target)
	_, _ = client.Write([]byte{0x05, 0x04, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
}
