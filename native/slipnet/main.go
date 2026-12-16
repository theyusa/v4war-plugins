package main

import (
	"log"
	"net"
	"strconv"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func main() {
	cfg := common.LoadConfig("slipnet")
	u := cfg.ParseURI()

	host, portStr, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		host = "127.0.0.1"
		portStr = "5201"
	}

	domain := strings.TrimSpace(cfg.Server)
	resolver := cfg.ExtraString("resolver")
	keepaliveSec := cfg.ExtraString("keepalive")

	if u != nil {
		q := u.Query()
		if v := q.Get("domain"); v != "" {
			domain = v
		} else if u.Hostname() != "" && domain == "" {
			domain = u.Hostname()
		}
		if resolver == "" && q.Get("resolver") != "" {
			resolver = q.Get("resolver")
		}
		if keepaliveSec == "" && q.Get("keepalive") != "" {
			keepaliveSec = q.Get("keepalive")
		}
	}
	if resolver == "" {
		resolver = "8.8.8.8:53"
	} else if !strings.Contains(resolver, ":") {
		resolver += ":53"
	}

	args := []string{
		"--tcp-listen-host", host,
		"--tcp-listen-port", portStr,
		"--resolver", resolver,
	}
	if domain != "" {
		args = append(args, "--domain", domain)
	}
	if sec, err := strconv.Atoi(keepaliveSec); err == nil && sec > 0 {
		args = append(args, "--keep-alive-interval", strconv.Itoa(sec*1000))
	}

	engine := common.SiblingBinary("libslipnet_engine.so")
	log.Printf("v4war-plugin[slipnet]: starting %s on %s:%s", engine, host, portStr)
	if err := common.ExecEngine(engine, args); err != nil {
		log.Fatalf("slipnet: exec failed: %v", err)
	}
}
