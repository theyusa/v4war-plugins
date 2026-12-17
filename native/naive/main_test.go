package main

import (
	"slices"
	"testing"

	"github.com/theyusa/v4war-plugins/native/common"
)

func TestBuildNaiveArgsPreservesURIQueryAndSniMap(t *testing.T) {
	cfg := common.PluginConfig{
		Listen:   "127.0.0.1:10808",
		Protocol: "naive",
		LinkURI:  "naive+https://user1:p%40ss@203.0.113.5:8443?sni=edge.example.com&extra-headers=Host%3A%20edge.example.com%0AX-Test%3A%201&insecure-concurrency=4&padding=false#Edge",
	}
	args, err := buildNaiveArgs(cfg)
	if err != nil {
		t.Fatalf("buildNaiveArgs error: %v", err)
	}
	want := []string{
		"--listen=socks://127.0.0.1:10808",
		"--proxy=https://user1:p%40ss@edge.example.com:8443",
		"--host-resolver-rules=MAP edge.example.com 203.0.113.5",
		"--insecure-concurrency=4",
		"--extra-headers=Host: edge.example.com\r\nX-Test: 1",
		"--no-padding",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("args mismatch:\n got:  %#v\n want: %#v", args, want)
	}
}

func TestBuildNaiveArgsQuicAndIPv6(t *testing.T) {
	cfg := common.PluginConfig{
		Listen:     "127.0.0.1:10809",
		Protocol:   "naive",
		Server:     "2001:db8::9",
		ServerPort: 443,
		LinkURI:    "naive+quic://alice:secret@[2001:db8::9]:443?sni=q.example.org",
	}
	args, err := buildNaiveArgs(cfg)
	if err != nil {
		t.Fatalf("buildNaiveArgs error: %v", err)
	}
	if !slices.Contains(args, "--proxy=quic://alice:secret@q.example.org:443") {
		t.Fatalf("missing quic proxy URL in %#v", args)
	}
	if !slices.Contains(args, "--host-resolver-rules=MAP q.example.org 2001:db8::9") {
		t.Fatalf("missing IPv6 MAP rule in %#v", args)
	}
}
