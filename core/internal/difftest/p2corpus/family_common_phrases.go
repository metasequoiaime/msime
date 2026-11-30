package main

import "strings"

// 常用语家庭：偏好目录下的 `CommonPhrases.json` 无编码常用语存储。种子文档里两条常用语（一条带备注和分类，一条来自短语包）、一个已安装的短语包和一个分类，所以 load、编辑动作、分类动作和 import_categories 都在真实的文件上读写。add 自己生成 id，它在录制里和其他 uuid 一样归一化，返回的 id 用来接着 replace 和 remove。损坏和超大的文档来自下面各自的种子，最后一个会话只发注册和每种动作形状都拒绝的参数。

const (
	commonPhrasesSampleCategory = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	commonPhrasesSamplePack     = "33333333-3333-4333-8333-333333333333"
	commonPhrasesFirstPhrase    = "11111111-1111-4111-8111-111111111111"
	commonPhrasesSecondPhrase   = "22222222-2222-4222-8222-222222222222"
	commonPhrasesPackResource   = "44444444-4444-4444-8444-444444444444"
)

func init() {
	register(family{
		name:    "common_phrases",
		goos:    []string{"darwin"},
		methods: func(string) []string { return []string{"common_phrases"} },
		sessions: func(string) []spec {
			return []spec{{setup: commonPhrasesSeed, run: commonPhrasesCalls}, {setup: commonPhrasesBrokenSeed, run: commonPhrasesLoadOnly}, {setup: commonPhrasesOversizedSeed, run: commonPhrasesLoadOnly}, {run: commonPhrasesInvalid}}
		},
	})
}

// commonPhrasesDocument is the seeded file, written the way the Rust writer lays it out.
func commonPhrasesDocument() []byte {
	return mustJSON(map[string]any{
		"phrases": []any{
			map[string]any{"id": commonPhrasesFirstPhrase, "text": "第一行\n第二行", "note": "备注", "category": commonPhrasesSampleCategory, "pack": nil},
			map[string]any{"id": commonPhrasesSecondPhrase, "text": "来自短语包的一句", "pack": commonPhrasesSamplePack},
		},
		"packs":             []any{map[string]any{"id": commonPhrasesSamplePack, "name": "示例包", "revision": 2}},
		"categories":        []any{map[string]any{"id": commonPhrasesSampleCategory, "name": "工作任务"}},
		"expanded_category": commonPhrasesSampleCategory,
	})
}

func commonPhrasesSeed(sb *sandbox) error {
	return sb.write("state/CommonPhrases.json", commonPhrasesDocument(), 0o600)
}

func commonPhrasesBrokenSeed(sb *sandbox) error {
	return sb.write("state/CommonPhrases.json", []byte("{broken"), 0o600)
}

// commonPhrasesOversizedSeed writes a document past the 2 MiB file limit with a phrase whose text is over every per-phrase limit: the size is refused before the text is read.
func commonPhrasesOversizedSeed(sb *sandbox) error {
	return sb.write("state/CommonPhrases.json", []byte(`{"phrases":[{"id":"`+commonPhrasesFirstPhrase+`","text":"`+strings.Repeat("长", 700_000)+`","pack":null}],"packs":[]}`), 0o600)
}

// commonPhrasesPack returns a phrase pack the request takes, with the phrases given; a fresh resource id, or the seeded one when id is empty.
func commonPhrasesPack(id string, phrases []any) map[string]any {
	if id == "" {
		id = commonPhrasesPackResource
	}
	return map[string]any{
		"id": id, "kind": "phrase", "name": "示例短语包", "description": "合成数据的短语包", "author": "测试",
		"content":  map[string]any{"phrases": phrases},
		"revision": 3, "saves": 12, "saved": false, "owned": false,
		"rating_count": 2, "rating_average": 4.5, "my_rating": 1,
	}
}

func commonPhrasesLoadOnly(s *session) {
	s.call("common_phrases", map[string]any{"directory": s.state, "action": map[string]any{"operation": "load"}})
	s.call("common_phrases", map[string]any{"directory": s.state, "action": map[string]any{"operation": "add", "text": "写不进损坏文件的正文"}})
}

func commonPhrasesCalls(s *session) {
	directory := s.state
	act := func(action map[string]any) answer {
		return s.call("common_phrases", map[string]any{"directory": directory, "action": action})
	}
	act(map[string]any{"operation": "load"})
	added := act(map[string]any{"operation": "add", "text": "新加的一行\n和第二行", "note": "刚加的"})
	var document struct {
		Phrases []struct {
			ID string `json:"id"`
		} `json:"phrases"`
	}
	if err := decodeValue(added, &document); err != nil || len(document.Phrases) == 0 {
		s.fail(errNoValue)
		return
	}
	newID := document.Phrases[len(document.Phrases)-1].ID
	act(map[string]any{"operation": "add", "text": "新加的一行\n和第二行"})
	act(map[string]any{"operation": "add", "text": strings.Repeat("长", 1001)})
	act(map[string]any{"operation": "add", "text": ""})
	act(map[string]any{"operation": "add", "text": "只带正文"})
	act(map[string]any{"operation": "replace", "id": commonPhrasesFirstPhrase, "text": "改过的第一行"})
	act(map[string]any{"operation": "replace", "id": commonPhrasesFirstPhrase, "text": "清掉备注", "note": ""})
	act(map[string]any{"operation": "replace", "id": newID, "text": "改过的新条目", "note": "还是备注"})
	act(map[string]any{"operation": "replace", "id": "55555555-5555-4555-8555-555555555555", "text": "没有这一条"})
	act(map[string]any{"operation": "move", "id": commonPhrasesSecondPhrase, "index": 0})
	act(map[string]any{"operation": "move", "id": newID, "index": 99})
	act(map[string]any{"operation": "remove", "id": newID})
	act(map[string]any{"operation": "remove", "id": newID})
	act(map[string]any{"operation": "add_category", "name": "第二个分类"})
	act(map[string]any{"operation": "add_category", "name": "  "})
	act(map[string]any{"operation": "add_category", "name": "全部"})
	act(map[string]any{"operation": "rename_category", "id": commonPhrasesSampleCategory, "name": "改名的分类"})
	act(map[string]any{"operation": "categorize", "id": commonPhrasesSecondPhrase, "category": commonPhrasesSampleCategory})
	act(map[string]any{"operation": "categorize", "id": commonPhrasesSecondPhrase, "category": nil})
	act(map[string]any{"operation": "set_expanded_category", "category": ""})
	act(map[string]any{"operation": "set_expanded_category", "category": commonPhrasesSampleCategory})
	act(map[string]any{"operation": "set_expanded_category", "category": "没有这个分类"})
	act(map[string]any{"operation": "remove_category", "id": commonPhrasesSampleCategory})
	act(map[string]any{"operation": "remove_category", "id": commonPhrasesSampleCategory})
	load := act(map[string]any{"operation": "load"})
	var loaded struct {
		Phrases []struct {
			ID string `json:"id"`
		} `json:"phrases"`
	}
	if err := decodeValue(load, &loaded); err != nil {
		s.fail(errNoValue)
		return
	}
	var present []string
	for _, phrase := range loaded.Phrases {
		present = append(present, phrase.ID)
	}
	act(map[string]any{"operation": "import_categories",
		"categories":        []any{map[string]any{"id": commonPhrasesSampleCategory, "name": "导入的分类", "texts": []string{"来自短语包的一句"}}},
		"expanded_category": "all", "phrase_ids": present})
	act(map[string]any{"operation": "import_categories", "categories": []any{}, "expanded_category": "", "phrase_ids": []string{}})
	act(map[string]any{"operation": "install_pack", "resource": commonPhrasesPack("", []any{
		map[string]any{"text": "短语包的第一句\n第二行", "group": "问候"},
		map[string]any{"text": "短语包的第二句"},
		map[string]any{"text": strings.Repeat("长", 1001)},
	})})
	act(map[string]any{"operation": "install_pack", "resource": commonPhrasesPack("", nil)})
	act(map[string]any{"operation": "install_pack", "resource": commonPhrasesPack(commonPhrasesPackResource, []any{map[string]any{"text": "同一版本的另一份"}})})
	act(map[string]any{"operation": "remove_pack", "id": commonPhrasesSamplePack})
	act(map[string]any{"operation": "remove_pack", "id": commonPhrasesSamplePack})
	act(map[string]any{"operation": "load"})
	act(map[string]any{"operation": "load", "text": "这个动作不带正文"})
}

func commonPhrasesInvalid(s *session) {
	s.invalid("common_phrases")
	for _, params := range []any{
		map[string]any{"directory": "relative", "action": map[string]any{"operation": "load"}},
		map[string]any{"directory": "", "action": map[string]any{"operation": "load"}},
		map[string]any{"directory": "/x", "action": map[string]any{}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": ""}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "unknown"}},
		map[string]any{"directory": "/x"},
		map[string]any{"action": map[string]any{"operation": "load"}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "load", "extra": 1}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "remove"}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "remove", "id": "not-a-uuid"}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "move", "id": commonPhrasesFirstPhrase, "index": -1}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "add"}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "install_pack"}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "install_pack", "resource": commonPhrasesPack(commonPhrasesPackResource, nil)}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "import_categories", "categories": []any{}, "expanded_category": "all"}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "categorize", "id": commonPhrasesFirstPhrase}},
		[]any{map[string]any{"directory": "/x"}},
		"x",
		// 动作里多余的成员被 Rust 接受（serde 的 deny_unknown_fields 在内部标记的枚举上不生效），所以它们在到达文件锁之后才报 IO。
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "load", "extra": 1}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "add", "text": "多余成员", "extra": 1}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "remove", "id": commonPhrasesFirstPhrase, "extra": 1}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "install_pack", "resource": commonPhrasesPack("", []any{map[string]any{"text": "带多余成员的包"}}), "extra": 1}},
		// 请求顶层的多余成员仍然被拒绝（CommonPhrasesRequest 带 deny_unknown_fields）。
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "load"}, "extra": 1},
		// 备份里的分类条目带多余成员。
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "import_categories", "categories": []any{map[string]any{"id": commonPhrasesSampleCategory, "name": "多余成员的分类", "texts": []string{"正文"}, "extra": 1}}, "expanded_category": "all", "phrase_ids": []string{}}},
		// 两个动作各自对 category 的类型：categorize 要 UUID 或 null，set_expanded_category 要字符串。
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "categorize", "id": commonPhrasesFirstPhrase, "category": 1}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "set_expanded_category", "category": nil}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "set_expanded_category", "category": 1}},
		// add 的 note 是字符串，不接受 null；replace 的 note 是 Option，接受 null。
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "add", "text": "带 null 备注", "note": nil}},
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "replace", "id": commonPhrasesFirstPhrase, "text": "带 null 备注", "note": nil}},
		// 未知 id 和越界 index 同时出错时，Rust 先找 id（NotFound），再看 index。
		map[string]any{"directory": "/x", "action": map[string]any{"operation": "move", "id": "55555555-5555-4555-8555-555555555555", "index": 99}},
	} {
		s.call("common_phrases", params)
	}
}
