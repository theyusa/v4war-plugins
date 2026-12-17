package main

import (
	"errors"
	"log"
	"net"
	"strconv"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func buildDnsttArgs(cfg common.PluginConfig) ([]string, []string, error) {
	domain := strings.TrimSpace(cfg.Server)
	pubkey := ""
	transport := strings.ToLower(cfg.ExtraString("transport"))
	resolver := cfg.ExtraString("resolver")
	utlsFP := cfg.ExtraString("utls")
	backend := strings.ToLower(cfg.ExtraString("backend"))
	var warnings []string

	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.LinkURI)), "dnst://") {
		if d, err := common.DecodeDnstLink(cfg.LinkURI); err == nil {
			if d.Domain != "" {
				domain = d.Domain
			}
			if v := strings.TrimSpace(d.Params["pubkey"]); v != "" {
				pubkey = v
			}
			if d.Backend != "" && backend == "" {
				backend = d.Backend
			}
			if resolver == "" && len(d.Resolvers) > 0 {
				resolver = d.Resolvers[0]
			}
		}
	} else if u := cfg.ParseURI(); u != nil {
		q := u.Query()
		if v := strings.TrimSpace(q.Get("domain")); v != "" {
			domain = v
		} else if u.Host != "" && domain == "" {
			domain = u.Hostname()
		}
		if v := strings.TrimSpace(q.Get("pubkey")); v != "" {
			pubkey = v
		}
		switch {
		case q.Get("doh") != "":
			if transport == "" {
				transport = "doh"
			}
			if resolver == "" {
				resolver = q.Get("doh")
			}
		case q.Get("dot") != "":
			if transport == "" {
				transport = "dot"
			}
			if resolver == "" {
				resolver = q.Get("dot")
			}
		case q.Get("udp") != "":
			if transport == "" {
				transport = "udp"
			}
			if resolver == "" {
				resolver = q.Get("udp")
			}
		case q.Get("resolver") != "":
			if resolver == "" {
				resolver = q.Get("resolver")
			}
		}
		if t := strings.ToLower(strings.TrimSpace(q.Get("transport"))); t != "" && cfg.ExtraString("transport") == "" {
			transport = t
		}
		if utlsFP == "" && q.Get("utls") != "" {
			utlsFP = q.Get("utls")
		}
	}

	if v := cfg.ExtraString("domain"); v != "" {
		domain = v
	}
	if v := cfg.ExtraString("pubkey"); v != "" {
		pubkey = v
	}
	if backend == "ssh" {
		warnings = append(warnings, "v4war-plugin[dnstt]: backend=ssh requires chaining an SSH outbound over this DNSTT profile")
	}

	switch transport {
	case "", "doh":
		transport = "doh"
	case "dot", "udp":
	default:
		return nil, warnings, errors.New("dnstt: unsupported transport " + transport)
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
	} else if transport == "dot" || transport == "udp" {
		defPort := 53
		if transport == "dot" {
			defPort = 853
		}
		h, p := common.SplitHostPortDefault(resolver, defPort)
		if h != "" {
			resolver = net.JoinHostPort(h, strconv.Itoa(p))
		}
	}

	if domain == "" {
		return nil, warnings, errors.New("dnstt: missing tunnel domain")
	}

	listen := strings.TrimSpace(cfg.Listen)
	if listen == "" {
		listen = "127.0.0.1:0"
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
	args = append(args, domain, listen)
	return args, warnings, nil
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
		return "3*Firefox,2*Chrome,1*iOS"
	}
}

func main() {
	cfg := common.LoadConfig("dnstt")
	args, warnings, err := buildDnsttArgs(cfg)
	for _, w := range warnings {
		log.Print(w)
	}
	if err != nil {
		log.Fatal(err)
	}

	engine := common.SiblingBinary("libdnstt_engine.so")
	log.Printf("v4war-plugin[dnstt]: starting %s on %s", engine, cfg.Listen)
	if err := common.ExecEngine(engine, args); err != nil {
		log.Fatalf("dnstt: exec failed: %v", err)
	}
}
