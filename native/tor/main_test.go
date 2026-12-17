package main

import (
	"strings"
	"testing"

	"github.com/theyusa/v4war-plugins/native/common"
)

func TestBuildTorrcCoreDirectivesAndOnionAutomap(t *testing.T) {
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:19050",
		Protocol: "tor",
		ExtraConfig: map[string]interface{}{
			"use_ipv6":      true,
			"exit_nodes":    "{ch},{nl}",
			"exclude_nodes": "{cn},{ru}",
			"strict_nodes":  true,
		},
	}
	torrc, warnings := buildTorrc(cfg, "/tmp/tor-data")
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	required := []string{
		"SocksPort 127.0.0.1:19050 IsolateDestAddr",
		"ClientOnly 1",
		"AutomapHostsOnResolve 1",
		"AutomapHostsSuffixes .onion",
		"VirtualAddrNetworkIPv4 10.192.0.0/10",
		"HardwareAccel 1",
		"ClientUseIPv6 1",
		"ExitNodes {ch},{nl}",
		"ExcludeNodes {cn},{ru}",
		"StrictNodes 1",
		"DataDirectory /tmp/tor-data",
	}
	for _, want := range required {
		if !strings.Contains(torrc, want) {
			t.Errorf("torrc missing %q:\n%s", want, torrc)
		}
	}
}

func TestBuildTorrcBridgesAndPluggableTransportWarning(t *testing.T) {
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:19051",
		Protocol: "tor",
		ExtraConfig: map[string]interface{}{
			"transport": "obfs4",
			"bridges":   []interface{}{"obfs4 192.0.2.1:443 AABBCC cert=xyz iat-mode=0"},
		},
	}
	torrc, warnings := buildTorrc(cfg, "/tmp/tor-data")
	if len(warnings) == 0 {
		t.Fatalf("expected PT warning for obfs4")
	}
	if !strings.Contains(torrc, "UseBridges 1") || !strings.Contains(torrc, "Bridge obfs4 192.0.2.1:443") {
		t.Fatalf("missing bridge directives:\n%s", torrc)
	}
}
