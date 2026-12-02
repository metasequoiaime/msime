package collections

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	communityresource "msime/core/community/resource"
)

func communityDictionaryResource(revision uint32, entries ...communityresource.SharedWord) communityresource.Resource {
	return communityresource.Resource{
		ID:            "11111111-1111-4111-8111-111111111111",
		Kind:          communityresource.KindDictionary,
		Name:          "社区词库",
		Description:   "合成描述",
		Author:        "合成作者",
		Content:       communityresource.Content{Entries: entries},
		Revision:      revision,
		RatingAverage: 0,
	}
}

func TestInstallCommunityCreatesAndUpdatesCollection(t *testing.T) {
	directory := t.TempDir()
	first := communityDictionaryResource(1,
		communityresource.SharedWord{Kind: "pinyin", Code: "NI'HAO", Word: "你好", Weight: 1},
		communityresource.SharedWord{Kind: "pinyin", Code: "shi'jie", Word: "世界", Weight: 2},
	)
	view, err := InstallCommunity(directory, first)
	if err != nil || len(view.Collections) != 1 || view.Collections[0].Source.Type != "community" || view.Collections[0].Source.Revision != 1 || view.Collections[0].EntryCount != 2 {
		t.Fatalf("first install = %#v, err=%v", view, err)
	}
	collectionID := view.Collections[0].ID

	second := communityDictionaryResource(2,
		communityresource.SharedWord{Kind: "pinyin", Code: "shi'jie", Word: "世界", Weight: 2},
		communityresource.SharedWord{Kind: "pinyin", Code: "xin'ci", Word: "新词", Weight: 3},
	)
	view, err = InstallCommunity(directory, second)
	if err != nil || len(view.Collections) != 1 || view.Collections[0].ID != collectionID || view.Collections[0].Source.Revision != 2 || view.Collections[0].EntryCount != 2 {
		t.Fatalf("second install = %#v, err=%v", view, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, DirectoryName, collectionID.String()+".json"))
	var file collectionFile
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	if err != nil || len(file.Entries) != 2 || file.Entries[0].Value != "世界" || file.Entries[1].Value != "新词" {
		t.Fatalf("updated entries = %#v, err=%v", file, err)
	}
}

func TestInstallCommunityRejectsMixedKinds(t *testing.T) {
	resource := communityDictionaryResource(1,
		communityresource.SharedWord{Kind: "pinyin", Code: "ni'hao", Word: "你好"},
		communityresource.SharedWord{Kind: "wubi", Code: "abcd", Word: "你好"},
	)
	if _, err := InstallCommunity(t.TempDir(), resource); err != ErrInvalid {
		t.Fatalf("mixed kinds error = %v", err)
	}
}
