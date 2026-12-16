package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func main() {
	cfg := common.LoadConfig("juicity")
	workDir, err := common.WorkDir(cfg, "juicity")
	if err != nil {
		log.Fatalf("juicity: workdir failed: %v", err)
	}

	u := cfg.ParseURI()
	server := cfg.Server
	if cfg.ServerPort > 0 && server != "" && !strings.Contains(server, ":") {
		server = fmt.Sprintf("%s:%d", server, cfg.ServerPort)
	}
	uuid := ""
	password := ""
	sni := ""
	allowInsecure := false
	cc := "bbr"
	pinned := ""

	if u != nil {
		if u.Host != "" {
			server = u.Host
		}
		if u.User != nil {
			uuid = u.User.Username()
			if pw, ok := u.User.Password(); ok {
				password = pw
			}
		}
		q := u.Query()
		if v := q.Get("sni"); v != "" {
			sni = v
		}
		if v := q.Get("congestion_control"); v != "" {
			cc = v
		}
		if v := strings.ToLower(q.Get("allow_insecure")); v == "1" || v == "true" {
			allowInsecure = true
		}
		if v := q.Get("pinned_certchain_sha256"); v != "" {
			pinned = v
		}
	}

	if v := cfg.ExtraString("congestion_control"); v != "" {
		cc = v
	}
	if b, ok := cfg.ExtraBool("allow_insecure"); ok {
		allowInsecure = b
	}
	if sni == "" && server != "" {
		sni = strings.Split(server, ":")[0]
	}

	clientCfg := map[string]interface{}{
		"listen":             cfg.Listen,
		"server":             server,
		"uuid":               uuid,
		"password":           password,
		"sni":                sni,
		"allow_insecure":     allowInsecure,
		"congestion_control": cc,
		"log_level":          "info",
	}
	if pinned != "" {
		clientCfg["pinned_certchain_sha256"] = pinned
	}

	raw, _ := json.MarshalIndent(clientCfg, "", "  ")
	cfgPath := filepath.Join(workDir, "juicity.json")
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		log.Fatalf("juicity: write config failed: %v", err)
	}

	engine := common.SiblingBinary("libjuicity_engine.so")
	log.Printf("v4war-plugin[juicity]: starting %s on %s -> %s", engine, cfg.Listen, server)
	if err := common.ExecEngine(engine, []string{"run", "-c", cfgPath}); err != nil {
		log.Fatalf("juicity: exec failed: %v", err)
	}
}
