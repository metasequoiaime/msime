package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"msime/core/internal/difftest"
)

// sandbox is a session's HOME before its bridge starts.
type sandbox struct {
	home string
}

// path is the absolute path of rel below HOME.
func (sb *sandbox) path(rel string) string { return filepath.Join(sb.home, filepath.FromSlash(rel)) }

// write creates the file rel below HOME with mode, and its missing parents owner-only.
func (sb *sandbox) write(rel string, data []byte, mode os.FileMode) error {
	p := sb.path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p, data, mode); err != nil {
		return err
	}
	return os.Chmod(p, mode)
}

// mkdir creates the directory rel below HOME with mode.
func (sb *sandbox) mkdir(rel string, mode os.FileMode) error {
	p := sb.path(rel)
	if err := os.MkdirAll(p, 0o700); err != nil {
		return err
	}
	return os.Chmod(p, mode)
}

// session is one recorded bridge process being scripted. A failure of the harness itself (the bridge gone, a call not answered in time, a file not written) is kept in err; every call after it is skipped and the recording fails.
type session struct {
	home, state string
	goos        string
	describe    map[string]describeMethod
	c           *difftest.Client
	err         error
}

// answer is a decoded envelope.
type answer struct {
	raw   []byte
	OK    bool            `json:"ok"`
	Error string          `json:"error"`
	Value json.RawMessage `json:"value"`
}

// rev is the revision member of the answer's value, 0 when there is none.
func (a answer) rev() uint64 {
	var v struct {
		Revision uint64 `json:"revision"`
	}
	_ = json.Unmarshal(a.Value, &v)
	return v.Revision
}

// path is the absolute path of rel below HOME.
func (s *session) path(rel string) string { return filepath.Join(s.home, filepath.FromSlash(rel)) }

// encode writes params as the settings pages send them: JSON without HTML escaping. json.RawMessage and []byte are sent as they are.
func encode(params any) []byte {
	switch p := params.(type) {
	case nil:
		return []byte("null")
	case json.RawMessage:
		return p
	case []byte:
		return p
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(params); err != nil {
		panic(fmt.Sprintf("p2corpus: params %v: %v", params, err))
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}

// call sends one call and returns its answer.
func (s *session) call(method string, params any) answer {
	if s.err != nil {
		return answer{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	raw, err := s.c.Call(ctx, method, encode(params))
	if err != nil {
		s.err = fmt.Errorf("%s %s: %w", method, clip(encode(params)), err)
		return answer{}
	}
	a := answer{raw: raw}
	if err := json.Unmarshal(raw, &a); err != nil {
		s.err = fmt.Errorf("%s: answer %s: %w", method, clip(raw), err)
	}
	return a
}

// job runs method as a job (job.start) and waits for its result (job.result until it is no longer pending; the corpus keeps only the last).
func (s *session) job(method string, params any) answer {
	start := s.call("job.start", map[string]any{"method": method, "params": json.RawMessage(encode(params))})
	if !start.OK {
		return start
	}
	var v struct {
		Job json.Number `json:"job"`
	}
	if err := json.Unmarshal(start.Value, &v); err != nil || v.Job == "" {
		s.fail(fmt.Errorf("job.start %s: no job in %s", method, clip(start.raw)))
		return answer{}
	}
	deadline := time.Now().Add(2 * time.Minute)
	for s.err == nil {
		res := s.call("job.result", map[string]any{"job": v.Job})
		if res.Error != "dispatch_job_pending" {
			return res
		}
		if time.Now().After(deadline) {
			s.fail(fmt.Errorf("job %s of %s still pending", v.Job, method))
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return answer{}
}

func (s *session) fail(err error) {
	if s.err == nil {
		s.err = err
	}
}

// write writes the file rel below HOME between calls; the recorder takes it as a change the caller made.
func (s *session) write(rel string, data []byte, mode os.FileMode) {
	if s.err == nil {
		s.fail((&sandbox{home: s.home}).write(rel, data, mode))
	}
}

// remove removes rel below HOME, with everything in it.
func (s *session) remove(rel string) {
	if s.err == nil {
		s.fail(os.RemoveAll(s.path(rel)))
	}
}

// invalid sends every call the registration of method refuses for its shape (invalidParams).
func (s *session) invalid(method string) {
	m, ok := s.describe[method]
	if !ok {
		s.fail(fmt.Errorf("invalid %s: dispatch.describe does not describe it", method))
		return
	}
	for _, p := range invalidParams(m) {
		s.call(method, p)
	}
}

// describeMethod is one entry of dispatch.describe, as far as the generator reads it.
type describeMethod struct {
	Name  string `json:"name"`
	Shape string `json:"shape"`
	Args  []struct {
		Name string `json:"name"`
		Enc  string `json:"enc"`
	} `json:"args"`
}

// invalidParams lists params a method's registration refuses before its handler does any work, from its dispatch.describe entry, as the generator of core/internal/difftest/fuzz.go derives them but with fixed values:
//
//   - a method without params gets an object with a key, an empty array, a number, a string and a boolean;
//   - a single-argument method of the built-in table gets values of the wrong JSON type for its argument (for a JSON argument, which the export parses on its own, a number and a boolean, which no request it decodes accepts);
//   - a multi-argument method of the built-in table (a name without a dot) gets params that are not an object, an unknown key beside valid arguments, each required argument missing and each argument of a wrong type or out of range, the others valid;
//   - an extension method (a dotted name) decodes its params with serde on its own and may accept unknown keys or default a missing one, so it gets params that are not an object and each argument of a wrong type with the others well formed (text arguments a relative path, which no extension method accepts as a path).
//
// Methods with system side effects are given only these, and their extension-method form never sends a well-formed object, so nothing the registration accepts reaches their handler.
func invalidParams(m describeMethod) []any {
	ext := strings.Contains(m.Name, ".")
	switch m.Shape {
	case "void":
		return []any{map[string]any{"p2corpus": 1}, []any{}, 7, "p2corpus", true}
	case "buf":
		if len(m.Args) == 1 && m.Args[0].Enc == "json" {
			return []any{7, true}
		}
		if len(m.Args) == 1 {
			return wrongValues(m.Args[0].Enc)
		}
		return nil
	case "multi":
		out := []any{"p2corpus", 7, true}
		if ext {
			out = append(out, []any{})
		} else {
			out = append(out, []any{"p2corpus"})
		}
		valid := func() map[string]any {
			o := map[string]any{}
			for _, a := range m.Args {
				if ext && a.Enc == "opt_text" {
					continue
				}
				o[a.Name] = validValue(a.Enc)
			}
			return o
		}
		if !ext {
			unknown := valid()
			unknown["p2corpus_unknown"] = "x"
			out = append(out, unknown)
			for _, a := range m.Args {
				if a.Enc != "opt_text" {
					missing := valid()
					delete(missing, a.Name)
					out = append(out, missing)
				}
			}
		}
		for _, a := range m.Args {
			for _, w := range wrongValues(a.Enc) {
				o := valid()
				o[a.Name] = w
				out = append(out, o)
			}
		}
		return out
	}
	return nil
}

// validValue is a well-formed value of an encoding that names nothing on the machine: a relative path for text.
func validValue(enc string) any {
	switch enc {
	case "text", "opt_text":
		return "p2corpus-relative"
	case "u64":
		return 1
	case "i32":
		return -1
	case "bool":
		return false
	}
	return map[string]any{}
}

// wrongValues are values the dispatcher refuses for an encoding; none for JSON, which accepts anything.
func wrongValues(enc string) []any {
	switch enc {
	case "text":
		return []any{7, nil, []any{"p2corpus"}, map[string]any{}}
	case "opt_text":
		return []any{7, map[string]any{}}
	case "u64":
		return []any{"p2corpus", -1, json.Number("9007199254740992"), json.Number("1.5")}
	case "i32":
		return []any{"p2corpus", json.Number("2147483648"), json.Number("-2147483649")}
	case "bool":
		return []any{0, "p2corpus"}
	}
	return nil
}

// repoFile reads a file of the repository by its slash-separated path.
func repoFile(rel string) ([]byte, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	repo, err := difftest.RepoRoot(wd)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
}

// mustJSON marshals v as indented JSON, the way the Rust writers lay out the documents the seeds stand for.
func mustJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}

var errNoValue = errors.New("no value")

// decodeValue decodes an ok answer's value into v.
func decodeValue(a answer, v any) error {
	if !a.OK || len(a.Value) == 0 {
		return errNoValue
	}
	dec := json.NewDecoder(bytes.NewReader(a.Value))
	dec.UseNumber()
	return dec.Decode(v)
}
