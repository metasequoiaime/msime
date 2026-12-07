// SPDX-License-Identifier: GPL-3.0-only

package punctuation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func translateAll(policy *Policy, keys string) []string {
	result := make([]string, 0, len(keys))
	for i := 0; i < len(keys); i++ {
		value, ok := policy.Translate(keys[i])
		if !ok {
			result = append(result, "")
			continue
		}
		result = append(result, value)
	}
	return result
}

func TestPolicyMatchesSharedContract(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "contracts", "punctuation", "policy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		ContractVersion int `json:"contractVersion"`
		Simple          []struct {
			Input  string `json:"input"`
			Output string `json:"output"`
		} `json:"simple"`
		Nested struct {
			OpeningInput string `json:"openingInput"`
			ClosingInput string `json:"closingInput"`
			Opening      string `json:"opening"`
			NestedOpen   string `json:"nestedOpening"`
			Closing      string `json:"closing"`
			NestedClose  string `json:"nestedClosing"`
		} `json:"nested"`
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	if contract.ContractVersion != 5 || len(contract.Simple) != len(simple) {
		t.Fatalf("contract version=%d simple=%d", contract.ContractVersion, len(contract.Simple))
	}
	for key, output := range simple {
		found := false
		for _, row := range contract.Simple {
			if row.Input == string([]byte{key}) {
				found = true
				if row.Output != output {
					t.Fatalf("key %q = %q, want %q", key, output, row.Output)
				}
			}
		}
		if !found {
			t.Fatalf("contract lacks key %q", key)
		}
	}
	if contract.Nested.OpeningInput != "<" || contract.Nested.ClosingInput != ">" || contract.Nested.Opening != nestedOpening || contract.Nested.NestedOpen != nestedOpeningInner || contract.Nested.Closing != nestedClosing || contract.Nested.NestedClose != nestedClosingInner {
		t.Fatalf("nested contract = %+v", contract.Nested)
	}
}

func TestPolicyContractTable(t *testing.T) {
	policy := New()
	if got := translateAll(policy, ".\"\"''()[]`$^_<<>>\\"); len(got) != 18 || got[0] != "。" || got[1] != "“" || got[2] != "”" || got[13] != "《" || got[14] != "〈" || got[15] != "〉" || got[16] != "》" || got[17] != "、" {
		t.Fatalf("idle map = %#v", got)
	}
	if got := translateAll(policy, "a@-1 /"); len(got) != 6 || got[0] != "" || got[5] != "" {
		t.Fatalf("unmapped keys = %#v", got)
	}
	if got, ok := policy.Translate('>'); !ok || got != "》" {
		t.Fatalf("unmatched close = %q, %v", got, ok)
	}
}

func TestPolicyStylesAndUndo(t *testing.T) {
	policy := New()
	if got, _ := policy.Translate('"'); got != "“" {
		t.Fatal(got)
	}
	policy.UndoLastQuote()
	if got, _ := policy.Translate('"'); got != "“" {
		t.Fatal(got)
	}
	policy = New()
	policy.SetMarks(Marks{Quotes: QuoteCorner, Brackets: BracketHollow, EnumerationCommaBackslash: true})
	if got := translateAll(policy, "'\"'\"[]"); got[0] != "「" || got[1] != "『" || got[2] != "」" || got[3] != "』" || got[4] != "〖" || got[5] != "〗" {
		t.Fatalf("styled = %#v", got)
	}
	policy.SetPairedEnabled(false)
	policy.SetMarks(DefaultMarks())
	if got, _ := policy.Translate('<'); got != "《" {
		t.Fatal(got)
	}
	policy.SetPairedEnabled(true)
	policy.BalanceAfterAutoClose('<')
	if got, _ := policy.Translate('<'); got != "《" {
		t.Fatal(got)
	}
}
