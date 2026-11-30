package account

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func syntheticDeviceRow() map[string]any {
	return map[string]any{"id": strings.Repeat("b", 64), "platform": "web", "name": "合成浏览器", "app_version": "", "created_at": "2026-01-01T00:00:00Z", "last_active": "2026-01-02T03:04:05.123456789Z", "current": false}
}

func devicesHTTPCases() []authHTTPInput {
	var rows []authHTTPInput
	encode := func(value any) string {
		data, err := sjson.Marshal(value)
		if err != nil {
			panic(err)
		}
		return string(data)
	}
	add := func(op, name string, change func(*authHTTPInput)) {
		row := authHTTPInput{ID: "devices-" + op + "-" + name, Op: op, Token: strings.Repeat("a", 64), DeviceID: strings.Repeat("b", 64), Status: 200, Body: encode(map[string]any{"sessions": []any{syntheticDeviceRow()}})}
		if op == "revoke_device" {
			row.Status, row.Body = 204, ""
		}
		change(&row)
		rows = append(rows, row)
	}
	for _, op := range []string{"list_devices", "revoke_device"} {
		add(op, "valid", func(r *authHTTPInput) {})
		add(op, "invalid-token", func(r *authHTTPInput) { r.Token = "opaque-token" })
		for _, status := range []int{302, 401, 403, 404, 409, 429, 503} {
			add(op, strconv.Itoa(status), func(r *authHTTPInput) {
				r.Status = status
				r.Retry = "17"
				r.Body = `{"error":{"code":"synthetic_rejected"}}`
			})
		}
		add(op, "large-success", func(r *authHTTPInput) { r.Status = 200; r.Large = true })
		add(op, "invalid-utf8", func(r *authHTTPInput) { r.Status = 200; r.InvalidUTF8 = true })
	}
	for _, id := range []string{"", strings.Repeat("b", 63), strings.Repeat("B", 64), strings.Repeat("b", 65), "../sessions"} {
		add("revoke_device", "id-"+id, func(r *authHTTPInput) { r.DeviceID = id })
	}
	for _, body := range []string{`{}`, `{"sessions":null}`, `{"sessions":{}}`, `[]`, `{"sessions":[]}`, `{"sessions":[null,[],7,{}]}`, `{"sessions":[{}],"sessions":[]}`, `{"sessions":[],"extra":1,"extra":2}`} {
		add("list_devices", "shape-"+strconv.Itoa(len(rows)), func(r *authHTTPInput) { r.Body = body })
	}
	for _, field := range []string{"id", "platform", "name", "app_version", "created_at", "last_active", "current"} {
		for _, value := range []any{nil, 17, "", true, []any{}} {
			add("list_devices", "field-"+field+"-"+strconv.Itoa(len(rows)), func(r *authHTTPInput) {
				item := syntheticDeviceRow()
				item[field] = value
				r.Body = encode(map[string]any{"sessions": []any{item}})
			})
		}
		add("list_devices", "missing-"+field, func(r *authHTTPInput) {
			item := syntheticDeviceRow()
			delete(item, field)
			r.Body = encode(map[string]any{"sessions": []any{item}})
		})
	}
	for _, field := range []struct {
		name  string
		limit int
	}{{"platform", 32}, {"name", 512}, {"app_version", 64}} {
		for _, count := range []int{field.limit, field.limit + 1} {
			add("list_devices", field.name+"-bytes-"+strconv.Itoa(count), func(r *authHTTPInput) {
				item := syntheticDeviceRow()
				item[field.name] = strings.Repeat("a", count)
				r.Body = encode(map[string]any{"sessions": []any{item}})
			})
		}
	}
	for _, count := range []int{50, 51, 60} {
		add("list_devices", "count-"+strconv.Itoa(count), func(r *authHTTPInput) {
			items := make([]any, count)
			for i := range items {
				items[i] = syntheticDeviceRow()
			}
			r.Body = encode(map[string]any{"sessions": items})
		})
	}
	add("list_devices", "limit-before-filter", func(r *authHTTPInput) {
		items := make([]any, 51)
		items[50] = syntheticDeviceRow()
		r.Body = encode(map[string]any{"sessions": items})
	})
	addTime := func(name, value string) {
		add("list_devices", "time-"+name, func(r *authHTTPInput) {
			item := syntheticDeviceRow()
			item["created_at"] = value
			r.Body = encode(map[string]any{"sessions": []any{item}})
		})
	}
	for i, value := range []string{
		"2026-01-01T00:00:00Z", "2026-01-01t00:00:00z", "0000-01-01T00:00:00Z", "9999-12-31T23:59:59Z",
		"2026-01-01T1:00:00Z", "2026-01-01T00:00:00,1Z", "2026-01-01T00:00:00+24:00", "2026-01-01T00:00:00+00:60", "2026-01-01T00:00:00-23:59",
		"2026-02-29T00:00:00Z", "2024-02-29T00:00:00Z", "2026-01-01T24:00:00Z", "2026-01-01T00:60:00Z",
		"2016-12-31T23:59:60Z", "2026-01-31T23:59:60Z", "2026-01-30T23:59:60Z", "2026-02-01T08:59:60+09:00", "2024-02-29T23:59:60.123Z", "2024-02-28T23:59:60Z",
		"2026-01-01T00:00:00." + strings.Repeat("1", 43) + "Z", "2026-01-01T00:00:00." + strings.Repeat("1", 44) + "Z",
		"2026-01-01雪00:00:00Z", "2026-01-01  00:00:00Z", "2026-01-01T00:00:00Z ", "2026-01-01T00:00:00+0000",
	} {
		addTime(strconv.Itoa(i), value)
	}
	for separator := 0; separator < 128; separator++ {
		addTime("separator-"+strconv.Itoa(separator), "2026-01-01"+string(rune(separator))+"00:00:00Z")
	}
	return rows
}

func TestDevicesHTTPMatchesFrozenOriginalRust(t *testing.T) {
	oracle := os.Getenv("MSIME_ACCOUNT_DEVICES_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original devices client required")
	}
	for _, row := range devicesHTTPCases() {
		t.Run(row.ID, func(t *testing.T) {
			actual, _ := json.Marshal(runAuthHTTP(t, row, ""))
			want, _ := json.Marshal(runAuthHTTP(t, row, oracle))
			if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, want)) {
				t.Fatalf("Go: %s\nRust: %s", actual, want)
			}
		})
	}
}

var devicesSources = []string{"crates/client-services/src/account.rs", "crates/client-services/src/account/devices.rs", "tools/netx-golden/account_devices.rs"}

func TestDevicesHTTPMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/devices-http.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden authHTTPGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if golden.Format != 1 || !reflect.DeepEqual(golden.Inputs, devicesHTTPCases()) || len(golden.Results) != len(golden.Inputs) {
		t.Fatal("original devices HTTP corpus changed or incomplete")
	}
	for _, source := range devicesSources {
		if golden.SHA256[source] != accountFileHash(t, "../../"+source) {
			t.Fatal("original device source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if value, err := hex.DecodeString(golden.NativeConfirmations[platform][artifact]); err != nil || len(value) != sha256.Size {
				t.Fatal("missing original devices native proof", platform, artifact)
			}
		}
	}
	for i, row := range golden.Inputs {
		t.Run(row.ID, func(t *testing.T) {
			actual, err := json.Marshal(runAuthHTTP(t, row, ""))
			if err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(golden.Results[i])
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, want)) {
				t.Fatalf("Go: %s\nRust: %s", actual, want)
			}
		})
	}
}

func TestRecordOriginalDevicesHTTP(t *testing.T) {
	oracle, library, output := os.Getenv("MSIME_ACCOUNT_DEVICES_ORACLE"), os.Getenv("MSIME_ACCOUNT_DEVICES_LIBRARY"), os.Getenv("MSIME_ACCOUNT_DEVICES_OUTPUT")
	if oracle == "" || library == "" || output == "" {
		t.Skip("explicit original devices oracle, library and output required")
	}
	golden := authHTTPGolden{Format: 1, Inputs: devicesHTTPCases(), SHA256: make(map[string]string)}
	for _, row := range golden.Inputs {
		golden.Results = append(golden.Results, runAuthHTTP(t, row, oracle))
	}
	for _, source := range devicesSources {
		golden.SHA256[source] = accountFileHash(t, "../../"+source)
	}
	golden.NativeConfirmations = map[string]map[string]string{runtime.GOOS: {"oracle": accountFileHash(t, oracle), "services_rlib": accountFileHash(t, library)}}
	if t.Failed() {
		t.Fatal("incomplete devices recording")
	}
	data, err := json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("recorded", len(golden.Inputs), "original device HTTP cases")
}
