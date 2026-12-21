package jsonschema

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCompileErrors(t *testing.T) {
	cases := []struct {
		name   string
		schema string
	}{
		{"empty", ""},
		{"invalid_json", "{"},
		{"array_root", "[]"},
		{"string_root", `"hello"`},
		{"number_root", "42"},
		{"null_root", "null"},
		{"invalid_regex", `{"type":"string","pattern":"["}`},
		{"unresolved_ref", `{"$ref":"#/$defs/missing"}`},
		{"external_ref", `{"$ref":"https://example.com/schema.json"}`},
		{"unknown_type", `{"type":"bogus"}`},
		{"empty_type_array", `{"type":[]}`},
		{"bad_multiple_of", `{"type":"number","multipleOf":0}`},
		{"negative_min_length", `{"type":"string","minLength":-1}`},
		{"empty_all_of", `{"allOf":[]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Compile([]byte(tc.schema)); err == nil {
				t.Fatalf("expected Compile error for %s (%s)", tc.name, tc.schema)
			}
		})
	}
}

func TestBooleanSchemas(t *testing.T) {
	sTrue, err := Compile([]byte("true"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []string{"null", "true", "42", `"abc"`, "[]", "{}"} {
		if err := sTrue.ValidateBytes([]byte(sample)); err != nil {
			t.Fatalf("true schema rejected %s: %v", sample, err)
		}
	}

	sFalse, err := Compile([]byte("false"))
	if err != nil {
		t.Fatal(err)
	}
	if err := sFalse.ValidateBytes([]byte("1")); err == nil {
		t.Fatal("false schema accepted 1")
	}
}

func TestTypesAndPathErrors(t *testing.T) {
	s, err := Compile([]byte(`{
		"type": "object",
		"properties": {
			"items": {
				"type": "array",
				"items": {
					"type": "object",
					"properties": {
						"name": {"type": "string"},
						"count": {"type": "integer"},
						"ratio": {"type": "number"},
						"active": {"type": "boolean"},
						"note": {"type": ["string", "null"]}
					},
					"required": ["name"]
				}
			}
		},
		"required": ["items"]
	}`))
	if err != nil {
		t.Fatal(err)
	}

	valid := `{"items":[{"name":"a","count":3,"ratio":1.5,"active":true,"note":null},{"name":"b","count":2.0,"note":"ok"}]}`
	if err := s.ValidateBytes([]byte(valid)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	bad := `{"items":[{"name":123}]}`
	err = s.ValidateBytes([]byte(bad))
	if err == nil {
		t.Fatal("expected error for non-string name")
	}
	want := "$.items[0].name: expected string, got number"
	if err.Error() != want {
		t.Fatalf("got %q, want %q", err.Error(), want)
	}

	badInt := `{"items":[{"name":"x","count":1.5}]}`
	if err := s.ValidateBytes([]byte(badInt)); err == nil || !strings.Contains(err.Error(), "$.items[0].count: expected integer, got number") {
		t.Fatalf("unexpected error for non-integer: %v", err)
	}

	badUnion := `{"items":[{"name":"x","note":42}]}`
	if err := s.ValidateBytes([]byte(badUnion)); err == nil || !strings.Contains(err.Error(), "$.items[0].note") {
		t.Fatalf("unexpected error for union type: %v", err)
	}
}

func TestEnumAndConst(t *testing.T) {
	s, err := Compile([]byte(`{
		"type": "object",
		"properties": {
			"status": {"enum": ["open", "closed", 1]},
			"version": {"const": 2}
		},
		"required": ["status", "version"]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateBytes([]byte(`{"status": 1.0, "version": 2.0}`)); err != nil {
		t.Fatalf("expected 1.0 == 1 and 2.0 == 2: %v", err)
	}
	if err := s.ValidateBytes([]byte(`{"status": "pending", "version": 2}`)); err == nil || !strings.Contains(err.Error(), "$.status") {
		t.Fatalf("expected enum error, got %v", err)
	}
	if err := s.ValidateBytes([]byte(`{"status": "open", "version": 3}`)); err == nil || !strings.Contains(err.Error(), "$.version") {
		t.Fatalf("expected const error, got %v", err)
	}
}

func TestObjectKeywords(t *testing.T) {
	s, err := Compile([]byte(`{
		"type": "object",
		"properties": {"a": {"type": "string"}},
		"required": ["a"],
		"additionalProperties": false,
		"minProperties": 1,
		"maxProperties": 2
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateBytes([]byte(`{"a":"ok"}`)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := s.ValidateBytes([]byte(`{}`)); err == nil || !strings.Contains(err.Error(), "at least 1") {
		t.Fatalf("expected minProperties error, got %v", err)
	}
	if err := s.ValidateBytes([]byte(`{"a":"ok","b":1}`)); err == nil || !strings.Contains(err.Error(), "$.b") {
		t.Fatalf("expected additionalProperties error, got %v", err)
	}

	sAddSchema, err := Compile([]byte(`{
		"type": "object",
		"properties": {"id": {"type": "integer"}},
		"additionalProperties": {"type": "string"},
		"maxProperties": 2
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sAddSchema.ValidateBytes([]byte(`{"id":1,"tag":"v1"}`)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := sAddSchema.ValidateBytes([]byte(`{"id":1,"tag":99}`)); err == nil || !strings.Contains(err.Error(), "$.tag: expected string, got number") {
		t.Fatalf("expected additionalProperties schema error, got %v", err)
	}
	if err := sAddSchema.ValidateBytes([]byte(`{"id":1,"a":"x","b":"y"}`)); err == nil || !strings.Contains(err.Error(), "at most 2") {
		t.Fatalf("expected maxProperties error, got %v", err)
	}
}

func TestArrayKeywords(t *testing.T) {
	sPrefix, err := Compile([]byte(`{
		"type": "array",
		"prefixItems": [{"type": "string"}, {"type": "integer"}],
		"items": {"type": "boolean"},
		"minItems": 2,
		"maxItems": 4,
		"uniqueItems": true
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sPrefix.ValidateBytes([]byte(`["a", 1, true, false]`)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := sPrefix.ValidateBytes([]byte(`["a"]`)); err == nil || !strings.Contains(err.Error(), "at least 2") {
		t.Fatalf("expected minItems error, got %v", err)
	}
	if err := sPrefix.ValidateBytes([]byte(`["a", 1, true, false, true]`)); err == nil || !strings.Contains(err.Error(), "at most 4") {
		t.Fatalf("expected maxItems error, got %v", err)
	}
	if err := sPrefix.ValidateBytes([]byte(`["a", 1, true, true]`)); err == nil || !strings.Contains(err.Error(), "uniqueItems") {
		t.Fatalf("expected uniqueItems error, got %v", err)
	}
	if err := sPrefix.ValidateBytes([]byte(`["a", 1, "bad"]`)); err == nil || !strings.Contains(err.Error(), "$[2]: expected boolean") {
		t.Fatalf("expected items error, got %v", err)
	}

	sTuple, err := Compile([]byte(`{
		"type": "array",
		"items": [{"type": "string"}, {"type": "number"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sTuple.ValidateBytes([]byte(`["ok", 3.14, true]`)); err != nil {
		t.Fatalf("unexpected tuple error: %v", err)
	}
	if err := sTuple.ValidateBytes([]byte(`["ok", "bad"]`)); err == nil || !strings.Contains(err.Error(), "$[1]: expected number") {
		t.Fatalf("expected tuple item error, got %v", err)
	}
}

func TestNumberAndStringKeywords(t *testing.T) {
	sNum, err := Compile([]byte(`{
		"type": "number",
		"minimum": 0,
		"maximum": 1,
		"exclusiveMinimum": 0,
		"exclusiveMaximum": 1,
		"multipleOf": 0.1
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sNum.ValidateBytes([]byte(`0.3`)); err != nil {
		t.Fatalf("expected 0.3 to satisfy multipleOf 0.1: %v", err)
	}
	if err := sNum.ValidateBytes([]byte(`0`)); err == nil {
		t.Fatal("expected exclusiveMinimum failure for 0")
	}
	if err := sNum.ValidateBytes([]byte(`1`)); err == nil {
		t.Fatal("expected exclusiveMaximum failure for 1")
	}
	if err := sNum.ValidateBytes([]byte(`0.25`)); err == nil {
		t.Fatal("expected multipleOf failure for 0.25")
	}

	sDraft4, err := Compile([]byte(`{
		"type": "number",
		"minimum": 10,
		"exclusiveMinimum": true,
		"maximum": 20,
		"exclusiveMaximum": true
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sDraft4.ValidateBytes([]byte(`15`)); err != nil {
		t.Fatalf("unexpected draft4 error: %v", err)
	}
	if err := sDraft4.ValidateBytes([]byte(`10`)); err == nil {
		t.Fatal("expected draft4 exclusiveMinimum failure for 10")
	}
	if err := sDraft4.ValidateBytes([]byte(`20`)); err == nil {
		t.Fatal("expected draft4 exclusiveMaximum failure for 20")
	}

	sStr, err := Compile([]byte(`{
		"type": "string",
		"minLength": 2,
		"maxLength": 4,
		"pattern": "^[a-zé]+$"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sStr.ValidateBytes([]byte(`"café"`)); err != nil {
		t.Fatalf("expected rune count 4 to pass: %v", err)
	}
	if err := sStr.ValidateBytes([]byte(`"a"`)); err == nil {
		t.Fatal("expected minLength error")
	}
	if err := sStr.ValidateBytes([]byte(`"abcde"`)); err == nil {
		t.Fatal("expected maxLength error")
	}
	if err := sStr.ValidateBytes([]byte(`"AB"`)); err == nil {
		t.Fatal("expected pattern error")
	}
}

func TestCompositionKeywords(t *testing.T) {
	sAll, err := Compile([]byte(`{"allOf":[{"type":"integer"},{"minimum":5},{"maximum":10}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sAll.ValidateBytes([]byte(`7`)); err != nil {
		t.Fatalf("unexpected allOf error: %v", err)
	}
	if err := sAll.ValidateBytes([]byte(`12`)); err == nil {
		t.Fatal("expected allOf error")
	}

	sAny, err := Compile([]byte(`{"anyOf":[{"type":"string"},{"type":"integer"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sAny.ValidateBytes([]byte(`"ok"`)); err != nil {
		t.Fatalf("unexpected anyOf error: %v", err)
	}
	if err := sAny.ValidateBytes([]byte(`true`)); err == nil {
		t.Fatal("expected anyOf error")
	}

	sOne, err := Compile([]byte(`{"oneOf":[{"type":"integer","multipleOf":2},{"type":"integer","multipleOf":3}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sOne.ValidateBytes([]byte(`4`)); err != nil {
		t.Fatalf("expected 4 to match exactly one: %v", err)
	}
	if err := sOne.ValidateBytes([]byte(`6`)); err == nil || !strings.Contains(err.Error(), "matched 2") {
		t.Fatalf("expected 6 to match 2 schemas in oneOf, got %v", err)
	}
	if err := sOne.ValidateBytes([]byte(`5`)); err == nil {
		t.Fatal("expected 5 to match 0 schemas in oneOf")
	}

	sNot, err := Compile([]byte(`{"not":{"type":"null"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sNot.ValidateBytes([]byte(`"ok"`)); err != nil {
		t.Fatalf("unexpected not error: %v", err)
	}
	if err := sNot.ValidateBytes([]byte(`null`)); err == nil {
		t.Fatal("expected not error for null")
	}
}

func TestLocalRefsAndCycleGuard(t *testing.T) {
	sDefs, err := Compile([]byte(`{
		"$defs": {
			"node": {
				"type": "object",
				"properties": {
					"value": {"type": "integer"},
					"next": {"$ref": "#/$defs/node"}
				},
				"required": ["value"],
				"additionalProperties": false
			}
		},
		"$ref": "#/$defs/node"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sDefs.ValidateBytes([]byte(`{"value":1,"next":{"value":2,"next":{"value":3}}}`)); err != nil {
		t.Fatalf("unexpected recursive $defs error: %v", err)
	}
	if err := sDefs.ValidateBytes([]byte(`{"value":1,"next":{"value":"bad"}}`)); err == nil || !strings.Contains(err.Error(), "$.next.value: expected integer, got string") {
		t.Fatalf("unexpected recursive error: %v", err)
	}

	sLegacy, err := Compile([]byte(`{
		"definitions": {
			"tag": {"type": "string", "minLength": 1}
		},
		"type": "array",
		"items": {"$ref": "#/definitions/tag"}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sLegacy.ValidateBytes([]byte(`["go","cli"]`)); err != nil {
		t.Fatalf("unexpected definitions ref error: %v", err)
	}
	if err := sLegacy.ValidateBytes([]byte(`["go",""]`)); err == nil || !strings.Contains(err.Error(), "$[1]") {
		t.Fatalf("expected definitions ref failure at $[1], got %v", err)
	}

	sCycle, err := Compile([]byte(`{
		"$defs": {
			"a": {"$ref": "#/$defs/b"},
			"b": {"$ref": "#/$defs/a"}
		},
		"$ref": "#/$defs/a"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := sCycle.ValidateBytes([]byte(`{}`)); err == nil || !strings.Contains(err.Error(), "cyclic $ref") {
		t.Fatalf("expected cyclic $ref error, got %v", err)
	}
}

func TestExtractJSONAndValidateText(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "raw_trimmed",
			input: "  \n{\"ok\":true}\n ",
			want:  `{"ok":true}`,
		},
		{
			name:  "fenced_json",
			input: "Here is the answer:\n```json\n{\"ok\":true}\n```\nDone.",
			want:  `{"ok":true}`,
		},
		{
			name:  "fenced_plain",
			input: "Result:\n```\n[1, 2]\n```",
			want:  `[1, 2]`,
		},
		{
			name:  "skip_non_json_fence",
			input: "```go\nvar x = 1\n```\n```JSON\n{\"ok\":true}\n```",
			want:  `{"ok":true}`,
		},
		{
			name:    "invalid_prose",
			input:   "Not json at all",
			wantErr: true,
		},
		{
			name:    "empty",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "invalid_inside_fence",
			input:   "```json\n{bad}\n```",
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExtractJSON(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}

	s, err := Compile([]byte(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}`))
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := s.ValidateText("Answer:\n```json\n{\"ok\": true}\n```")
	if err != nil {
		t.Fatalf("unexpected ValidateText error: %v", err)
	}
	if normalized != `{"ok": true}` {
		t.Fatalf("got %q, want %q", normalized, `{"ok": true}`)
	}
	if _, err := s.ValidateText(`{"ok":"yes"}`); err == nil || !strings.Contains(err.Error(), "$.ok: expected boolean, got string") {
		t.Fatalf("unexpected ValidateText failure: %v", err)
	}
}

func TestCompileRejectsUnsupportedAssertionKeywords(t *testing.T) {
	for _, keyword := range unsupportedKeywords {
		t.Run(keyword, func(t *testing.T) {
			_, err := Compile([]byte(`{"properties":{"a":{"` + keyword + `":{}}}}`))
			if err == nil || !strings.Contains(err.Error(), "#/properties/a/"+keyword+": unsupported keyword") {
				t.Fatalf("Compile error = %v, want unsupported keyword with its pointer", err)
			}
		})
	}
	// Annotations, vendor keywords and properties that merely share a name stay accepted.
	schema := `{"$schema":"x","$id":"y","title":"t","description":"d","default":1,"examples":[1],"format":"email","x-vendor":true,` +
		`"properties":{"contains":{"type":"string"},"if":{"type":"string"}}}`
	if _, err := Compile([]byte(schema)); err != nil {
		t.Fatalf("Compile rejected an accepted schema: %v", err)
	}
}

func TestSharedRefsAreEvaluatedOnce(t *testing.T) {
	const levels = 60 // 2^60 visits without memoization: never finishes
	var schema strings.Builder
	schema.WriteString(`{"$ref":"#/$defs/d60","$defs":{"d0":true`)
	for i := 1; i <= levels; i++ {
		fmt.Fprintf(&schema, `,"d%d":{"allOf":[{"$ref":"#/$defs/d%d"},{"$ref":"#/$defs/d%d"}]}`, i, i-1, i-1)
	}
	schema.WriteString(`}}`)
	compiled, err := Compile([]byte(schema.String()))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- compiled.ValidateBytes([]byte(`{}`)) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("shared $refs are re-evaluated exponentially")
	}
}

func TestAbortedEvaluationIsNotAMismatch(t *testing.T) {
	deep := strings.Repeat(`{"allOf":[`, maxValidationDepth+10) + `true` + strings.Repeat(`]}`, maxValidationDepth+10)
	cases := map[string]struct {
		schema  string
		aborted bool
	}{
		"not depth":          {`{"not":` + deep + `}`, true},
		"not cycle":          {`{"$defs":{"a":{"$ref":"#/$defs/a"}},"not":{"$ref":"#/$defs/a"}}`, true},
		"oneOf depth":        {`{"oneOf":[true,` + deep + `]}`, true},
		"anyOf depth":        {`{"anyOf":[false,` + deep + `]}`, true},
		"anyOf other branch": {`{"anyOf":[` + deep + `,true]}`, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			compiled, err := Compile([]byte(tc.schema))
			if err != nil {
				t.Fatal(err)
			}
			err = compiled.ValidateBytes([]byte(`{}`))
			if errors.Is(err, errEvaluationAborted) != tc.aborted || (!tc.aborted && err != nil) {
				t.Fatalf("err = %v, want aborted=%v", err, tc.aborted)
			}
		})
	}
}
