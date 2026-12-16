package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func main() {
	cfg := common.LoadConfig("masterdns")
	workDir, err := common.WorkDir(cfg, "masterdns")
	if err != nil {
		log.Fatalf("masterdns: workdir failed: %v", err)
	}

	host, portStr, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		host = "127.0.0.1"
		portStr = "18000"
	}
	port, _ := strconv.Atoi(portStr)
	if port <= 0 {
		port = 18000
	}

	u := cfg.ParseURI()
	domain := strings.TrimSpace(cfg.Server)
	encKey := ""
	encMethod := 1
	var resolvers []string

	if u != nil {
		q := u.Query()
		if v := q.Get("domain"); v != "" {
			domain = v
		} else if u.Hostname() != "" && domain == "" {
			domain = u.Hostname()
		}
		if u.User != nil && u.User.Username() != "" {
			encKey = u.User.Username()
		}
		if v := q.Get("key"); v != "" {
			encKey = v
		}
		if v := q.Get("enc"); v != "" {
			if m, err := strconv.Atoi(v); err == nil {
				encMethod = m
			}
		}
		for _, r := range strings.Split(q.Get("resolvers"), ",") {
			if s := strings.TrimSpace(r); s != "" {
				resolvers = append(resolvers, s)
			}
		}
	}
	if extraRes := cfg.ExtraStringList("resolvers"); len(extraRes) > 0 {
		resolvers = extraRes
	}
	if len(resolvers) == 0 {
		resolvers = []string{"8.8.8.8:53", "1.1.1.1:53"}
	}
	if domain == "" {
		domain = "v.example.com"
	}
	if encKey == "" {
		encMethod = 0
	}

	resolversPath := filepath.Join(workDir, "resolvers.txt")
	_ = os.WriteFile(resolversPath, []byte(strings.Join(resolvers, "\n")+"\n"), 0o600)

	tomlContent := fmt.Sprintf(
		"DOMAINS = [%q]\nDATA_ENCRYPTION_METHOD = %d\nENCRYPTION_KEY = %q\nPROTOCOL_TYPE = \"SOCKS5\"\nLISTEN_IP = %q\nLISTEN_PORT = %d\nSOCKS5_AUTH = false\nLOCAL_DNS_ENABLED = false\n",
		domain, encMethod, encKey, host, port,
	)
	tomlPath := filepath.Join(workDir, "client_config.toml")
	if err := os.WriteFile(tomlPath, []byte(tomlContent), 0o600); err != nil {
		log.Fatalf("masterdns: write toml failed: %v", err)
	}

	engine := common.SiblingBinary("libmasterdns_engine.so")
	log.Printf("v4war-plugin[masterdns]: starting %s on %s:%d", engine, host, port)
	if err := common.ExecEngine(engine, []string{"-config", tomlPath, "-resolvers", resolversPath}); err != nil {
		log.Fatalf("masterdns: exec failed: %v", err)
	}
}
