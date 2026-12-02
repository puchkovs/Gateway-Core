package strictjson

import (
	"testing"
)

func TestUnicodeEscapes(t *testing.T) {
	for _, tt := range []struct {
		json  string
		valid bool
	}{{`{"x":"\ud800"}`, false}, {`{"x":"\udc00"}`, false}, {`{"x":"\ud800\u0041"}`, false}, {`{"x":"\ud83d\ude00"}`, true}, {`{"x":"\\ud800"}`, true}, {`{"x":"\"\u0061"}`, true}} {
		if e := Check([]byte(tt.json), 32); (e == nil) != tt.valid {
			t.Fatal(tt.json, e)
		}
	}
}
