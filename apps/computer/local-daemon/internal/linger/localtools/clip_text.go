package localtools

import "unicode/utf8"

// clipUTF8 returns at most limit bytes of text. It ends the text before a
// character the limit would cut in two, so valid UTF-8 stays valid.
func clipUTF8(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
