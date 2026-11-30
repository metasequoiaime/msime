package sjson

import (
	"errors"
	"math"
	"strconv"
)

// appendFloat writes f the way serde_json 1.0.154 does through zmij 1.0.23 (zmij/src/lib.rs `write`): the shortest digits that read back as f, in fixed notation while the decimal exponent is within -5..=15 for 64-bit and -6..=12 for 32-bit values (always with a fraction, "1.0", "100.0"), otherwise as d[.ddd]e±x ("1e+21", "1e-7"). serde_json writes a value that is not finite as null (serde_json/src/ser.rs serialize_f64).
func appendFloat(dst []byte, f float64, bitSize int) []byte {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return append(dst, "null"...)
	}
	if math.Signbit(f) {
		dst = append(dst, '-')
		f = -f
	}
	if f == 0 {
		return append(dst, "0.0"...)
	}
	// strconv's shortest form is the same digit string zmij picks: the shortest that rounds back, the closest to f among those.
	var scratch [32]byte
	sci := strconv.AppendFloat(scratch[:0], f, 'e', -1, bitSize)
	mark := 0
	for sci[mark] != 'e' {
		mark++
	}
	exponent, _ := strconv.Atoi(string(sci[mark+1:]))
	var digitBuf [24]byte
	digits := append(digitBuf[:0], sci[0])
	if mark > 1 {
		digits = append(digits, sci[2:mark]...)
	}
	low, high := -5, 15
	if bitSize == 32 {
		low, high = -6, 12
	}
	n := len(digits)
	switch {
	case exponent >= low && exponent <= high && n-1 <= exponent:
		// 1234e7 -> 12340000000.0
		dst = append(dst, digits...)
		for range exponent + 1 - n {
			dst = append(dst, '0')
		}
		return append(dst, ".0"...)
	case exponent >= low && exponent <= high && exponent >= 0:
		// 1234e-2 -> 12.34
		dst = append(dst, digits[:exponent+1]...)
		dst = append(dst, '.')
		return append(dst, digits[exponent+1:]...)
	case exponent >= low && exponent <= high:
		// 1234e-6 -> 0.001234
		dst = append(dst, "0."...)
		for range -exponent - 1 {
			dst = append(dst, '0')
		}
		return append(dst, digits...)
	}
	// 1234e30 -> 1.234e+33
	dst = append(dst, digits[0])
	if n > 1 {
		dst = append(dst, '.')
		dst = append(dst, digits[1:]...)
	}
	dst = append(dst, 'e')
	if exponent >= 0 {
		dst = append(dst, '+')
	} else {
		dst = append(dst, '-')
		exponent = -exponent
	}
	return strconv.AppendInt(dst, int64(exponent), 10)
}

// numberKind is what serde_json's parser makes of a JSON number (serde_json/src/de.rs ParserNumber): a non-negative integer that fits u64, a negative one that fits i64, or anything else as f64.
type numberKind uint8

const (
	numberU64 numberKind = iota
	numberI64
	numberF64
)

type number struct {
	kind numberKind
	u64  uint64
	i64  int64
	f64  float64
}

var errNumberOutOfRange = errors.New("number out of range")

// pow10 is serde_json's POW10 table (de.rs, built without the float_roundtrip feature, which nothing in Cargo.lock enables): 1e0 through 1e308, each the correctly rounded double of its literal, as a Go constant expression is too.
var pow10 = func() (table [309]float64) {
	for i := range table {
		table[i], _ = strconv.ParseFloat("1e"+strconv.Itoa(i), 64)
	}
	return table
}()

const (
	u64Div10 = math.MaxUint64 / 10
	u64Mod10 = math.MaxUint64 % 10
	i32Div10 = math.MaxInt32 / 10
	i32Mod10 = math.MaxInt32 % 10
)

// parseNumber reads a JSON number that jsontext has already checked against the grammar, step for step as serde_json 1.0.154 does without float_roundtrip (de.rs parse_integer through f64_from_parts). That parser is not correctly rounded: it multiplies or divides a u64 significand by one power of ten, so some of serde_json's own 17-digit output reads back one unit in the last place away (1.2700632755865363e+155 becomes 1.2700632755865365e+155). A value read here is the value Rust reads.
func parseNumber(raw []byte) (number, error) {
	p := numberParser{raw: raw}
	positive := true
	if p.peek() == '-' {
		positive = false
		p.pos++
	}
	if p.peek() == '0' {
		p.pos++
		return p.afterInteger(positive, 0)
	}
	var significand uint64
	for isDigit(p.peek()) {
		digit := uint64(p.peek() - '0')
		if significand >= u64Div10 && (significand > u64Div10 || digit > u64Mod10) {
			f, err := p.longInteger(positive, significand)
			return number{kind: numberF64, f64: f}, err
		}
		p.pos++
		significand = significand*10 + digit
	}
	return p.afterInteger(positive, significand)
}

type numberParser struct {
	raw []byte
	pos int
}

func (p *numberParser) peek() byte {
	if p.pos < len(p.raw) {
		return p.raw[p.pos]
	}
	return 0
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// afterInteger is de.rs parse_number.
func (p *numberParser) afterInteger(positive bool, significand uint64) (number, error) {
	switch p.peek() {
	case '.':
		f, err := p.decimal(positive, significand, 0)
		return number{kind: numberF64, f64: f}, err
	case 'e', 'E':
		f, err := p.exponent(positive, significand, 0)
		return number{kind: numberF64, f64: f}, err
	}
	if positive {
		return number{kind: numberU64, u64: significand}, nil
	}
	negated := -int64(significand)
	// serde_json reads -0 and anything below i64::MIN as a float.
	if negated >= 0 {
		return number{kind: numberF64, f64: -float64(significand)}, nil
	}
	return number{kind: numberI64, i64: negated}, nil
}

// decimal is de.rs parse_decimal together with parse_decimal_overflow.
func (p *numberParser) decimal(positive bool, significand uint64, exponentBeforePoint int32) (float64, error) {
	p.pos++
	var exponentAfterPoint int32
	for isDigit(p.peek()) {
		digit := uint64(p.peek() - '0')
		if significand >= u64Div10 && (significand > u64Div10 || digit > u64Mod10) {
			// Every further digit is dropped.
			for isDigit(p.peek()) {
				p.pos++
			}
			exponent := exponentBeforePoint + exponentAfterPoint
			if c := p.peek(); c == 'e' || c == 'E' {
				return p.exponent(positive, significand, exponent)
			}
			return fromParts(positive, significand, exponent)
		}
		p.pos++
		significand = significand*10 + digit
		exponentAfterPoint--
	}
	exponent := exponentBeforePoint + exponentAfterPoint
	if c := p.peek(); c == 'e' || c == 'E' {
		return p.exponent(positive, significand, exponent)
	}
	return fromParts(positive, significand, exponent)
}

// exponent is de.rs parse_exponent together with parse_exponent_overflow.
func (p *numberParser) exponent(positive bool, significand uint64, startingExponent int32) (float64, error) {
	p.pos++
	positiveExponent := true
	switch p.peek() {
	case '+':
		p.pos++
	case '-':
		positiveExponent = false
		p.pos++
	}
	var exponent int32
	for isDigit(p.peek()) {
		digit := int32(p.peek() - '0')
		if exponent >= i32Div10 && (exponent > i32Div10 || digit > i32Mod10) {
			if significand != 0 && positiveExponent {
				return 0, errNumberOutOfRange
			}
			if positive {
				return 0, nil
			}
			return math.Copysign(0, -1), nil
		}
		p.pos++
		exponent = exponent*10 + digit
	}
	if positiveExponent {
		return fromParts(positive, significand, saturatingAdd(startingExponent, exponent))
	}
	return fromParts(positive, significand, saturatingAdd(startingExponent, -exponent))
}

// longInteger is de.rs parse_long_integer: digits past what a u64 holds only raise the exponent.
func (p *numberParser) longInteger(positive bool, significand uint64) (float64, error) {
	var exponent int32
	for {
		switch c := p.peek(); {
		case isDigit(c):
			p.pos++
			exponent++
		case c == '.':
			return p.decimal(positive, significand, exponent)
		case c == 'e' || c == 'E':
			return p.exponent(positive, significand, exponent)
		default:
			return fromParts(positive, significand, exponent)
		}
	}
}

// saturatingAdd is i32::saturating_add; b is never i32::MIN here, so negating an exponent before the call is exact.
func saturatingAdd(a, b int32) int32 {
	sum := int64(a) + int64(b)
	if sum > math.MaxInt32 {
		return math.MaxInt32
	}
	if sum < math.MinInt32 {
		return math.MinInt32
	}
	return int32(sum)
}

// fromParts is de.rs f64_from_parts without float_roundtrip.
func fromParts(positive bool, significand uint64, exponent int32) (float64, error) {
	f := float64(significand)
	for {
		// exponent.wrapping_abs() as usize: i32::MIN stays out of the table, as it does in Rust.
		magnitude := int64(exponent)
		if magnitude < 0 {
			magnitude = -magnitude
		}
		if magnitude < int64(len(pow10)) {
			if exponent >= 0 {
				f *= pow10[magnitude]
				if math.IsInf(f, 0) {
					return 0, errNumberOutOfRange
				}
			} else {
				f /= pow10[magnitude]
			}
			break
		}
		if f == 0 {
			break
		}
		if exponent >= 0 {
			return 0, errNumberOutOfRange
		}
		f /= 1e308
		exponent += 308
	}
	if positive {
		return f, nil
	}
	return -f, nil
}
