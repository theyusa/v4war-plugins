package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

func main() {
	cfg := common.LoadConfig("tor")
	workDir, err := common.WorkDir(cfg, "tor")
	if err != nil {
		log.Fatalf("tor: workdir failed: %v", err)
	}

	var torrc strings.Builder
	fmt.Fprintf(&torrc, "SocksPort %s\n", cfg.Listen)

	if useIPv6, ok := cfg.ExtraBool("use_ipv6"); ok && useIPv6 {
		torrc.WriteString("ClientUseIPv6 1\n")
	}

	bridges := cfg.ExtraStringList("bridges")
	if u := cfg.ParseURI(); u != nil {
		q := u.Query()
		for _, b := range q["bridge"] {
			if decoded, err := url.QueryUnescape(b); err == nil && strings.TrimSpace(decoded) != "" {
				bridges = append(bridges, strings.TrimSpace(decoded))
			}
		}
	}

	dataBase := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_DATA_DIR"))
	if dataBase == "" {
		dataBase = workDir
	}
	profileHash := sha256.Sum256([]byte("tor|" + cfg.LinkURI + "|" + strings.Join(bridges, ";")))
	dataDir := filepath.Join(dataBase, "tor-data-"+hex.EncodeToString(profileHash[:6]))
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatalf("tor: datadir failed: %v", err)
	}
	fmt.Fprintf(&torrc, "DataDirectory %s\n", dataDir)
	torrc.WriteString("AvoidDiskWrites 1\n")
	torrc.WriteString("DisableNetwork 0\n")
	torrc.WriteString("Log notice stdout\n")
	torrc.WriteString("SocksTimeout 120\n")
	torrc.WriteString("DormantCanceledByStartup 1\n")
	torrc.WriteString("DormantOnFirstStartup 0\n")
	torrc.WriteString("DormantTimeoutDisabledByIdleStreams 1\n")
	torrc.WriteString("KeepalivePeriod 60\n")
	torrc.WriteString("CircuitBuildTimeout 30\n")
	torrc.WriteString("LearnCircuitBuildTimeout 1\n")
	torrc.WriteString("NumEntryGuards 3\n")
	torrc.WriteString("ConnectionPadding auto\n")
	if len(bridges) > 0 {
		torrc.WriteString("UseBridges 1\n")
		for _, b := range bridges {
			if b != "" {
				fmt.Fprintf(&torrc, "Bridge %s\n", b)
			}
		}
	}

	torrcPath := filepath.Join(workDir, "torrc")
	if err := os.WriteFile(torrcPath, []byte(torrc.String()), 0o600); err != nil {
		log.Fatalf("tor: write torrc failed: %v", err)
	}

	engine := common.SiblingBinary("libtor_engine.so")
	log.Printf("v4war-plugin[tor]: starting %s on %s", engine, cfg.Listen)
	if err := common.ExecEngine(engine, []string{"-f", torrcPath}); err != nil {
		log.Fatalf("tor: exec failed: %v", err)
	}
}
