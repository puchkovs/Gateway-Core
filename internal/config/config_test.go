package config

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestParserContracts(t *testing.T) {
	tests := []struct{ name, input, code string }{
		{"valid", `{"schema_version":1}`, ""},
		{"schema_missing", `{}`, "schema_required"},
		{"schema_version", `{"schema_version":2}`, "schema_version"},
		{"unknown", `{"schema_version":1,"secret-canary":"value-canary"}`, "unknown_field"},
		{"case", `{"schema_version":1,"API":{}}`, "unknown_field"},
		{"nested_unknown", `{"schema_version":1,"api":{"secret-canary":1}}`, "unknown_field"},
		{"duplicate", `{"schema_version":1,"schema_version":1}`, "duplicate_key"},
		{"nested_duplicate", `{"schema_version":1,"api":{"listen":"x","listen":"y"}}`, "duplicate_key"},
		{"escaped_duplicate", `{"schema_version":1,"api":{"listen":"x","li\u0073ten":"y"}}`, "duplicate_key"},
		{"array_duplicate", `{"schema_version":1,"keys":[{"id":"a","id":"b"}]}`, "duplicate_key"},
		{"deep", strings.Repeat("[", 33) + "0" + strings.Repeat("]", 33), "depth_exceeded"},
		{"max_depth", strings.Repeat("[", 32) + "0" + strings.Repeat("]", 32), "object_required"},
		{"oversize", strings.Repeat(" ", MaxDocumentBytes+1), "document_too_large"},
		{"broken", `{"schema_version":1,`, "invalid_json"},
		{"array_root", `[]`, "object_required"},
		{"bad_type", `{"schema_version":"secret-canary"}`, "field_type"},
		{"bad_nested_type", `{"schema_version":1,"api":[]}`, "object_required"},
		{"bad_array_type", `{"schema_version":1,"keys":{}}`, "array_required"},
		{"fraction", `{"schema_version":1.0}`, "field_type"},
		{"overflow", `{"schema_version":1,"retries":{"max_attempts":999999999999999999999}}`, "field_type"},
		{"range_low", `{"schema_version":1,"retries":{"max_attempts":0}}`, "range"},
		{"range_high", `{"schema_version":1,"retries":{"max_attempts":4}}`, "range"},
		{"ceiling", `{"schema_version":1,"request":{"timeout_ms":120001}}`, "range"},
		{"timeout_order", `{"schema_version":1,"request":{"timeout_ms":100}}`, "timeout_order"},
		{"admission_order", `{"schema_version":1,"admission":{"active_global":1}}`, "admission_order"},
		{"shutdown_order", `{"schema_version":1,"shutdown":{"total_ms":1000}}`, "shutdown_order"},
		{"stream_order", `{"schema_version":1,"stream":{"frame_max_bytes":1}}`, "stream_order"},
		{"trailing", `{"schema_version":1} {}`, "trailing_value"},
		{"trailing_garbage", `{"schema_version":1} xyz`, "trailing_value"},
		{"null", `{"schema_version":1,"api":null}`, "null_not_allowed"},
		{"null_scalar", `{"schema_version":1,"cache":{"enabled":null}}`, "null_not_allowed"},
		{"null_root", `null`, "null_not_allowed"},
		{"bad_utf8", "{\xff}", "invalid_utf8"},
		{"cache_future", `{"schema_version":1,"cache":{"enabled":true}}`, "unsupported_cache"},
		{"replay_future", `{"schema_version":1,"retries":{"replay_policy":"unsafe"}}`, "unsupported_replay_policy"},
		{"log_level", `{"schema_version":1,"logging":{"level":"secret-canary"}}`, "log_level"},
		{"listener", `{"schema_version":1,"api":{"listen":"localhost:0"}}`, "listener"},
		{"invalid_listener_host", `{"schema_version":1,"api":{"listen":"bad host:8080"}}`, "listener"},
		{"same_listeners", `{"schema_version":1,"api":{"listen":"127.0.0.1:9090"}}`, "listener"},
		{"secret_reference", `{"schema_version":1,"secrets":{"client_key_pepper":{"env":"A","file":"B"}}}`, "secret_reference"},
		{"missing_provider_fields", `{"schema_version":1,"providers":[{}]}`, "provider_id"},
		{"missing_deployment_fields", `{"schema_version":1,"deployments":[{}]}`, "deployment_id"},
		{"missing_alias_fields", `{"schema_version":1,"aliases":[{}]}`, "alias_id"},
		{"missing_key_fields", `{"schema_version":1,"keys":[{}]}`, "key_identity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tt.input))
			if tt.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var ce *Error
			if !errors.As(err, &ce) || ce.Code != tt.code {
				t.Fatalf("want %s, got %v", tt.code, err)
			}
			if strings.Contains(err.Error(), "canary") {
				t.Fatal("input leaked")
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	a, e := Parse(strings.NewReader(`{"schema_version":1}`))
	if e != nil {
		t.Fatal(e)
	}
	b, e := Parse(strings.NewReader(`{"schema_version":1,"request":{},"retries":{}}`))
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("defaults differ")
	}
	if a.API.Listen != "127.0.0.1:8080" || a.Management.Listen != "127.0.0.1:9090" || a.Request.TimeoutMs != 60000 || a.Attempt.TimeoutMs != 45000 || a.Admission.ActiveGlobal != 32 || a.Retries.MaxAttempts != 2 || a.Limits.RpmPerKey != 60 || a.Cache.Enabled {
		t.Fatal("normative defaults differ")
	}
	a2, e := Parse(strings.NewReader(`{"schema_version":1,"retries":{"max_attempts":3},"admission":{"queue_tenant":0,"queue_global":0}}`))
	if e != nil || a2.Retries.MaxAttempts != 3 || a2.Admission.QueueGlobal != 0 {
		t.Fatal("explicit values lost", e)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("secret-canary") }
func TestReadErrors(t *testing.T) {
	if _, err := Parse(brokenReader{}); err == nil || err.Error() != "configuration: read_failed" {
		t.Fatal(err)
	}
	if _, err := Load("secret-canary/missing"); err == nil || err.Error() != "configuration: open_failed" {
		t.Fatal(err)
	}
}

const catalogFixture = `{"schema_version":1,"secrets":{"client_key_pepper":{"env":"GC_KEY_PEPPER"}},"providers":[{"id":"p","adapter":"mock","base_url":"http://127.0.0.1:18080","network_policy":{"allow_exact":["127.0.0.1:18080"]}}],"deployments":[{"id":"d","provider":"p","model":"fixture","capabilities":["chat","text","stream"],"output_cap_max":4096}],"aliases":[{"id":"a","revision":1,"strategy":"static","targets":[{"deployment":"d","priority":0}]}]}`

func TestCatalog(t *testing.T) {
	if _, err := Parse(strings.NewReader(catalogFixture)); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, old, new string }{
		{"dangling_provider", `"provider":"p"`, `"provider":"missing"`},
		{"dangling_target", `"deployment":"d"`, `"deployment":"missing"`},
		{"future_capability", `"text"`, `"tools"`},
		{"duplicate_capability", `"text"`, `"chat"`},
		{"placeholder_hash", `"aliases":[`, `"keys":[{"id":"k","tenant":"t","hash":"<HMAC_SHA256_HEX>","pepper_version":1,"allow_aliases":["a"]}],"aliases":[`},
		{"no_http_permission", `"allow_exact":["127.0.0.1:18080"]`, `"allow_exact":[]`},
		{"remote_http", `127.0.0.1`, `192.0.2.1`},
		{"embedded_credential", `http://127.0.0.1`, `http://secret-canary@127.0.0.1`},
		{"query", `18080","network`, `18080?secret-canary=x","network`},
		{"unknown_adapter", `"mock"`, `"other"`},
		{"cycle_like_alias_target", `"deployment":"d"`, `"deployment":"a"`},
		{"negative_priority", `"priority":0`, `"priority":-1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(strings.ReplaceAll(catalogFixture, tt.old, tt.new)))
			if err == nil {
				t.Fatal("accepted invalid catalog")
			}
			if strings.Contains(err.Error(), "canary") {
				t.Fatal("secret leak")
			}
		})
	}
}

func TestDocumentBoundary(t *testing.T) {
	base := `{"schema_version":1}`
	if _, e := Parse(strings.NewReader(base + strings.Repeat(" ", MaxDocumentBytes-len(base)))); e != nil {
		t.Fatal(e)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{`{"schema_version":1}`, catalogFixture, `{"a":1,"a":2}`, `[]`, `null`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		c, e := Parse(strings.NewReader(string(b)))
		if e != nil {
			var ce *Error
			if !errors.As(e, &ce) {
				t.Fatal("unsafe error")
			}
			return
		}
		encoded, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		// The parser must never contact endpoints, resolve refs or panic on any input.
		if len(encoded) == 0 || c.SchemaVersion != 1 {
			t.Fatal("invalid accepted state")
		}
	})
}

var _ io.Reader = brokenReader{}

func TestPopulatedRequiredFields(t *testing.T) {
	var base map[string]any
	if e := json.Unmarshal([]byte(catalogFixture), &base); e != nil {
		t.Fatal(e)
	}
	base["keys"] = []any{map[string]any{"id": "fixture-key", "tenant": "fixture-tenant", "hash": strings.Repeat("12", 32), "pepper_version": 1, "allow_aliases": []any{"a"}}}
	encoded, e := json.Marshal(base)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Parse(strings.NewReader(string(encoded))); e != nil {
		t.Fatal(e)
	}
	required := map[string][]string{
		"providers":   {"id", "adapter", "base_url"},
		"deployments": {"id", "provider", "model", "capabilities", "output_cap_max"},
		"aliases":     {"id", "revision", "strategy", "targets"},
		"keys":        {"id", "tenant", "hash", "pepper_version", "allow_aliases"},
	}
	for group, fields := range required {
		for _, field := range fields {
			t.Run(group+"/"+field, func(t *testing.T) {
				var x map[string]any
				if e := json.Unmarshal(encoded, &x); e != nil {
					t.Fatal(e)
				}
				delete(x[group].([]any)[0].(map[string]any), field)
				b, e := json.Marshal(x)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = Parse(strings.NewReader(string(b))); e == nil {
					t.Fatal("missing required catalog field accepted")
				}
			})
		}
	}
}

func TestSecretReferencesAreNotResolved(t *testing.T) {
	t.Setenv("GC_UNREAD_SECRET_CANARY", "secret-canary-value")
	for _, ref := range []string{`{"env":"GC_UNREAD_SECRET_CANARY"}`, `{"file":"/nonexistent/secret-canary-file"}`} {
		c, e := Parse(strings.NewReader(`{"schema_version":1,"secrets":{"client_key_pepper":` + ref + `}}`))
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(c.Secrets.ClientKeyPepper.Env, "secret-canary-value") || strings.Contains(c.Secrets.ClientKeyPepper.File, "secret-canary-value") {
			t.Fatal("resolved secret stored")
		}
	}
}

func TestUnpairedUnicodeEscapeRejected(t *testing.T) {
	_, e := Parse(strings.NewReader(`{"schema_version":1,"secrets":{"client_key_pepper":{"file":"\ud800"}}}`))
	if e == nil {
		t.Fatal("operator string silently changed by JSON decoding")
	}
}

func TestOpenAIOutputCapField(t *testing.T) {
	base := strings.Replace(catalogFixture, `"adapter":"mock","base_url":"http://127.0.0.1:18080"`, `"adapter":"openai","base_url":"https://api.openai.com"`, 1)
	for _, field := range []string{"max_tokens", "max_completion_tokens"} {
		raw := strings.Replace(base, `"output_cap_max":4096`, `"output_cap_max":4096,"openai_output_cap_field":"`+field+`"`, 1)
		c, err := Parse(strings.NewReader(raw))
		if err != nil || c.Deployments[0].OpenAIOutputCapField != field {
			t.Fatalf("explicit field %s rejected: %v", field, err)
		}
	}
	for _, raw := range []string{base, strings.Replace(base, `"output_cap_max":4096`, `"output_cap_max":4096,"openai_output_cap_field":"guess"`, 1), strings.Replace(catalogFixture, `"output_cap_max":4096`, `"output_cap_max":4096,"openai_output_cap_field":"max_tokens"`, 1)} {
		if _, err := Parse(strings.NewReader(raw)); err == nil {
			t.Fatal("invalid field accepted")
		}
	}
}
