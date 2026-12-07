package project

import (
	"encoding/json"
	"strings"
	"testing"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// TestParseSimConfig_EveryKind: a row of each pattern kind of the simulation
// protocol parses into the form's rows, and the rows encode back into the
// protocol's JSON (task 66_2).
func TestParseSimConfig_EveryKind(t *testing.T) {
	raw := apiv0.JSONObject(`{
		"tags": [
			{"tag": "a.constant", "pattern": {"kind": "constant", "value": 12}},
			{"tag": "a.ramp", "interval": "500ms", "pattern": {"kind": "ramp", "start": 0, "rate": 1.5, "max": 100}},
			{"tag": "a.sine", "pattern": {"kind": "sine", "offset": 5, "amplitude": 2, "period": "1s"}},
			{"tag": "a.walk", "pattern": {"kind": "random_walk", "start": 0, "step": 1, "min": -10, "max": 10}},
			{"tag": "a.step", "pattern": {"kind": "step", "values": [1, "two", true], "hold": "250ms"}}
		]
	}`)

	rows, ok := parseSimConfig(raw)
	if !ok || len(rows) != 5 {
		t.Fatalf("parseSimConfig: ok %v, %d rows", ok, len(rows))
	}
	if rows[0].tag != "a.constant" || rows[0].kind != "constant" || rows[0].fields["value"] != "12" {
		t.Errorf("constant row: %+v", rows[0])
	}
	if rows[1].interval != "500ms" || rows[1].fields["rate"] != "1.5" || rows[1].fields["max"] != "100" {
		t.Errorf("ramp row: %+v", rows[1])
	}
	if rows[2].fields["period"] != "1s" {
		t.Errorf("sine row: %+v", rows[2])
	}
	if rows[4].fields["values"] != "1, two, true" || rows[4].fields["hold"] != "250ms" {
		t.Errorf("step row: %+v", rows[4])
	}

	encoded := encodeSimConfig(rows)
	again, ok := parseSimConfig(encoded)
	if !ok || !simConfigRowsEqual(again, rows) {
		t.Errorf("the encoded config does not parse into the same rows: %s", encoded)
	}
}

// TestEncodeSimConfig_TypedValues: a text that parses as a number goes as a
// number, "true" and "false" as booleans, the rest as quoted strings; an
// empty optional field is left out, an empty required one goes as it is, for
// the server to refuse (task 66_2).
func TestEncodeSimConfig_TypedValues(t *testing.T) {
	rows := []simConfigRow{
		{tag: "t.const", kind: "constant", fields: map[string]string{"value": "true"}},
		{tag: "t.const2", kind: "constant", fields: map[string]string{"value": "hello"}},
		{tag: "t.ramp", kind: "ramp", fields: map[string]string{"start": "0", "rate": "2.5", "max": ""}},
		{tag: "t.sine", kind: "sine", fields: map[string]string{"offset": "", "amplitude": "1", "period": "1s"}},
		{tag: "t.step", kind: "step", fields: map[string]string{"values": "", "hold": ""}},
	}

	var decoded struct {
		Tags []struct {
			Tag     string         `json:"tag"`
			Pattern map[string]any `json:"pattern"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(encodeSimConfig(rows), &decoded); err != nil {
		t.Fatalf("the encoded config: %v", err)
	}
	if len(decoded.Tags) != 5 {
		t.Fatalf("the encoded config holds %d tags, want 5", len(decoded.Tags))
	}
	patternOf := func(tag string) map[string]any {
		for _, entry := range decoded.Tags {
			if entry.Tag == tag {
				return entry.Pattern
			}
		}
		t.Fatalf("no tag %q in the encoded config", tag)
		return nil
	}
	if got := patternOf("t.const")["value"]; got != true {
		t.Errorf(`"true" encoded as %v (%T), want a boolean`, got, got)
	}
	if got := patternOf("t.const2")["value"]; got != "hello" {
		t.Errorf(`"hello" encoded as %v (%T), want a string`, got, got)
	}
	if got := patternOf("t.ramp")["rate"]; got != 2.5 {
		t.Errorf(`"2.5" encoded as %v (%T), want a number`, got, got)
	}
	if _, present := patternOf("t.ramp")["max"]; present {
		t.Error("an empty optional field went into the JSON")
	}
	if got := patternOf("t.sine")["offset"]; got != "" {
		t.Errorf("an empty required field encoded as %v, want the empty string as it is", got)
	}
	if got := patternOf("t.sine")["period"]; got != "1s" {
		t.Errorf("a duration encoded as %v (%T), want a string", got, got)
	}
	if got := patternOf("t.step")["values"]; len(got.([]any)) != 0 {
		t.Errorf("an empty values text encoded as %v, want an empty list", got)
	}
}

// TestEncodeSimConfig_CommaSeparatedValues: the step pattern's values go as a
// list of scalars, each encoded by the one rule.
func TestEncodeSimConfig_CommaSeparatedValues(t *testing.T) {
	rows := []simConfigRow{
		{tag: "t.step", kind: "step", fields: map[string]string{"values": "1, two, true, 3.5", "hold": "500ms"}},
	}
	var decoded struct {
		Tags []struct {
			Pattern struct {
				Values []any `json:"values"`
			} `json:"pattern"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(encodeSimConfig(rows), &decoded); err != nil {
		t.Fatalf("the encoded config: %v", err)
	}
	values := decoded.Tags[0].Pattern.Values
	if len(values) != 4 || values[0] != 1.0 || values[1] != "two" || values[2] != true || values[3] != 3.5 {
		t.Errorf("the values encoded as %v", values)
	}
}

// TestEncodeSimConfig_OnlyJSONNumbersAndTheirDigits: a text ParseFloat reads as
// a number but JSON has no literal for — NaN, Inf, a leading plus — goes as a
// string, so the config stays encodable instead of collapsing to {}, and a long
// integer keeps every digit (task 66_2).
func TestEncodeSimConfig_OnlyJSONNumbersAndTheirDigits(t *testing.T) {
	for _, text := range []string{"NaN", "Inf", "+Inf", "Infinity", "+1", ".5", "1."} {
		encoded := encodeSimConfig([]simConfigRow{
			{tag: "t", kind: "constant", fields: map[string]string{"value": text}},
		})
		if !strings.Contains(string(encoded), `"value":"`+text+`"`) {
			t.Errorf("%q encoded as %s, want the string", text, encoded)
		}
	}
	encoded := encodeSimConfig([]simConfigRow{
		{tag: "t", kind: "constant", fields: map[string]string{"value": "9007199254740993"}},
	})
	if !strings.Contains(string(encoded), `"value":9007199254740993`) {
		t.Errorf("a long integer lost its digits: %s", encoded)
	}
}

// TestParseSimConfig_Unrepresentable: a shape the form does not understand —
// an unknown pattern kind, a field the kind does not own, a key that is not
// the protocol's — is not parsed, so it is shown read-only rather than
// silently rewritten (task 66_2).
func TestParseSimConfig_Unrepresentable(t *testing.T) {
	cases := map[string]string{
		"unknown top-level key":  `{"other": 1}`,
		"tags not a list":        `{"tags": {}}`,
		"row not an object":      `{"tags": ["x"]}`,
		"tag not a string":       `{"tags": [{"tag": 1, "pattern": {"kind": "constant", "value": 1}}]}`,
		"unknown row key":        `{"tags": [{"tag": "t", "extra": 1, "pattern": {"kind": "constant", "value": 1}}]}`,
		"pattern not an object":  `{"tags": [{"tag": "t", "pattern": 1}]}`,
		"unknown kind":           `{"tags": [{"tag": "t", "pattern": {"kind": "weird", "value": 1}}]}`,
		"field the kind disowns": `{"tags": [{"tag": "t", "pattern": {"kind": "constant", "start": 1}}]}`,
		"values not a list":      `{"tags": [{"tag": "t", "pattern": {"kind": "step", "values": "1,2", "hold": "1s"}}]}`,
		"a list in a scalar":     `{"tags": [{"tag": "t", "pattern": {"kind": "ramp", "start": [1], "rate": 1}}]}`,
		"not an object at all":   `[1]`,
		"not JSON":               `{`,
	}
	for name, raw := range cases {
		if _, ok := parseSimConfig(apiv0.JSONObject(raw)); ok {
			t.Errorf("%s: %s parsed as representable", name, raw)
		}
	}
}

// TestParseSimConfig_EmptyAndMissingFields: the empty object and a config
// without tags are the empty configuration, and a missing required field is
// an empty field of the form, not an unreadable row.
func TestParseSimConfig_EmptyAndMissingFields(t *testing.T) {
	for _, raw := range []apiv0.JSONObject{apiv0.JSONObject(`{}`), apiv0.JSONObject(``), nil} {
		rows, ok := parseSimConfig(raw)
		if !ok || len(rows) != 0 {
			t.Errorf("%q: ok %v, %d rows, want the empty configuration", raw, ok, len(rows))
		}
	}
	rows, ok := parseSimConfig(apiv0.JSONObject(`{"tags": [{"tag": "t", "pattern": {"kind": "ramp"}}]}`))
	if !ok || len(rows) != 1 {
		t.Fatalf("a row without fields: ok %v, %+v", ok, rows)
	}
	if rows[0].fields["start"] != "" || rows[0].fields["rate"] != "" {
		t.Errorf("the missing fields are the form's empty ones: %+v", rows[0])
	}
}
