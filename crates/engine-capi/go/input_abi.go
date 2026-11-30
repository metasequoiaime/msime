// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "unsafe"

// 以下类型逐字段镜像 ABI 1.2 的正式 C 头；输入的 struct_size 由绑定填写，借用字符串只在 owner worker 上拷贝。
type cKeyEvent struct {
	structSize, kind, codepoint, modifiers     uint32
	press, capsLock, contextBefore, geometryID uint32
	x, y                                       float32
}

type cInputResult struct {
	structSize, status                                                          uint32
	generation                                                                  uint64
	caret, selectedPosition, efficiencyRank, tailChars                          uint32
	soundCue, typingEffect, commitSource, commitScheme, commitLocalMode, answer uint32
	commit, commitCursorSuffix, preedit, diagnostic                             cStr
}

type cInputView struct {
	structSize, flags                                                                     uint32
	generation                                                                            uint64
	scheme, localMode, keyGrid, caretByte, preeditCaret                                   uint32
	conversionFocusStart, conversionFocusEnd                                              uint32
	page, pageSize, pageCount, candidateCount, highlighted                                uint32
	preedit, editingText, phrasePrefix, reading, displayReading, conversion               cStr
	caretEditPrefix, spellingSymbols, nineKeyReading, nineKeyStrokes, gridHelpcodeDisplay cStr
}

type cInputCandidate struct {
	structSize, flags                                     uint32
	generation                                            uint64
	row, seat, source, fixedPosition                      uint32
	text, code, annotation, translation, scriptAnnotation cStr
}

type cField struct{ structSize, op, traits uint32 }

// KeyEvent 是一次 ABI 1.2 按键；Kind 决定读取哪些字段。P1 的字符/触点种类只支持 ASCII，Codepoint 和 ContextBefore 仍按 Unicode 标量传递校验。
type KeyEvent struct {
	Kind          InputKeyKind
	Codepoint     rune
	Modifiers     uint32
	Press         uint32
	CapsLock      bool
	ContextBefore rune
	GeometryID    uint32
	X, Y          float32
}

func (k KeyEvent) c() cKeyEvent {
	var caps uint32
	if k.CapsLock {
		caps = 1
	}
	return cKeyEvent{
		structSize: uint32(unsafe.Sizeof(cKeyEvent{})),
		kind:       uint32(k.Kind), codepoint: uint32(k.Codepoint), modifiers: k.Modifiers,
		press: k.Press, capsLock: caps, contextBefore: uint32(k.ContextBefore), geometryID: k.GeometryID,
		x: k.X, y: k.Y,
	}
}

// InputResult 是输入派发的结果，Flags 镜像 C 的 status 位；所有字符串都已复制，不随下一次会话调用失效。
type InputResult struct {
	Flags                                              InputFlags
	Generation                                         uint64
	Caret, SelectedPosition, EfficiencyRank, TailChars uint32
	SoundCue, TypingEffect, CommitSource               uint32
	CommitScheme                                       Scheme
	CommitLocalMode                                    LocalMode
	Answer                                             uint32
	Commit, CommitCursorSuffix, Preedit, Diagnostic    string
}

func (r cInputResult) goValue() InputResult {
	return InputResult{
		Flags:              InputFlags(r.status),
		Generation:         r.generation,
		Caret:              r.caret,
		SelectedPosition:   r.selectedPosition,
		EfficiencyRank:     r.efficiencyRank,
		TailChars:          r.tailChars,
		SoundCue:           r.soundCue,
		TypingEffect:       r.typingEffect,
		CommitSource:       r.commitSource,
		CommitScheme:       Scheme(r.commitScheme),
		CommitLocalMode:    LocalMode(r.commitLocalMode),
		Answer:             r.answer,
		Commit:             r.commit.goString(),
		CommitCursorSuffix: r.commitCursorSuffix.goString(),
		Preedit:            r.preedit.goString(),
		Diagnostic:         r.diagnostic.goString(),
	}
}

// InputView 是热路径视图的独立副本；Highlighted 为 NoRow 时没有高亮候选，Generation 原样交给候选和选择接口。
type InputView struct {
	Flags                                                                                 InputViewFlags
	Generation                                                                            uint64
	Scheme                                                                                Scheme
	LocalMode                                                                             LocalMode
	KeyGrid                                                                               KeyGrid
	CaretByte, PreeditCaret, ConversionFocusStart, ConversionFocusEnd                     uint32
	Page, PageSize, PageCount, CandidateCount, Highlighted                                uint32
	Preedit, EditingText, PhrasePrefix, Reading, DisplayReading, Conversion               string
	CaretEditPrefix, SpellingSymbols, NineKeyReading, NineKeyStrokes, GridHelpcodeDisplay string
}

func (v cInputView) goValue() InputView {
	return InputView{
		Flags:                InputViewFlags(v.flags),
		Generation:           v.generation,
		Scheme:               Scheme(v.scheme),
		LocalMode:            LocalMode(v.localMode),
		KeyGrid:              KeyGrid(v.keyGrid),
		CaretByte:            v.caretByte,
		PreeditCaret:         v.preeditCaret,
		ConversionFocusStart: v.conversionFocusStart,
		ConversionFocusEnd:   v.conversionFocusEnd,
		Page:                 v.page,
		PageSize:             v.pageSize,
		PageCount:            v.pageCount,
		CandidateCount:       v.candidateCount,
		Highlighted:          v.highlighted,
		Preedit:              v.preedit.goString(),
		EditingText:          v.editingText.goString(),
		PhrasePrefix:         v.phrasePrefix.goString(),
		Reading:              v.reading.goString(),
		DisplayReading:       v.displayReading.goString(),
		Conversion:           v.conversion.goString(),
		CaretEditPrefix:      v.caretEditPrefix.goString(),
		SpellingSymbols:      v.spellingSymbols.goString(),
		NineKeyReading:       v.nineKeyReading.goString(),
		NineKeyStrokes:       v.nineKeyStrokes.goString(),
		GridHelpcodeDisplay:  v.gridHelpcodeDisplay.goString(),
	}
}

// InputCandidate 是当前页候选的独立副本。Row 是页内行号，Seat 是 Select 所需的整代座位，两者不能互换。
type InputCandidate struct {
	Flags                                                 InputCandidateFlags
	Generation                                            uint64
	Row, Seat                                             uint32
	Source                                                Source
	FixedPosition                                         uint32
	Text, Code, Annotation, Translation, ScriptAnnotation string
}

func (c cInputCandidate) goValue() InputCandidate {
	return InputCandidate{
		Flags:            InputCandidateFlags(c.flags),
		Generation:       c.generation,
		Row:              c.row,
		Seat:             c.seat,
		Source:           Source(c.source),
		FixedPosition:    c.fixedPosition,
		Text:             c.text.goString(),
		Code:             c.code.goString(),
		Annotation:       c.annotation.goString(),
		Translation:      c.translation.goString(),
		ScriptAnnotation: c.scriptAnnotation.goString(),
	}
}

// Field 是焦点/激活/字段属性操作，只有 FocusTraits 读取 Traits。
type Field struct {
	Op     FocusOp
	Traits FieldTraits
}

func (f Field) c() cField {
	return cField{structSize: uint32(unsafe.Sizeof(cField{})), op: uint32(f.Op), traits: uint32(f.Traits)}
}
