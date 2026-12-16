package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func main() {
	cfg := common.LoadConfig("naive")
	u := cfg.ParseURI()

	proxyURL := ""
	if u != nil {
		cloned := *u
		switch strings.ToLower(cloned.Scheme) {
		case "naive+quic":
			cloned.Scheme = "quic"
		default:
			cloned.Scheme = "https"
		}
		cloned.RawQuery = ""
		cloned.Fragment = ""
		proxyURL = cloned.String()
	} else if cfg.Server != "" {
		port := cfg.ServerPort
		if port <= 0 {
			port = 443
		}
		proxyURL = fmt.Sprintf("https://%s:%d", cfg.Server, port)
	}
	if proxyURL == "" {
		log.Fatalf("naive: missing proxy URI or server")
	}

	args := []string{
		"--listen=socks://" + cfg.Listen,
		"--proxy=" + proxyURL,
	}
	if n := cfg.ExtraString("concurrency"); n != "" && n != "0" && n != "1" {
		args = append(args, "--insecure-concurrency="+n)
	} else if b, ok := cfg.ExtraBool("insecure_concurrency"); ok && b {
		args = append(args, "--insecure-concurrency=2")
	}
	if hdrs := cfg.ExtraString("extra_headers"); hdrs != "" {
		args = append(args, "--extra-headers="+hdrs)
	}

	engine := common.SiblingBinary("libnaive_engine.so")
	log.Printf("v4war-plugin[naive]: starting %s on %s", engine, cfg.Listen)
	if err := common.ExecEngine(engine, args); err != nil {
		log.Fatalf("naive: exec failed: %v", err)
	}
}
