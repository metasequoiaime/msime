package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
)

// The permission flags written into an entry's args, in the fixed order msime-mcp and the entries list them (mcp_clients::McpFlag). msime-mcp without them is read-only; the page turns both on by default.
const (
	FlagWrite = "--allow-write"
	FlagRead  = "--allow-dictionary-read"
)

// AllFlags are the flags in their order.
var AllFlags = []string{FlagWrite, FlagRead}

// The assistants the page can write the entry into itself (mcp_clients::McpClient).
const (
	ClientClaudeDesktop = "claude_desktop"
	ClientCursor        = "cursor"
)

// ClientNames are the writable assistants' names.
var ClientNames = map[string]string{ClientClaudeDesktop: "Claude Desktop", ClientCursor: "Cursor"}

// ClientStatus is one writable assistant's configuration as mcp_status reports it.
type ClientStatus struct {
	ID         string   `json:"id"`
	Path       string   `json:"path"`
	Configured bool     `json:"configured"`
	Flags      []string `json:"flags"`
	// Stale is an entry that points at a Nix store generation of the server, which an upgrade or a collection removes.
	Stale bool `json:"stale"`
}

// Status is mcp_status' value (mcp_clients::McpServerStatus).
type Status struct {
	// Command is msime-mcp beside the settings app, as the entries name it.
	Command   string `json:"command"`
	Installed bool   `json:"installed"`
	// Options is the runtime options the entry points the server at; Config the entry to paste, both null before the input method is set up.
	Options *string        `json:"options"`
	Config  *string        `json:"config"`
	Clients []ClientStatus `json:"clients"`
}

// Kind is how a token of a command or configuration is colored (mcp-syntax.tsx).
type Kind uint8

const (
	Plain Kind = iota
	Program
	Flag
	String
	Placeholder
)

// Token is a run of a command's text.
type Token struct {
	Text string
	Kind Kind
}

// Text joins tokens back into the text the user copies.
func Text(tokens []Token) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteString(t.Text)
	}
	return b.String()
}

var (
	shellSafe   = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
	windowsPath = regexp.MustCompile(`^[A-Za-z]:\\`)
)

// shellQuote quotes value for the shell the path suggests: cmd's double quotes for a Windows path, POSIX single quotes elsewhere; a value of only safe characters goes bare.
func shellQuote(value string, windows bool) string {
	if shellSafe.MatchString(value) {
		return value
	}
	if windows {
		return `"` + strings.ReplaceAll(value, `"`, `\"`) + `"`
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// IsWindows reports whether the server's path is a Windows one, whose commands take cmd's quoting and a file for the call's arguments.
func (s Status) IsWindows() bool { return windowsPath.MatchString(s.Command) }

// ServerProgram is msime-mcp with its runtime options and the permission flags.
func ServerProgram(s Status, flags []string) []Token {
	windows := s.IsWindows()
	out := []Token{{shellQuote(s.Command, windows), Program}}
	if s.Options != nil && *s.Options != "" {
		out = append(out, Token{" ", Plain}, Token{"--options", Flag}, Token{" ", Plain}, Token{shellQuote(*s.Options, windows), String})
	}
	for _, f := range flags {
		out = append(out, Token{" ", Plain}, Token{f, Flag})
	}
	return out
}

// The assistants whose own command line registers the server.
const (
	AssistantClaudeCode = "claude_code"
	AssistantCodex      = "codex"
)

// InstallCommand registers the server with assistant's command line.
func InstallCommand(assistant string, s Status, flags []string) []Token {
	var head []Token
	if assistant == AssistantClaudeCode {
		head = []Token{{"claude", Program}, {" mcp add ", Plain}, {"--scope", Flag}, {" user msime ", Plain}}
	} else {
		head = []Token{{"codex", Program}, {" mcp add msime ", Plain}}
	}
	return append(append(head, Token{"--", Flag}, Token{" ", Plain}), ServerProgram(s, flags)...)
}

// RemoveCommand removes an earlier registration.
func RemoveCommand(assistant string) []Token {
	if assistant == AssistantClaudeCode {
		return []Token{{"claude", Program}, {" mcp remove ", Plain}, {"--scope", Flag}, {" user msime", Plain}}
	}
	return []Token{{"codex", Program}, {" mcp remove msime", Plain}}
}

// Instructions are the words of the terminal usage, from the page's catalog.
type Instructions struct {
	Intro, Tools, WindowsCall, Quote, JSON, Diagnose string
	ToolName, FilePath, JSONArguments                string
}

// TerminalInstructions tell an assistant that runs commands how to call the same tools without registering the server (mcpTerminalInstructions).
func TerminalInstructions(w Instructions, s Status, flags []string) []Token {
	program := ServerProgram(s, flags)
	var call []Token
	if s.IsWindows() {
		call = append([]Token{{w.WindowsCall + " ", Plain}}, program...)
		call = append(call, Token{" call ", Plain}, Token{"<" + w.ToolName + ">", Placeholder}, Token{" ", Plain}, Token{"@<" + w.FilePath + ">", Placeholder})
	} else {
		call = append(append([]Token{}, program...), Token{" call ", Plain}, Token{"<" + w.ToolName + ">", Placeholder}, Token{" ", Plain},
			Token{"'<" + w.JSONArguments + ">'", String}, Token{w.Quote, Plain}, Token{"@<" + w.FilePath + ">", Placeholder})
	}
	out := []Token{{w.Intro, Plain}}
	out = append(out, program...)
	out = append(out, Token{w.Tools, Plain})
	out = append(out, call...)
	out = append(out, Token{w.JSON, Plain})
	out = append(out, program...)
	return append(out, Token{w.Diagnose, Plain})
}

// SameFlags reports whether a and b hold the same flags.
func SameFlags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, f := range a {
		if !hasFlag(b, f) {
			return false
		}
	}
	return true
}

func hasFlag(flags []string, flag string) bool {
	for _, f := range flags {
		if f == flag {
			return true
		}
	}
	return false
}

// ToggleFlag is current with flag on or off, in the flags' order; unknown flags drop out.
func ToggleFlag(current []string, flag string, on bool) []string {
	out := []string{}
	for _, f := range AllFlags {
		if (f == flag && on) || (f != flag && hasFlag(current, f)) {
			out = append(out, f)
		}
	}
	return out
}

// KnownFlags are the flags of saved in their order, as savedFlags reads the remembered choice.
func KnownFlags(saved []string) []string {
	out := []string{}
	for _, f := range AllFlags {
		if hasFlag(saved, f) {
			out = append(out, f)
		}
	}
	return out
}

// ConfigWithFlags is the entry to paste with the flags added to the msime server's args, printed as the React page prints it (JSON.stringify with two spaces, members in their order). Without flags, and for a document not shaped as an MCP entry, it is config as it came.
func ConfigWithFlags(config string, flags []string) string {
	if len(flags) == 0 {
		return config
	}
	root, err := decodeOrdered(config)
	if err != nil {
		return config
	}
	servers := root.member("mcpServers")
	msime := servers.member("msime")
	args := msime.member("args")
	if args == nil || args.kind != '[' {
		return config
	}
	for _, f := range flags {
		raw, _ := json.Marshal(f)
		args.items = append(args.items, &node{scalar: raw})
	}
	var b strings.Builder
	root.write(&b, "")
	return b.String()
}

// node is a JSON value that keeps its members' order.
type node struct {
	kind    byte // '{', '[' or 0 for a scalar
	keys    []string
	members []*node
	items   []*node
	scalar  json.RawMessage
}

func (n *node) member(key string) *node {
	if n == nil || n.kind != '{' {
		return nil
	}
	for i, k := range n.keys {
		if k == key {
			return n.members[i]
		}
	}
	return nil
}

var errShape = errors.New("mcp: not one JSON value")

func decodeOrdered(text string) (*node, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	n, err := readNode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errShape
	}
	return n, nil
}

func readNode(dec *json.Decoder) (*node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			n := &node{kind: '{'}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return nil, errShape
				}
				value, err := readNode(dec)
				if err != nil {
					return nil, err
				}
				n.keys, n.members = append(n.keys, key), append(n.members, value)
			}
			_, err := dec.Token()
			return n, err
		case '[':
			n := &node{kind: '['}
			for dec.More() {
				item, err := readNode(dec)
				if err != nil {
					return nil, err
				}
				n.items = append(n.items, item)
			}
			_, err := dec.Token()
			return n, err
		}
		return nil, errShape
	case json.Number:
		return &node{scalar: json.RawMessage(t.String())}, nil
	default:
		raw, err := marshal(t)
		return &node{scalar: raw}, err
	}
}

// marshal encodes a scalar without escaping HTML, as JSON.stringify writes it.
func marshal(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

func (n *node) write(b *strings.Builder, indent string) {
	inner := indent + "  "
	switch n.kind {
	case '{':
		if len(n.keys) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{")
		for i, k := range n.keys {
			if i > 0 {
				b.WriteString(",")
			}
			key, _ := marshal(k)
			b.WriteString("\n" + inner)
			b.Write(key)
			b.WriteString(": ")
			n.members[i].write(b, inner)
		}
		b.WriteString("\n" + indent + "}")
	case '[':
		if len(n.items) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[")
		for i, item := range n.items {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n" + inner)
			item.write(b, inner)
		}
		b.WriteString("\n" + indent + "]")
	default:
		b.Write(n.scalar)
	}
}
