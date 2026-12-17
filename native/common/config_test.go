package common

import (
	"encoding/base64"
	"testing"
)

func TestExtraIntAndBool(t *testing.T) {
	cfg := PluginConfig{
		ExtraConfig: map[string]interface{}{
			"mtu_num":     float64(1420),
			"mtu_str":     " 1280 ",
			"padding_on":  true,
			"padding_off": "false",
		},
	}
	if got := cfg.ExtraInt("mtu_num", 0); got != 1420 {
		t.Fatalf("ExtraInt(mtu_num) = %d, want 1420", got)
	}
	if got := cfg.ExtraInt("mtu_str", 0); got != 1280 {
		t.Fatalf("ExtraInt(mtu_str) = %d, want 1280", got)
	}
	if got := cfg.ExtraInt("missing", 443); got != 443 {
		t.Fatalf("ExtraInt(missing) = %d, want 443", got)
	}
	if b, ok := cfg.ExtraBool("padding_on"); !ok || !b {
		t.Fatalf("ExtraBool(padding_on) = (%v, %v), want (true, true)", b, ok)
	}
	if b, ok := cfg.ExtraBool("padding_off"); !ok || b {
		t.Fatalf("ExtraBool(padding_off) = (%v, %v), want (false, true)", b, ok)
	}
}

func TestSplitHostPortDefault(t *testing.T) {
	cases := []struct {
		in   string
		def  int
		host string
		port int
	}{
		{"example.com:8443", 443, "example.com", 8443},
		{"example.com", 443, "example.com", 443},
		{"[::1]:853", 53, "::1", 853},
		{"[2001:db8::1]", 443, "2001:db8::1", 443},
		{"2001:db8::1", 443, "2001:db8::1", 443},
		{"1.1.1.1", 53, "1.1.1.1", 53},
	}
	for _, tc := range cases {
		h, p := SplitHostPortDefault(tc.in, tc.def)
		if h != tc.host || p != tc.port {
			t.Errorf("SplitHostPortDefault(%q, %d) = (%q, %d), want (%q, %d)", tc.in, tc.def, h, p, tc.host, tc.port)
		}
	}
}

func TestDecodeBase64Flexible(t *testing.T) {
	raw := []byte(`{"hello":"world+1/2"}`)
	std := base64.StdEncoding.EncodeToString(raw)
	if dec, err := DecodeBase64Flexible(std); err != nil || string(dec) != string(raw) {
		t.Fatalf("std decode failed: err=%v got=%q", err, dec)
	}
	rawURL := base64.RawURLEncoding.EncodeToString(raw)
	if dec, err := DecodeBase64Flexible(" \n" + rawURL + "\t"); err != nil || string(dec) != string(raw) {
		t.Fatalf("rawurl decode failed: err=%v got=%q", err, dec)
	}
}

func TestDecodeDnstLinkReadableAndJSON(t *testing.T) {
	readable := "dnst://t.example.org/dnstt/socks?pubkey=deadbeef&user=alice+bob#MyTag"
	d1, err := DecodeDnstLink(readable)
	if err != nil {
		t.Fatalf("DecodeDnstLink readable error: %v", err)
	}
	if d1.Domain != "t.example.org" || d1.Transport != "dnstt" || d1.Backend != "socks" || d1.Tag != "MyTag" {
		t.Fatalf("unexpected readable struct: %+v", d1)
	}
	if d1.Params["pubkey"] != "deadbeef" || d1.Params["user"] != "alice bob" {
		t.Fatalf("unexpected params: %+v", d1.Params)
	}

	jsonPayload := `{"tag":"M1","transport":{"type":"masterdns","domain":"m.example.net","encryption":3,"mkey":"secret"},"backend":{"type":"socks"},"resolvers":["1.1.1.1:53","8.8.8.8:53"]}`
	b64 := base64.RawURLEncoding.EncodeToString([]byte(jsonPayload))
	d2, err := DecodeDnstLink("dnst://" + b64)
	if err != nil {
		t.Fatalf("DecodeDnstLink json error: %v", err)
	}
	if d2.Transport != "masterdns" || d2.Domain != "m.example.net" || d2.Backend != "socks" || d2.Tag != "M1" {
		t.Fatalf("unexpected json struct: %+v", d2)
	}
	if d2.Params["encryption"] != "3" || d2.Params["mkey"] != "secret" || len(d2.Resolvers) != 2 {
		t.Fatalf("unexpected json params/resolvers: %+v", d2)
	}
}
