package jsonout

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"sort"

	"github.com/btdstudio/daiku/internal/text"
)

// Escaped returns a deep copy of v in which every string and every string map
// key is shown as text.Display(s, text.Document) does (ADR-0008). Unexported
// struct fields are copied as is. Named string types keep their type, nil
// slices and maps stay nil, and empty ones stay empty. When two map keys
// escape alike, the later raw key (in sorted order) wins.
func Escaped(v any) any {
	if v == nil {
		return nil
	}
	return esc(reflect.ValueOf(v)).Interface()
}

func esc(v reflect.Value) reflect.Value {
	t := v.Type()
	switch v.Kind() {
	case reflect.String:
		n := reflect.New(t).Elem()
		n.SetString(text.Display(v.String(), text.Document))
		return n
	case reflect.Struct:
		n := reflect.New(t).Elem()
		n.Set(v)
		for i := 0; i < t.NumField(); i++ {
			if t.Field(i).IsExported() {
				n.Field(i).Set(esc(v.Field(i)))
			}
		}
		return n
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(t)
		}
		n := reflect.MakeSlice(t, v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			n.Index(i).Set(esc(v.Index(i)))
		}
		return n
	case reflect.Array:
		n := reflect.New(t).Elem()
		for i := 0; i < v.Len(); i++ {
			n.Index(i).Set(esc(v.Index(i)))
		}
		return n
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(t)
		}
		keys := v.MapKeys()
		if t.Key().Kind() == reflect.String {
			sort.Slice(keys, func(a, b int) bool { return keys[a].String() < keys[b].String() })
		}
		n := reflect.MakeMapWithSize(t, v.Len())
		for _, k := range keys {
			n.SetMapIndex(esc(k), esc(v.MapIndex(k)))
		}
		return n
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(t)
		}
		n := reflect.New(t.Elem())
		n.Elem().Set(esc(v.Elem()))
		return n
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(t)
		}
		n := reflect.New(t).Elem()
		n.Set(esc(v.Elem()))
		return n
	}
	return v
}

// WriteLine writes v as compact JSON and one newline, without HTML escaping.
// Like Write, it puts back U+FFFD, U+2028 and U+2029.
func WriteLine(w io.Writer, v any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	_, err := w.Write(unescape(b.Bytes()))
	return err
}
