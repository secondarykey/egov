package egov

import (
	"encoding/json"
	"io/fs"
	"testing"
)

// 配布するロケールが埋め込まれていて、どれも JSON として読めること。
func TestEmbeddedLocales(t *testing.T) {
	entries, err := fs.ReadDir(embeddedLocales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
		data, err := embeddedLocales.ReadFile("locales/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(data) {
			t.Errorf("%s is not valid JSON", e.Name())
		}
	}
	for _, want := range []string{"default.json", "languages.json", "ja.json", "en.json"} {
		if !names[want] {
			t.Errorf("%s is not embedded", want)
		}
	}
}
