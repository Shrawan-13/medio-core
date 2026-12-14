// Package parser provides generic navigation helpers over innertube JSON.
//
// Innertube responses are deeply nested objects whose shape depends on which
// renderer produced a node. Renderers appear as object keys named `*Renderer`
// (e.g. `{"musicResponsiveListItemRenderer": {...}}`). All helpers here work
// directly on decoded `any` values (map[string]any / []any / string /
// json.Number / bool / nil) rather than on typed structs.
//
// # Object iteration order
//
// The Rust original decodes responses with serde_json whose `Map` is a BTreeMap,
// so `Value::iter()` yields keys in **sorted** order. Go map iteration is
// randomised, so every helper here that has to pick a key out of an object
// iterates over explicitly sorted keys to reproduce the original behaviour
// deterministically. This is observable: `Renderer` returns the
// alphabetically-first `*Renderer` key of a node.
package parser

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Get returns the value of an object field.
//
// It mirrors serde_json's `Value::get(&str)`: objects match by exact key, and
// arrays accept a numeric key as an index. It returns false when v is neither.
func Get(v any, key string) (any, bool) {
	switch node := v.(type) {
	case map[string]any:
		val, ok := node[key]
		return val, ok
	case []any:
		i, err := strconv.Atoi(key)
		if err != nil || i < 0 || i >= len(node) {
			return nil, false
		}
		return node[i], true
	}
	return nil, false
}

// At returns the i-th element of an array.
func At(v any, i int) (any, bool) {
	arr, ok := v.([]any)
	if !ok || i < 0 || i >= len(arr) {
		return nil, false
	}
	return arr[i], true
}

// Ptr walks a "/"-separated path of object keys and array indices, mirroring
// serde_json's `Value::pointer`. It returns false if any step is missing or has
// the wrong type. A leading slash is optional and empty segments are skipped.
func Ptr(v any, path string) (any, bool) {
	path = strings.TrimPrefix(path, "/")
	if path == "" {
		return v, true
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "" {
			continue
		}
		next, ok := Get(v, seg)
		if !ok {
			return nil, false
		}
		v = next
	}
	return v, true
}

// StrAt returns the string at path.
func StrAt(v any, path string) (string, bool) {
	got, ok := Ptr(v, path)
	if !ok {
		return "", false
	}
	return Str(got)
}

// UintAt returns the unsigned integer at path.
func UintAt(v any, path string) (uint64, bool) {
	got, ok := Ptr(v, path)
	if !ok {
		return 0, false
	}
	return Uint(got)
}

// IntAt returns the signed integer at path.
func IntAt(v any, path string) (int64, bool) {
	got, ok := Ptr(v, path)
	if !ok {
		return 0, false
	}
	return Int(got)
}

// BoolAt returns the bool at path.
func BoolAt(v any, path string) (bool, bool) {
	got, ok := Ptr(v, path)
	if !ok {
		return false, false
	}
	return Bool(got)
}

// StringAt returns the plain string at path, or "" when absent or not a string.
// It is the `.get(path).and_then(Value::as_str)` helper.
func StringAt(v any, path string) string {
	s, _ := StrAt(v, path)
	return s
}

// TextAt returns the text NODE at path with its runs/simpleText flattened, or ""
// when absent.
//
// Use this for innertube title/description fields, which are text nodes rather
// than plain strings (`{"runs":[{"text":"Drake"}]}`). Use StringAt for genuinely
// scalar fields such as ids and page types.
func TextAt(v any, path string) string {
	node, ok := Ptr(v, path)
	if !ok {
		return ""
	}
	s, _ := Text(node)
	return s
}

// Str coerces v to a string, matching serde_json's `Value::as_str`.
func Str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

// Int coerces v to an int64, matching serde_json's `Value::as_i64`: non-integral
// numbers (and non-numbers) yield false.
func Int(v any) (int64, bool) {
	switch x := v.(type) {
	case json.Number:
		i, err := x.Int64()
		if err != nil {
			return 0, false
		}
		return i, true
	case float64:
		if x != math.Trunc(x) || math.IsInf(x, 0) || math.IsNaN(x) {
			return 0, false
		}
		return int64(x), true
	case int:
		return int64(x), true
	case int64:
		return x, true
	case int32:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint64:
		return int64(x), true
	}
	return 0, false
}

// Uint coerces v to a uint64, matching serde_json's `Value::as_u64`: negative
// and non-integral numbers yield false.
func Uint(v any) (uint64, bool) {
	switch x := v.(type) {
	case json.Number:
		u, err := strconv.ParseUint(x.String(), 10, 64)
		if err != nil {
			return 0, false
		}
		return u, true
	case float64:
		if x != math.Trunc(x) || x < 0 || math.IsInf(x, 0) || math.IsNaN(x) {
			return 0, false
		}
		return uint64(x), true
	case int:
		if x < 0 {
			return 0, false
		}
		return uint64(x), true
	case int64:
		if x < 0 {
			return 0, false
		}
		return uint64(x), true
	case int32:
		if x < 0 {
			return 0, false
		}
		return uint64(x), true
	case uint32:
		return uint64(x), true
	case uint64:
		return x, true
	}
	return 0, false
}

// Float coerces v to a float64.
func Float(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return 0, false
		}
		return f, true
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint64:
		return float64(x), true
	}
	return 0, false
}

// Bool coerces v to a bool, matching serde_json's `Value::as_bool`.
func Bool(v any) (bool, bool) {
	b, ok := v.(bool)
	return b, ok
}

// Arr coerces v to a slice, matching serde_json's `Value::as_array`.
func Arr(v any) ([]any, bool) {
	a, ok := v.([]any)
	return a, ok
}

// Obj coerces v to an object, matching serde_json's `Value::as_object`.
func Obj(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

// ArrAt returns the array at path.
func ArrAt(v any, path string) ([]any, bool) {
	got, ok := Ptr(v, path)
	if !ok {
		return nil, false
	}
	return Arr(got)
}

// sortedKeys returns an object's keys in sorted order, reproducing the
// serde_json BTreeMap iteration order of the Rust original.
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
