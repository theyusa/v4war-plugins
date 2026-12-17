package main

import (
	"errors"
	"log"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func buildNaiveArgs(cfg common.PluginConfig) ([]string, error) {
	u := cfg.ParseURI()

	scheme := "https"
	server := strings.TrimSpace(cfg.Server)
	port := cfg.ServerPort
	username := cfg.ExtraString("username")
	password := cfg.ExtraString("password")
	sni := cfg.ExtraString("sni")
	extraHeaders := cfg.ExtraString("extra_headers")
	insecureConc := cfg.ExtraString("concurrency")
	padding := true
	hasPaddingOverride := false

	if useQuic, ok := cfg.ExtraBool("quic"); ok && useQuic {
		scheme = "quic"
	}

	if u != nil {
		if strings.EqualFold(u.Scheme, "naive+quic") || strings.EqualFold(u.Scheme, "quic") {
			scheme = "quic"
		}
		if h := u.Hostname(); h != "" {
			server = h
		}
		if p, err := strconv.Atoi(u.Port()); err == nil && p > 0 {
			port = p
		}
		if u.User != nil {
			if un := u.User.Username(); un != "" {
				username = un
			}
			if pw, ok := u.User.Password(); ok && pw != "" {
				password = pw
			}
		}
		q := u.Query()
		if sni == "" {
			if v := strings.TrimSpace(q.Get("sni")); v != "" {
				sni = v
			}
		}
		if extraHeaders == "" {
			if v := q.Get("extra-headers"); v != "" {
				extraHeaders = v
			} else if v := q.Get("extra_headers"); v != "" {
				extraHeaders = v
			}
		}
		if insecureConc == "" || insecureConc == "0" || insecureConc == "1" {
			if v := strings.TrimSpace(q.Get("insecure-concurrency")); v != "" {
				insecureConc = v
			} else if v := strings.TrimSpace(q.Get("concurrency")); v != "" {
				insecureConc = v
			}
		}
		if v := strings.ToLower(strings.TrimSpace(q.Get("padding"))); v != "" {
			hasPaddingOverride = true
			padding = !(v == "false" || v == "0" || v == "no" || v == "off")
		}
	}

	if b, ok := cfg.ExtraBool("padding"); ok {
		hasPaddingOverride = true
		padding = b
	}

	if server == "" && sni == "" {
		return nil, errors.New("naive: missing proxy URI or server")
	}
	if server == "" {
		server = sni
	}
	if port <= 0 {
		port = 443
	}

	proxyHost := server
	var hostResolverRules string
	if sni != "" && !strings.EqualFold(sni, server) {
		proxyHost = sni
		hostResolverRules = "MAP " + sni + " " + strings.Trim(server, "[]")
	}

	proxyURL := &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(proxyHost, strconv.Itoa(port)),
	}
	if username != "" || password != "" {
		proxyURL.User = url.UserPassword(username, password)
	}

	listen := strings.TrimSpace(cfg.Listen)
	if listen == "" {
		listen = "127.0.0.1:0"
	}

	args := []string{
		"--listen=socks://" + listen,
		"--proxy=" + proxyURL.String(),
	}
	if hostResolverRules != "" {
		args = append(args, "--host-resolver-rules="+hostResolverRules)
	}
	if insecureConc != "" && insecureConc != "0" && insecureConc != "1" {
		args = append(args, "--insecure-concurrency="+insecureConc)
	} else if b, ok := cfg.ExtraBool("insecure_concurrency"); ok && b {
		args = append(args, "--insecure-concurrency=2")
	}
	if normHdr := normalizeExtraHeaders(extraHeaders); normHdr != "" {
		args = append(args, "--extra-headers="+normHdr)
	}
	if hasPaddingOverride && !padding {
		args = append(args, "--no-padding")
	}
	return args, nil
}

func normalizeExtraHeaders(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	var out []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\r\n")
}

func main() {
	cfg := common.LoadConfig("naive")
	args, err := buildNaiveArgs(cfg)
	if err != nil {
		log.Fatal(err)
	}

	engine := common.SiblingBinary("libnaive_engine.so")
	log.Printf("v4war-plugin[naive]: starting %s on %s", engine, cfg.Listen)
	if err := common.ExecEngine(engine, args); err != nil {
		log.Fatalf("naive: exec failed: %v", err)
	}
}
