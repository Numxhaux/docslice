package pyjson

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Parse reads JSON into what Dump writes: an Object with its members in the order written, a []any, a string, a
// bool, nil, and a number as an int when it is written as one, else a float64.
func Parse(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := value(dec)
	if err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("pyjson: more than one value")
	}
	return v, nil
}

func value(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch x := t.(type) {
	case json.Delim:
		if x == '[' {
			list := []any{}
			for dec.More() {
				v, err := value(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
		obj := Object{}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := value(dec)
			if err != nil {
				return nil, err
			}
			obj = append(obj, Member{Key: key.(string), Value: v})
		}
		_, err := dec.Token()
		return obj, err
	case json.Number:
		if !strings.ContainsAny(x.String(), ".eE") {
			if n, err := x.Int64(); err == nil {
				return int(n), nil
			}
		}
		return x.Float64()
	}
	return t, nil
}

// Get returns the value of an object's member, and whether it has one of that name.
func (o Object) Get(key string) (any, bool) {
	for _, m := range o {
		if m.Key == key {
			return m.Value, true
		}
	}
	return nil, false
}

// Text returns a member that is a string; "" for any other.
func (o Object) Text(key string) string {
	s, _ := o.Lookup(key).(string)
	return s
}

// Lookup returns the value of a member; nil when there is none.
func (o Object) Lookup(key string) any {
	v, _ := o.Get(key)
	return v
}

// List returns a member that is a list; nil for any other.
func (o Object) List(key string) []any {
	l, _ := o.Lookup(key).([]any)
	return l
}

// Int returns a member that is a whole number, and whether it is one.
func (o Object) Int(key string) (int, bool) {
	n, ok := o.Lookup(key).(int)
	return n, ok
}

// Set gives a member a value where it stands, or adds it after the others.
func (o Object) Set(key string, v any) Object {
	for i := range o {
		if o[i].Key == key {
			out := append(Object(nil), o...)
			out[i].Value = v
			return out
		}
	}
	return append(append(Object(nil), o...), Member{Key: key, Value: v})
}
