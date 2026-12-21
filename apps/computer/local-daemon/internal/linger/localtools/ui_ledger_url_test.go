package localtools

import (
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeLedgerPageURLCutsLongPathsBetweenCharacters(t *testing.T) {
	for _, test := range []struct{ name, raw, want string }{
		{
			name: "cut inside an escape",
			raw:  "https://example.com/ab/" + strings.Repeat("é", 40) + "?token=secret",
			want: "https://example.com/ab/" + strings.Repeat("%C3%A9", 19),
		},
		{
			name: "cut between the bytes of a character",
			raw:  "https://example.com/a/" + strings.Repeat("é", 40),
			want: "https://example.com/a/" + strings.Repeat("%C3%A9", 19),
		},
		{
			name: "cut inside a four-byte character",
			raw:  "https://example.com/" + strings.Repeat("x", 110) + "😀/more",
			want: "https://example.com/" + strings.Repeat("x", 110),
		},
		{
			name: "cut after a whole character",
			raw:  "https://example.com/abcd/" + strings.Repeat("é", 40),
			want: "https://example.com/abcd/" + strings.Repeat("%C3%A9", 19),
		},
		{
			name: "cut after an escaped space",
			raw:  "https://example.com/" + strings.Repeat("x", 116) + " tail",
			want: "https://example.com/" + strings.Repeat("x", 116) + "%20",
		},
		{
			name: "local file",
			raw:  "file:///ab/" + strings.Repeat("é", 40),
			want: "file:///ab/" + strings.Repeat("%C3%A9", 19),
		},
		{
			name: "host with an IPv6 zone",
			raw:  "http://[fe80::1%25en0]:8080/app?token=secret",
			want: "http://[fe80::1%25en0]:8080/app",
		},
		{
			name: "short path",
			raw:  "https://example.com/caf%C3%A9",
			want: "https://example.com/caf%C3%A9",
		},
	} {
		got := SanitizeLedgerPageURL(test.raw)
		if got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
		parsed, err := url.Parse(got)
		if err != nil || !utf8.ValidString(parsed.Path) {
			t.Errorf("%s: %q does not parse to a valid path: %v", test.name, got, err)
		}
	}
}

func FuzzSanitizeLedgerPageURL(f *testing.F) {
	f.Add("https://user:secret@example.com/ab/" + strings.Repeat("é", 40) + "?token=abc#frag")
	f.Add("https://example.com/" + strings.Repeat("x", 110) + "😀/more")
	f.Add("https://example.com/" + strings.Repeat("%25", 50))
	f.Add("http://[fe80::1%25en0]:8080/app")
	f.Add("file:///ab/" + strings.Repeat("é", 40))
	f.Fuzz(func(t *testing.T, raw string) {
		got := SanitizeLedgerPageURL(raw)
		if got == "" {
			return
		}
		parsed, err := url.Parse(got)
		if err != nil {
			t.Fatalf("SanitizeLedgerPageURL(%q) = %q does not parse: %v", raw, got, err)
		}
		if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			t.Fatalf("SanitizeLedgerPageURL(%q) = %q keeps credentials, a query or a fragment", raw, got)
		}
		if len(parsed.EscapedPath()) > maxLedgerPathBytes {
			t.Fatalf("SanitizeLedgerPageURL(%q) = %q has a path of %d bytes", raw, got, len(parsed.EscapedPath()))
		}
		if source, err := url.Parse(strings.TrimSpace(raw)); err == nil && utf8.ValidString(source.Path) && !utf8.ValidString(parsed.Path) {
			t.Fatalf("SanitizeLedgerPageURL(%q) = %q cuts a character", raw, got)
		}
	})
}
