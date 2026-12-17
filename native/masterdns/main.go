package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/theyusa/v4war-plugins/native/common"
)

type masterDnsPlan struct {
	Domains             []string
	Resolvers           []string
	ProtocolType        string
	ListenIP            string
	ListenPort          int
	EncryptionMethod    int
	EncryptionKey       string
	UploadCompression   int
	DownloadCompression int
	BalancingStrategy   int
	PacketDuplication   int
	BaseEncodeData      bool
}

var encMethodMap = map[string]int{
	"none":        0,
	"xor":         1,
	"chacha20":    2,
	"aes-128-gcm": 3,
	"aes-192-gcm": 4,
	"aes-256-gcm": 5,
}

var compressionMap = map[string]int{
	"off":  0,
	"none": 0,
	"zstd": 1,
	"lz4":  2,
	"zlib": 3,
}

var strategyMap = map[string]int{
	"round_robin":               0,
	"round-robin":               0,
	"random":                    1,
	"least_loss":                3,
	"lowest_latency":            4,
	"fastest":                   4,
	"hybrid":                    5,
	"loss_then_latency":         6,
	"least_loss_top_random":     7,
	"least_loss_top_round_robin": 8,
}

func buildMasterDnsPlan(cfg common.PluginConfig) (masterDnsPlan, error) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(cfg.Listen))
	if err != nil {
		host = "127.0.0.1"
		portStr = "18000"
	}
	port, _ := strconv.Atoi(portStr)
	if port <= 0 {
		port = 18000
	}

	plan := masterDnsPlan{
		ProtocolType:      "SOCKS5",
		ListenIP:          host,
		ListenPort:        port,
		EncryptionMethod:  1, // XOR default when key present
		BalancingStrategy: 4, // lowest_latency default
		PacketDuplication: 1,
	}

	if d := strings.TrimSpace(cfg.Server); d != "" {
		plan.Domains = appendDomainList(plan.Domains, d)
	}

	rawURI := strings.TrimSpace(cfg.LinkURI)
	switch {
	case strings.HasPrefix(strings.ToLower(rawURI), "dnst://"):
		if d, err := common.DecodeDnstLink(rawURI); err == nil {
			plan.Domains = appendDomainList(plan.Domains, d.Domain)
			if d.Backend == "custom" || d.Backend == "tcp" {
				plan.ProtocolType = "TCP"
			}
			if k := d.Params["mkey"]; k != "" {
				plan.EncryptionKey = k
			}
			if m, ok := parseEncryptionMethod(d.Params["encryption"]); ok {
				plan.EncryptionMethod = m
			}
			plan.Resolvers = appendUniqueTrimmed(plan.Resolvers, d.Resolvers...)
		}
	case rawURI != "":
		parseMasterDnsOpaqueOrURI(rawURI, &plan)
	}

	// Structured overrides from extra_config
	for _, d := range cfg.ExtraStringList("domains") {
		plan.Domains = appendDomainList(plan.Domains, d)
	}
	if d := cfg.ExtraString("domain"); d != "" {
		plan.Domains = appendDomainList(plan.Domains, d)
	}
	if extraRes := cfg.ExtraStringList("resolvers"); len(extraRes) > 0 {
		plan.Resolvers = appendUniqueTrimmed(nil, extraRes...)
	} else if r := cfg.ExtraString("resolver"); r != "" {
		plan.Resolvers = appendUniqueTrimmed(nil, strings.Split(r, ",")...)
	}
	if mode := strings.ToUpper(cfg.ExtraString("mode")); mode == "TCP" || mode == "SOCKS5" {
		plan.ProtocolType = mode
	}
	if m, ok := parseEncryptionMethod(cfg.ExtraString("encryption_method")); ok {
		plan.EncryptionMethod = m
	}
	if k := cfg.ExtraString("encryption_key"); k != "" {
		plan.EncryptionKey = k
	}
	if c, ok := parseCompression(cfg.ExtraString("upload_compression")); ok {
		plan.UploadCompression = c
	}
	if c, ok := parseCompression(cfg.ExtraString("download_compression")); ok {
		plan.DownloadCompression = c
	}
	if st, ok := parseStrategy(cfg.ExtraString("strategy")); ok {
		plan.BalancingStrategy = st
	}
	if st, ok := parseStrategy(cfg.ExtraString("balancing_strategy")); ok {
		plan.BalancingStrategy = st
	}
	if dup := cfg.ExtraInt("packet_duplication", 0); dup > 0 {
		plan.PacketDuplication = dup
	}
	if b, ok := cfg.ExtraBool("base64_response"); ok {
		plan.BaseEncodeData = b
	}

	if len(plan.Domains) == 0 {
		return plan, errors.New("masterdns: missing tunnel domain")
	}
	if plan.EncryptionKey == "" {
		plan.EncryptionMethod = 0
	}
	if len(plan.Resolvers) == 0 {
		plan.Resolvers = []string{"8.8.8.8:53", "1.1.1.1:53"}
	} else {
		plan.Resolvers = normalizeResolvers(plan.Resolvers)
	}
	return plan, nil
}

func parseMasterDnsOpaqueOrURI(raw string, plan *masterDnsPlan) {
	if _, rest, found := strings.Cut(raw, "://"); found {
		trimmed := strings.TrimSpace(rest)
		if idx := strings.IndexByte(trimmed, '#'); idx >= 0 {
			trimmed = trimmed[:idx]
		}
		if strings.EqualFold(trimmed, "v1") || strings.HasPrefix(strings.ToLower(trimmed), "v1?") {
			qStr := ""
			if _, qs, ok := strings.Cut(trimmed, "?"); ok {
				qStr = qs
			}
			if q, err := url.ParseQuery(qStr); err == nil {
				for _, dom := range splitMulti(q.Get("domains")) {
					plan.Domains = appendDomainList(plan.Domains, dom)
				}
				if k := q.Get("key"); k != "" {
					plan.EncryptionKey = k
				}
				if m, ok := parseEncryptionMethod(q.Get("enc")); ok {
					plan.EncryptionMethod = m
				}
				plan.Resolvers = appendUniqueTrimmed(plan.Resolvers, splitMulti(q.Get("resolvers"))...)
				if bal, err := strconv.Atoi(strings.TrimSpace(q.Get("bal"))); err == nil && bal >= 0 {
					plan.BalancingStrategy = bal
				}
				if dup, err := strconv.Atoi(strings.TrimSpace(q.Get("dup"))); err == nil && dup > 0 {
					plan.PacketDuplication = dup
				}
				return
			}
		} else if !strings.ContainsAny(trimmed, "?/@:") {
			if dec, err := common.DecodeBase64Flexible(trimmed); err == nil {
				var obj map[string]interface{}
				if json.Unmarshal(dec, &obj) == nil {
					if prof, ok := obj["profile"].(map[string]interface{}); ok {
						if srv, ok := prof["server"].(map[string]interface{}); ok {
							if d, ok := srv["domain"].(string); ok {
								plan.Domains = appendDomainList(plan.Domains, d)
							}
							if ds, ok := srv["domains"].([]interface{}); ok {
								for _, item := range ds {
									if s, ok := item.(string); ok {
										plan.Domains = appendDomainList(plan.Domains, s)
									}
								}
							}
							if k, ok := srv["encryption_key"].(string); ok && k != "" {
								plan.EncryptionKey = k
							} else if k, ok := srv["encryptionKey"].(string); ok && k != "" {
								plan.EncryptionKey = k
							}
							if m, ok := parseEncryptionMethod(fmt.Sprint(pickMap(srv, "encryption_method", "encryptionMethod"))); ok {
								plan.EncryptionMethod = m
							}
							return
						}
					}
				}
			}
		}
	}

	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	q := u.Query()
	for _, dom := range splitMulti(q.Get("domains")) {
		plan.Domains = appendDomainList(plan.Domains, dom)
	}
	if v := strings.TrimSpace(q.Get("domain")); v != "" {
		plan.Domains = appendDomainList(plan.Domains, v)
	} else if u.Host != "" && len(plan.Domains) == 0 {
		plan.Domains = appendDomainList(plan.Domains, u.Hostname())
	}
	if u.User != nil && u.User.Username() != "" {
		plan.EncryptionKey = u.User.Username()
	}
	if v := q.Get("key"); v != "" {
		plan.EncryptionKey = v
	}
	if m, ok := parseEncryptionMethod(q.Get("enc")); ok {
		plan.EncryptionMethod = m
	} else if m, ok := parseEncryptionMethod(q.Get("encryption_method")); ok {
		plan.EncryptionMethod = m
	}
	if r := q.Get("resolvers"); r != "" {
		plan.Resolvers = appendUniqueTrimmed(plan.Resolvers, splitMulti(r)...)
	}
}

func renderMasterDnsToml(plan masterDnsPlan) string {
	var quotedDomains []string
	for _, d := range plan.Domains {
		quotedDomains = append(quotedDomains, fmt.Sprintf("%q", d))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "DOMAINS = [%s]\n", strings.Join(quotedDomains, ", "))
	fmt.Fprintf(&b, "DATA_ENCRYPTION_METHOD = %d\n", plan.EncryptionMethod)
	fmt.Fprintf(&b, "ENCRYPTION_KEY = %q\n", plan.EncryptionKey)
	fmt.Fprintf(&b, "PROTOCOL_TYPE = %q\n", plan.ProtocolType)
	fmt.Fprintf(&b, "LISTEN_IP = %q\n", plan.ListenIP)
	fmt.Fprintf(&b, "LISTEN_PORT = %d\n", plan.ListenPort)
	fmt.Fprintf(&b, "SOCKS5_AUTH = false\n")
	fmt.Fprintf(&b, "LOCAL_DNS_ENABLED = false\n")
	fmt.Fprintf(&b, "BASE_ENCODE_DATA = %t\n", plan.BaseEncodeData)
	fmt.Fprintf(&b, "UPLOAD_COMPRESSION_TYPE = %d\n", plan.UploadCompression)
	fmt.Fprintf(&b, "DOWNLOAD_COMPRESSION_TYPE = %d\n", plan.DownloadCompression)
	fmt.Fprintf(&b, "RESOLVER_BALANCING_STRATEGY = %d\n", plan.BalancingStrategy)
	fmt.Fprintf(&b, "PACKET_DUPLICATION_COUNT = %d\n", plan.PacketDuplication)
	return b.String()
}

func pickMap(m map[string]interface{}, a, b string) interface{} {
	if v, ok := m[a]; ok {
		return v
	}
	return m[b]
}

func parseEncryptionMethod(raw string) (int, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 5 {
		return n, true
	}
	if id, ok := encMethodMap[s]; ok {
		return id, true
	}
	return 0, false
}

func parseCompression(raw string) (int, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 3 {
		return n, true
	}
	if id, ok := compressionMap[s]; ok {
		return id, true
	}
	return 0, false
}

func parseStrategy(raw string) (int, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 8 {
		return n, true
	}
	if id, ok := strategyMap[s]; ok {
		return id, true
	}
	return 0, false
}

func splitMulti(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
}

func appendDomainList(existing []string, raw string) []string {
	for _, part := range splitMulti(raw) {
		p := strings.TrimSpace(part)
		if p != "" && !containsString(existing, p) {
			existing = append(existing, p)
		}
	}
	return existing
}

func appendUniqueTrimmed(existing []string, items ...string) []string {
	for _, item := range items {
		p := strings.TrimSpace(item)
		if p != "" && !containsString(existing, p) {
			existing = append(existing, p)
		}
	}
	return existing
}

func normalizeResolvers(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		h, p := common.SplitHostPortDefault(item, 53)
		if h != "" {
			out = append(out, net.JoinHostPort(h, strconv.Itoa(p)))
		}
	}
	return out
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func main() {
	cfg := common.LoadConfig("masterdns")
	workDir, err := common.WorkDir(cfg, "masterdns")
	if err != nil {
		log.Fatalf("masterdns: workdir failed: %v", err)
	}

	plan, err := buildMasterDnsPlan(cfg)
	if err != nil {
		log.Fatal(err)
	}

	resolversPath := filepath.Join(workDir, "resolvers.txt")
	if err := os.WriteFile(resolversPath, []byte(strings.Join(plan.Resolvers, "\n")+"\n"), 0o600); err != nil {
		log.Fatalf("masterdns: write resolvers failed: %v", err)
	}

	tomlPath := filepath.Join(workDir, "client_config.toml")
	if err := os.WriteFile(tomlPath, []byte(renderMasterDnsToml(plan)), 0o600); err != nil {
		log.Fatalf("masterdns: write toml failed: %v", err)
	}

	engine := common.SiblingBinary("libmasterdns_engine.so")
	log.Printf("v4war-plugin[masterdns]: starting %s on %s:%d (domains=%d)", engine, plan.ListenIP, plan.ListenPort, len(plan.Domains))
	if err := common.ExecEngine(engine, []string{"-config", tomlPath, "-resolvers", resolversPath}); err != nil {
		log.Fatalf("masterdns: exec failed: %v", err)
	}
}
