package svc

import (
	"encoding/json"
	"errors"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/vocabulary"
	"msime/core/wire"
)

const vocabularyReviewPathLimit = 16 * 1024

func init() { addArea("vocabulary_review", vocabularyReviewRegister) }

func vocabularyReviewRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "vocabulary_review",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, vocabularyReview)
}

func vocabularyReview(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > 17*1024*1024 {
		return Err("invalid", nil)
	}
	var request struct {
		sjson.DenyUnknownFields
		Directory string          `json:"directory"`
		Resources string          `json:"resources"`
		Day       string          `json:"day"`
		Action    json.RawMessage `json:"action"`
		Plugins   *string         `json:"plugins"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid", nil)
	}
	if len(request.Directory) > vocabularyReviewPathLimit || len(request.Resources) > vocabularyReviewPathLimit || !pathtrust.IsAbs(request.Directory) || !pathtrust.IsAbs(request.Resources) {
		return Err("invalid", nil)
	}
	if request.Plugins != nil && (len(*request.Plugins) > vocabularyReviewPathLimit || !pathtrust.IsAbs(*request.Plugins)) {
		return Err("invalid", nil)
	}
	return vocabularyReviewAction(r, request.Directory, request.Resources, optionalString(request.Plugins), request.Day, request.Action)
}

func vocabularyReviewAction(r *Request, directory, resources, plugins, day string, actionData []byte) []byte {
	var action struct {
		Operation string `json:"operation"`
	}
	if err := sjson.Unmarshal(actionData, &action); err != nil {
		return Err("invalid", nil)
	}
	if action.Operation != "load" {
		switch action.Operation {
		case "set_settings":
			var set struct {
				sjson.DenyUnknownFields
				Operation    string  `json:"operation"`
				Wordbook     *string `json:"wordbook"`
				NewPerDay    *uint32 `json:"new_per_day"`
				SessionLimit *uint32 `json:"session_limit"`
			}
			if err := sjson.Unmarshal(actionData, &set); err != nil || set.Operation != "set_settings" || set.Wordbook == nil || set.NewPerDay == nil || set.SessionLimit == nil {
				return Err("invalid", nil)
			}
			if err := vocabulary.VocabularyReviewSetSettings(directory, *set.Wordbook, *set.NewPerDay, *set.SessionLimit); err != nil {
				return vocabularyReviewMutationError(err)
			}
			return vocabularyReviewStatus(directory, resources, plugins, day)
		case "answer":
			var answer struct {
				sjson.DenyUnknownFields
				Operation string  `json:"operation"`
				Wordbook  *string `json:"wordbook"`
				Word      *string `json:"word"`
				Known     *bool   `json:"known"`
			}
			if err := sjson.Unmarshal(actionData, &answer); err != nil || answer.Operation != "answer" || answer.Wordbook == nil || answer.Word == nil || answer.Known == nil {
				return Err("invalid", nil)
			}
			if err := vocabulary.VocabularyReviewAnswer(directory, resources, plugins, day, *answer.Wordbook, *answer.Word, *answer.Known); err != nil {
				return vocabularyReviewMutationError(err)
			}
			return vocabularyReviewStatus(directory, resources, plugins, day)
		case "import":
			var imported struct {
				sjson.DenyUnknownFields
				Operation string  `json:"operation"`
				Name      *string `json:"name"`
				Text      *string `json:"text"`
			}
			if err := sjson.Unmarshal(actionData, &imported); err != nil || imported.Operation != "import" || imported.Name == nil || imported.Text == nil {
				return Err("invalid", nil)
			}
			if err := vocabulary.VocabularyReviewImport(directory, *imported.Name, *imported.Text); err != nil {
				return vocabularyReviewMutationError(err)
			}
			return vocabularyReviewStatus(directory, resources, plugins, day)
		case "remove":
			var removed struct {
				sjson.DenyUnknownFields
				Operation string  `json:"operation"`
				Wordbook  *string `json:"wordbook"`
			}
			if err := sjson.Unmarshal(actionData, &removed); err != nil || removed.Operation != "remove" || removed.Wordbook == nil {
				return Err("invalid", nil)
			}
			if err := vocabulary.VocabularyReviewRemove(directory, *removed.Wordbook); err != nil {
				return vocabularyReviewMutationError(err)
			}
			return vocabularyReviewStatus(directory, resources, plugins, day)
		case "remove_personal_word":
			var personal struct {
				sjson.DenyUnknownFields
				Operation string  `json:"operation"`
				Word      *string `json:"word"`
			}
			if err := sjson.Unmarshal(actionData, &personal); err != nil || personal.Operation != "remove_personal_word" || personal.Word == nil {
				return Err("invalid", nil)
			}
			if err := vocabulary.VocabularyReviewRemovePersonalWord(directory, *personal.Word); err != nil {
				return vocabularyReviewMutationError(err)
			}
			return vocabularyReviewStatus(directory, resources, plugins, day)
		case "reset":
			var reset struct {
				sjson.DenyUnknownFields
				Operation string `json:"operation"`
			}
			if err := sjson.Unmarshal(actionData, &reset); err != nil || reset.Operation != "reset" {
				return Err("invalid", nil)
			}
			if err := vocabulary.VocabularyReviewReset(directory); err != nil {
				return vocabularyReviewMutationError(err)
			}
			return vocabularyReviewStatus(directory, resources, plugins, day)
		default:
			return InvalidParams(r.Method, "unknown vocabulary review action")
		}
	}
	var load struct {
		sjson.DenyUnknownFields
		Operation string `json:"operation"`
	}
	if err := sjson.Unmarshal(actionData, &load); err != nil || load.Operation != "load" {
		return Err("invalid", nil)
	}
	return vocabularyReviewStatus(directory, resources, plugins, day)
}

func vocabularyReviewStatus(directory, resources, plugins, day string) []byte {
	status, err := vocabulary.VocabularyReviewLoad(directory, resources, plugins, day)
	if err != nil {
		if errors.Is(err, vocabulary.ErrInvalidVocabularyReview) {
			return Err("invalid", nil)
		}
		return Err("storage", nil)
	}
	return OK(status)
}

func vocabularyReviewMutationError(err error) []byte {
	switch {
	case errors.Is(err, vocabulary.ErrVocabularyBuiltinWordbook):
		return Err("wordbook_builtin", nil)
	case errors.Is(err, vocabulary.ErrVocabularyPackWordbook):
		return Err("wordbook_pack", nil)
	case errors.Is(err, vocabulary.ErrInvalidVocabularyReview):
		return Err("invalid", nil)
	case errors.Is(err, vocabulary.ErrVocabularyUnknownWordbook):
		return Err("wordbook_missing", nil)
	case vocabulary.ErrorKindOf(err) == vocabulary.ErrorLibraryFull:
		return Err("wordbook_full", nil)
	case vocabulary.ErrorKindOf(err) == vocabulary.ErrorInvalidWordbook:
		return Err("invalid", nil)
	case vocabulary.ErrorKindOf(err) == vocabulary.ErrorUnknownWordbook:
		return Err("wordbook_missing", nil)
	case errors.Is(err, vocabulary.ErrImportEmpty), errors.Is(err, vocabulary.ErrImportTooLarge), errors.Is(err, vocabulary.ErrImportControl), errors.Is(err, vocabulary.ErrImportNoUsableRows):
		return Err("wordbook_unreadable", nil)
	default:
		return Err("storage", nil)
	}
}

func optionalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
