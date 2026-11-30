package svc

import (
	"fmt"
	"math"
	"sort"

	"msime/core/base/sjson"
	"msime/core/wire"
)

// Kind is how one argument of a C export row is decoded, the dispatcher's builtin Kind (crates/host-api/src/dispatch/builtin.rs:10-50): several native widths share one wire encoding, each checked against its own range.
type Kind uint8

const (
	// KindJSON is any JSON value: the params bytes as sent in the buf shape, re-serialized as serde_json writes them in multi.
	KindJSON Kind = iota + 1
	// KindText is a JSON string.
	KindText
	// KindNonEmptyText is a JSON string that must not be empty.
	KindNonEmptyText
	// KindOptText is a JSON string, or null (or a missing key) for none.
	KindOptText
	KindU64
	KindU32
	KindU8
	// KindUsize is usize on a 64-bit target, whose range the wire caps at 2^53 - 1.
	KindUsize
	KindI8
	KindBool
)

// Enc is the encoding dispatch.describe reports for the kind (Kind::enc).
func (k Kind) Enc() string {
	switch k {
	case KindJSON:
		return wire.EncJSON
	case KindText, KindNonEmptyText:
		return wire.EncText
	case KindOptText:
		return wire.EncOptText
	case KindU64, KindU32, KindU8, KindUsize:
		return wire.EncU64
	case KindI8:
		return wire.EncI32
	case KindBool:
		return wire.EncBool
	}
	panic(fmt.Sprintf("svc: unknown kind %d", k))
}

func (k Kind) unsignedMax() uint64 {
	switch k {
	case KindU32:
		return math.MaxUint32
	case KindU8:
		return math.MaxUint8
	}
	return wire.MaxU53
}

// RowArg is one argument of a row: the C parameter name and its kind.
type RowArg struct {
	Name string
	Kind Kind
}

// RowArgs are the args a row's Spec describes.
func RowArgs(args []RowArg) []wire.Arg {
	out := make([]wire.Arg, len(args))
	for i, a := range args {
		out[i] = wire.Arg{Name: a.Name, Enc: a.Kind.Enc()}
	}
	return out
}

// DecodeRow decodes params (never empty) for a row of this shape and these args, as builtin::decode does (builtin.rs:183-230), into one value per argument: []byte for KindJSON, string for the texts, *string for KindOptText (nil for none), uint64 for the unsigned kinds, int64 for KindI8 and bool for KindBool. A failure's text is the dispatch_invalid_params detail the row answers with.
func DecodeRow(shape string, args []RowArg, params []byte) ([]any, error) {
	switch shape {
	case wire.ShapeVoid:
		if TakesNoParams(params) {
			return []any{}, nil
		}
		return nil, fmt.Errorf("this method takes no params")
	case wire.ShapeBuf:
		if args[0].Kind == KindJSON {
			// Forwarded as sent, so the export reads exactly the document the caller wrote.
			return []any{append([]byte(nil), params...)}, nil
		}
		value, err := ParseValue(params)
		if err != nil {
			return nil, fmt.Errorf("params are not JSON: %w", err)
		}
		v, err := decodeRowValue(value, args[0])
		if err != nil {
			return nil, err
		}
		return []any{v}, nil
	case wire.ShapeMulti:
		value, err := ParseValue(params)
		if err != nil {
			return nil, fmt.Errorf("params are not JSON: %w", err)
		}
		object, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("params must be an object")
		}
		// serde_json's map is ordered by key, so the first unknown key in that order is named.
		keys := make([]string, 0, len(object))
		for k := range object {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			known := false
			for _, a := range args {
				known = known || a.Name == k
			}
			if !known {
				return nil, fmt.Errorf("unknown key %s", k)
			}
		}
		out := make([]any, len(args))
		for i, a := range args {
			v, present := object[a.Name]
			switch {
			case present:
				d, err := decodeRowValue(v, a)
				if err != nil {
					return nil, err
				}
				out[i] = d
			case a.Kind == KindOptText:
				out[i] = (*string)(nil)
			default:
				return nil, fmt.Errorf("missing key %s", a.Name)
			}
		}
		return out, nil
	}
	panic("svc: unknown shape " + shape)
}

// decodeRowValue is builtin::decode_value (builtin.rs:143-181).
func decodeRowValue(value any, a RowArg) (any, error) {
	switch a.Kind {
	case KindJSON:
		return sjson.Marshal(value)
	case KindText, KindNonEmptyText, KindOptText:
		switch s := value.(type) {
		case nil:
			if a.Kind == KindOptText {
				return (*string)(nil), nil
			}
		case string:
			if a.Kind == KindNonEmptyText && s == "" {
				return nil, fmt.Errorf("%s must not be empty", a.Name)
			}
			if a.Kind == KindOptText {
				return &s, nil
			}
			return s, nil
		}
		return nil, fmt.Errorf("%s must be a string", a.Name)
	case KindU64, KindU32, KindU8, KindUsize:
		if n, ok := value.(uint64); ok && n <= a.Kind.unsignedMax() {
			return n, nil
		}
		return nil, fmt.Errorf("%s must be an integer from 0 to %d", a.Name, a.Kind.unsignedMax())
	case KindI8:
		var n int64
		switch v := value.(type) {
		case uint64:
			if v > math.MaxInt64 {
				return nil, fmt.Errorf("%s must be an integer from -128 to 127", a.Name)
			}
			n = int64(v)
		case int64:
			n = v
		default:
			return nil, fmt.Errorf("%s must be an integer from -128 to 127", a.Name)
		}
		if n < math.MinInt8 || n > math.MaxInt8 {
			return nil, fmt.Errorf("%s must be an integer from -128 to 127", a.Name)
		}
		return n, nil
	case KindBool:
		if b, ok := value.(bool); ok {
			return b, nil
		}
		return nil, fmt.Errorf("%s must be a boolean", a.Name)
	}
	panic(fmt.Sprintf("svc: unknown kind %d", a.Kind))
}
