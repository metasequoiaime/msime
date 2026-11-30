package scheme

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// Parts of a custom shuangpin table, client-core's ShuangpinCustomProfile members.
const (
	partInitials = "initials"
	partFinals   = "finals"
	partZero     = "zero_initials"
)

var tableParts = []string{partInitials, partFinals, partZero}

var finalUnits = []string{"a", "o", "e", "i", "u", "v", "ai", "ei", "ui", "ao", "ou", "iu", "ie", "ve", "ue", "an", "en", "in", "un",
	"ang", "eng", "ing", "ong", "ia", "ua", "uo", "uai", "ian", "uan", "iao", "iang", "uang", "iong"}

var zeroUnits = []string{"a", "ai", "an", "ang", "ao", "e", "ei", "en", "eng", "er", "o", "ou"}

// letterUnits are the cells of the 26-key editor, in the Engine's MULTI_LETTER_INITIALS, FINALS and ZERO_INITIALS order.
var letterUnits = map[string][]string{partInitials: {"zh", "ch", "sh"}, partFinals: finalUnits, partZero: zeroUnits}

// nineUnits are the cells of the nine-key editor: every initial, then the same finals and zero initials.
var nineUnits = map[string][]string{
	partInitials: {"b", "p", "m", "f", "d", "t", "n", "l", "g", "k", "h", "j", "q", "x", "r", "z", "c", "s", "y", "w", "zh", "ch", "sh"},
	partFinals:   finalUnits,
	partZero:     zeroUnits,
}

// table is a custom shuangpin table by part, unit and key.
type table map[string]map[string]string

// normalizedTable is a table's canonical form: all three parts, keys in lower case, empty keys left out. Exports and comparisons use it.
func normalizedTable(t table) table {
	out := table{}
	for _, p := range tableParts {
		part := map[string]string{}
		for unit, key := range t[p] {
			if key != "" {
				part[unit] = strings.ToLower(key)
			}
		}
		out[p] = part
	}
	return out
}

func sameTable(a, b table) bool {
	x, y := normalizedTable(a), normalizedTable(b)
	for _, p := range tableParts {
		if len(x[p]) != len(y[p]) {
			return false
		}
		for unit, key := range x[p] {
			if y[p][unit] != key {
				return false
			}
		}
	}
	return true
}

func emptyTable(t table) bool {
	n := normalizedTable(t)
	for _, p := range tableParts {
		if len(n[p]) > 0 {
			return false
		}
	}
	return true
}

// tableValue is t in the preferences document's form.
func tableValue(t table) map[string]any {
	out := map[string]any{}
	for _, p := range tableParts {
		part := map[string]any{}
		for unit, key := range t[p] {
			part[unit] = key
		}
		out[p] = part
	}
	return out
}

// tableFromValue reads a stored table; members that are not string maps are left out.
func tableFromValue(v any) table {
	t := table{}
	m, _ := v.(map[string]any)
	for _, p := range tableParts {
		part := map[string]string{}
		if entries, ok := m[p].(map[string]any); ok {
			for unit, key := range entries {
				if s, ok := key.(string); ok {
					part[unit] = s
				}
			}
		}
		t[p] = part
	}
	return t
}

// exportTable is the export file: the canonical table as indented JSON with a final newline, members sorted.
func exportTable(t table) []byte {
	n := normalizedTable(t)
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, p := range tableParts {
		b.WriteString("  " + quote(p) + ": {")
		units := make([]string, 0, len(n[p]))
		for unit := range n[p] {
			units = append(units, unit)
		}
		slices.Sort(units)
		for j, unit := range units {
			if j == 0 {
				b.WriteString("\n")
			}
			b.WriteString("    " + quote(unit) + ": " + quote(n[p][unit]))
			if j < len(units)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		if len(units) > 0 {
			b.WriteString("  ")
		}
		b.WriteString("}")
		if i < len(tableParts)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.Bytes()
}

func quote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

// maxTableImportBytes bounds an imported table: a valid one is under 1 KB.
const maxTableImportBytes = 64 * 1024

// parseError is why an imported file is not a table, by message key and its arguments.
type parseError struct {
	kind       string // notJSON, notObject, unknownPart, partNotObject, keyNotString
	part, unit string
}

func (e *parseError) Error() string { return "scheme: import: " + e.kind }

// parseTable reads an imported file: only the three parts, each an object of string keys (the preference's deny_unknown_fields). Whether the table is usable is the host's to say.
func parseTable(data []byte) (table, error) {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, &parseError{kind: "notJSON"}
	}
	m, ok := value.(map[string]any)
	if !ok {
		return nil, &parseError{kind: "notObject"}
	}
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	t := table{}
	for _, name := range names {
		if !slices.Contains(tableParts, name) {
			return nil, &parseError{kind: "unknownPart", part: name}
		}
		entries, ok := m[name].(map[string]any)
		if !ok {
			return nil, &parseError{kind: "partNotObject", part: name}
		}
		part := map[string]string{}
		units := make([]string, 0, len(entries))
		for unit := range entries {
			units = append(units, unit)
		}
		slices.Sort(units)
		for _, unit := range units {
			key, ok := entries[unit].(string)
			if !ok {
				return nil, &parseError{kind: "keyNotString", part: name, unit: unit}
			}
			part[unit] = key
		}
		t[name] = part
	}
	return t, nil
}

// problem is the host's answer to why a table cannot be used (host-api's custom_shuangpin_profile_problem, or the nine-key layout's problem); the Engine stops at the first one.
type problem struct {
	Kind   string `json:"kind"`
	Part   string `json:"part,omitempty"`
	Unit   string `json:"unit,omitempty"`
	Key    string `json:"key,omitempty"`
	Code   string `json:"code,omitempty"`
	First  string `json:"first,omitempty"`
	Second string `json:"second,omitempty"`
}

// cell is the editor cell a problem points at, "" for a code conflict, which no one cell owns.
func (p *problem) cell() string {
	if p == nil || p.Part == "" || p.Unit == "" {
		return ""
	}
	return p.Part + "/" + p.Unit
}
