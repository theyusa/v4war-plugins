package main

import (
	"encoding/base64"
	"slices"
	"testing"

	"github.com/theyusa/v4war-plugins/native/common"
)

func TestBuildDnsttArgsLegacyAndDnstLinks(t *testing.T) {
	// Readable dnst:// link with IPv6 DoT resolver override
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:7000",
		Protocol: "dnstt",
		LinkURI:  "dnst://t.example.org/dnstt/socks?pubkey=abcd1234",
		ExtraConfig: map[string]interface{}{
			"transport": "dot",
			"resolver":  "2001:4860:4860::8888",
			"utls":      "chrome",
		},
	}
	args, warnings, err := buildDnsttArgs(cfg)
	if err != nil {
		t.Fatalf("buildDnsttArgs error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	want := []string{
		"-dot", "[2001:4860:4860::8888]:853",
		"-pubkey", "abcd1234",
		"-utls", "Chrome",
		"t.example.org",
		"127.0.0.1:7000",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("args mismatch:\n got:  %#v\n want: %#v", args, want)
	}

	// Base64 JSON dnst:// link with ssh backend warning
	payload := `{"transport":{"type":"dnstt","domain":"ssh.example.org","pubkey":"ff00"},"backend":{"type":"ssh","user":"root"},"resolvers":["https://cloudflare-dns.com/dns-query"]}`
	b64 := base64.RawURLEncoding.EncodeToString([]byte(payload))
	cfg2 := common.PluginConfig{
		Listen:   "127.0.0.1:7001",
		Protocol: "dnstt",
		LinkURI:  "dnst://" + b64,
	}
	args2, warnings2, err := buildDnsttArgs(cfg2)
	if err != nil {
		t.Fatalf("buildDnsttArgs json error: %v", err)
	}
	if len(warnings2) == 0 {
		t.Fatalf("expected warning for ssh backend")
	}
	want2 := []string{
		"-doh", "https://cloudflare-dns.com/dns-query",
		"-pubkey", "ff00",
		"ssh.example.org",
		"127.0.0.1:7001",
	}
	if !slices.Equal(args2, want2) {
		t.Fatalf("json args mismatch:\n got:  %#v\n want: %#v", args2, want2)
	}
}

func TestBuildDnsttArgsMissingDomainErrors(t *testing.T) {
	if _, _, err := buildDnsttArgs(common.PluginConfig{Listen: "127.0.0.1:7000"}); err == nil {
		t.Fatalf("expected error on missing domain")
	}
}
