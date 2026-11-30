package main

import (
	"encoding/base64"
	"fmt"
	"strings"

	"msime/core/dictionary/scel/sceltest"
)

// 第三方词库与导入家庭：`dictionary_collections` 的导入路径。覆盖每一种文本格式、换列重读、重复与坏行、
// 细胞词库的成功与十种拒绝形状，以及导入到已有集合、停用的集合、词已在别处启用的集合。每一步之后都读一次视图，
// 所以集合文件、索引和待发送队列的落盘结果也在比较之内。

func init() {
	register(family{
		name:    "dictionary_collections",
		goos:    []string{"darwin"},
		methods: func(string) []string { return []string{"dictionary_collections"} },
		sessions: func(string) []spec {
			return []spec{
				{run: dictionaryCollectionsImportFormats},
				{run: dictionaryCollectionsImportRejections},
				{run: dictionaryCollectionsImportIntoExisting},
				{run: dictionaryCollectionsImportSCEL},
				{run: dictionaryCollectionsImportSCELRejections},
				{run: dictionaryCollectionsImportDisabledTarget},
				{run: dictionaryCollectionsImportChecksBeforeTheDirectory},
			}
		},
	})
}

// dictionaryCollectionsOptions 是这份请求的 HostOptions：完整偏好用发布过的 macOS 文档，共享目录落在会话 HOME 的 state 下。
func dictionaryCollectionsOptions(s *session) map[string]any {
	return dictionarySnapshotOptions(s, s.path("state"))
}

func dictionaryCollectionsRequest(options, action map[string]any) map[string]any {
	return map[string]any{"options": options, "action": action}
}

// dictionaryCollectionsImport 是一次文本或细胞词库导入。
func dictionaryCollectionsImport(name, format string, text *string, bytesBase64 *string) map[string]any {
	action := map[string]any{"operation": "import", "name": name, "kind": "pinyin", "format": format}
	if text != nil {
		action["text"] = *text
	}
	if bytesBase64 != nil {
		action["bytes_base64"] = *bytesBase64
	}
	return action
}

// dictionaryCollectionsID 取出导入或新建之后视图里最后一个集合的 id。
func dictionaryCollectionsID(s *session, a answer) *string {
	var view struct {
		Collections []struct {
			ID string `json:"id"`
		} `json:"collections"`
	}
	if decodeValue(a, &view) != nil || len(view.Collections) == 0 {
		s.fail(fmt.Errorf("dictionary_collections: no collection in %s", clip(a.raw)))
		return nil
	}
	id := view.Collections[len(view.Collections)-1].ID
	return &id
}

// dictionaryCollectionsImportFormats 让每种文本格式都成功一次：标准列序、换列重读、Windows 列序、Rime 头、
// 按文本认出的 Gboard、带权重的行，以及开头的 BOM。
func dictionaryCollectionsImportFormats(s *session) {
	options := dictionaryCollectionsOptions(s)
	text := func(value string) *string { return &value }
	importText := func(name, format, content string) {
		s.call("dictionary_collections", dictionaryCollectionsRequest(options, dictionaryCollectionsImport(name, format, text(content), nil)))
	}
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "load"}))
	importText("标准词库", "standard", "你好\tni'hao\t100\n世界\tshi'jie\n")
	// 列序反了：按要求的标准列序一条也读不出，换另一种顺序重读并标出 swapped。
	importText("txt 词库", "txt", "ni'hao\t你好\n")
	importText("Windows 词库", "windows", "ni'hao\t你好\t5\n")
	importText("Rime 词库", "rime", "# Rime 头\n---\nname: synthetic\nversion: \"1\"\n...\n你好\tni hao\n")
	// 标准格式的文本里带着 Gboard 头，解析器按整份文本换成 Gboard 的列序。
	importText("Gboard 词库", "standard", "# Gboard Dictionary version:1\nni'hao\t你好\tzh-CN\n")
	importText("BOM 词库", "standard", "\ufeff你好\tni'hao\n")
	// 同一份文件里重复的词算重复，bad weight 的行算失败。
	importText("重复与坏行", "standard", "你好\tni'hao\n你好\tni'hao\n世界\tshi'jie\t-1\n")
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "load"}))
}

// dictionaryCollectionsImportRejections 是文本导入的拒绝形状：空文本、只有控制字符、只有注释、
// 未知格式、大写格式、既不给自己也不给文本、给了字节、细胞词库只给文本。
func dictionaryCollectionsImportRejections(s *session) {
	options := dictionaryCollectionsOptions(s)
	text := func(value string) *string { return &value }
	bytes := func(value string) *string { return &value }
	call := func(action map[string]any) {
		s.call("dictionary_collections", dictionaryCollectionsRequest(options, action))
	}
	call(dictionaryCollectionsImport("空文本", "standard", text(""), nil))
	call(dictionaryCollectionsImport("空串文本", "txt", text(""), nil))
	call(dictionaryCollectionsImport("控制字符", "standard", text("你好\x01ni'hao\n"), nil))
	call(dictionaryCollectionsImport("只有注释", "standard", text("# 只有注释\n"), nil))
	call(dictionaryCollectionsImport("未知格式", "bogus", text("你好\tni'hao\n"), nil))
	call(dictionaryCollectionsImport("大写格式", "TXT", text("你好\tni'hao\n"), nil))
	call(dictionaryCollectionsImport("没有文本", "standard", nil, nil))
	call(dictionaryCollectionsImport("标准格式带字节", "standard", text("你好\tni'hao\n"), bytes("QQ==")))
	call(dictionaryCollectionsImport("细胞词库只给文本", "scel", text("你好\tni'hao\n"), nil))
	// 缺 format 或 kind、空 id、内建 id 都是请求形状问题。
	call(map[string]any{"operation": "import", "name": "缺格式", "kind": "pinyin", "text": "你好\tni'hao\n"})
	call(map[string]any{"operation": "import", "name": "缺种类", "format": "standard", "text": "你好\tni'hao\n"})
	call(map[string]any{"operation": "import", "id": "", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n"})
	call(map[string]any{"operation": "import", "id": "builtin:dictionary", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n"})
	call(map[string]any{"operation": "import", "name": "一个多出来的成员", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n", "extra": 1})
	// 汉字导入要 Engine 的读音表，Go 把它整条交回 Rust；两边都必须给出同一个答复。
	call(dictionaryCollectionsImport("汉字词库", "hans", text("你好\n"), nil))
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "load"}))
}

// dictionaryCollectionsImportIntoExisting 先由导入新建一个集合，再往它里面导入：重复、新词、
// 只有注释、找不到的 id、种类不符，最后读一次视图。
func dictionaryCollectionsImportIntoExisting(s *session) {
	options := dictionaryCollectionsOptions(s)
	text := func(value string) *string { return &value }
	first := s.call("dictionary_collections", dictionaryCollectionsRequest(options, dictionaryCollectionsImport("累加词库", "standard", text("你好\tni'hao\n"), nil)))
	id := dictionaryCollectionsID(s, first)
	if id == nil {
		return
	}
	importInto := func(content string) {
		s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
			"operation": "import", "id": *id, "name": "被忽略的名字", "kind": "pinyin", "format": "standard", "text": content,
		}))
	}
	// 已有的词算重复。
	importInto("你好\tni'hao\n")
	// 新词加上文件里的重复。
	importInto("世界\tshi'jie\n世界\tshi'jie\n")
	// 只有注释：已有集合也不接受空导入。
	importInto("# 什么也没有\n")
	// 同一批词再导一次，全部是重复。
	importInto("你好\tni'hao\n世界\tshi'jie\n")
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
		"operation": "import", "id": "55555555-5555-4555-8555-555555555555", "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n",
	}))
	// 同名的集合并未要求同一种词库，种类不符时整次导入被拒。
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
		"operation": "import", "id": *id, "kind": "wubi", "format": "standard", "text": "你\tni\n",
	}))
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "load"}))
}

// dictionaryCollectionsImportSCEL 是细胞词库的成功路径：新建集合、导入已有集合、重复导入。
func dictionaryCollectionsImportSCEL(s *session) {
	options := dictionaryCollectionsOptions(s)
	bytes := func(value string) *string { return &value }
	encoded := sceltest.Base64([]sceltest.Group{
		{Reading: []string{"ni", "hao"}, Words: []string{"你好", "妮好"}},
		{Reading: []string{"shi", "jie"}, Words: []string{"世界"}},
	})
	first := s.call("dictionary_collections", dictionaryCollectionsRequest(options, dictionaryCollectionsImport("细胞词库", "scel", nil, bytes(encoded))))
	id := dictionaryCollectionsID(s, first)
	if id == nil {
		return
	}
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
		"operation": "import", "id": *id, "kind": "pinyin", "format": "scel",
		"bytes_base64": sceltest.Base64([]sceltest.Group{{Reading: []string{"kuai", "le"}, Words: []string{"快乐"}}}),
	}))
	// 再加一遍同一份文件里的词，全部是重复。
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
		"operation": "import", "id": *id, "kind": "pinyin", "format": "scel",
		"bytes_base64": sceltest.Base64([]sceltest.Group{{Reading: []string{"kuai", "le"}, Words: []string{"快乐"}}}),
	}))
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "load"}))
}

// dictionaryCollectionsImportSCELRejections 是细胞词库的拒绝形状：拼音以外、同时带文本、空字节、
// 非法 base64、不是细胞词库、截断、空文件、读不出读音的行。
func dictionaryCollectionsImportSCELRejections(s *session) {
	options := dictionaryCollectionsOptions(s)
	bytes := func(value string) *string { return &value }
	text := func(value string) *string { return &value }
	call := func(action map[string]any) {
		s.call("dictionary_collections", dictionaryCollectionsRequest(options, action))
	}
	call(map[string]any{"operation": "import", "name": "五笔", "kind": "wubi", "format": "scel",
		"bytes_base64": sceltest.Base64([]sceltest.Group{{Reading: []string{"ni"}, Words: []string{"你"}}})})
	call(map[string]any{"operation": "import", "name": "未知种类", "kind": "bogus", "format": "scel",
		"bytes_base64": sceltest.Base64([]sceltest.Group{{Reading: []string{"ni"}, Words: []string{"你"}}})})
	call(dictionaryCollectionsImport("同时带文本", "scel", text("你好\tni'hao\n"), bytes("QQ==")))
	call(dictionaryCollectionsImport("空字节", "scel", nil, bytes("")))
	call(dictionaryCollectionsImport("非法 base64", "scel", nil, bytes("不是 base64!")))
	call(dictionaryCollectionsImport("不是细胞词库", "scel", nil, bytes(base64.StdEncoding.EncodeToString([]byte("ABC")))))
	truncated := sceltest.Build([]sceltest.Group{{Reading: []string{"ni"}, Words: []string{"你"}}})
	call(dictionaryCollectionsImport("截断", "scel", nil, bytes(base64.StdEncoding.EncodeToString(truncated[:len(truncated)-3]))))
	call(dictionaryCollectionsImport("空细胞词库", "scel", nil, bytes(base64.StdEncoding.EncodeToString(sceltest.Empty()))))
	unreadable := sceltest.Base64([]sceltest.Group{{Reading: []string{"?", "jie"}, Words: []string{"越界"}}})
	call(dictionaryCollectionsImport("读不出读音", "scel", nil, bytes(unreadable)))
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "load"}))
}

// dictionaryCollectionsImportDisabledTarget 覆盖停用的集合与已在别处启用的词：停用的集合照样收下词条但不排待发送队列，
// 已在另一个启用集合里的词也不再排。
func dictionaryCollectionsImportDisabledTarget(s *session) {
	options := dictionaryCollectionsOptions(s)
	text := func(value string) *string { return &value }
	created, err := dictionaryCollections2(s, options)
	if err != nil {
		s.fail(err)
		return
	}
	firstID, secondID := created[0], created[1]
	// 第一个集合先停用，再往里面导入：词条入集合，不排进待发送队列。
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
		"operation": "set_enabled", "id": firstID, "enabled": false,
	}))
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
		"operation": "import", "id": firstID, "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n",
	}))
	// 第二个集合启用着，导入同一批词：第一个集合停用了，不算「已在启用集合里」，所以照常排队。
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{
		"operation": "import", "id": secondID, "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n",
	}))
	// 第三个集合启用着，导入同一批词：第二个集合已经启用且已有这些词，所以只入集合、不再排队。
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, dictionaryCollectionsImport("第三个", "txt", text("你好\tni'hao\n"), nil)))
	s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "load"}))
}

// dictionaryCollections2 用两个 create 造出两个空集合，返回它们的 id。
func dictionaryCollections2(s *session, options map[string]any) ([2]string, error) {
	var ids [2]string
	for i, name := range []string{"集合一", "集合二"} {
		a := s.call("dictionary_collections", dictionaryCollectionsRequest(options, map[string]any{"operation": "create", "name": name, "kind": "pinyin"}))
		created := dictionaryCollectionsID(s, a)
		if created == nil {
			return ids, fmt.Errorf("create %s failed", name)
		}
		ids[i] = *created
	}
	return ids, nil
}

// dictionaryCollectionsImportChecksBeforeTheDirectory 让名称与 id 的问题先于文本出现：名称无效时即使文本为空也报名称错，
// 而且共享目录下不会先建出集合目录。
func dictionaryCollectionsImportChecksBeforeTheDirectory(s *session) {
	options := dictionaryCollectionsOptions(s)
	text := func(value string) *string { return &value }
	call := func(action map[string]any) {
		s.call("dictionary_collections", dictionaryCollectionsRequest(options, action))
	}
	call(dictionaryCollectionsImport(" ", "standard", text(""), nil))
	call(map[string]any{"operation": "import", "name": strings.Repeat("长", 65), "kind": "pinyin", "format": "standard", "text": "你好\tni'hao\n"})
	call(dictionaryCollectionsImport("正常名字", "standard", text("你好\tni'hao\n"), nil))
}
