package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "valid.json")
	bad := filepath.Join(dir, "bad.json")
	if e := os.WriteFile(good, []byte(`{"schema_version":1}`), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(bad, []byte(`{"schema_version":"secret-canary"}`), 0600); e != nil {
		t.Fatal(e)
	}
	tests := []struct {
		name     string
		args     []string
		env      string
		code     int
		contains string
	}{
		{"version", []string{"version"}, "", 0, "config_schema=1"},
		{"help", []string{"help"}, "", 0, "Usage:"},
		{"flag_help", []string{"--help"}, "", 0, "Usage:"},
		{"no_args", nil, "", 0, "Usage:"},
		{"valid", []string{"config", "validate", "--config", good}, "", 0, "configuration valid"},
		{"env", []string{"config", "validate"}, good, 0, "configuration valid"},
		{"explicit_wins", []string{"config", "validate", "--config", good}, bad, 0, "configuration valid"},
		{"equals_wins", []string{"config", "validate", "--config=" + good}, bad, 0, "configuration valid"},
		{"invalid", []string{"config", "validate", "--config", bad}, good, 2, "field_type"},
		{"empty_explicit", []string{"config", "validate", "--config="}, good, 2, "missing_path"},
		{"missing", []string{"config", "validate"}, "", 2, "missing_path"},
		{"missing_flag_value", []string{"config", "validate", "--config"}, good, 2, "missing_path"},
		{"unknown_flag", []string{"config", "validate", "--secret-canary"}, good, 2, "invalid_arguments"},
		{"duplicate_flag", []string{"config", "validate", "--config", good, "--config", bad}, "", 2, "invalid_arguments"},
		{"serve", []string{"serve"}, "", 2, "unknown command"},
		{"extra_version", []string{"version", "secret-canary"}, "", 2, "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, err bytes.Buffer
			code := Run(tt.args, func(k string) string {
				if k != "GC_CONFIG" {
					t.Fatal(k)
				}
				return tt.env
			}, &out, &err)
			s := out.String() + err.String()
			if code != tt.code || !strings.Contains(s, tt.contains) {
				t.Fatalf("code=%d output=%s", code, s)
			}
			if strings.Contains(s, "canary") {
				t.Fatal("input leak")
			}
		})
	}
}
