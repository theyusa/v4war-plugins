package main

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/theyusa/v4war-plugins/native/common"
)

func TestBuildMasterDnsPlanFormatsAndToml(t *testing.T) {
	// yptun format + named extra_config overrides
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:18000",
		Protocol: "masterdns",
		LinkURI:  "masterdns://v1?domains=d1.example.com,d2.example.org&key=mysecret&enc=5&resolvers=9.9.9.9,2606:4700:4700::1111&bal=3&dup=2#Test",
		ExtraConfig: map[string]interface{}{
			"upload_compression":   "zstd",
			"download_compression": "lz4",
			"base64_response":      true,
		},
	}
	plan, err := buildMasterDnsPlan(cfg)
	if err != nil {
		t.Fatalf("buildMasterDnsPlan error: %v", err)
	}
	if !slices.Equal(plan.Domains, []string{"d1.example.com", "d2.example.org"}) {
		t.Fatalf("domains = %#v", plan.Domains)
	}
	if !slices.Equal(plan.Resolvers, []string{"9.9.9.9:53", "[2606:4700:4700::1111]:53"}) {
		t.Fatalf("resolvers = %#v", plan.Resolvers)
	}
	if plan.EncryptionMethod != 5 || plan.BalancingStrategy != 3 || plan.PacketDuplication != 2 || plan.UploadCompression != 1 || plan.DownloadCompression != 2 || !plan.BaseEncodeData {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	toml := renderMasterDnsToml(plan)
	if !strings.Contains(toml, `DOMAINS = ["d1.example.com", "d2.example.org"]`) ||
		!strings.Contains(toml, "DATA_ENCRYPTION_METHOD = 5") ||
		!strings.Contains(toml, "UPLOAD_COMPRESSION_TYPE = 1") ||
		!strings.Contains(toml, "DOWNLOAD_COMPRESSION_TYPE = 2") ||
		!strings.Contains(toml, "BASE_ENCODE_DATA = true") {
		t.Fatalf("unexpected TOML:\n%s", toml)
	}

	// whitedns.profile base64 JSON format
	profileJSON := `{"schema":"whitedns.profile","version":1,"profile":{"name":"P1","server":{"domains":["w1.example.net"],"encryptionKey":"k1","encryptionMethod":2}}}`
	b64 := base64.RawURLEncoding.EncodeToString([]byte(profileJSON))
	plan2, err := buildMasterDnsPlan(common.PluginConfig{Listen: "127.0.0.1:18001", LinkURI: "masterdns://" + b64})
	if err != nil {
		t.Fatalf("buildMasterDnsPlan profile json error: %v", err)
	}
	if !slices.Equal(plan2.Domains, []string{"w1.example.net"}) || plan2.EncryptionMethod != 2 || plan2.EncryptionKey != "k1" {
		t.Fatalf("unexpected profile json plan: %+v", plan2)
	}
}

func TestBuildMasterDnsPlanRejectsMissingDomain(t *testing.T) {
	if _, err := buildMasterDnsPlan(common.PluginConfig{Listen: "127.0.0.1:18000"}); err == nil {
		t.Fatalf("expected error on missing domain (no v.example.com fallback)")
	}
}
