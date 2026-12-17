package main

import (
	"testing"

	"github.com/theyusa/v4war-plugins/native/common"
)

func TestBuildJuicityConfigIPv6AndExtraOverrides(t *testing.T) {
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:2080",
		Protocol: "juicity",
		LinkURI:  "juicity://11111111-2222-3333-4444-555555555555:secret@[2001:db8::1]:8443?congestion_control=cubic#IPv6",
		ExtraConfig: map[string]interface{}{
			"sni":                     "cdn.example.com",
			"pinned_certchain_sha256": "abc123pin",
			"allow_insecure":          true,
		},
	}
	got, err := buildJuicityConfig(cfg)
	if err != nil {
		t.Fatalf("buildJuicityConfig error: %v", err)
	}
	if got["server"] != "[2001:db8::1]:8443" {
		t.Fatalf("server = %v, want [2001:db8::1]:8443", got["server"])
	}
	if got["sni"] != "cdn.example.com" {
		t.Fatalf("sni = %v, want cdn.example.com", got["sni"])
	}
	if got["pinned_certchain_sha256"] != "abc123pin" || got["allow_insecure"] != true {
		t.Fatalf("unexpected overrides: %+v", got)
	}

	// Default SNI on IPv6 without override should not truncate on first colon
	cfg2 := common.PluginConfig{
		Protocol: "juicity",
		LinkURI:  "juicity://uuid1:pass1@[2001:db8::1]:8443",
	}
	got2, err := buildJuicityConfig(cfg2)
	if err != nil {
		t.Fatalf("buildJuicityConfig IPv6 fallback error: %v", err)
	}
	if got2["sni"] != "2001:db8::1" {
		t.Fatalf("IPv6 fallback sni = %v, want 2001:db8::1", got2["sni"])
	}
}

func TestBuildJuicityConfigValidationErrors(t *testing.T) {
	if _, err := buildJuicityConfig(common.PluginConfig{Server: "a.com", ServerPort: 443}); err == nil {
		t.Fatalf("expected error for missing uuid")
	}
	if _, err := buildJuicityConfig(common.PluginConfig{
		Server:      "a.com",
		ServerPort:  443,
		ExtraConfig: map[string]interface{}{"uuid": "u1"},
	}); err == nil {
		t.Fatalf("expected error for missing password")
	}
}
