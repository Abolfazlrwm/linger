package localtools

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestClipUTF8EndsBeforeACutCharacter(t *testing.T) {
	for _, test := range []struct {
		name, text string
		limit      int
		want       string
	}{
		{"shorter than the limit", "café", 8, "café"},
		{"exactly the limit", "café", 5, "café"},
		{"limit between characters", "cafés", 5, "café"},
		{"limit inside two bytes", "cafés", 4, "caf"},
		{"limit inside three bytes", "a€b", 3, "a"},
		{"limit inside four bytes", "a😀b", 4, "a"},
		{"limit before the first character", "€", 2, ""},
		{"zero limit", "abc", 0, ""},
		{"negative limit", "abc", -1, ""},
	} {
		if got := clipUTF8(test.text, test.limit); got != test.want {
			t.Errorf("%s: clipUTF8(%q, %d) = %q, want %q", test.name, test.text, test.limit, got, test.want)
		}
	}
}

func TestCompactFailedStructuredCutsErrorsBetweenCharacters(t *testing.T) {
	long := strings.Repeat("x", 3999) + "€ past the limit"
	want := strings.Repeat("x", 3999)
	encode := func(value any) json.RawMessage {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	content := encode([]map[string]string{{"type": "text", "text": long}})
	for _, test := range []struct {
		name       string
		structured map[string]any
	}{
		{"error text", map[string]any{"outcome": "failed", "error": long}},
		{"error message", map[string]any{"error": map[string]string{"code": "COMPUTER_FAILED", "message": long}}},
		{"content in place of a message", map[string]any{"error": map[string]string{"code": "COMPUTER_FAILED"}}},
		{"content in place of an error", map[string]any{"outcome": "failed"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var compact struct {
				Error json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal(compactFailedStructured(encode(test.structured), content), &compact); err != nil {
				t.Fatal(err)
			}
			var message string
			if json.Unmarshal(compact.Error, &message) != nil {
				var detail struct {
					Message string `json:"message"`
				}
				if err := json.Unmarshal(compact.Error, &detail); err != nil {
					t.Fatal(err)
				}
				message = detail.Message
			}
			if message != want {
				t.Fatalf("error ends %q (%d bytes), want %q (%d bytes)", message[max(0, len(message)-8):], len(message), want[len(want)-8:], len(want))
			}
		})
	}
}
