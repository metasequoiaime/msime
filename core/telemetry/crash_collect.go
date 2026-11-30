package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"uuid"
)

const (
	maxCrashRecordBytes       = 64 * 1024
	maxCrashRecordsPerStart   = 8
	maxQueuedEvents           = 64
	maxOpenSessions           = 16
	maxCrashedProcesses       = 16
	maxReceivedCrashes        = 128
	staleUnreadableCrashAfter = 7 * 24 * time.Hour
	maxCrashMessageCharacters = 1000
	maxCrashStackCharacters   = 16_000
	maxCrashStackBytes        = 12 * 1024
)

func (context crashContext) valid() bool {
	return validPlatform(context.Platform) && validSingleLine(context.Version, 1, 64) &&
		validCrashToken(context.Version) && validCrashToken(context.Revision) &&
		validCrashToken(context.Run) && validCrashToken(context.Attempt) &&
		validCrashToken(context.Arch) && validCrashToken(context.Component) &&
		context.Arch != "" && context.Component != "" &&
		(context.ConsentEpoch == nil || validConsentEpoch(*context.ConsentEpoch))
}

func validCrashToken(value string) bool {
	if len(value) > 64 {
		return false
	}
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9' || character == '.' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func parseCrashContext(header string) (crashContext, bool) {
	if len(header) > 1024 || !strings.HasPrefix(header, crashRecordPrefix) {
		return crashContext{}, false
	}
	var context crashContext
	if sjson.Unmarshal([]byte(strings.TrimSuffix(header[len(crashRecordPrefix):], "\n")), &context) != nil || !context.valid() {
		return crashContext{}, false
	}
	return context, true
}

func (context crashContext) message(summary string) string {
	public := context
	public.ConsentEpoch = nil
	metadata := "\n[msime-crash-v1] " + string(mustJSON(public))
	available := maxCrashMessageCharacters - utf8.RuneCountInString(metadata)
	if available < 0 {
		available = 0
	}
	return string([]rune(summary)[:minInt(available, utf8.RuneCountInString(summary))]) + metadata
}

func collectCrashRecords(directory *storage.Directory, request BeginRequest, state *state, installID string, queue *[]telemetryEvent) (collectedCrashRecords, error) {
	names, err := directory.ReadNames()
	if err != nil {
		return collectedCrashRecords{}, ErrStorage
	}
	sort.Strings(names)
	collected := collectedCrashRecords{}
	acceptsLegacy := request.ConsentEpoch == "" || state.LegacyRecordsEpoch != nil && *state.LegacyRecordsEpoch == request.ConsentEpoch
	for _, name := range names {
		if collected.crashes >= maxCrashRecordsPerStart {
			break
		}
		if filepath.Ext(name) != ".crash" {
			continue
		}
		contents, stale, ok := readCrashRecord(directory, name)
		if !ok {
			if stale {
				collected.records = append(collected.records, name)
			}
			continue
		}
		event, stem, sessionIndex, status := crashEvent(contents, name, request, state.OpenSessions, installID, request.ConsentEpoch, acceptsLegacy)
		if status == crashRecordRevoked {
			collected.records = append(collected.records, name)
			continue
		}
		if status != crashRecordValid {
			if staleCrashRecord(directory, name) {
				collected.records = append(collected.records, name)
			}
			continue
		}
		receipt := crashReceiptID(stem)
		if containsString(state.ReceivedCrashes, receipt) {
			collected.records = append(collected.records, name)
			continue
		}
		needed := 0
		if !queueContains(queue, event.ID) {
			needed++
		}
		if sessionIndex >= 0 && !queueContains(queue, "session-"+stem) {
			needed++
		}
		if !queueCanAccept(*queue, needed) {
			break
		}
		if sessionIndex >= 0 {
			session := state.OpenSessions[sessionIndex]
			state.OpenSessions = append(state.OpenSessions[:sessionIndex], state.OpenSessions[sessionIndex+1:]...)
			collected.sessions = append(collected.sessions, session.ID)
			if session.PID != nil {
				state.CrashedProcesses = removeUint32(state.CrashedProcesses, *session.PID)
				state.CrashedProcesses = append(state.CrashedProcesses, *session.PID)
			}
			pushEvent(queue, telemetryEvent{ID: "session-" + session.ID, Kind: "session_crash", Platform: session.Platform, Version: session.Version, InstallID: installID})
			collected.sessionCrashed = true
		}
		pushEvent(queue, event)
		state.ReceivedCrashes = append(state.ReceivedCrashes, receipt)
		if len(state.ReceivedCrashes) > maxReceivedCrashes {
			state.ReceivedCrashes = state.ReceivedCrashes[len(state.ReceivedCrashes)-maxReceivedCrashes:]
		}
		collected.crashes++
		collected.records = append(collected.records, name)
	}
	if len(state.CrashedProcesses) > maxCrashedProcesses {
		state.CrashedProcesses = state.CrashedProcesses[len(state.CrashedProcesses)-maxCrashedProcesses:]
	}
	return collected, nil
}

type collectedCrashRecords struct {
	records        []string
	sessions       []string
	crashes        int
	sessionCrashed bool
}

func readCrashRecord(directory *storage.Directory, name string) ([]byte, bool, bool) {
	file, err := directory.OpenFile(name)
	if err != nil {
		return nil, false, false
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, maxCrashRecordBytes, func() error { return errors.New("crash record too large") })
	if err != nil || len(data) == 0 {
		return nil, staleFile(file), false
	}
	return data, false, true
}

func staleFile(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && time.Since(info.ModTime()) > staleUnreadableCrashAfter
}

func staleCrashRecord(directory *storage.Directory, name string) bool {
	file, err := directory.OpenFile(name)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	return err == nil && time.Since(info.ModTime()) > staleUnreadableCrashAfter
}

type crashRecordStatus uint8

const (
	crashRecordUnavailable crashRecordStatus = iota
	crashRecordRevoked
	crashRecordValid
)

func crashEvent(contents []byte, name string, request BeginRequest, sessions []telemetrySession, installID, consentEpoch string, acceptsLegacy bool) (telemetryEvent, string, int, crashRecordStatus) {
	text := string(contents)
	var context *crashContext
	if strings.HasPrefix(text, crashRecordPrefix) {
		header, rest, found := strings.Cut(text, "\n")
		if !found {
			return telemetryEvent{}, "", -1, crashRecordUnavailable
		}
		parsed, ok := parseCrashContext(header)
		if !ok {
			return telemetryEvent{}, "", -1, crashRecordUnavailable
		}
		context = &parsed
		text = rest
	}
	message, stack, _ := strings.Cut(text, "\n")
	message = cleanCrashMessage(message)
	if strings.TrimSpace(message) == "" {
		message = "unknown crash"
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	sessionIndex := -1
	for index, session := range sessions {
		if session.ID == stem {
			sessionIndex = index
			if context == nil {
				var sessionContext crashContext
				if sjson.Unmarshal(session.Context, &sessionContext) == nil && sessionContext.valid() {
					context = &sessionContext
				}
			}
			break
		}
	}
	if context != nil && consentEpoch != "" && (context.ConsentEpoch == nil || *context.ConsentEpoch != consentEpoch) {
		if !acceptsLegacy || context.ConsentEpoch != nil {
			return telemetryEvent{}, "", -1, crashRecordRevoked
		}
	}
	platform, version := request.Platform, request.Version
	if context != nil {
		platform, version = context.Platform, context.Version
	} else if sessionIndex >= 0 {
		platform, version = sessions[sessionIndex].Platform, sessions[sessionIndex].Version
	}
	if context != nil {
		message = context.message(message)
	}
	idStem := stem
	if _, err := uuid.Parse(stem); err != nil {
		hash := sha256.Sum256([]byte(stem))
		idStem = hex.EncodeToString(hash[:])
	}
	event := telemetryEvent{ID: "crash-" + idStem, Kind: "crash", Platform: platform, Version: version, Message: message, Stack: cleanCrashStack(stack), InstallID: installID}
	if !validCrashEvent(event) {
		return telemetryEvent{}, "", -1, crashRecordUnavailable
	}
	return event, stem, sessionIndex, crashRecordValid
}

func validCrashEvent(event telemetryEvent) bool {
	return validSingleLine(event.ID, 16, 128) && validPlatform(event.Platform) && validSingleLine(event.Version, 1, 64) && strings.TrimSpace(event.Message) != ""
}

func queueContains(queue *[]telemetryEvent, id string) bool {
	for _, event := range *queue {
		if event.ID == id {
			return true
		}
	}
	return false
}

func queueCanAccept(queue []telemetryEvent, needed int) bool {
	available := maxQueuedEvents - len(queue)
	for _, event := range queue {
		if event.Kind != "crash" && event.Kind != "session_crash" {
			available++
		}
	}
	return needed <= available
}

func allCrashEvents(queue []telemetryEvent) bool {
	for _, event := range queue {
		if event.Kind != "crash" && event.Kind != "session_crash" {
			return false
		}
	}
	return true
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// crashReceiptID 生成与 Rust 相同的崩溃记录 UUID 收据。收据会在
// telemetry-state.json 间共享，不能使用线上事件 id。
func crashReceiptID(stem string) string {
	if parsed, err := uuid.Parse(stem); err == nil {
		return parsed.String()
	}
	hash := sha256.Sum256([]byte(stem))
	var parsed uuid.UUID
	copy(parsed[:], hash[:16])
	return parsed.String()
}

func removeUint32(values []uint32, target uint32) []uint32 {
	result := values[:0]
	for _, value := range values {
		if value != target {
			result = append(result, value)
		}
	}
	return result
}

func cleanCrashText(value string) string {
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	return strings.Map(func(character rune) rune {
		if character < 32 && character != '\n' && character != '\t' {
			return -1
		}
		return character
	}, value)
}

func cleanCrashMessage(value string) string {
	lines := strings.Split(cleanCrashText(value), "\n")
	for index := range lines {
		lines[index] = stripCrashDirectories(lines[index])
	}
	return truncateRunes(strings.TrimSpace(strings.Join(lines, "\n")), maxCrashMessageCharacters)
}

func cleanCrashStack(value string) string {
	stack := ""
	characters := 0
	for _, line := range strings.Split(cleanCrashText(value), "\n") {
		line = strings.TrimRight(stripCrashDirectories(line), " \t")
		if line == "" {
			continue
		}
		separator := 0
		if stack != "" {
			separator = 1
		}
		lineCharacters := utf8.RuneCountInString(line)
		if len(stack)+separator+len(line) > maxCrashStackBytes || characters+separator+lineCharacters > maxCrashStackCharacters {
			if stack == "" {
				for _, character := range line {
					if len(stack)+utf8.RuneLen(character) > maxCrashStackBytes || characters+1 > maxCrashStackCharacters {
						break
					}
					stack += string(character)
					characters++
				}
			}
			break
		}
		if separator == 1 {
			stack += "\n"
		}
		stack += line
		characters += separator + lineCharacters
	}
	return stack
}

func stripCrashDirectories(line string) string {
	characters := []rune(line)
	starts := make([]int, 0)
	for index := range characters {
		if pathStartsAt(characters, index) {
			starts = append(starts, index)
		}
	}
	if len(starts) == 0 {
		return line
	}
	removed := make([]bool, len(characters))
	for position, start := range starts {
		end := len(characters)
		if position+1 < len(starts) {
			end = starts[position+1]
		}
		for index := end - 1; index >= start; index-- {
			if characters[index] == '/' || characters[index] == '\\' {
				for removedIndex := start; removedIndex <= index; removedIndex++ {
					removed[removedIndex] = true
				}
				break
			}
		}
	}
	var builder strings.Builder
	for index, character := range characters {
		if !removed[index] {
			builder.WriteRune(character)
		}
	}
	return builder.String()
}

func pathStartsAt(characters []rune, index int) bool {
	previous := rune(0)
	hasPrevious := index > 0
	if hasPrevious {
		previous = characters[index-1]
	}
	if hasPrevious && previous == ':' {
		if characters[index] != '/' && characters[index] != '\\' {
			return false
		}
		return !(index >= 2 && isASCIIAlpha(characters[index-2]) && pathStartsAt(characters, index-2))
	}
	if hasPrevious && !unicode.IsSpace(previous) && previous != '(' && previous != '[' && previous != '{' && previous != '<' && previous != '\'' && previous != '"' && previous != '=' && previous != ',' && previous != ';' {
		return false
	}
	next := func(offset int) (rune, bool) {
		position := index + offset
		if position >= len(characters) {
			return 0, false
		}
		return characters[position], true
	}
	switch character := characters[index]; {
	case character == '/' || character == '\\':
		return true
	case character == '~':
		nextCharacter, ok := next(1)
		return ok && (nextCharacter == '/' || nextCharacter == '\\')
	default:
		nextCharacter, hasNext := next(1)
		afterNext, hasAfterNext := next(2)
		return isASCIIAlpha(character) && hasNext && nextCharacter == ':' && hasAfterNext && (afterNext == '/' || afterNext == '\\')
	}
}

func isASCIIAlpha(character rune) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
}

func truncateRunes(value string, maximum int) string {
	runes := []rune(value)
	if len(runes) > maximum {
		return string(runes[:maximum])
	}
	return value
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
