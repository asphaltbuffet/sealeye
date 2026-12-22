package sealeyedoc

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

// yamlStep is how far each level is indented.
const yamlStep = 2

// marshalYAML writes v, which is made of structs with json tags, slices,
// strings and bools, in the YAML that has the same keys as its JSON. Strings
// are written as JSON strings, which are also YAML strings, so nothing in
// them can be mistaken for syntax.
func marshalYAML(v any) []byte {
	var out bytes.Buffer

	writeYAML(&out, reflect.ValueOf(v), 0)

	return out.Bytes()
}

// writeYAML writes the lines of a struct or slice, indented by indent spaces.
func writeYAML(out *bytes.Buffer, v reflect.Value, indent int) {
	pad := strings.Repeat(" ", indent)

	switch v.Kind() { //nolint:exhaustive // the document has no other kinds
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Type().Field(i)
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")

			if opts == "omitempty" && isEmpty(v.Field(i)) {
				continue
			}

			out.WriteString(pad + name + ":")
			writeYAMLValue(out, v.Field(i), indent+yamlStep)
		}
	case reflect.Slice:
		for i := range v.Len() {
			item := v.Index(i)

			if s, ok := yamlScalar(item); ok {
				out.WriteString(pad + "- " + s + "\n")

				continue
			}

			// The item's first line carries the dash in place of its indent.
			var inner bytes.Buffer

			writeYAML(&inner, item, indent+yamlStep)
			out.WriteString(pad + "- " + strings.TrimPrefix(inner.String(), pad+strings.Repeat(" ", yamlStep)))
		}
	}
}

// writeYAMLValue finishes a line that holds a key.
func writeYAMLValue(out *bytes.Buffer, v reflect.Value, indent int) {
	if s, ok := yamlScalar(v); ok {
		out.WriteString(" " + s + "\n")

		return
	}

	out.WriteString("\n")
	writeYAML(out, v, indent)
}

func yamlScalar(v reflect.Value) (string, bool) {
	switch v.Kind() { //nolint:exhaustive // the document has no other kinds
	case reflect.String:
		var b bytes.Buffer

		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v.String()) // a string always encodes

		return yamlControls.Replace(strings.TrimSuffix(b.String(), "\n")), true
	case reflect.Bool:
		if v.Bool() {
			return "true", true
		}

		return "false", true
	default:
		return "", false
	}
}

// isEmpty reports what encoding/json leaves out for omitempty.
func isEmpty(v reflect.Value) bool {
	if v.Kind() == reflect.Slice {
		return v.Len() == 0
	}

	return v.IsZero()
}

// yamlControls escapes the characters that JSON writes as they are and YAML
// rejects or reads as a line break.
var yamlControls = strings.NewReplacer(
	"\u0085",
	`\u0085`,
	"\u007f",
	`\u007f`,
) //nolint:gochecknoglobals // a constant table
