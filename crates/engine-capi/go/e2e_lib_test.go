// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib && msime_engine_e2e

package msimeengine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestE2EABIEqualsFrozenOriginalRust(t *testing.T) {
	library := testLibrary(t)
	data, err := os.ReadFile("testdata/e2e-codec.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Format int `json:"format"`
		Inputs []struct {
			Kind       string  `json:"kind"`
			Domain     string  `json:"domain"`
			Value      string  `json:"value"`
			Stored     *string `json:"stored"`
			Payload    string  `json:"payload"`
			BodyQuotes int     `json:"body_quotes"`
		} `json:"inputs"`
		Results             []json.RawMessage            `json:"results"`
		NativeConfirmations map[string]map[string]string `json:"native_confirmations"`
		SHA256              map[string]string            `json:"sha256"`
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Format != 1 || len(corpus.Inputs) != 171 || len(corpus.Results) != len(corpus.Inputs) {
		t.Fatal("incomplete original E2E corpus")
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "msime_client_core", "msime_client_services"} {
			if digest, err := hex.DecodeString(corpus.NativeConfirmations[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing original native E2E provenance", platform, artifact)
			}
		}
	}
	const source = "tools/netx-golden/e2e_codec.rs"
	tool, err := os.ReadFile("../../../" + source)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(tool)
	if corpus.SHA256[source] != hex.EncodeToString(digest[:]) {
		t.Fatal("original E2E probe source changed")
	}
	for i, input := range corpus.Inputs {
		t.Run(strconv.Itoa(i)+"/"+input.Kind, func(t *testing.T) {
			var want struct {
				Value json.RawMessage `json:"value"`
				Error *string         `json:"error"`
			}
			if err := json.Unmarshal(corpus.Results[i], &want); err != nil {
				t.Fatal(err)
			}
			var result any
			var err error
			switch input.Kind {
			case "drive":
				if input.BodyQuotes != 0 {
					var request map[string]json.RawMessage
					if err := json.Unmarshal([]byte(input.Payload), &request); err != nil {
						t.Fatal(err)
					}
					body, err := json.Marshal(map[string]any{"enabled": false, "key_id": nil, "wrap": nil, "devices": []any{}, "padding": strings.Repeat(`"`, input.BodyQuotes)})
					if err != nil {
						t.Fatal(err)
					}
					response, err := json.Marshal(map[string]any{"status": 200, "body": string(body)})
					if err != nil {
						t.Fatal(err)
					}
					request["response"] = response
					payload, err := json.Marshal(request)
					if err != nil {
						t.Fatal(err)
					}
					input.Payload = string(payload)
				}
				result, err = library.E2EDrive([]byte(input.Payload))
			case "valid":
				result, err = library.E2EHasIdentity(input.Domain, input.Value)
			case "other_identity":
				result, err = library.E2EOtherIdentity(input.Domain, input.Stored, input.Value)
			default:
				t.Fatal("unknown E2E corpus operation")
			}
			if want.Error != nil {
				var failure *Error
				if !errors.As(err, &failure) || failure.Status != StatusInvalidArgument || failure.Message != *want.Error {
					t.Fatal("changed original E2E error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			actual, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var left, right any
			if json.Unmarshal(actual, &left) != nil || json.Unmarshal(want.Value, &right) != nil || !reflect.DeepEqual(left, right) {
				t.Fatal("formal E2E ABI changed original Rust result")
			}
		})
	}
}
