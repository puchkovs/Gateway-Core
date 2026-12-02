package config

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const SchemaVersion = 1

// MaxDocumentBytes bounds the operator document independently of request bodies.
const MaxDocumentBytes = 1 << 20
const MaxDepth = 32

// Error contains only a fixed diagnostic code, never input data or filenames.
type Error struct{ Code string }

func (e *Error) Error() string  { return "configuration: " + e.Code }
func invalid(code string) error { return &Error{Code: code} }

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, invalid("open_failed")
	}
	defer f.Close()
	return Parse(f)
}

// Parse does not resolve secrets, contact endpoints or bind listeners.
func Parse(r io.Reader) (Config, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxDocumentBytes+1))
	if err != nil {
		return Config{}, invalid("read_failed")
	}
	if len(b) > MaxDocumentBytes {
		return Config{}, invalid("document_too_large")
	}
	if !utf8.Valid(b) {
		return Config{}, invalid("invalid_utf8")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err = scan(d, 0); err != nil {
		return Config{}, err
	}
	if _, err = d.Token(); !errors.Is(err, io.EOF) {
		return Config{}, invalid("trailing_value")
	}
	var raw any
	if json.Unmarshal(b, &raw) != nil {
		return Config{}, invalid("invalid_json")
	}
	if err = shape(raw, reflect.TypeFor[Config]()); err != nil {
		return Config{}, err
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		return Config{}, invalid("object_required")
	}
	if _, ok = obj["schema_version"]; !ok {
		return Config{}, invalid("schema_required")
	}
	c := defaults()
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&c) != nil {
		return Config{}, invalid("field_type")
	}
	if c.SchemaVersion != SchemaVersion {
		return Config{}, invalid("schema_version")
	}
	if err = validateBounds(c); err != nil {
		return Config{}, err
	}
	if err = validateCatalog(c); err != nil {
		return Config{}, err
	}
	return c, nil
}

// scan checks duplicate decoded names and limits open containers before recursion.
func scan(d *json.Decoder, depth int) error {
	t, err := d.Token()
	if err != nil {
		return invalid("invalid_json")
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	if depth >= MaxDepth {
		return invalid("depth_exceeded")
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return invalid("invalid_json")
			}
			name, ok := k.(string)
			if !ok {
				return invalid("invalid_json")
			}
			if seen[name] {
				return invalid("duplicate_key")
			}
			seen[name] = true
			if err = scan(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err = scan(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return invalid("invalid_json")
	}
	end, err := d.Token()
	if err != nil {
		return invalid("invalid_json")
	}
	if (delim == '{' && end != json.Delim('}')) || (delim == '[' && end != json.Delim(']')) {
		return invalid("invalid_json")
	}
	return nil
}

// shape rejects null and exact-case unknown fields, unlike encoding/json's
// case-insensitive struct matching. Typed decoding handles scalar types/overflow.
func shape(v any, t reflect.Type) error {
	if v == nil {
		return invalid("null_not_allowed")
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		obj, ok := v.(map[string]any)
		if !ok {
			return invalid("object_required")
		}
		fields := map[string]reflect.Type{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			fields[f.Tag.Get("json")] = f.Type
		}
		for k, val := range obj {
			ft, ok := fields[k]
			if !ok {
				return invalid("unknown_field")
			}
			if err := shape(val, ft); err != nil {
				return err
			}
		}
	case reflect.Slice:
		a, ok := v.([]any)
		if !ok {
			return invalid("array_required")
		}
		for _, x := range a {
			if err := shape(x, t.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
var hostLabel = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)

func validRef(r *SecretRef) bool {
	if r == nil {
		return true
	}
	return (envName.MatchString(r.Env) && r.File == "") || (r.Env == "" && len(r.File) > 0 && len(r.File) <= 4096)
}
func listener(s string) bool {
	h, p, e := net.SplitHostPort(s)
	n, e2 := strconv.Atoi(p)
	if e != nil || e2 != nil || n < 1 || n > 65535 {
		return false
	}
	if net.ParseIP(h) != nil {
		return true
	}
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}
func validateCatalog(c Config) error {
	if !listener(c.API.Listen) || !listener(c.Management.Listen) || c.API.Listen == c.Management.Listen {
		return invalid("listener")
	}
	if !validRef(c.Secrets.ClientKeyPepper) {
		return invalid("secret_reference")
	}
	if len(c.Providers) > 128 || len(c.Deployments) > c.Catalog.MaxDeployments || len(c.Aliases) > c.Catalog.MaxAliases || len(c.Keys) > 1024 {
		return invalid("catalog_limit")
	}
	providers := map[string]bool{}
	deployments := map[string]bool{}
	aliases := map[string]bool{}
	keys := map[string]bool{}
	for _, p := range c.Providers {
		if !identifier.MatchString(p.ID) || providers[p.ID] {
			return invalid("provider_id")
		}
		providers[p.ID] = true
		if p.Adapter != "mock" && p.Adapter != "openai" && p.Adapter != "ollama" {
			return invalid("adapter")
		}
		u, e := url.Parse(p.BaseURL)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
			return invalid("endpoint")
		}
		if !validRef(p.Credential) {
			return invalid("secret_reference")
		}
		if len(p.NetworkPolicy.AllowExact) > 128 {
			return invalid("network_policy")
		}
		for _, a := range p.NetworkPolicy.AllowExact {
			if !listener(a) {
				return invalid("network_policy")
			}
		}
		if u.Scheme == "http" {
			ip := net.ParseIP(u.Hostname())
			allowed := false
			for _, a := range p.NetworkPolicy.AllowExact {
				if a == u.Host {
					allowed = true
				}
			}
			if (p.Adapter != "mock" && p.Adapter != "ollama") || ip == nil || !ip.IsLoopback() || !allowed {
				return invalid("http_endpoint_policy")
			}
		}
	}
	for _, d := range c.Deployments {
		if !identifier.MatchString(d.ID) || deployments[d.ID] {
			return invalid("deployment_id")
		}
		deployments[d.ID] = true
		if !providers[d.Provider] || len(d.Model) == 0 || len(d.Model) > 256 || d.OutputCapMax < 1 || d.OutputCapMax > 4096 {
			return invalid("deployment")
		}
		seen := map[string]bool{}
		if len(d.Capabilities) == 0 {
			return invalid("capabilities")
		}
		for _, cap := range d.Capabilities {
			switch cap {
			case "chat", "text", "stream":
			default:
				return invalid("unsupported_capability")
			}
			if seen[cap] {
				return invalid("duplicate_capability")
			}
			seen[cap] = true
		}
	}
	for _, a := range c.Aliases {
		if !identifier.MatchString(a.ID) || aliases[a.ID] {
			return invalid("alias_id")
		}
		aliases[a.ID] = true
		if a.Revision < 1 || (a.Strategy != "static" && a.Strategy != "priority") || len(a.Targets) < 1 || len(a.Targets) > c.Policy.FallbackDepth || (a.Strategy == "static" && len(a.Targets) != 1) {
			return invalid("alias")
		}
		seen := map[string]bool{}
		for _, t := range a.Targets {
			if !deployments[t.Deployment] || t.Priority < 0 || t.Priority > 127 || seen[t.Deployment] {
				return invalid("alias_target")
			}
			seen[t.Deployment] = true
		}
	}
	for _, k := range c.Keys {
		if !identifier.MatchString(k.ID) || !identifier.MatchString(k.Tenant) || keys[k.ID] {
			return invalid("key_identity")
		}
		keys[k.ID] = true
		h, e := hex.DecodeString(k.Hash)
		if e != nil || len(h) != 32 || k.PepperVersion < 1 || len(k.AllowAliases) == 0 || len(k.AllowAliases) > 128 || c.Secrets.ClientKeyPepper == nil {
			return invalid("key_contract")
		}
		allZero := true
		for _, b := range h {
			if b != 0 {
				allZero = false
			}
		}
		if allZero {
			return invalid("key_hash")
		}
		seen := map[string]bool{}
		for _, a := range k.AllowAliases {
			if !aliases[a] || seen[a] {
				return invalid("key_alias")
			}
			seen[a] = true
		}
	}
	return nil
}
