// Package strictjson provides bounded JSON structure checks shared by config and API.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxDepth = 32

type Error struct{ Code string }

func (e *Error) Error() string  { return "json: " + e.Code }
func invalid(code string) error { return &Error{code} }
func Check(b []byte, depth int) error {
	if !utf8.Valid(b) {
		return invalid("invalid_utf8")
	}
	if depth < 1 || depth > 32 {
		return invalid("depth_exceeded")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e := scanLimit(d, 0, depth); e != nil {
		return e
	}
	if _, e := d.Token(); !errors.Is(e, io.EOF) {
		return invalid("trailing_value")
	}
	return unicodeEscapes(b)
}
func Shape(v any, t reflect.Type) error { return shape(v, t) }

// scan checks duplicate decoded names and limits open containers before recursion.
func scanLimit(d *json.Decoder, depth, limit int) error {
	t, err := d.Token()
	if err != nil {
		return invalid("invalid_json")
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	if depth >= limit {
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
			if err = scanLimit(d, depth+1, limit); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err = scanLimit(d, depth+1, limit); err != nil {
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
	if t == reflect.TypeFor[json.RawMessage]() {
		return nil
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
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			fields[name] = f.Type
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

// encoding/json replaces isolated UTF-16 surrogate escapes. Reject them instead
// of silently changing authenticated operator or user strings.
func unicodeEscapes(b []byte) error {
	inside := false
	for i := 0; i < len(b); i++ {
		if b[i] == '"' {
			inside = !inside
			continue
		}
		if !inside || b[i] != '\\' {
			continue
		}
		if i+1 >= len(b) {
			return invalid("invalid_json")
		}
		if b[i+1] != 'u' {
			i++
			continue
		}
		if i+6 > len(b) {
			return invalid("invalid_json")
		}
		v, e := strconv.ParseUint(string(b[i+2:i+6]), 16, 16)
		if e != nil {
			return invalid("invalid_json")
		}
		if v >= 0xd800 && v <= 0xdbff {
			if i+12 > len(b) || string(b[i+6:i+8]) != "\\u" {
				return invalid("invalid_utf8")
			}
			low, e := strconv.ParseUint(string(b[i+8:i+12]), 16, 16)
			if e != nil || low < 0xdc00 || low > 0xdfff {
				return invalid("invalid_utf8")
			}
			i += 11
		} else if v >= 0xdc00 && v <= 0xdfff {
			return invalid("invalid_utf8")
		} else {
			i += 5
		}
	}
	return nil
}
