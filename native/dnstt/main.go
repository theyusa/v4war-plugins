package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func main() {
	cfg := common.LoadConfig("dnstt")
	u := cfg.ParseURI()

	domain := strings.TrimSpace(cfg.Server)
	pubkey := ""
	transport := strings.ToLower(cfg.ExtraString("transport"))
	resolver := cfg.ExtraString("resolver")
	utlsFP := cfg.ExtraString("utls")

	if u != nil {
		q := u.Query()
		if v := q.Get("domain"); v != "" {
			domain = v
		} else if u.Host != "" && domain == "" {
			domain = u.Hostname()
		}
		if v := q.Get("pubkey"); v != "" {
			pubkey = v
		}
		switch {
		case q.Get("doh") != "":
			transport = "doh"
			resolver = q.Get("doh")
		case q.Get("dot") != "":
			transport = "dot"
			resolver = q.Get("dot")
		case q.Get("udp") != "":
			transport = "udp"
			resolver = q.Get("udp")
		}
		if utlsFP == "" && q.Get("utls") != "" {
			utlsFP = q.Get("utls")
		}
	}

	if transport == "" {
		transport = "doh"
	}
	if resolver == "" {
		switch transport {
		case "doh":
			resolver = "https://dns.google/dns-query"
		case "dot":
			resolver = "dns.google:853"
		default:
			resolver = "8.8.8.8:53"
		}
	}

	var args []string
	switch transport {
	case "doh":
		args = append(args, "-doh", resolver)
	case "dot":
		args = append(args, "-dot", resolver)
	default:
		args = append(args, "-udp", resolver)
	}
	if pubkey != "" {
		args = append(args, "-pubkey", pubkey)
	}
	if utlsFP != "" {
		args = append(args, "-utls", mapUTLS(utlsFP))
	}
	if domain == "" {
		log.Fatalf("dnstt: missing tunnel domain")
	}
	args = append(args, domain, cfg.Listen)

	engine := common.SiblingBinary("libdnstt_engine.so")
	log.Printf("v4war-plugin[dnstt]: starting %s on %s (transport=%s domain=%s)", engine, cfg.Listen, transport, domain)
	if err := common.ExecEngine(engine, args); err != nil {
		log.Fatalf("dnstt: exec failed: %v", err)
	}
}

func mapUTLS(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "chrome":
		return "Chrome"
	case "firefox":
		return "Firefox"
	case "none":
		return "none"
	default:
		return fmt.Sprintf("3*Firefox,2*Chrome,1*iOS")
	}
}
