// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
)

type englishCompletionRequest struct {
	Prefix      *string `json:"prefix"`
	Limit       *uint8  `json:"limit"`
	Correction  bool    `json:"correction"`
	Completions bool    `json:"completions"`
}

type englishCompletionResponse struct {
	Prefix    string   `json:"prefix"`
	Items     []string `json:"items"`
	Corrected bool     `json:"corrected,omitempty"`
}

var englishCanonicalWords = map[string]string{
	"a": "a", "i": "I", "im": "I'm", "ive": "I've", "youre": "you're", "youve": "you've", "youll": "you'll", "youd": "you'd", "hes": "he's", "shes": "she's", "theyre": "they're", "theyve": "they've", "theyll": "they'll", "theyd": "they'd", "weve": "we've", "itll": "it'll", "thats": "that's", "thatll": "that'll", "whats": "what's", "whatll": "what'll", "theres": "there's", "therell": "there'll", "heres": "here's", "wheres": "where's", "whered": "where'd", "whos": "who's", "wholl": "who'll", "hows": "how's", "howd": "how'd", "arent": "aren't", "isnt": "isn't", "wasnt": "wasn't", "werent": "weren't", "dont": "don't", "doesnt": "doesn't", "didnt": "didn't", "havent": "haven't", "hasnt": "hasn't", "hadnt": "hadn't", "wont": "won't", "cant": "can't", "couldnt": "couldn't", "shouldnt": "shouldn't", "wouldnt": "wouldn't", "mustnt": "mustn't", "neednt": "needn't", "wouldve": "would've", "couldve": "could've", "shouldve": "should've", "chinese": "Chinese", "english": "English",
}

var englishProtectedWords = map[string]struct{}{
	"omg": {}, "thx": {}, "lol": {}, "lmao": {}, "rofl": {}, "brb": {}, "btw": {}, "idk": {}, "imo": {}, "imho": {}, "tbh": {}, "wfh": {}, "fyi": {}, "afk": {}, "gg": {}, "ok": {}, "okay": {}, "pls": {}, "plz": {}, "cya": {}, "ty": {}, "np": {}, "u": {}, "ur": {}, "ttyl": {}, "ikr": {}, "smh": {}, "nvm": {}, "dm": {}, "rn": {}, "xd": {}, "asap": {}, "irl": {}, "tmr": {}, "tmrw": {}, "bc": {}, "cuz": {}, "ppl": {}, "msg": {}, "pic": {}, "pics": {}, "gf": {}, "bf": {}, "bff": {}, "jk": {}, "ya": {}, "yea": {}, "yeah": {}, "nope": {}, "yep": {}, "lmk": {}, "idc": {}, "ngl": {}, "omw": {}, "sry": {},
}

func englishCanonicalCorrection(request []byte, resources string) ([]byte, bool, error) {
	var input englishCompletionRequest
	decoder := json.NewDecoder(bytes.NewReader(request))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil {
		return nil, false, nil
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || input.Prefix == nil || input.Limit == nil {
		return nil, false, nil
	}
	if !input.Correction || !filepath.IsAbs(resources) || *input.Limit == 0 || *input.Limit > 32 || *input.Prefix == "" || len(*input.Prefix) > 128 || !englishPrefixValid(*input.Prefix) {
		return nil, false, nil
	}
	raw := *input.Prefix
	if strings.IndexFunc(raw, func(r rune) bool { return r >= 'A' && r <= 'Z' }) > 0 {
		return nil, false, nil
	}
	lower := strings.ToLower(raw)
	if _, ok := englishProtectedWords[lower]; ok {
		return englishCompletionJSON(raw, []string{raw}, false, input.Completions), true, nil
	}
	display, ok := englishCanonicalWords[strings.ReplaceAll(lower, "'", "")]
	if !ok || (strings.Contains(lower, "'") && !strings.EqualFold(display, lower)) {
		return nil, false, nil
	}
	if raw[0] >= 'A' && raw[0] <= 'Z' {
		display = strings.ToUpper(display[:1]) + display[1:]
	}
	if display == raw || strings.EqualFold(display, raw) {
		return englishCompletionJSON(raw, []string{raw}, false, input.Completions), true, nil
	}
	if *input.Limit == 1 {
		return englishCompletionJSON(raw, []string{raw}, false, input.Completions), true, nil
	}
	return englishCompletionJSON(raw, []string{raw, display}, true, input.Completions), true, nil
}

func englishCompletionJSON(prefix string, items []string, corrected, completions bool) []byte {
	value := englishCompletionResponse{Prefix: prefix, Items: items}
	if completions {
		value.Corrected = corrected
	}
	encoded, _ := json.Marshal(value)
	return encoded
}

func englishPrefixValid(value string) bool {
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '\'') {
			return false
		}
	}
	return true
}
