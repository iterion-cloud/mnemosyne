// Package strictjson decodes the small, closed JSON schemas of the client.
package strictjson

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"unicode/utf8"
)

const (
	maxDepth = 16
	maxItems = 256 // Largest page the search service can return.
)

// Decode accepts one object. dst must point to a struct with explicit lowercase
// JSON tags. Fields may be strings, structs, pointers to either, int64 or slices.
// Each array may contain up to 256 items, with at most 16 nested containers.
// Missing fields are zeroed. On failure dst is unchanged.
func Decode(data []byte, dst any) bool {
	p := reflect.ValueOf(dst)
	if p.Kind() != reflect.Pointer || p.IsNil() || p.Elem().Kind() != reflect.Struct {
		return false
	}
	v := reflect.New(p.Elem().Type()).Elem()
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if !read(d, v, 0) || len(bytes.Trim(data[d.InputOffset():], " \t\r\n")) != 0 {
		return false
	}
	p.Elem().Set(v)
	return true
}

// encoding/json substitutes U+FFFD for invalid UTF-8 and unpaired surrogates.
// Refuse that character in decoded keys and values, including literal U+FFFD.
func validString(s string) bool {
	return !strings.ContainsRune(s, utf8.RuneError)
}

func read(d *json.Decoder, v reflect.Value, depth int) bool {
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		v = v.Elem()
		if v.Kind() != reflect.String && v.Kind() != reflect.Struct {
			return false
		}
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	if v.Kind() == reflect.String {
		s, ok := token.(string)
		if !ok || !validString(s) {
			return false
		}
		v.SetString(s)
		return true
	}
	if v.Kind() == reflect.Int64 {
		n, ok := token.(json.Number)
		if !ok {
			return false
		}
		i, err := n.Int64()
		if err != nil {
			return false
		}
		v.SetInt(i)
		return true
	}
	if depth >= maxDepth {
		return false
	}
	switch v.Kind() {
	case reflect.Struct:
		if token != json.Delim('{') || !readFields(d, v, depth+1) {
			return false
		}
	case reflect.Slice:
		if token != json.Delim('[') {
			return false
		}
		v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		for d.More() {
			if v.Len() == maxItems {
				return false
			}
			item := reflect.New(v.Type().Elem()).Elem()
			if !read(d, item, depth+1) {
				return false
			}
			v.Set(reflect.Append(v, item))
		}
	default:
		return false
	}
	// Token checks that the closing delimiter matches this container.
	_, err = d.Token()
	return err == nil
}

// Match decoded keys exactly. Removing a field after use also catches
// duplicate names with different JSON escape sequences.
func readFields(d *json.Decoder, v reflect.Value, depth int) bool {
	t := v.Type()
	fields := make(map[string]int, t.NumField())
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || f.Anonymous || name == "" || name == "-" || strings.ToLower(name) != name {
			return false
		}
		if _, found := fields[name]; found {
			return false
		}
		fields[name] = i
	}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || !validString(name) {
			return false
		}
		i, found := fields[name]
		if !found || !read(d, v.Field(i), depth) {
			return false
		}
		delete(fields, name)
	}
	return true
}
