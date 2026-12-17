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

func buildTorrc(cfg common.PluginConfig, dataDir string) (string, []string) {
	var torrc strings.Builder
	var warnings []string

	listen := strings.TrimSpace(cfg.Listen)
	if listen == "" {
		listen = "127.0.0.1:0"
	}
	fmt.Fprintf(&torrc, "SocksPort %s IsolateDestAddr\n", listen)
	torrc.WriteString("ClientOnly 1\n")
	torrc.WriteString("AutomapHostsOnResolve 1\n")
	torrc.WriteString("AutomapHostsSuffixes .onion\n")
	torrc.WriteString("VirtualAddrNetworkIPv4 10.192.0.0/10\n")
	torrc.WriteString("HardwareAccel 1\n")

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

	transport := strings.ToLower(cfg.ExtraString("transport"))
	needsPT := transport == "obfs4" || transport == "snowflake" || transport == "webtunnel"
	for _, b := range bridges {
		lb := strings.ToLower(strings.TrimSpace(b))
		if strings.HasPrefix(lb, "obfs4 ") || strings.HasPrefix(lb, "snowflake ") || strings.HasPrefix(lb, "webtunnel ") {
			needsPT = true
			break
		}
	}
	if needsPT {
		warnings = append(warnings, fmt.Sprintf(
			"v4war-plugin[tor]: warning: pluggable transport (%s) requested, but no standalone PT binary (lyrebird/snowflake) is bundled in tor plugin APK; only vanilla ORPort bridges work natively",
			transport,
		))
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

	if exitNodes := normalizeTorNodeList(cfg, "exit_nodes"); len(exitNodes) > 0 {
		fmt.Fprintf(&torrc, "ExitNodes %s\n", strings.Join(exitNodes, ","))
	}
	if excludeNodes := normalizeTorNodeList(cfg, "exclude_nodes"); len(excludeNodes) > 0 {
		fmt.Fprintf(&torrc, "ExcludeNodes %s\n", strings.Join(excludeNodes, ","))
	}
	if strict, ok := cfg.ExtraBool("strict_nodes"); ok && strict {
		torrc.WriteString("StrictNodes 1\n")
	}

	if len(bridges) > 0 {
		torrc.WriteString("UseBridges 1\n")
		for _, b := range bridges {
			b = strings.TrimSpace(b)
			if b != "" {
				fmt.Fprintf(&torrc, "Bridge %s\n", b)
			}
		}
	}

	return torrc.String(), warnings
}

func normalizeTorNodeList(cfg common.PluginConfig, key string) []string {
	raw := cfg.ExtraStringList(key)
	var out []string
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			p := strings.TrimSpace(part)
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func main() {
	cfg := common.LoadConfig("tor")
	workDir, err := common.WorkDir(cfg, "tor")
	if err != nil {
		log.Fatalf("tor: workdir failed: %v", err)
	}

	dataBase := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_DATA_DIR"))
	if dataBase == "" {
		dataBase = workDir
	}
	bridges := cfg.ExtraStringList("bridges")
	profileHash := sha256.Sum256([]byte("tor|" + cfg.LinkURI + "|" + strings.Join(bridges, ";")))
	dataDir := filepath.Join(dataBase, "tor-data-"+hex.EncodeToString(profileHash[:6]))
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatalf("tor: datadir failed: %v", err)
	}

	torrcText, warnings := buildTorrc(cfg, dataDir)
	for _, w := range warnings {
		log.Print(w)
	}

	torrcPath := filepath.Join(workDir, "torrc")
	if err := os.WriteFile(torrcPath, []byte(torrcText), 0o600); err != nil {
		log.Fatalf("tor: write torrc failed: %v", err)
	}

	engine := common.SiblingBinary("libtor_engine.so")
	log.Printf("v4war-plugin[tor]: starting %s on %s", engine, cfg.Listen)
	if err := common.ExecEngine(engine, []string{"-f", torrcPath}); err != nil {
		log.Fatalf("tor: exec failed: %v", err)
	}
}
