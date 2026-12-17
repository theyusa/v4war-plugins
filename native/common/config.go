package common

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// PluginConfig captures V4War's runtime SPI inputs (--listen, --uri, --config, V4WAR_PLUGIN_*).
type PluginConfig struct {
	Listen      string                 `json:"listen"`
	Protocol    string                 `json:"protocol"`
	Server      string                 `json:"server"`
	ServerPort  int                    `json:"server_port"`
	LinkURI     string                 `json:"link_uri"`
	ExtraConfig map[string]interface{} `json:"extra_config"`
	ConfigPath  string                 `json:"-"`
}

func LoadConfig(defaultProto string) PluginConfig {
	listenAddr := flag.String("listen", "127.0.0.1:0", "Loopback SOCKS5 listen address")
	uri := flag.String("uri", "", "Protocol URI")
	configPath := flag.String("config", "", "Path to V4War plugin config JSON")
	flag.Parse()

	cfg := PluginConfig{
		Listen:     strings.TrimSpace(*listenAddr),
		Protocol:   defaultProto,
		LinkURI:    strings.TrimSpace(*uri),
		ConfigPath: strings.TrimSpace(*configPath),
	}
	if cfg.ConfigPath != "" {
		if raw, err := os.ReadFile(cfg.ConfigPath); err == nil {
			_ = json.Unmarshal(raw, &cfg)
		}
	}
	if v := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_PORT")); v != "" && (cfg.Listen == "" || strings.HasSuffix(cfg.Listen, ":0")) {
		cfg.Listen = "127.0.0.1:" + v
	}
	if v := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_SERVER")); v != "" && cfg.Server == "" {
		cfg.Server = v
	}
	if v := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_SERVER_PORT")); v != "" && cfg.ServerPort == 0 {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.ServerPort = p
		}
	}
	if v := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_URI")); v != "" && cfg.LinkURI == "" {
		cfg.LinkURI = v
	}
	if v := strings.TrimSpace(os.Getenv("V4WAR_PLUGIN_EXTRA_CONFIG")); v != "" && len(cfg.ExtraConfig) == 0 {
		_ = json.Unmarshal([]byte(v), &cfg.ExtraConfig)
	}
	return cfg
}

func (c PluginConfig) ParseURI() *url.URL {
	if c.LinkURI == "" {
		return nil
	}
	u, err := url.Parse(c.LinkURI)
	if err != nil {
		return nil
	}
	return u
}

func (c PluginConfig) ExtraString(key string) string {
	if c.ExtraConfig == nil {
		return ""
	}
	v, ok := c.ExtraConfig[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case bool:
		return strconv.FormatBool(t)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func (c PluginConfig) ExtraInt(key string, def int) int {
	if c.ExtraConfig == nil {
		return def
	}
	v, ok := c.ExtraConfig[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			return n
		}
		return def
	default:
		return def
	}
}

func (c PluginConfig) ExtraBool(key string) (bool, bool) {
	if c.ExtraConfig == nil {
		return false, false
	}
	v, ok := c.ExtraConfig[key]
	if !ok || v == nil {
		return false, false
	}
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		s := strings.TrimSpace(strings.ToLower(t))
		switch s {
		case "true", "1", "yes", "on":
			return true, true
		case "false", "0", "no", "off":
			return false, true
		default:
			return false, false
		}
	case float64:
		return t != 0, true
	case int:
		return t != 0, true
	default:
		return false, false
	}
}

func (c PluginConfig) ExtraStringList(key string) []string {
	if c.ExtraConfig == nil {
		return nil
	}
	v, ok := c.ExtraConfig[key]
	if !ok || v == nil {
		return nil
	}
	var out []string
	switch t := v.(type) {
	case []interface{}:
		for _, item := range t {
			if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
				out = append(out, s)
			}
		}
	case []string:
		for _, item := range t {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, line := range strings.FieldsFunc(t, func(r rune) bool {
			return r == '\n' || r == '\r' || r == ','
		}) {
			if s := strings.TrimSpace(line); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// SplitHostPortDefault splits host:port (including bracketed or bare IPv6) and returns defaultPort when omitted.
func SplitHostPortDefault(raw string, defaultPort int) (string, int) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", defaultPort
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		return strings.TrimSuffix(strings.TrimPrefix(s, "["), "]"), defaultPort
	}
	if h, pStr, err := net.SplitHostPort(s); err == nil {
		if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
			return h, p
		}
		return h, defaultPort
	}
	// Bare IPv6 has multiple colons; single-colon without valid port could be host:
	if ip := net.ParseIP(s); ip != nil {
		return ip.String(), defaultPort
	}
	return s, defaultPort
}

// DecodeBase64Flexible decodes standard or URL-safe base64, with or without padding, trimming surrounding whitespace.
func DecodeBase64Flexible(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	var clean strings.Builder
	clean.Grow(len(s))
	for _, r := range s {
		switch r {
		case ' ', '+':
			clean.WriteByte('-')
		case '/':
			clean.WriteByte('_')
		case '\r', '\n', '\t':
			continue
		default:
			if r >= 128 {
				return nil, errors.New("non-ascii character in base64")
			}
			clean.WriteRune(r)
		}
	}
	trimmed := strings.TrimRight(clean.String(), "=")
	if trimmed == "" {
		return nil, errors.New("empty base64 payload")
	}
	return base64.RawURLEncoding.DecodeString(trimmed)
}

func SiblingBinary(name string) string {
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	return filepath.Join(filepath.Dir(exe), name)
}

func WorkDir(cfg PluginConfig, tag string) (string, error) {
	base := os.TempDir()
	if cfg.ConfigPath != "" {
		base = filepath.Dir(cfg.ConfigPath)
	}
	h := sha256.Sum256([]byte(cfg.Listen + "|" + cfg.Protocol + "|" + cfg.LinkURI))
	dir := filepath.Join(base, fmt.Sprintf("%s-%s", tag, hex.EncodeToString(h[:6])))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}
