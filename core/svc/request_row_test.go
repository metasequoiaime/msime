package svc

import (
	"reflect"
	"testing"

	"msime/core/wire"
)

// The details builtin::decode answers with (crates/host-api/src/dispatch/builtin.rs:183-230), as the recorded corpus shows them for the export rows.
func TestRequestRowDecodesAsTheBuiltinRows(t *testing.T) {
	text := []RowArg{{Name: "value", Kind: KindText}}
	multi := []RowArg{{Name: "directory", Kind: KindText}, {Name: "expected_revision", Kind: KindU64}, {Name: "snapshot", Kind: KindJSON}, {Name: "note", Kind: KindOptText}}
	small := []RowArg{{Name: "mode", Kind: KindU8}, {Name: "variant", Kind: KindU32}, {Name: "offset", Kind: KindI8}, {Name: "enabled", Kind: KindBool}, {Name: "id", Kind: KindNonEmptyText}}
	s := func(v string) *string { return &v }
	for _, c := range []struct {
		shape  string
		args   []RowArg
		params string
		want   []any
		detail string
	}{
		{wire.ShapeVoid, nil, "null", []any{}, ""},
		{wire.ShapeVoid, nil, " {} ", []any{}, ""},
		{wire.ShapeVoid, nil, "[]", nil, "this method takes no params"},
		{wire.ShapeBuf, []RowArg{{Name: "request", Kind: KindJSON}}, `{"b" : 1,"a":2}`, []any{[]byte(`{"b" : 1,"a":2}`)}, ""},
		{wire.ShapeBuf, []RowArg{{Name: "request", Kind: KindJSON}}, `not json`, []any{[]byte(`not json`)}, ""},
		{wire.ShapeBuf, text, `"surface"`, []any{"surface"}, ""},
		{wire.ShapeBuf, text, `7`, nil, "value must be a string"},
		{wire.ShapeBuf, text, `"x`, nil, "params are not JSON: EOF while parsing a string at line 1 column 2"},
		{wire.ShapeMulti, multi, `[]`, nil, "params must be an object"},
		{wire.ShapeMulti, multi, `{"zz":1,"directory":"/d","b":2}`, nil, "unknown key b"},
		{wire.ShapeMulti, multi, `{"directory":"/d"}`, nil, "missing key expected_revision"},
		{wire.ShapeMulti, multi, `{"expected_revision":1}`, nil, "missing key directory"},
		{wire.ShapeMulti, multi, `{"directory":7,"expected_revision":-1}`, nil, "directory must be a string"},
		{wire.ShapeMulti, multi, `{"directory":"/d","expected_revision":9007199254740992,"snapshot":1}`, nil, "expected_revision must be an integer from 0 to 9007199254740991"},
		{wire.ShapeMulti, multi, `{"directory":"/d","expected_revision":1.0,"snapshot":1}`, nil, "expected_revision must be an integer from 0 to 9007199254740991"},
		{wire.ShapeMulti, multi, `{"directory":"/d","expected_revision":3,"snapshot":{"b":1,"a":[1.0,1e2]},"note":null}`, []any{"/d", uint64(3), []byte(`{"a":[1.0,100.0],"b":1}`), (*string)(nil)}, ""},
		{wire.ShapeMulti, multi, `{"directory":"/d","expected_revision":3,"snapshot":null,"note":"n"}`, []any{"/d", uint64(3), []byte(`null`), s("n")}, ""},
		{wire.ShapeMulti, multi, `{"directory":"/d","expected_revision":3,"snapshot":null}`, []any{"/d", uint64(3), []byte(`null`), (*string)(nil)}, ""},
		{wire.ShapeMulti, multi, `{"directory":"/d","expected_revision":3,"snapshot":null,"note":1}`, nil, "note must be a string"},
		{wire.ShapeMulti, small, `{"mode":256,"variant":0,"offset":0,"enabled":true,"id":"x"}`, nil, "mode must be an integer from 0 to 255"},
		{wire.ShapeMulti, small, `{"mode":1,"variant":4294967296,"offset":0,"enabled":true,"id":"x"}`, nil, "variant must be an integer from 0 to 4294967295"},
		{wire.ShapeMulti, small, `{"mode":1,"variant":1,"offset":128,"enabled":true,"id":"x"}`, nil, "offset must be an integer from -128 to 127"},
		{wire.ShapeMulti, small, `{"mode":1,"variant":1,"offset":-128,"enabled":1,"id":"x"}`, nil, "enabled must be a boolean"},
		{wire.ShapeMulti, small, `{"mode":1,"variant":1,"offset":-128,"enabled":false,"id":""}`, nil, "id must not be empty"},
		{wire.ShapeMulti, small, `{"mode":1,"variant":1,"offset":-128,"enabled":false,"id":"x"}`, []any{uint64(1), uint64(1), int64(-128), false, "x"}, ""},
		{wire.ShapeMulti, multi, `{"directory":"/d",}`, nil, "params are not JSON: trailing comma at line 1 column 19"},
	} {
		got, err := DecodeRow(c.shape, c.args, []byte(c.params))
		switch {
		case c.detail != "" && (err == nil || err.Error() != c.detail):
			t.Errorf("%s %s: %v %v, want the detail %q", c.shape, c.params, got, err, c.detail)
		case c.detail == "" && (err != nil || !reflect.DeepEqual(got, c.want)):
			t.Errorf("%s %s: %#v %v, want %#v", c.shape, c.params, got, err, c.want)
		}
	}
	if got := RowArgs(small); !reflect.DeepEqual(got, []wire.Arg{{Name: "mode", Enc: "u64"}, {Name: "variant", Enc: "u64"}, {Name: "offset", Enc: "i32"}, {Name: "enabled", Enc: "bool"}, {Name: "id", Enc: "text"}}) {
		t.Errorf("args %v", got)
	}
}
