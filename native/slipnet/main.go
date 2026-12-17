package main

import (
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func buildSlipnetArgs(cfg common.PluginConfig, workDir string) ([]string, error) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(cfg.Listen))
	if err != nil {
		host = "127.0.0.1"
		portStr = "5201"
	}

	domain := strings.TrimSpace(cfg.Server)
	var resolvers []string
	keepaliveSec := cfg.ExtraString("keepalive")
	congestion := strings.ToLower(cfg.ExtraString("congestion_control"))
	cert := cfg.ExtraString("cert")
	authoritative, hasAuth := cfg.ExtraBool("authoritative")
	gso, _ := cfg.ExtraBool("gso")

	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.LinkURI)), "dnst://") {
		if d, err := common.DecodeDnstLink(cfg.LinkURI); err == nil {
			if d.Domain != "" {
				domain = d.Domain
			}
			if cert == "" && d.Params["cert"] != "" {
				cert = d.Params["cert"]
			}
			if keepaliveSec == "" && d.Params["keepalive"] != "" {
				keepaliveSec = d.Params["keepalive"]
			}
			if len(d.Resolvers) > 0 {
				resolvers = append(resolvers, d.Resolvers...)
			}
		}
	} else if u := cfg.ParseURI(); u != nil {
		q := u.Query()
		if v := strings.TrimSpace(q.Get("domain")); v != "" {
			domain = v
		} else if u.Host != "" && domain == "" {
			domain = u.Hostname()
		}
		for _, raw := range q["resolver"] {
			for _, part := range strings.Split(raw, ",") {
				if s := strings.TrimSpace(part); s != "" {
					resolvers = append(resolvers, s)
				}
			}
		}
		for _, raw := range strings.Split(q.Get("resolvers"), ",") {
			if s := strings.TrimSpace(raw); s != "" {
				resolvers = append(resolvers, s)
			}
		}
		if keepaliveSec == "" && q.Get("keepalive") != "" {
			keepaliveSec = q.Get("keepalive")
		}
		if congestion == "" {
			if v := strings.TrimSpace(q.Get("cc")); v != "" {
				congestion = strings.ToLower(v)
			} else if v := strings.TrimSpace(q.Get("congestion_control")); v != "" {
				congestion = strings.ToLower(v)
			}
		}
		if cert == "" && q.Get("cert") != "" {
			cert = q.Get("cert")
		}
		if !hasAuth {
			if v := strings.ToLower(strings.TrimSpace(q.Get("authoritative"))); v == "1" || v == "true" {
				authoritative = true
			}
		}
	}

	if v := cfg.ExtraString("domain"); v != "" {
		domain = v
	}
	if extraResList := cfg.ExtraStringList("resolvers"); len(extraResList) > 0 {
		resolvers = extraResList
	} else if single := cfg.ExtraString("resolver"); single != "" {
		var parsed []string
		for _, part := range strings.Split(single, ",") {
			if s := strings.TrimSpace(part); s != "" {
				parsed = append(parsed, s)
			}
		}
		if len(parsed) > 0 {
			resolvers = parsed
		}
	}

	if domain == "" {
		return nil, errors.New("slipnet: missing tunnel domain")
	}
	if len(resolvers) == 0 {
		resolvers = []string{"8.8.8.8:53"}
	}

	args := []string{
		"--tcp-listen-host", host,
		"--tcp-listen-port", portStr,
		"--domain", domain,
	}
	for _, r := range resolvers {
		h, p := common.SplitHostPortDefault(r, 53)
		if h == "" {
			continue
		}
		if authoritative {
			args = append(args, "--authoritative", net.JoinHostPort(h, strconv.Itoa(p)))
		} else {
			args = append(args, "--resolver", net.JoinHostPort(h, strconv.Itoa(p)))
		}
	}
	if congestion != "" {
		args = append(args, "--congestion-control", congestion)
	}
	if keepaliveSec != "" {
		if sec, err := strconv.Atoi(strings.TrimSpace(keepaliveSec)); err == nil && sec > 0 {
			args = append(args, "--keep-alive-interval", strconv.Itoa(sec*1000))
		}
	}
	if gso {
		args = append(args, "--gso")
	}
	if cert = strings.TrimSpace(cert); cert != "" {
		if strings.Contains(cert, "-----BEGIN") {
			if workDir == "" {
				return nil, errors.New("slipnet: missing workdir for inline cert")
			}
			certPath := filepath.Join(workDir, "cert.pem")
			if err := os.WriteFile(certPath, []byte(cert+"\n"), 0o600); err != nil {
				return nil, err
			}
			args = append(args, "--cert", certPath)
		} else {
			args = append(args, "--cert", cert)
		}
	}

	return args, nil
}

func main() {
	cfg := common.LoadConfig("slipnet")
	workDir, err := common.WorkDir(cfg, "slipnet")
	if err != nil {
		log.Fatalf("slipnet: workdir failed: %v", err)
	}

	args, err := buildSlipnetArgs(cfg, workDir)
	if err != nil {
		log.Fatal(err)
	}

	engine := common.SiblingBinary("libslipnet_engine.so")
	log.Printf("v4war-plugin[slipnet]: starting %s on %s", engine, cfg.Listen)
	if err := common.ExecEngine(engine, args); err != nil {
		log.Fatalf("slipnet: exec failed: %v", err)
	}
}
