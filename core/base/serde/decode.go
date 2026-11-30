package serde

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"msime/core/base/sjson"
)

// This file decodes params as serde_json 1.0.154 decodes them into the Rust types the handlers declare, so a Go handler refuses a request with the same detail, line and column included, as the Rust one: Request::parse is serde_json::from_slice into a #[derive(Deserialize)] struct (crates/host-api/src/dispatch/mod.rs:148-154). The decoder follows serde_json's Deserializer over a slice (de.rs) step for step: where it peeks and where it consumes decides the position an error reports, and which error wins when two apply.
//
// Go types stand for Rust types:
//
//   - a struct with a blank field `_ Serde` tagged `serde:"Name"` or `serde:"Name,deny_unknown_fields"` is a #[derive(Deserialize)] struct of that name; each other exported field is tagged `serde:"member"` or `serde:"member,default"` (#[serde(default)], the Go zero value standing for Default::default());
//   - a pointer is Option<T>: null is None, and a missing member is None, as serde's derive treats an Option field;
//   - string is String; bool is bool; uint8..uint64, uint (usize), int8..int64 and int (isize), float32 and float64 are the Rust primitives; U53 is the dispatcher's U53;
//   - a slice is Vec<T>; a map with string keys is a HashMap<String, T>, the last of two equal keys winning;
//   - any is serde_json::Value: nil, bool, string, uint64 for a non-negative integer, int64 for a negative one, float64 otherwise, []any and map[string]any (the last of two equal keys winning);
//   - json.RawMessage is a serde_json::Value kept as the bytes the caller sent;
//   - a string type with a SerdeVariants method is an enum of unit variants named by it.

// Serde marks a struct as a Rust #[derive(Deserialize)] struct: a blank field `_ Serde` tagged `serde:"Name"` gives the Rust name its errors say (struct Name), and `serde:"Name,deny_unknown_fields"` makes an unknown member an error.
type Serde struct{}

// U53 is an integer no larger than 2^53 - 1, the dispatcher's U53 (mod.rs:332-341): a larger one fails with "integer exceeds 2^53-1".
type U53 uint64

// Variants is implemented by a string type that stands for a Rust enum of unit variants: SerdeVariants lists the variant names in declaration order, as serde's derive lists them in unknown variant errors.
type Variants interface {
	SerdeVariants() []string
}

// SerdeError is a serde_json error: its message, and the line and column it was found at (0 when serde_json reports none).
type SerdeError struct {
	Msg    string
	Line   int
	Column int
}

// Error is serde_json's Display: the message, followed by " at line L column C" when there is a position.
func (e *SerdeError) Error() string {
	if e.Line == 0 {
		return e.Msg
	}
	return fmt.Sprintf("%s at line %d column %d", e.Msg, e.Line, e.Column)
}

// serde_json's ErrorCode messages (error.rs).
const (
	errEOFList        = "EOF while parsing a list"
	errEOFObject      = "EOF while parsing an object"
	errEOFString      = "EOF while parsing a string"
	errEOFValue       = "EOF while parsing a value"
	errColon          = "expected `:`"
	errListCommaOrEnd = "expected `,` or `]`"
	errObjCommaOrEnd  = "expected `,` or `}`"
	errIdent          = "expected ident"
	errValue          = "expected value"
	errEscape         = "invalid escape"
	errNumber         = "invalid number"
	errRange          = "number out of range"
	errCodePoint      = "invalid unicode code point"
	errControl        = "control character (\\u0000-\\u001F) found while parsing a string"
	errKeyString      = "key must be a string"
	errLoneSurrogate  = "lone leading surrogate in hex escape"
	errTrailingComma  = "trailing comma"
	errTrailing       = "trailing characters"
	errHexEnd         = "unexpected end of hex escape"
	errRecursion      = "recursion limit exceeded"
)

// Parse decodes data into v, a non-nil pointer, as serde_json::from_slice decodes it into the Rust type v's type stands for (see the comment at the top of this file). Errors are *SerdeError. A type outside that vocabulary panics: a programming error.
func Parse(data []byte, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		panic("svc: Parse needs a non-nil pointer")
	}
	d := &decoder{s: data, depth: recursionLimit}
	if err := d.decode(rv.Elem()); err != nil {
		return err
	}
	return d.end()
}

// ParseValue decodes data as serde_json::from_slice::<serde_json::Value> does.
func ParseValue(data []byte) (any, error) {
	var v any
	if err := Parse(data, &v); err != nil {
		return nil, err
	}
	return v, nil
}

// StructTypeError 给结构体自定义反序列化器返回 serde 的类型错误；调用方已经确定输入是标量，错误不带 from_value 不提供的位置。
func StructTypeError(data []byte, name string) error {
	d := &decoder{s: data, depth: recursionLimit}
	err := d.invalidTypeHere("struct " + name)
	var positioned *SerdeError
	if errors.As(err, &positioned) {
		return &SerdeError{Msg: positioned.Msg}
	}
	return err
}

// TakesNoParams reports whether params are what a method without arguments accepts: null, or an empty object (mod.rs:519-526).
func TakesNoParams(params []byte) bool {
	v, err := ParseValue(params)
	if err != nil {
		return false
	}
	switch v := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(v) == 0
	}
	return false
}

// CanonicalJSON returns what serde_json writes for data read as a serde_json::Value: members sorted, the last of two equal keys kept, numbers as serde_json writes them. crates/host-bridge hands the dispatcher its params this way (Value::to_string), so a Go bridge does the same for its Go methods to see the bytes the Rust ones see.
func CanonicalJSON(data []byte) ([]byte, error) {
	v, err := ParseValue(data)
	if err != nil {
		return nil, err
	}
	return sjson.Marshal(v)
}

// recursionLimit is serde_json's remaining_depth at the start: 128 nested arrays and objects fail.
const recursionLimit = 128

type decoder struct {
	s     []byte
	i     int
	depth int
}

// position is serde_json's position_of_index: the line of index i and its column, the number of bytes since the line began.
func (d *decoder) positionOf(i int) (int, int) {
	start := 0
	line := 1
	for j := 0; j < i; j++ {
		if d.s[j] == '\n' {
			line++
			start = j + 1
		}
	}
	return line, i - start
}

// error is an error at the position of the last byte read (Deserializer::error).
func (d *decoder) error(msg string) error {
	line, col := d.positionOf(d.i)
	return &SerdeError{Msg: msg, Line: line, Column: col}
}

// peekError is an error at the position of the next byte (Deserializer::peek_error).
func (d *decoder) peekError(msg string) error {
	line, col := d.positionOf(min(len(d.s), d.i+1))
	return &SerdeError{Msg: msg, Line: line, Column: col}
}

// fix gives an error without a position the current one (Deserializer::fix_position).
func (d *decoder) fix(err error) error {
	var se *SerdeError
	if errors.As(err, &se) && se.Line == 0 {
		line, col := d.positionOf(d.i)
		return &SerdeError{Msg: se.Msg, Line: line, Column: col}
	}
	return err
}

// custom is an error without a position, as a Deserialize impl raises one (de::Error::custom and the helpers built on it).
func custom(msg string) error { return &SerdeError{Msg: msg} }

func invalidType(unexpected, expected string) error {
	return custom("invalid type: " + unexpected + ", expected " + expected)
}

func invalidValue(unexpected, expected string) error {
	return custom("invalid value: " + unexpected + ", expected " + expected)
}

// oneOf is serde's OneOf display of the expected names.
func oneOf(names []string) string {
	switch len(names) {
	case 1:
		return "`" + names[0] + "`"
	case 2:
		return "`" + names[0] + "` or `" + names[1] + "`"
	}
	var b strings.Builder
	b.WriteString("one of ")
	for i, n := range names {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("`" + n + "`")
	}
	return b.String()
}

func (d *decoder) peek() (byte, bool) {
	if d.i < len(d.s) {
		return d.s[d.i], true
	}
	return 0, false
}

// peekOrNull is the next byte, 0 at the end.
func (d *decoder) peekOrNull() byte {
	c, _ := d.peek()
	return c
}

func (d *decoder) next() (byte, bool) {
	if d.i < len(d.s) {
		c := d.s[d.i]
		d.i++
		return c, true
	}
	return 0, false
}

// whitespace skips spaces, tabs and line ends and returns the next byte (parse_whitespace).
func (d *decoder) whitespace() (byte, bool) {
	for d.i < len(d.s) {
		switch d.s[d.i] {
		case ' ', '\n', '\t', '\r':
			d.i++
		default:
			return d.s[d.i], true
		}
	}
	return 0, false
}

// end fails on anything but whitespace after the value (Deserializer::end).
func (d *decoder) end() error {
	if _, ok := d.whitespace(); ok {
		return d.peekError(errTrailing)
	}
	return nil
}

// enter counts one level of nesting before an array or object is read (check_recursion).
func (d *decoder) enter() error {
	d.depth--
	if d.depth == 0 {
		return d.peekError(errRecursion)
	}
	return nil
}

func (d *decoder) leave() { d.depth++ }

func (d *decoder) ident(rest string) error {
	for i := 0; i < len(rest); i++ {
		c, ok := d.next()
		if !ok {
			return d.error(errEOFValue)
		}
		if c != rest[i] {
			return d.error(errIdent)
		}
	}
	return nil
}

// number is serde_json's ParserNumber.
type number struct {
	kind byte // 'u', 'i' or 'f'
	u    uint64
	i    int64
	f    float64
}

// unexpected is the number as serde's Unexpected displays it.
func (n number) unexpected() string {
	switch n.kind {
	case 'u':
		return "integer `" + strconv.FormatUint(n.u, 10) + "`"
	case 'i':
		return "integer `" + strconv.FormatInt(n.i, 10) + "`"
	}
	return "floating point `" + rustFloat(n.f) + "`"
}

// rustFloat is how serde_json shows a float in an invalid type or value error (JsonUnexpected, error.rs): as it writes the number, which sjson reproduces; only finite floats reach it.
func rustFloat(f float64) string {
	raw, err := sjson.Marshal(f)
	if err != nil {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return string(raw)
}

// integer reads a number whose sign was consumed already (parse_integer): an integer that fits stays one, anything else is a float.
func (d *decoder) integer(positive bool) (number, error) {
	start := d.i
	if !positive {
		start--
	}
	c, ok := d.next()
	if !ok {
		return number{}, d.error(errEOFValue)
	}
	var significand uint64
	switch {
	case c == '0':
		if isDigit(d.peekOrNull()) {
			return number{}, d.peekError(errNumber)
		}
	case c >= '1' && c <= '9':
		significand = uint64(c - '0')
		for isDigit(d.peekOrNull()) {
			digit := uint64(d.peekOrNull() - '0')
			if significand > (math.MaxUint64-digit)/10 {
				// Too long for u64: the rest is read as a float (parse_long_integer).
				for isDigit(d.peekOrNull()) {
					d.i++
				}
				return d.floatTail(start)
			}
			d.i++
			significand = significand*10 + digit
		}
	default:
		return number{}, d.error(errNumber)
	}
	switch d.peekOrNull() {
	case '.', 'e', 'E':
		return d.floatTail(start)
	}
	if positive {
		return number{kind: 'u', u: significand}, nil
	}
	neg := -int64(significand)
	if neg >= 0 {
		// An underflow, or -0.
		return number{kind: 'f', f: -float64(significand)}, nil
	}
	return number{kind: 'i', i: neg}, nil
}

// floatTail reads the fraction and exponent of a float whose integer part ends at d.i (parse_decimal and parse_exponent) and computes it from the text since start as serde_json's parser does.
func (d *decoder) floatTail(start int) (number, error) {
	if d.peekOrNull() == '.' {
		d.i++
		digits := 0
		for isDigit(d.peekOrNull()) {
			d.i++
			digits++
		}
		if digits == 0 {
			if _, ok := d.peek(); ok {
				return number{}, d.peekError(errNumber)
			}
			return number{}, d.peekError(errEOFValue)
		}
	}
	if c := d.peekOrNull(); c == 'e' || c == 'E' {
		d.i++
		if c := d.peekOrNull(); c == '+' || c == '-' {
			d.i++
		}
		c, ok := d.next()
		if !ok {
			return number{}, d.error(errEOFValue)
		}
		if !isDigit(c) {
			return number{}, d.error(errNumber)
		}
		for isDigit(d.peekOrNull()) {
			d.i++
		}
	}
	var f float64
	if err := sjson.Unmarshal(d.s[start:d.i], &f); err != nil {
		return number{}, d.error(errRange)
	}
	return number{kind: 'f', f: f}, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// str reads a string whose opening quote was consumed (parse_str with validation).
func (d *decoder) str() (string, error) {
	var scratch []byte
	start := d.i
	for {
		for d.i < len(d.s) && d.s[d.i] != '"' && d.s[d.i] != '\\' && d.s[d.i] >= 0x20 {
			d.i++
		}
		if d.i == len(d.s) {
			return "", d.error(errEOFString)
		}
		switch d.s[d.i] {
		case '"':
			scratch = append(scratch, d.s[start:d.i]...)
			d.i++
			if !utf8.Valid(scratch) {
				// as_str points at the first invalid byte by counting back from the closing quote.
				valid := 0
				for valid < len(scratch) {
					r, size := utf8.DecodeRune(scratch[valid:])
					if r == utf8.RuneError && size <= 1 {
						break
					}
					valid += size
				}
				line, col := d.positionOf(d.i)
				return "", &SerdeError{Msg: errCodePoint, Line: line, Column: max(0, col-(len(scratch)-valid))}
			}
			return string(scratch), nil
		case '\\':
			scratch = append(scratch, d.s[start:d.i]...)
			d.i++
			var err error
			if scratch, err = d.escape(scratch); err != nil {
				return "", err
			}
			start = d.i
		default:
			d.i++
			return "", d.error(errControl)
		}
	}
}

func (d *decoder) escape(scratch []byte) ([]byte, error) {
	c, ok := d.next()
	if !ok {
		return nil, d.error(errEOFString)
	}
	switch c {
	case '"', '\\', '/':
		return append(scratch, c), nil
	case 'b':
		return append(scratch, '\b'), nil
	case 'f':
		return append(scratch, '\f'), nil
	case 'n':
		return append(scratch, '\n'), nil
	case 'r':
		return append(scratch, '\r'), nil
	case 't':
		return append(scratch, '\t'), nil
	case 'u':
		return d.unicodeEscape(scratch)
	}
	return nil, d.error(errEscape)
}

func (d *decoder) hex4() (rune, error) {
	if len(d.s)-d.i < 4 {
		d.i = len(d.s)
		return 0, d.error(errEOFString)
	}
	var v rune
	for _, c := range d.s[d.i : d.i+4] {
		switch {
		case c >= '0' && c <= '9':
			v = v<<4 | rune(c-'0')
		case c >= 'a' && c <= 'f':
			v = v<<4 | rune(c-'a'+10)
		case c >= 'A' && c <= 'F':
			v = v<<4 | rune(c-'A'+10)
		default:
			d.i += 4
			return 0, d.error(errEscape)
		}
	}
	d.i += 4
	return v, nil
}

func (d *decoder) unicodeEscape(scratch []byte) ([]byte, error) {
	n, err := d.hex4()
	if err != nil {
		return nil, err
	}
	if n >= 0xDC00 && n <= 0xDFFF {
		return nil, d.error(errLoneSurrogate)
	}
	if n < 0xD800 || n > 0xDBFF {
		return utf8.AppendRune(scratch, n), nil
	}
	for _, want := range []byte{'\\', 'u'} {
		c, ok := d.peek()
		if !ok {
			return nil, d.error(errEOFString)
		}
		d.i++
		if c != want {
			return nil, d.error(errHexEnd)
		}
	}
	n2, err := d.hex4()
	if err != nil {
		return nil, err
	}
	if n2 < 0xDC00 || n2 > 0xDFFF {
		return nil, d.error(errLoneSurrogate)
	}
	return utf8.AppendRune(scratch, (n-0xD800)<<10|(n2-0xDC00)+0x10000), nil
}

// rustDebug is Rust's Debug of a str, which serde's Unexpected::Str shows: quoted, with \", \\, \n, \r, \t and \0 escaped, and as \u{hex} every character Rust does not count printable (controls, format characters, unassigned and private use code points, and every space but the ASCII one, which is what unicode.IsPrint leaves out) or that extends a grapheme. Go's Unicode tables and Rust's may be of different versions, so a code point assigned in only one of them is escaped differently.
// DebugString 返回 Rust Debug 形式的字符串，供错误文本及原有兼容向量共用。
func DebugString(s string) string { return rustDebug(s) }

func rustDebug(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case 0:
			b.WriteString(`\0`)
		default:
			if !unicode.IsPrint(r) || unicode.In(r, unicode.Mn, unicode.Me, unicode.Other_Grapheme_Extend) {
				fmt.Fprintf(&b, `\u{%x}`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// invalidTypeHere reads the value at the cursor to name it in an invalid type error (peek_invalid_type).
func (d *decoder) invalidTypeHere(expected string) error {
	var err error
	switch d.peekOrNull() {
	case 'n':
		d.i++
		if e := d.ident("ull"); e != nil {
			return e
		}
		err = invalidType("null", expected)
	case 't':
		d.i++
		if e := d.ident("rue"); e != nil {
			return e
		}
		err = invalidType("boolean `true`", expected)
	case 'f':
		d.i++
		if e := d.ident("alse"); e != nil {
			return e
		}
		err = invalidType("boolean `false`", expected)
	case '-':
		d.i++
		n, e := d.integer(false)
		if e != nil {
			return e
		}
		err = invalidType(n.unexpected(), expected)
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		n, e := d.integer(true)
		if e != nil {
			return e
		}
		err = invalidType(n.unexpected(), expected)
	case '"':
		d.i++
		s, e := d.str()
		if e != nil {
			return e
		}
		err = invalidType("string "+rustDebug(s), expected)
	case '[':
		err = invalidType("sequence", expected)
	case '{':
		err = invalidType("map", expected)
	default:
		return d.peekError(errValue)
	}
	return d.fix(err)
}

var (
	rawMessageType = reflect.TypeFor[json.RawMessage]()
	anyType        = reflect.TypeFor[any]()
	u53Type        = reflect.TypeFor[U53]()
	variantsType   = reflect.TypeFor[Variants]()
)

// decode reads one value into rv, choosing the Deserialize impl of the Rust type rv's type stands for.
func (d *decoder) decode(rv reflect.Value) error {
	t := rv.Type()
	switch {
	case t == rawMessageType:
		start, err := d.valueStart()
		if err != nil {
			return err
		}
		if _, err := d.any(); err != nil {
			return err
		}
		rv.SetBytes(append([]byte(nil), d.s[start:d.i]...))
		return nil
	case t == anyType:
		v, err := d.any()
		if err != nil {
			return err
		}
		if v == nil {
			rv.SetZero()
		} else {
			rv.Set(reflect.ValueOf(v))
		}
		return nil
	case t.Kind() == reflect.String && t.Implements(variantsType):
		return d.enum(rv)
	case t == u53Type:
		n, err := d.unsigned("u64", math.MaxUint64)
		if err != nil {
			return err
		}
		if n > uint64(1<<53-1) {
			return custom("integer exceeds 2^53-1")
		}
		rv.SetUint(n)
		return nil
	}
	switch t.Kind() {
	case reflect.Pointer:
		if c, _ := d.whitespace(); c == 'n' {
			d.i++
			if err := d.ident("ull"); err != nil {
				return err
			}
			rv.SetZero()
			return nil
		}
		elem := reflect.New(t.Elem())
		if err := d.decode(elem.Elem()); err != nil {
			return err
		}
		rv.Set(elem)
		return nil
	case reflect.String:
		s, err := d.string()
		if err != nil {
			return err
		}
		rv.SetString(s)
		return nil
	case reflect.Bool:
		return d.bool(rv)
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
		name := map[reflect.Kind]string{reflect.Uint8: "u8", reflect.Uint16: "u16", reflect.Uint32: "u32", reflect.Uint64: "u64", reflect.Uint: "usize"}[t.Kind()]
		n, err := d.unsigned(name, math.MaxUint64>>(64-t.Bits()))
		if err != nil {
			return err
		}
		rv.SetUint(n)
		return nil
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
		name := map[reflect.Kind]string{reflect.Int8: "i8", reflect.Int16: "i16", reflect.Int32: "i32", reflect.Int64: "i64", reflect.Int: "isize"}[t.Kind()]
		n, err := d.signed(name, t.Bits())
		if err != nil {
			return err
		}
		rv.SetInt(n)
		return nil
	case reflect.Float32, reflect.Float64:
		return d.float(rv)
	case reflect.Slice:
		return d.seq(rv)
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			break
		}
		return d.mapping(rv)
	case reflect.Struct:
		if handled, err := d.customStruct(rv); handled {
			return err
		}
		return d.structure(rv, structOf(t))
	}
	panic("svc: Parse cannot stand " + t.String() + " for a Rust type")
}

// valueStart skips whitespace before a value and returns where it begins.
func (d *decoder) valueStart() (int, error) {
	d.whitespace()
	return d.i, nil
}

// string is deserialize_string with String's visitor.
func (d *decoder) string() (string, error) {
	c, ok := d.whitespace()
	if !ok {
		return "", d.peekError(errEOFValue)
	}
	if c != '"' {
		return "", d.fix(d.invalidTypeHere("a string"))
	}
	d.i++
	return d.str()
}

func (d *decoder) bool(rv reflect.Value) error {
	c, ok := d.whitespace()
	if !ok {
		return d.peekError(errEOFValue)
	}
	switch c {
	case 't':
		d.i++
		if err := d.ident("rue"); err != nil {
			return err
		}
		rv.SetBool(true)
		return nil
	case 'f':
		d.i++
		if err := d.ident("alse"); err != nil {
			return err
		}
		rv.SetBool(false)
		return nil
	}
	return d.fix(d.invalidTypeHere("a boolean"))
}

// numberHere reads a number for deserialize_number, or the invalid type error of a value that is not one.
func (d *decoder) numberHere(expected string) (number, error) {
	c, ok := d.whitespace()
	if !ok {
		return number{}, d.peekError(errEOFValue)
	}
	switch {
	case c == '-':
		d.i++
		return d.integer(false)
	case isDigit(c):
		return d.integer(true)
	}
	return number{}, d.fix(d.invalidTypeHere(expected))
}

// unsigned is an unsigned primitive's visitor: a negative integer and a too large one are invalid values, a float an invalid type.
func (d *decoder) unsigned(name string, max uint64) (uint64, error) {
	n, err := d.numberHere(name)
	if err != nil {
		return 0, err
	}
	switch {
	case n.kind == 'u' && n.u <= max:
		return n.u, nil
	case n.kind == 'f':
		return 0, d.fix(invalidType(n.unexpected(), name))
	}
	return 0, d.fix(invalidValue(n.unexpected(), name))
}

func (d *decoder) signed(name string, bits int) (int64, error) {
	n, err := d.numberHere(name)
	if err != nil {
		return 0, err
	}
	hi := int64(math.MaxInt64 >> (64 - bits))
	lo := -hi - 1
	switch {
	case n.kind == 'u' && n.u <= uint64(hi):
		return int64(n.u), nil
	case n.kind == 'i' && n.i >= lo && n.i <= hi:
		return n.i, nil
	case n.kind == 'f':
		return 0, d.fix(invalidType(n.unexpected(), name))
	}
	return 0, d.fix(invalidValue(n.unexpected(), name))
}

func (d *decoder) float(rv reflect.Value) error {
	name := "f64"
	if rv.Kind() == reflect.Float32 {
		name = "f32"
	}
	n, err := d.numberHere(name)
	if err != nil {
		return err
	}
	var f float64
	switch n.kind {
	case 'u':
		f = float64(n.u)
	case 'i':
		f = float64(n.i)
	default:
		f = n.f
	}
	if rv.Kind() == reflect.Float32 {
		f = float64(float32(f))
	}
	rv.SetFloat(f)
	return nil
}

// element is SeqAccess::next_element_seed up to the element: false at the end of the list.
func (d *decoder) element(first *bool) (bool, error) {
	c, ok := d.whitespace()
	if !ok {
		return false, d.peekError(errEOFList)
	}
	switch {
	case c == ']':
		return false, nil
	case c == ',' && !*first:
		d.i++
		c, ok = d.whitespace()
	case *first:
		*first = false
	default:
		return false, d.peekError(errListCommaOrEnd)
	}
	if !ok {
		return false, d.peekError(errEOFValue)
	}
	if c == ']' {
		return false, d.peekError(errTrailingComma)
	}
	return true, nil
}

func (d *decoder) endSeq() error {
	c, ok := d.whitespace()
	switch {
	case !ok:
		return d.peekError(errEOFList)
	case c == ']':
		d.i++
		return nil
	case c == ',':
		d.i++
		if c, ok := d.whitespace(); ok && c == ']' {
			return d.peekError(errTrailingComma)
		}
	}
	return d.peekError(errTrailing)
}

// key is MapAccess::next_key_seed up to the key's string: false at the end of the object.
func (d *decoder) key(first *bool) (string, bool, error) {
	c, ok := d.whitespace()
	if !ok {
		return "", false, d.peekError(errEOFObject)
	}
	switch {
	case c == '}':
		return "", false, nil
	case c == ',' && !*first:
		d.i++
		c, ok = d.whitespace()
	case *first:
		*first = false
	default:
		return "", false, d.peekError(errObjCommaOrEnd)
	}
	switch {
	case !ok:
		return "", false, d.peekError(errEOFValue)
	case c == '"':
		d.i++
		s, err := d.str()
		return s, err == nil, err
	case c == '}':
		return "", false, d.peekError(errTrailingComma)
	}
	return "", false, d.peekError(errKeyString)
}

func (d *decoder) colon() error {
	c, ok := d.whitespace()
	switch {
	case !ok:
		return d.peekError(errEOFObject)
	case c == ':':
		d.i++
		return nil
	}
	return d.peekError(errColon)
}

func (d *decoder) endMap() error {
	c, ok := d.whitespace()
	switch {
	case !ok:
		return d.peekError(errEOFObject)
	case c == '}':
		d.i++
		return nil
	case c == ',':
		return d.peekError(errTrailingComma)
	}
	return d.peekError(errTrailing)
}

// container reads an array or an object at the cursor with visit, as deserialize_seq, deserialize_map and deserialize_struct do: the visitor's error wins over the one closing the container raises, and an error without a position gets the one reached after that.
func (d *decoder) container(expected string, seq, object func() error) error {
	c, ok := d.whitespace()
	if !ok {
		return d.peekError(errEOFValue)
	}
	var err error
	switch {
	case c == '[' && seq != nil:
		if e := d.enter(); e != nil {
			return e
		}
		d.i++
		err = seq()
		d.leave()
		if e := d.endSeq(); err == nil {
			err = e
		}
	case c == '{' && object != nil:
		if e := d.enter(); e != nil {
			return e
		}
		d.i++
		err = object()
		d.leave()
		if e := d.endMap(); err == nil {
			err = e
		}
	default:
		err = d.invalidTypeHere(expected)
	}
	if err != nil {
		return d.fix(err)
	}
	return nil
}

func (d *decoder) seq(rv reflect.Value) error {
	out := reflect.MakeSlice(rv.Type(), 0, 0)
	err := d.container("a sequence", func() error {
		first := true
		for {
			more, err := d.element(&first)
			if err != nil || !more {
				return err
			}
			elem := reflect.New(rv.Type().Elem()).Elem()
			if err := d.decode(elem); err != nil {
				return err
			}
			out = reflect.Append(out, elem)
		}
	}, nil)
	if err == nil {
		rv.Set(out)
	}
	return err
}

func (d *decoder) mapping(rv reflect.Value) error {
	out := reflect.MakeMap(rv.Type())
	err := d.container("a map", nil, func() error {
		first := true
		for {
			k, more, err := d.key(&first)
			if err != nil || !more {
				return err
			}
			if err := d.colon(); err != nil {
				return err
			}
			elem := reflect.New(rv.Type().Elem()).Elem()
			if err := d.decode(elem); err != nil {
				return err
			}
			out.SetMapIndex(reflect.ValueOf(k).Convert(rv.Type().Key()), elem)
		}
	})
	if err == nil {
		rv.Set(out)
	}
	return err
}

// any is serde_json::Value's Deserialize (deserialize_any).
func (d *decoder) any() (any, error) {
	c, ok := d.whitespace()
	if !ok {
		return nil, d.peekError(errEOFValue)
	}
	var v any
	var err error
	switch c {
	case 'n':
		d.i++
		return nil, d.ident("ull")
	case 't':
		d.i++
		return true, d.ident("rue")
	case 'f':
		d.i++
		return false, d.ident("alse")
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		positive := c != '-'
		if !positive {
			d.i++
		}
		n, err := d.integer(positive)
		if err != nil {
			return nil, err
		}
		switch n.kind {
		case 'u':
			return n.u, nil
		case 'i':
			return n.i, nil
		}
		return n.f, nil
	case '"':
		d.i++
		return d.str()
	case '[':
		list := []any{}
		err = d.container("", func() error {
			first := true
			for {
				more, err := d.element(&first)
				if err != nil || !more {
					return err
				}
				e, err := d.any()
				if err != nil {
					return err
				}
				list = append(list, e)
			}
		}, nil)
		v = list
	case '{':
		object := map[string]any{}
		err = d.container("", nil, func() error {
			first := true
			for {
				k, more, err := d.key(&first)
				if err != nil || !more {
					return err
				}
				if err := d.colon(); err != nil {
					return err
				}
				e, err := d.any()
				if err != nil {
					return err
				}
				object[k] = e
			}
		})
		v = object
	default:
		return nil, d.peekError(errValue)
	}
	if err != nil {
		return nil, err
	}
	return v, nil
}

// ignore skips a value as serde_json's ignore_value does for a member a struct does not declare: iteratively, without the nesting limit, and with checks of its own that differ from the ones reading a value does (a trailing comma is an expected value, a number is never out of range, a string's bytes are not checked as UTF-8).
func (d *decoder) ignore() error {
	var frames []byte
	enclosing := byte(0)
	for {
		c, ok := d.whitespace()
		if !ok {
			return d.peekError(errEOFValue)
		}
		var frame byte
		switch c {
		case 'n':
			d.i++
			if err := d.ident("ull"); err != nil {
				return err
			}
		case 't':
			d.i++
			if err := d.ident("rue"); err != nil {
				return err
			}
		case 'f':
			d.i++
			if err := d.ident("alse"); err != nil {
				return err
			}
		case '-':
			d.i++
			if err := d.ignoreInteger(); err != nil {
				return err
			}
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			if err := d.ignoreInteger(); err != nil {
				return err
			}
		case '"':
			d.i++
			if err := d.ignoreStr(); err != nil {
				return err
			}
		case '[', '{':
			if enclosing != 0 {
				frames = append(frames, enclosing)
				enclosing = 0
			}
			d.i++
			frame = c
		default:
			return d.peekError(errValue)
		}
		acceptComma := false
		if frame == 0 {
			switch {
			case enclosing != 0:
				frame, enclosing, acceptComma = enclosing, 0, true
			case len(frames) > 0:
				frame, frames, acceptComma = frames[len(frames)-1], frames[:len(frames)-1], true
			default:
				return nil
			}
		}
	closing:
		for {
			c, ok := d.whitespace()
			switch {
			case ok && c == ',' && acceptComma:
				d.i++
				break closing
			case ok && (c == ']' && frame == '[' || c == '}' && frame == '{'):
			case ok:
				if acceptComma {
					if frame == '[' {
						return d.peekError(errListCommaOrEnd)
					}
					return d.peekError(errObjCommaOrEnd)
				}
				break closing
			default:
				if frame == '[' {
					return d.peekError(errEOFList)
				}
				return d.peekError(errEOFObject)
			}
			d.i++
			if len(frames) == 0 {
				return nil
			}
			frame, frames = frames[len(frames)-1], frames[:len(frames)-1]
			acceptComma = true
		}
		if frame == '{' {
			c, ok := d.whitespace()
			switch {
			case !ok:
				return d.peekError(errEOFObject)
			case c != '"':
				return d.peekError(errKeyString)
			}
			d.i++
			if err := d.ignoreStr(); err != nil {
				return err
			}
			if err := d.colon(); err != nil {
				return err
			}
		}
		enclosing = frame
	}
}

// ignoreInteger is ignore_integer and the ignore_decimal and ignore_exponent it leads to.
func (d *decoder) ignoreInteger() error {
	c, _ := d.next()
	switch {
	case c == '0':
		if isDigit(d.peekOrNull()) {
			return d.peekError(errNumber)
		}
	case c >= '1' && c <= '9':
		for isDigit(d.peekOrNull()) {
			d.i++
		}
	default:
		return d.error(errNumber)
	}
	if d.peekOrNull() == '.' {
		d.i++
		digits := 0
		for isDigit(d.peekOrNull()) {
			d.i++
			digits++
		}
		if digits == 0 {
			return d.peekError(errNumber)
		}
	}
	if c := d.peekOrNull(); c == 'e' || c == 'E' {
		d.i++
		if c := d.peekOrNull(); c == '+' || c == '-' {
			d.i++
		}
		if c, _ := d.next(); !isDigit(c) {
			return d.error(errNumber)
		}
		for isDigit(d.peekOrNull()) {
			d.i++
		}
	}
	return nil
}

// ignoreStr is SliceRead's ignore_str: a control character is reported where it stands, not after it.
func (d *decoder) ignoreStr() error {
	for {
		for d.i < len(d.s) && d.s[d.i] != '"' && d.s[d.i] != '\\' && d.s[d.i] >= 0x20 {
			d.i++
		}
		if d.i == len(d.s) {
			return d.error(errEOFString)
		}
		switch d.s[d.i] {
		case '"':
			d.i++
			return nil
		case '\\':
			d.i++
			c, ok := d.next()
			if !ok {
				return d.error(errEOFString)
			}
			switch c {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			case 'u':
				if _, err := d.hex4(); err != nil {
					return err
				}
			default:
				return d.error(errEscape)
			}
		default:
			return d.error(errControl)
		}
	}
}

// enum is deserialize_enum for an enum of unit variants: "variant" or {"variant": null}.
func (d *decoder) enum(rv reflect.Value) error {
	variants := rv.Interface().(Variants).SerdeVariants()
	c, ok := d.whitespace()
	if !ok {
		return d.peekError(errEOFValue)
	}
	switch c {
	case '"':
		name, err := d.variant(variants)
		if err != nil {
			return err
		}
		rv.SetString(name)
		return nil
	case '{':
		if err := d.enter(); err != nil {
			return err
		}
		d.i++
		name, err := d.mapVariant(variants)
		if err == nil {
			err = d.colon()
		}
		if err == nil {
			err = d.unit()
		}
		d.leave()
		if err != nil {
			return err
		}
		c, ok := d.whitespace()
		switch {
		case !ok:
			return d.error(errEOFObject)
		case c != '}':
			return d.error(errValue)
		}
		d.i++
		rv.SetString(name)
		return nil
	}
	return d.peekError(errValue)
}

// variant reads a variant name with deserialize_str and the derive's variant identifier visitor.
func (d *decoder) variant(variants []string) (string, error) {
	c, ok := d.whitespace()
	if !ok {
		return "", d.peekError(errEOFValue)
	}
	if c != '"' {
		return "", d.fix(d.invalidTypeHere("variant identifier"))
	}
	d.i++
	s, err := d.str()
	if err != nil {
		return "", err
	}
	return d.knownVariant(s, variants)
}

// mapVariant reads the key of {"variant": null} (VariantAccess::variant_seed): it must be a string, read as a map key is, so an unknown name gets the position after it.
func (d *decoder) mapVariant(variants []string) (string, error) {
	c, ok := d.whitespace()
	switch {
	case !ok:
		return "", d.peekError(errEOFObject)
	case c == '}':
		return "", d.peekError(errValue)
	case c != '"':
		return "", d.peekError(errKeyString)
	}
	d.i++
	s, err := d.str()
	if err != nil {
		return "", err
	}
	return d.knownVariant(s, variants)
}

// knownVariant is the derive's variant identifier visitor.
func (d *decoder) knownVariant(s string, variants []string) (string, error) {
	for _, v := range variants {
		if v == s {
			return s, nil
		}
	}
	if len(variants) == 0 {
		return "", d.fix(custom("unknown variant `" + s + "`, there are no variants"))
	}
	return "", d.fix(custom("unknown variant `" + s + "`, expected " + oneOf(variants)))
}

// unit is deserialize_unit with ()'s visitor.
func (d *decoder) unit() error {
	c, ok := d.whitespace()
	if !ok {
		return d.peekError(errEOFValue)
	}
	if c == 'n' {
		d.i++
		return d.ident("ull")
	}
	return d.fix(d.invalidTypeHere("unit"))
}

// structInfo is what serde's derive knows of a struct.
type structInfo struct {
	name   string
	deny   bool
	fields []fieldInfo
	names  []string // 按字段声明顺序展开各字段排序后的别名集合，与 serde 的 FIELDS 一致。
}

type fieldInfo struct {
	name     string
	names    []string
	index    int
	optional bool // Option<T>: a missing member is None
	def      bool // #[serde(default)]
}

var structs sync.Map // reflect.Type -> *structInfo

func structOf(t reflect.Type) *structInfo {
	if info, ok := structs.Load(t); ok {
		return info.(*structInfo)
	}
	info := &structInfo{}
	marked := false
	for i := range t.NumField() {
		f := t.Field(i)
		tag, tagged := f.Tag.Lookup("serde")
		if f.Type == reflect.TypeFor[Serde]() {
			name, opt, _ := strings.Cut(tag, ",")
			info.name, info.deny, marked = name, opt == "deny_unknown_fields", true
			if name == "" || (opt != "" && !info.deny) {
				panic("svc: " + t.String() + ": the Serde marker's tag is Name or Name,deny_unknown_fields")
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		field := deserializeFieldTag(t, f, tag, tagged)
		field.index = i
		info.fields = append(info.fields, field)
		info.names = append(info.names, field.names...)
	}
	if !marked {
		panic("svc: " + t.String() + " needs a blank Serde field naming its Rust struct")
	}
	actual, _ := structs.LoadOrStore(t, info)
	return actual.(*structInfo)
}

// structure is deserialize_struct with the derive's visitor: an object of members, or an array of the members in order.
func (d *decoder) structure(rv reflect.Value, info *structInfo) error {
	out := reflect.New(rv.Type()).Elem()
	err := d.container("struct "+info.name, func() error {
		first := true
		suffix := "s"
		if len(info.fields) == 1 {
			suffix = ""
		}
		for i, f := range info.fields {
			more, err := d.element(&first)
			if err != nil {
				return err
			}
			if !more {
				if f.def {
					continue
				}
				return custom(fmt.Sprintf("invalid length %d, expected struct %s with %d element%s", i, info.name, len(info.fields), suffix))
			}
			if err := d.decode(out.Field(f.index)); err != nil {
				return err
			}
		}
		return nil
	}, func() error {
		seen := make([]bool, len(info.fields))
		first := true
		for {
			k, more, err := d.key(&first)
			if err != nil {
				return err
			}
			if !more {
				break
			}
			index := -1
			for i, f := range info.fields {
				if f.matchesName(k) {
					index = i
					break
				}
			}
			if index < 0 {
				if info.deny {
					if len(info.names) == 0 {
						return custom("unknown field `" + k + "`, there are no fields")
					}
					return custom("unknown field `" + k + "`, expected " + oneOf(info.names))
				}
				if err := d.colon(); err != nil {
					return err
				}
				if err := d.ignore(); err != nil {
					return err
				}
				continue
			}
			if seen[index] {
				return custom("duplicate field `" + info.fields[index].name + "`")
			}
			if err := d.colon(); err != nil {
				return err
			}
			if err := d.decode(out.Field(info.fields[index].index)); err != nil {
				return err
			}
			seen[index] = true
		}
		for i, f := range info.fields {
			if !seen[i] && !f.optional && !f.def {
				return custom("missing field `" + f.name + "`")
			}
		}
		return nil
	})
	if err == nil {
		rv.Set(out)
	}
	return err
}
