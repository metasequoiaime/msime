package rust

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The versions this client speaks: the C ABI of msime_client.h and dispatch wire contract v1.
const (
	WantABI      = 3
	WantDispatch = 1
)

// Describe is dispatch.describe's value: what the linked Rust core offers on this target.
type Describe struct {
	ABI      int    `json:"abi"`
	Dispatch int    `json:"dispatch"`
	Platform string `json:"platform"`
	// SettingsHost is msime-settings-host's version, nil where no settings host is linked (iOS, Android). The desktop stdio bridge links and initializes one, so it reports 1 like the desktop library.
	SettingsHost *int     `json:"settings_host"`
	Methods      []Method `json:"methods"`
}

// Method is one entry of dispatch.describe: a built-in export, an adapter method or an extension.
type Method struct {
	Name string `json:"name"`
	// Shape is buf, void or multi for built-ins; extensions report their own.
	Shape string `json:"shape"`
	// Args lists a built-in's buffer and scalar parameters with their encodings; nil for extensions and adapters, whose params are free-form JSON.
	Args []Arg  `json:"args"`
	Ret  string `json:"ret"`
	// Job is never, allowed or required.
	Job string `json:"job"`
	// Cancel describes what job.cancel does for a job of this method; its form is the Rust side's and is kept raw.
	Cancel            json.RawMessage `json:"cancel"`
	Store             bool            `json:"store"`
	WritesPreferences bool            `json:"writes_preferences"`
}

// Arg is one parameter of a built-in method: its C name without the _length companion, and its encoding (json, text, opt_text, u64, i32 or bool).
type Arg struct {
	Name string `json:"name"`
	Enc  string `json:"enc"`
}

// Job values of Method.Job.
const (
	JobNever    = "never"
	JobAllowed  = "allowed"
	JobRequired = "required"
)

// Arg encodings of Arg.Enc.
const (
	EncJSON    = "json"
	EncText    = "text"
	EncOptText = "opt_text"
	EncU64     = "u64"
	EncI32     = "i32"
	EncBool    = "bool"
)

// check reports whether d is a contract this client speaks.
func (d Describe) check() error {
	if d.ABI != WantABI || d.Dispatch != WantDispatch {
		return fmt.Errorf("rust: incompatible core: abi %d dispatch %d, want abi %d dispatch %d", d.ABI, d.Dispatch, WantABI, WantDispatch)
	}
	return nil
}

// Lookup returns the method named name.
func (d Describe) Lookup(name string) (Method, bool) {
	for _, m := range d.Methods {
		if m.Name == name {
			return m, true
		}
	}
	return Method{}, false
}

// Spec is what a page's DTO expects of one Rust method, for CheckMethods.
type Spec struct {
	Name string
	// Args are the expected parameters in order, nil to skip the argument check (extension and adapter methods).
	Args []Arg
	// Job, when set, is the expected job mode.
	Job string
}

// CheckMethods compares specs with what d describes and returns one error listing every mismatch: a missing method, a parameter whose name or encoding differs, or a different job mode. Page packages call it from a test against dispatch.describe so a renamed parameter or a changed encoding fails in Go before it fails at run time.
func CheckMethods(d Describe, specs ...Spec) error {
	var problems []string
	for _, s := range specs {
		m, ok := d.Lookup(s.Name)
		if !ok {
			problems = append(problems, s.Name+": not described")
			continue
		}
		if s.Job != "" && m.Job != s.Job {
			problems = append(problems, fmt.Sprintf("%s: job %q, want %q", s.Name, m.Job, s.Job))
		}
		if s.Args == nil {
			continue
		}
		if len(m.Args) != len(s.Args) {
			problems = append(problems, fmt.Sprintf("%s: %d args %v, want %d %v", s.Name, len(m.Args), m.Args, len(s.Args), s.Args))
			continue
		}
		for i, a := range s.Args {
			if m.Args[i] != a {
				problems = append(problems, fmt.Sprintf("%s: arg %d is %s:%s, want %s:%s", s.Name, i, m.Args[i].Name, m.Args[i].Enc, a.Name, a.Enc))
			}
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("rust: method contract mismatch:\n  %s", strings.Join(problems, "\n  "))
	}
	return nil
}
