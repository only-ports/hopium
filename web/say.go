package web

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed src/texts/en.json
var english []byte

//go:embed src/texts/ru.json
var russian []byte

var texts = func() map[string]map[string]any {
	out := map[string]map[string]any{}
	for language, data := range map[string][]byte{"en": english, "ru": russian} {
		var tree map[string]any
		if err := json.Unmarshal(data, &tree); err != nil {
			panic(err)
		}
		out[language] = tree
	}
	return out
}()

// Say returns a text of the pages, for messages that leave the panel. Without a translation it is in English, without
// any text it is the key.
func Say(language, key string, values map[string]string) string {
	for _, tree := range []map[string]any{texts[language], texts["en"]} {
		var at any = tree
		for part := range strings.SplitSeq(key, ".") {
			inner, _ := at.(map[string]any)
			at = inner[part]
		}
		if text, ok := at.(string); ok {
			for name, value := range values {
				text = strings.ReplaceAll(text, "{{"+name+"}}", value)
			}
			return text
		}
	}
	return key
}
