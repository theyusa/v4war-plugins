package main

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func buildJuicityConfig(cfg common.PluginConfig) (map[string]interface{}, error) {
	u := cfg.ParseURI()
	host, port := common.SplitHostPortDefault(cfg.Server, 443)
	if cfg.ServerPort > 0 {
		port = cfg.ServerPort
	}
	uuid := ""
	password := ""
	sni := ""
	allowInsecure := false
	cc := "bbr"
	pinned := ""

	if u != nil {
		if h := u.Hostname(); h != "" {
			host = h
		}
		if p, err := strconv.Atoi(u.Port()); err == nil && p > 0 {
			port = p
		}
		if u.User != nil {
			uuid = u.User.Username()
			if pw, ok := u.User.Password(); ok {
				password = pw
			}
		}
		q := u.Query()
		if v := strings.TrimSpace(q.Get("sni")); v != "" {
			sni = v
		}
		if v := strings.TrimSpace(q.Get("congestion_control")); v != "" {
			cc = v
		}
		if v := strings.ToLower(strings.TrimSpace(q.Get("allow_insecure"))); v == "1" || v == "true" {
			allowInsecure = true
		}
		if v := strings.TrimSpace(q.Get("pinned_certchain_sha256")); v != "" {
			pinned = v
		}
	}

	if v := cfg.ExtraString("uuid"); v != "" {
		uuid = v
	}
	if v := cfg.ExtraString("password"); v != "" {
		password = v
	}
	if v := cfg.ExtraString("sni"); v != "" {
		sni = v
	}
	if v := cfg.ExtraString("congestion_control"); v != "" {
		cc = v
	}
	if v := cfg.ExtraString("pinned_certchain_sha256"); v != "" {
		pinned = v
	}
	if b, ok := cfg.ExtraBool("allow_insecure"); ok {
		allowInsecure = b
	}

	if host == "" {
		return nil, errors.New("juicity: missing server address")
	}
	if uuid == "" {
		return nil, errors.New("juicity: missing uuid")
	}
	if password == "" {
		return nil, errors.New("juicity: missing password")
	}
	if sni == "" {
		sni = host
	}
	serverAddr := net.JoinHostPort(host, strconv.Itoa(port))

	listen := strings.TrimSpace(cfg.Listen)
	if listen == "" {
		listen = "127.0.0.1:0"
	}

	out := map[string]interface{}{
		"listen":             listen,
		"server":             serverAddr,
		"uuid":               uuid,
		"password":           password,
		"sni":                sni,
		"allow_insecure":     allowInsecure,
		"congestion_control": cc,
		"log_level":          "info",
	}
	if pinned != "" {
		out["pinned_certchain_sha256"] = pinned
	}
	return out, nil
}

func main() {
	cfg := common.LoadConfig("juicity")
	workDir, err := common.WorkDir(cfg, "juicity")
	if err != nil {
		log.Fatalf("juicity: workdir failed: %v", err)
	}

	clientCfg, err := buildJuicityConfig(cfg)
	if err != nil {
		log.Fatal(err)
	}

	raw, _ := json.MarshalIndent(clientCfg, "", "  ")
	cfgPath := filepath.Join(workDir, "juicity.json")
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		log.Fatalf("juicity: write config failed: %v", err)
	}

	engine := common.SiblingBinary("libjuicity_engine.so")
	log.Printf("v4war-plugin[juicity]: starting %s on %s -> %v", engine, cfg.Listen, clientCfg["server"])
	if err := common.ExecEngine(engine, []string{"run", "-c", cfgPath}); err != nil {
		log.Fatalf("juicity: exec failed: %v", err)
	}
}
