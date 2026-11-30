package main

import "strings"

func init() {
	register(family{
		name:     "conversion",
		goos:     []string{"darwin", "linux", "windows"},
		methods:  func(string) []string { return conversionMethods },
		sessions: func(string) []spec { return []spec{{run: conversionValid}, {run: conversionInvalid}} },
	})
}

var conversionMethods = []string{"simplified_to_traditional", "convert_to_traditional"}

func conversionValid(s *session) {
	for _, text := range []string{"汉语输入法", "头发发展", "里面", "软件鼠标", "abc", "⿰女尔", ""} {
		s.call("simplified_to_traditional", text)
		for _, variant := range []uint64{0, 1, 2} {
			s.call("convert_to_traditional", map[string]any{"text": text, "variant": variant})
		}
	}
	s.call("convert_to_traditional", map[string]any{"text": strings.Repeat("汉", 400_000), "variant": 2})
}

func conversionInvalid(s *session) {
	for _, method := range conversionMethods {
		s.invalid(method)
	}
	s.call("convert_to_traditional", map[string]any{"text": "汉", "variant": 3})
}
