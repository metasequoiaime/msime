package serde

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"testing"
	"time"
)

type aliasPlain struct {
	_       Serde   `serde:"Plain"`
	Value   uint64  `serde:"value,alias=camelValue,alias=alt_value" json:"value"`
	Enabled bool    `serde:"enabled,default,alias=flag" json:"enabled"`
	Name    *string `serde:"name,alias=label" json:"name"`
}

type aliasStrict struct {
	_       Serde   `serde:"Strict,deny_unknown_fields"`
	Value   uint64  `serde:"value,alias=camelValue,alias=alt_value" json:"value"`
	Enabled bool    `serde:"enabled,default,alias=flag" json:"enabled"`
	Name    *string `serde:"name,alias=label" json:"name"`
}

type aliasInput struct {
	Deny bool   `json:"deny"`
	Body string `json:"body"`
}
type aliasGolden struct {
	Inputs  []aliasInput                 `json:"inputs"`
	Output  []json.RawMessage            `json:"output"`
	Sources map[string]string            `json:"sources"`
	Native  map[string]map[string]string `json:"native"`
}

func aliasCases() []aliasInput {
	var rows []aliasInput
	for _, body := range []string{
		`{"value":7}`, `{"camelValue":7,"flag":true,"label":"synthetic"}`, `{"alt_value":7,"name":null}`,
		`{"value":7,"camelValue":8}`, `{"camelValue":7,"value":8}`, `{"alt_value":7,"camelValue":8}`, `{"camelValue":7,"camelValue":8}`,
		`{"value":7,"enabled":false,"flag":true}`, `{"value":7,"label":null,"name":null}`,
		`{}`, `{"flag":true}`, `{"value":7,"unknown":true}`, `{"value":7,"unknown":true,"unknown":false}`,
		`{"value":7,"label":3}`, `{"value":7,"flag":null}`, `{"camelValue":null}`, `{"value":18446744073709551615}`, `{"value":18446744073709551616}`,
		`[7,true,null]`, `[7]`, `[7,false]`, `[7,false,null,0]`, `null`, `"synthetic"`,
		"{\n  \"value\": 7,\n  \"camelValue\": 8\n}", `{"cam\u0065lValue":7}`, `{"CamelValue":7}`,
	} {
		for _, deny := range []bool{false, true} {
			rows = append(rows, aliasInput{deny, body})
		}
	}
	return rows
}

func aliasHash(t *testing.T, path string) string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func aliasJSON(t *testing.T, data []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func aliasResult(row aliasInput) map[string]any {
	var value any
	var err error
	if row.Deny {
		var v aliasStrict
		err = Parse([]byte(row.Body), &v)
		value = v
	} else {
		var v aliasPlain
		err = Parse([]byte(row.Body), &v)
		value = v
	}
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return map[string]any{"value": value}
}

func TestFieldAliasesMatchRecordedSerde(t *testing.T) {
	data, err := os.ReadFile("testdata/field-alias.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden aliasGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(golden.Inputs, aliasCases()) || len(golden.Output) != len(golden.Inputs) {
		t.Fatal("original serde alias corpus changed or incomplete")
	}
	for _, source := range []string{"Cargo.lock", "tools/netx-golden/serde_alias.rs"} {
		if golden.Sources[source] != aliasHash(t, "../../../"+source) {
			t.Fatal("original serde alias source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "serde_rlib"} {
			if digest, err := hex.DecodeString(golden.Native[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing native serde alias provenance")
			}
		}
	}
	for i, row := range golden.Inputs {
		encoded, err := json.Marshal(aliasResult(row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(aliasJSON(t, encoded), aliasJSON(t, golden.Output[i])) {
			t.Fatalf("alias case %d\nGo: %s\nRust: %s", i, encoded, golden.Output[i])
		}
	}
}

func TestRecordOriginalSerdeAliases(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_SERDE_ALIAS_ORACLE"), os.Getenv("MSIME_SERDE_ALIAS_OUTPUT"), os.Getenv("MSIME_SERDE_ALIAS_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit pinned serde oracle, library and output required")
	}
	golden := aliasGolden{Inputs: aliasCases(), Sources: make(map[string]string)}
	input, err := json.Marshal(golden.Inputs)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, oracle)
	command.Stdin = bytes.NewReader(input)
	data, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &golden.Output); err != nil {
		t.Fatal(err)
	}
	if len(golden.Output) != len(golden.Inputs) {
		t.Fatal("incomplete original serde alias recording")
	}
	for i, row := range golden.Inputs {
		encoded, err := json.Marshal(aliasResult(row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(aliasJSON(t, encoded), aliasJSON(t, golden.Output[i])) {
			t.Fatalf("alias case %d\nGo: %s\nRust: %s", i, encoded, golden.Output[i])
		}
	}
	for _, source := range []string{"Cargo.lock", "tools/netx-golden/serde_alias.rs"} {
		golden.Sources[source] = aliasHash(t, "../../../"+source)
	}
	golden.Native = map[string]map[string]string{runtime.GOOS: {"oracle": aliasHash(t, oracle), "serde_rlib": aliasHash(t, library)}}
	data, err = json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d original serde alias cases", len(golden.Inputs))
}
