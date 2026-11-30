package prefs

import (
	"encoding/json"
	"math"
	"strconv"
)

// String follows the string at path, def when absent or not a string.
func String(s *Store, path, def string) func() string {
	return func() string {
		if v, ok := s.Get(path).(string); ok {
			return v
		}
		return def
	}
}

// Bool follows the boolean at path, def when absent or not a boolean.
func Bool(s *Store, path string, def bool) func() bool {
	return func() bool {
		if v, ok := s.Get(path).(bool); ok {
			return v
		}
		return def
	}
}

// Float follows the number at path, def when absent or not a number.
func Float(s *Store, path string, def float64) func() float64 {
	return func() float64 {
		if f, ok := number(s.Get(path)); ok {
			return f
		}
		return def
	}
}

// Int follows the integer at path, def when absent or not an integer.
func Int(s *Store, path string, def int64) func() int64 {
	return func() int64 {
		switch v := s.Get(path).(type) {
		case json.Number:
			if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
				return n
			}
			if f, err := v.Float64(); err == nil && f == math.Trunc(f) {
				return int64(f)
			}
		}
		return def
	}
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	}
	return 0, false
}
