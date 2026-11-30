// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import (
	"fmt"
	"sync"
)

// A group is the set of functions one ABI minor version added after 1.1. Each group lives in files of its own: a group file declares its function table type, registers the group from a package-level variable or init() with registerGroup, and reaches its table through groupTable; the static variant adds load_cgo_<group>.go with the group's symbol table (see load_cgo.go). Open binds the ABI 1.1 functions as before and then every registered group whose minor is not newer than the library's, so adding a group never edits library.go or load_cgo.go.
type group struct {
	// name identifies the group in errors, for example "input".
	name string
	// minor is the ABI minor version that introduced the group: Open binds it only when msime_engine_abi_version's minor is at least this.
	minor uint32
	// table returns a fresh function table of the group and its symbols, each a C function name and a pointer to the func field of that table which purego.RegisterFunc fills. Open stores the table on the Library once every symbol is bound.
	table func() (table any, symbols []groupSymbol)

	// index is the group's slot in Library.groupTables, assigned by registerGroup.
	index int
}

// groupSymbol is one function of a group: the C name and a pointer to the Go func variable to bind it to.
type groupSymbol struct {
	name string
	fptr any
}

var (
	groupsMu sync.Mutex
	groups   []*group
)

// registerGroup adds g to the groups Open binds and returns it, so a group file can keep it as the key its methods pass to groupTable. It is meant for package initialization; a Library opened before a group was registered does not have it. It panics on a duplicate name, a programming error.
func registerGroup(g *group) *group {
	groupsMu.Lock()
	defer groupsMu.Unlock()
	for _, other := range groups {
		if other.name == g.name {
			panic(fmt.Sprintf("msimeengine: group %q is registered twice", g.name))
		}
	}
	g.index = len(groups)
	groups = append(groups, g)
	return g
}

// registeredGroups is a snapshot of the registered groups for Open.
func registeredGroups() []*group {
	groupsMu.Lock()
	defer groupsMu.Unlock()
	return append([]*group(nil), groups...)
}

// bindGroups binds every group in list whose minor is not newer than the library's ABI minor and stores its table in l.groupTables at the group's index. A group the library is too old for gets no table; a group it should have but whose symbol is missing fails Open, like a missing ABI 1.1 function.
func (l *Library) bindGroups(handle uintptr, list []*group) error {
	size := 0
	for _, g := range list {
		size = max(size, g.index+1)
	}
	l.groupTables = make([]any, size)
	minor := l.abi & 0xffff
	for _, g := range list {
		if g.minor > minor {
			continue
		}
		table, symbols := g.table()
		for _, symbol := range symbols {
			if err := l.bind(handle, symbol.name, symbol.fptr); err != nil {
				return fmt.Errorf("msimeengine: group %s (ABI %d.%d): %w", g.name, ABIMajor, g.minor, err)
			}
		}
		l.groupTables[g.index] = table
	}
	return nil
}

// groupTable is the function table of g bound by Open, for g's methods; function names the C function the caller is about to call, for the error. On a library older than g it returns an *Error with StatusUnsupported, so errors.Is(err, StatusUnsupported) holds.
func groupTable[T any](l *Library, g *group, function string) (T, error) {
	var zero T
	if g.index < len(l.groupTables) && l.groupTables[g.index] != nil {
		// A type other than the one g.table returns is a bug in the group file, not a property of the library.
		return l.groupTables[g.index].(T), nil
	}
	return zero, &Error{
		Function: function,
		Status:   StatusUnsupported,
		Message:  fmt.Sprintf("%s has ABI %d.%d, the %s functions need %d.%d", l.path, l.abi>>16, l.abi&0xffff, g.name, ABIMajor, g.minor),
	}
}
