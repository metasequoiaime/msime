package prefs

import (
	"io/fs"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// The discovery and adoption of user supplied helpcode tables, the Go port of crates/client-core/src/helpcode.rs. A custom table is a .txt file (extension ASCII case-insensitive) below helpcodes/custom of a resource set or of the state root; its schema identifier is custom/<stem>.

// CustomHelpcodeSchema is a helpcode table found below helpcodes/custom (helpcode.rs:7-18).
type CustomHelpcodeSchema struct {
	// Schema is the identifier persisted in preferences and passed to the Engine.
	Schema string `json:"schema"`
	// FileStem is the file name without its extension.
	FileStem string `json:"file_stem"`
	// Name is the display name of a leading "# name:" comment, or empty.
	Name string `json:"name"`
	// NameEn is the English display name of a leading "# name_en:" comment, or empty.
	NameEn string `json:"name_en"`
}

// sectionsInputMaxHelpcodeBytes is MAX_HELPCODE_BYTES: larger tables are neither read for their names nor adopted.
const sectionsInputMaxHelpcodeBytes = 1024 * 1024

// sectionsInputHelpcodeExtensions are the spellings custom_helpcode_path tries, the exact lowercase one first and then the others in byte order.
var sectionsInputHelpcodeExtensions = [...]string{"txt", "TXT", "TXt", "TxT", "Txt", "tXT", "tXt", "txT"}

// CustomHelpcodeDirectory is custom_helpcode_directory: resources/helpcodes/custom.
func CustomHelpcodeDirectory(resources string) string {
	return pathtrust.Join(pathtrust.Join(resources, "helpcodes"), "custom")
}

// CustomHelpcodePath is custom_helpcode_path (helpcode.rs:25-39): the readable table of a custom schema, ok false when the schema is not a valid custom one, the directory has a symbolic link on its path, or no regular file (not a link) with one of the extension spellings exists.
func CustomHelpcodePath(resources, schema string) (string, bool) {
	stem, ok := CustomSchemaStem(schema)
	if !ok {
		return "", false
	}
	directory := CustomHelpcodeDirectory(resources)
	if storage.RejectSymlink(directory) != nil {
		return "", false
	}
	for _, extension := range sectionsInputHelpcodeExtensions {
		path := pathtrust.Join(directory, stem+"."+extension)
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			return path, true
		}
	}
	return "", false
}

// sectionsInputSplitExtension is Path::file_stem and Path::extension of a file name: the extension follows the last dot unless that dot is the first byte.
func sectionsInputSplitExtension(name string) (stem, extension string, ok bool) {
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 {
		return name, "", false
	}
	return name[:dot], name[dot+1:], true
}

// ListCustomHelpcodeSchemas is list_custom_helpcode_schemas (helpcode.rs:41-90): the regular .txt files (extension ASCII case-insensitive) of resources/helpcodes/custom with their display names, sorted by stem; for one stem the lowercase .txt wins, otherwise the smallest file name. A missing, unreadable or symlinked directory gives nil.
func ListCustomHelpcodeSchemas(resources string) []CustomHelpcodeSchema {
	directory := CustomHelpcodeDirectory(resources)
	if storage.RejectSymlink(directory) != nil {
		return nil
	}
	entries, err := os.ReadDir(directory)
	if err != nil && len(entries) == 0 {
		return nil
	}
	type candidate struct{ name, stem, extension string }
	var candidates []candidate
	for _, entry := range entries {
		if entry.Type()&fs.ModeType != 0 {
			continue
		}
		stem, extension, ok := sectionsInputSplitExtension(entry.Name())
		if !ok || sectionsInputASCIILower(extension) != "txt" {
			continue
		}
		candidates = append(candidates, candidate{name: entry.Name(), stem: stem, extension: extension})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		if left.stem != right.stem {
			return left.stem < right.stem
		}
		if leftOther, rightOther := left.extension != "txt", right.extension != "txt"; leftOther != rightOther {
			return !leftOther
		}
		return left.name < right.name
	})
	var schemas []CustomHelpcodeSchema
	for i, entry := range candidates {
		if i > 0 && candidates[i-1].stem == entry.stem {
			continue
		}
		if !utf8.ValidString(entry.stem) {
			continue
		}
		schema := "custom/" + entry.stem
		if !IsCustomSchema(schema) {
			continue
		}
		name, nameEn := sectionsInputReadDisplayNames(pathtrust.Join(directory, entry.name))
		schemas = append(schemas, CustomHelpcodeSchema{Schema: schema, FileStem: entry.stem, Name: name, NameEn: nameEn})
	}
	return schemas
}

// ListCustomHelpcodeSchemasIn is list_custom_helpcode_schemas_in (helpcode.rs:92-113): the tables of the user directory (helpcodes/custom of the state root) and of the resource set together, sorted by stem; for a stem in both, the user directory's, the order in which the Engine reads them (msime_engine::load_helpcode_keymap_in). A userRoot that is empty or not absolute lists the resource set only.
func ListCustomHelpcodeSchemasIn(resources, userRoot string) []CustomHelpcodeSchema {
	var schemas []CustomHelpcodeSchema
	if userRoot != "" && pathtrust.IsAbs(userRoot) {
		schemas = ListCustomHelpcodeSchemas(userRoot)
	}
	for _, schema := range ListCustomHelpcodeSchemas(resources) {
		listed := false
		for _, existing := range schemas {
			if existing.FileStem == schema.FileStem {
				listed = true
				break
			}
		}
		if !listed {
			schemas = append(schemas, schema)
		}
	}
	sort.SliceStable(schemas, func(i, j int) bool { return schemas[i].FileStem < schemas[j].FileStem })
	return schemas
}

// AdoptCustomHelpcodes is adopt_custom_helpcodes (helpcode.rs:115-142): it copies the custom tables of the resource sets in sources into userRoot/helpcodes/custom and returns how many it copied. A resource set is replaced whole on upgrade or dictionary update, so a table kept there would vanish and leave the preference's custom/<stem> pointing at nothing. A stem the user directory already has is left alone and the source is never removed; only tables that ListCustomHelpcodeSchemas lists and that hold at most 1 MiB are copied, as lowercase .txt, published without replacing anything, so concurrent adopters land one copy. A table that fails to read or write is just not counted. userRoot and every source must be absolute; a source that is userRoot is skipped.
func AdoptCustomHelpcodes(userRoot string, sources []string) int {
	if !pathtrust.IsAbs(userRoot) {
		return 0
	}
	destination := CustomHelpcodeDirectory(userRoot)
	adopted := 0
	for _, source := range sources {
		if !pathtrust.IsAbs(source) || pathtrust.Same(source, userRoot) {
			continue
		}
		for _, schema := range ListCustomHelpcodeSchemas(source) {
			if _, ok := CustomHelpcodePath(userRoot, schema.Schema); ok {
				continue
			}
			path, ok := CustomHelpcodePath(source, schema.Schema)
			if !ok {
				continue
			}
			contents, ok := sectionsInputReadHelpcodeTable(path)
			if !ok {
				continue
			}
			if sectionsInputCopyHelpcodeTable(destination, schema.FileStem, contents) {
				adopted++
			}
		}
	}
	return adopted
}

// sectionsInputCopyHelpcodeTable is copy_table: it creates the directory (refusing one that is not a real directory) and publishes stem.txt through a 0600 temporary file, synced, without replacing an existing file. The temporary name is core/base/storage's (.msime-private-<pid>-<n>) where Rust's tempfile uses .adopt-<random>; both start with a dot and never outlive the call.
func sectionsInputCopyHelpcodeTable(directory, stem string, contents []byte) bool {
	created, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !created {
		return false
	}
	opened, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return false
	}
	defer opened.Close()
	written, err := opened.WriteFileNoClobber(stem+".txt", contents)
	return err == nil && written
}

// sectionsInputReadHelpcodeTable is read_table: the file opened through its private parent directory and read up to 1 MiB.
func sectionsInputReadHelpcodeTable(path string) ([]byte, bool) {
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	contents, err := boundedio.ReadBounded(file, sectionsInputMaxHelpcodeBytes)
	if err != nil {
		return nil, false
	}
	return contents, true
}

// sectionsInputReadDisplayNames is read_display_names: the display names of a readable UTF-8 table, empty otherwise.
func sectionsInputReadDisplayNames(path string) (string, string) {
	contents, ok := sectionsInputReadHelpcodeTable(path)
	if !ok || !utf8.Valid(contents) {
		return "", ""
	}
	return HelpcodeDisplayNames(string(contents))
}

// HelpcodeDisplayNames is display_names (helpcode.rs:178-213): the "# name:" and "# name_en:" values (the colon may be full-width, the key ASCII case-insensitive) of the comment lines before the first line that is neither empty nor a comment, the last one of each winning; empty when missing. A leading BOM, trailing carriage returns and surrounding spaces and tabs are not part of a name.
func HelpcodeDisplayNames(text string) (string, string) {
	var name, nameEn string
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		// str::lines yields no empty line after a final newline (and none at all for empty text).
		lines = lines[:len(lines)-1]
	}
	for index, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		if index == 0 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		line = strings.Trim(line, " \t")
		if line == "" {
			continue
		}
		comment, ok := strings.CutPrefix(line, "#")
		if !ok {
			break
		}
		comment = strings.Trim(comment, " \t")
		key, value, found := strings.Cut(comment, ":")
		if !found {
			key, value, found = strings.Cut(comment, "：")
		}
		if !found {
			key, value = "", ""
		}
		key, value = strings.Trim(key, " \t"), strings.Trim(value, " \t")
		switch sectionsInputASCIILower(key) {
		case "name":
			name = value
		case "name_en":
			nameEn = value
		}
	}
	return name, nameEn
}
