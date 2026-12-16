package common

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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
	case bool:
		return strconv.FormatBool(t)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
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
		return s == "true" || s == "1" || s == "yes", true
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
	case string:
		for _, line := range strings.Split(t, "\n") {
			if s := strings.TrimSpace(line); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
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

func ExecEngine(binPath string, args []string) error {
	dir := filepath.Dir(binPath)
	env := os.Environ()
	updatedLD := false
	for i, kv := range env {
		if strings.HasPrefix(kv, "LD_LIBRARY_PATH=") {
			env[i] = kv + ":" + dir
			updatedLD = true
			break
		}
	}
	if !updatedLD {
		env = append(env, "LD_LIBRARY_PATH="+dir)
	}
	argv := append([]string{binPath}, args...)
	return syscall.Exec(binPath, argv, env)
}
