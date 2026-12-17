package common

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// DnstLink represents a decoded dnst:// link (both readable path form and base64-JSON form).
type DnstLink struct {
	Tag       string
	Domain    string
	Transport string
	Backend   string
	Params    map[string]string
	Resolvers []string
}

var dnstAllowedParams = map[string]bool{
	"pubkey":        true,
	"cert":          true,
	"record-type":   true,
	"dnstt-compat":  true,
	"clientid-size": true,
	"idle-timeout":  true,
	"keepalive":     true,
	"mkey":          true,
	"encryption":    true,
	"user":          true,
	"password":      true,
	"pk":            true,
	"method":        true,
}

var dnstTransportParams = map[string]bool{
	"pubkey":        true,
	"cert":          true,
	"record-type":   true,
	"dnstt-compat":  true,
	"clientid-size": true,
	"idle-timeout":  true,
	"keepalive":     true,
	"mkey":          true,
	"encryption":    true,
}

// DecodeDnstLink decodes a dnst:// link in either readable path syntax or base64-JSON syntax.
func DecodeDnstLink(link string) (*DnstLink, error) {
	trimmed := strings.TrimSpace(link)
	if len(trimmed) < 7 || !strings.EqualFold(trimmed[:7], "dnst://") {
		return nil, errors.New("not a dnst:// link")
	}
	rest := trimmed[7:]
	fragment := ""
	if hash := strings.IndexByte(rest, '#'); hash >= 0 {
		if dec, err := url.QueryUnescape(rest[hash+1:]); err == nil {
			fragment = strings.TrimSpace(dec)
		} else {
			fragment = strings.TrimSpace(rest[hash+1:])
		}
		rest = rest[:hash]
	}
	queryStr := ""
	if qIdx := strings.IndexByte(rest, '?'); qIdx >= 0 {
		queryStr = rest[qIdx+1:]
		rest = rest[:qIdx]
	}

	out := &DnstLink{
		Params: make(map[string]string),
	}

	if strings.Contains(rest, "/") {
		parts := strings.Split(rest, "/")
		out.Tag = fragment
		if len(parts) > 0 {
			out.Domain = strings.TrimSpace(unescapeQueryOrRaw(parts[0]))
		}
		if len(parts) > 1 {
			out.Transport = strings.ToLower(strings.TrimSpace(unescapeQueryOrRaw(parts[1])))
		}
		if len(parts) > 2 {
			out.Backend = strings.ToLower(strings.TrimSpace(unescapeQueryOrRaw(parts[2])))
		}
		for _, pair := range strings.Split(queryStr, "&") {
			if pair == "" {
				continue
			}
			k, v, hasEq := strings.Cut(pair, "=")
			key := strings.ToLower(strings.TrimSpace(unescapeForm(k)))
			if !dnstAllowedParams[key] {
				continue
			}
			if hasEq {
				out.Params[key] = unescapeForm(v)
			} else {
				out.Params[key] = ""
			}
		}
	} else {
		payload, err := DecodeBase64Flexible(rest)
		if err != nil {
			return nil, fmt.Errorf("damaged dnst base64: %w", err)
		}
		var root map[string]interface{}
		if err := json.Unmarshal(payload, &root); err != nil {
			return nil, fmt.Errorf("damaged dnst json: %w", err)
		}
		if tag, ok := root["tag"].(string); ok && strings.TrimSpace(tag) != "" {
			out.Tag = strings.TrimSpace(tag)
		} else {
			out.Tag = fragment
		}
		transportObj, _ := root["transport"].(map[string]interface{})
		backendObj, _ := root["backend"].(map[string]interface{})
		if transportObj != nil {
			out.Domain = strings.TrimSpace(jsonScalarString(transportObj["domain"]))
			out.Transport = strings.ToLower(strings.TrimSpace(jsonScalarString(transportObj["type"])))
		}
		if backendObj != nil {
			out.Backend = strings.ToLower(strings.TrimSpace(jsonScalarString(backendObj["type"])))
		}
		for name := range dnstAllowedParams {
			jsonKey := strings.ReplaceAll(name, "-", "_")
			layer := backendObj
			if dnstTransportParams[name] {
				layer = transportObj
			}
			if layer != nil {
				if val, exists := layer[jsonKey]; exists && val != nil {
					out.Params[name] = jsonScalarString(val)
				}
			}
		}
		if _, hasPK := out.Params["pk"]; !hasPK && backendObj != nil {
			if kVal, exists := backendObj["key"]; exists && kVal != nil {
				out.Params["pk"] = jsonScalarString(kVal)
			}
		}
		if rawResolvers, ok := root["resolvers"].([]interface{}); ok {
			for _, r := range rawResolvers {
				if s := strings.TrimSpace(jsonScalarString(r)); s != "" {
					out.Resolvers = append(out.Resolvers, s)
				}
			}
		}
	}

	if out.Transport == "" {
		return nil, errors.New("dnst link missing transport")
	}
	return out, nil
}

func unescapeForm(s string) string {
	dec, err := url.QueryUnescape(s)
	if err != nil {
		return strings.ReplaceAll(s, "+", " ")
	}
	return dec
}

func unescapeQueryOrRaw(s string) string {
	dec, err := url.PathUnescape(s)
	if err != nil {
		return s
	}
	return dec
}

func jsonScalarString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%g", t)
	default:
		return fmt.Sprint(t)
	}
}
