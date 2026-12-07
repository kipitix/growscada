package project

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// The UI's own model of the simulation protocol's configuration (task 66_2):
// it repeats the JSON shape the protocol reads and writes — a list of Tags,
// each with an optional interval and a pattern of one of five kinds —, and
// the domain types stay the server's: the UI parses and encodes the raw JSON
// itself, and a config it cannot represent is shown read-only, never sent.

// simPatternKinds are the pattern kinds the form offers, in its order.
var simPatternKinds = []string{"constant", "ramp", "sine", "random_walk", "step"}

// simField is one field of a pattern kind: its name in the JSON and whether
// an empty one is left out of it (the optional ones; a required one left
// empty goes as it is, for the server to refuse).
type simField struct {
	name     string
	optional bool
}

// simPatternFields is the table of the fields each pattern kind shows, in
// order.
var simPatternFields = map[string][]simField{
	"constant":    {{"value", false}},
	"ramp":        {{"start", false}, {"rate", false}, {"max", true}},
	"sine":        {{"offset", false}, {"amplitude", false}, {"period", false}},
	"random_walk": {{"start", false}, {"step", false}, {"min", false}, {"max", false}},
	"step":        {{"values", false}, {"hold", false}},
}

// simConfigRow is one Tag of the configuration as the form holds it: the
// Tag's name, the interval as typed and the pattern's kind with its fields as
// typed. values holds its list as one comma-separated text.
type simConfigRow struct {
	tag      string
	interval string
	kind     string
	fields   map[string]string
}

// parseSimConfig reads raw, the config of a Device of the simulation
// protocol, into the form's rows; false when raw is one the form cannot
// represent — a shape that is not the protocol's, a kind it does not know, a
// field the kind does not own —, which is then shown read-only rather than
// silently rewritten.
func parseSimConfig(raw apiv0.JSONObject) ([]simConfigRow, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, true
	}
	var top any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&top); err != nil {
		return nil, false
	}
	object, ok := top.(map[string]any)
	if !ok {
		return nil, false
	}
	for key := range object {
		if key != "tags" {
			return nil, false
		}
	}
	if object["tags"] == nil {
		return nil, true
	}
	list, ok := object["tags"].([]any)
	if !ok {
		return nil, false
	}
	rows := make([]simConfigRow, 0, len(list))
	for _, item := range list {
		row, ok := parseSimConfigRow(item)
		if !ok {
			return nil, false
		}
		rows = append(rows, row)
	}
	return rows, true
}

// parseSimConfigRow reads one entry of the tags list.
func parseSimConfigRow(item any) (simConfigRow, bool) {
	object, ok := item.(map[string]any)
	if !ok {
		return simConfigRow{}, false
	}
	for key := range object {
		if key != "tag" && key != "interval" && key != "pattern" {
			return simConfigRow{}, false
		}
	}
	row := simConfigRow{fields: map[string]string{}}
	tag, ok := object["tag"].(string)
	if !ok {
		return simConfigRow{}, false
	}
	row.tag = tag
	if object["interval"] != nil {
		interval, ok := simScalarText(object["interval"])
		if !ok {
			return simConfigRow{}, false
		}
		row.interval = interval
	}
	pattern, ok := object["pattern"].(map[string]any)
	if !ok {
		return simConfigRow{}, false
	}
	kind, ok := pattern["kind"].(string)
	if !ok {
		return simConfigRow{}, false
	}
	fields, known := simPatternFields[kind]
	if !known {
		return simConfigRow{}, false
	}
	row.kind = kind
	allowed := map[string]bool{"kind": true}
	for _, field := range fields {
		allowed[field.name] = true
	}
	for key, value := range pattern {
		if !allowed[key] {
			return simConfigRow{}, false
		}
		if key == "kind" {
			continue
		}
		if key == "values" {
			text, ok := simValuesText(value)
			if !ok {
				return simConfigRow{}, false
			}
			row.fields[key] = text
			continue
		}
		text, ok := simScalarText(value)
		if !ok {
			return simConfigRow{}, false
		}
		row.fields[key] = text
	}
	return row, true
}

// simScalarText is a JSON scalar as the form's text: a number as it was
// written, a boolean as "true"/"false", a string as itself.
func simScalarText(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

// simValuesText is a JSON list of scalars as the form's one text.
func simValuesText(value any) (string, bool) {
	list, ok := value.([]any)
	if !ok {
		return "", false
	}
	texts := make([]string, 0, len(list))
	for _, item := range list {
		text, ok := simScalarText(item)
		if !ok {
			return "", false
		}
		texts = append(texts, text)
	}
	return strings.Join(texts, ", "), true
}

// encodeSimConfig is the rows as the protocol's JSON object: a text that
// parses as a number goes as a number, "true" and "false" as booleans, the
// rest as quoted strings; an empty optional field is left out, an empty
// required one goes as it is, for the server to refuse.
func encodeSimConfig(rows []simConfigRow) apiv0.JSONObject {
	if len(rows) == 0 {
		return apiv0.JSONObject(`{}`)
	}
	tags := make([]any, len(rows))
	for i, row := range rows {
		entry := map[string]any{"tag": row.tag}
		if strings.TrimSpace(row.interval) != "" {
			entry["interval"] = strings.TrimSpace(row.interval)
		}
		pattern := map[string]any{"kind": row.kind}
		for _, field := range simPatternFields[row.kind] {
			text := strings.TrimSpace(row.fields[field.name])
			if text == "" && field.optional {
				continue
			}
			if field.name == "values" {
				pattern[field.name] = simEncodeValues(text)
				continue
			}
			if field.name == "period" || field.name == "hold" {
				// A duration is a string at the JSON boundary ("500ms"), as
				// the interval is.
				pattern[field.name] = text
				continue
			}
			pattern[field.name] = simEncodeScalar(text)
		}
		entry["pattern"] = pattern
		tags[i] = entry
	}
	data, err := json.Marshal(map[string]any{"tags": tags})
	if err != nil {
		return apiv0.JSONObject(`{}`)
	}
	return apiv0.JSONObject(data)
}

// simEncodeScalar is a text as a JSON value: a number when it is one, a
// boolean when it reads as one, a string otherwise. A number goes with the
// digits as they were typed (json.Number): a float64 would round a long
// integer, and "NaN" or "Inf" — which ParseFloat reads as numbers while JSON
// has none — would make the whole config unencodable.
func simEncodeScalar(text string) any {
	if number, ok := simNumber(text); ok {
		return number
	}
	if text == "true" || text == "false" {
		return text == "true"
	}
	return text
}

// simNumber is a text as a JSON number when it is one: a decimal literal of
// the JSON grammar, not merely something ParseFloat accepts (NaN, Inf and a
// leading plus are numbers to ParseFloat and not to JSON).
func simNumber(text string) (json.Number, bool) {
	if _, err := strconv.ParseFloat(text, 64); err != nil || !json.Valid([]byte(text)) {
		return "", false
	}
	return json.Number(text), true
}

// simEncodeValues is the comma-separated text of the step pattern's values as
// a JSON list of scalars.
func simEncodeValues(text string) []any {
	values := []any{}
	for _, part := range strings.Split(text, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		values = append(values, simEncodeScalar(part))
	}
	return values
}

// simConfigRowsEqual reports whether two working copies hold the same text.
func simConfigRowsEqual(a, b []simConfigRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].tag != b[i].tag || a[i].interval != b[i].interval || a[i].kind != b[i].kind {
			return false
		}
		if len(a[i].fields) != len(b[i].fields) {
			return false
		}
		for name, text := range a[i].fields {
			if b[i].fields[name] != text {
				return false
			}
		}
	}
	return true
}
