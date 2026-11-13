package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

// checkValue consumes one JSON value, rejecting duplicate keys recursively.
func checkValue(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			k, ok := key.(string)
			if !ok {
				return fmt.Errorf("invalid object key")
			}
			if seen[k] {
				return fmt.Errorf("duplicate field %q", k)
			}
			seen[k] = true
			if err := checkValue(d); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	case '[':
		for d.More() {
			if err := checkValue(d); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	default:
		return fmt.Errorf("unexpected delimiter")
	}
}
func checkShape(raw json.RawMessage, t reflect.Type, path string) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("%s must not be null", path)
	}
	if t.Kind() == reflect.Pointer {
		return checkShape(raw, t.Elem(), path)
	}
	switch t.Kind() {
	case reflect.Struct:
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil || object == nil {
			return fmt.Errorf("%s must be an object", path)
		}
		fields := map[string]reflect.StructField{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			parts := strings.Split(f.Tag.Get("json"), ",")
			name := parts[0]
			fields[name] = f
			_, exists := object[name]
			optional := len(parts) > 1 && parts[1] == "omitempty"
			if t == reflect.TypeOf(Plan{}) && name == "plan_id" {
				optional = false
			}
			if !exists && !optional {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
		for name, v := range object {
			f, ok := fields[name]
			if !ok {
				return fmt.Errorf("%s: unknown field %q", path, name)
			}
			if err := checkShape(v, f.Type, path+"."+name); err != nil {
				return err
			}
		}
		if t == reflect.TypeOf(Invocation{}) {
			var k string
			_ = json.Unmarshal(object["kind"], &k)
			if k == InvocationCI {
				if _, ok := object["run_id"]; !ok {
					return fmt.Errorf("%s.run_id is required", path)
				}
				if _, ok := object["attempt"]; !ok {
					return fmt.Errorf("%s.attempt is required", path)
				}
				if _, ok := object["nonce"]; ok {
					return fmt.Errorf("%s.nonce forbidden for CI", path)
				}
			}
			if k == InvocationLocal {
				if _, ok := object["nonce"]; !ok {
					return fmt.Errorf("%s.nonce is required", path)
				}
				if _, ok := object["run_id"]; ok {
					return fmt.Errorf("%s.run_id forbidden for local", path)
				}
				if _, ok := object["attempt"]; ok {
					return fmt.Errorf("%s.attempt forbidden for local", path)
				}
			}
		}
	case reflect.Slice:
		var arr []json.RawMessage
		if err := json.Unmarshal(raw, &arr); err != nil || arr == nil {
			return fmt.Errorf("%s must be an array", path)
		}
		for i, v := range arr {
			if err := checkShape(v, t.Elem(), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}
func decode(data []byte, out any) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("invalid UTF-8 in JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := checkValue(d); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return fmt.Errorf("trailing JSON: %w", err)
	}
	if err := checkShape(data, reflect.TypeOf(out).Elem(), "root"); err != nil {
		return err
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}
func EncodePlan(p Plan) ([]byte, error) {
	if err := VerifyPlan(p); err != nil {
		return nil, err
	}
	return json.Marshal(p)
}
func DecodePlan(data []byte) (Plan, error) {
	var p Plan
	if err := decode(data, &p); err != nil {
		return Plan{}, err
	}
	if err := VerifyPlan(p); err != nil {
		return Plan{}, err
	}
	return p, nil
}
func EncodeResult(r AppResult) ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}
func DecodeResult(data []byte) (AppResult, error) {
	var r AppResult
	if err := decode(data, &r); err != nil {
		return AppResult{}, err
	}
	if err := r.Validate(); err != nil {
		return AppResult{}, err
	}
	return r, nil
}
