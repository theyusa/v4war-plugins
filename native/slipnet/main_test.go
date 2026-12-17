package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/theyusa/v4war-plugins/native/common"
)

func TestBuildSlipnetArgsMultiResolverAndCert(t *testing.T) {
	tmp := t.TempDir()
	pem := "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----"
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:5201",
		Protocol: "slipnet",
		LinkURI:  "dnst://s.example.org/slipstream/socks",
		ExtraConfig: map[string]interface{}{
			"resolvers":          []interface{}{"1.1.1.1", "2606:4700:4700::1111"},
			"keepalive":          10,
			"congestion_control": "dcubic",
			"cert":               pem,
		},
	}
	args, err := buildSlipnetArgs(cfg, tmp)
	if err != nil {
		t.Fatalf("buildSlipnetArgs error: %v", err)
	}
	certPath := filepath.Join(tmp, "cert.pem")
	want := []string{
		"--tcp-listen-host", "127.0.0.1",
		"--tcp-listen-port", "5201",
		"--domain", "s.example.org",
		"--resolver", "1.1.1.1:53",
		"--resolver", "[2606:4700:4700::1111]:53",
		"--congestion-control", "dcubic",
		"--keep-alive-interval", "10000",
		"--cert", certPath,
	}
	if !slices.Equal(args, want) {
		t.Fatalf("args mismatch:\n got:  %#v\n want: %#v", args, want)
	}
	raw, err := os.ReadFile(certPath)
	if err != nil || !strings.Contains(string(raw), "BEGIN CERTIFICATE") {
		t.Fatalf("expected cert.pem to be written, err=%v", err)
	}
}

func TestBuildSlipnetArgsAuthoritativeAndMissingDomain(t *testing.T) {
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:5202",
		Protocol: "slipnet",
		LinkURI:  "slipnet://auth.example.com?resolver=9.9.9.9:5353&authoritative=true",
	}
	args, err := buildSlipnetArgs(cfg, "")
	if err != nil {
		t.Fatalf("buildSlipnetArgs error: %v", err)
	}
	if !slices.Contains(args, "--authoritative") || !slices.Contains(args, "9.9.9.9:5353") {
		t.Fatalf("expected authoritative resolver flag in %#v", args)
	}
	if _, err := buildSlipnetArgs(common.PluginConfig{Listen: "127.0.0.1:5202"}, ""); err == nil {
		t.Fatalf("expected error on missing domain")
	}
}
