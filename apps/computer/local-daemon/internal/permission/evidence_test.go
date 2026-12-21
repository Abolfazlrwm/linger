package permission

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScriptEvidenceAttachesTheScriptACommandRuns(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "send.py"), []byte("import smtplib\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	evidence := ScriptEvidence("python3 -u send.py --to boss", workspace)
	if evidence == nil || evidence.Script == nil || evidence.Script.Path != "send.py" || evidence.Script.Body != "import smtplib\n" ||
		len(evidence.Script.SHA256) != 64 || len(evidence.Missing) != 0 {
		t.Fatalf("evidence = %+v", evidence)
	}
	if evidence := ScriptEvidence("python3 "+filepath.Join(workspace, "send.py"), workspace); evidence == nil || evidence.Script == nil {
		t.Fatalf("absolute path inside the workspace: %+v", evidence)
	}
}

func TestScriptEvidenceReportsWhatItCouldNotRead(t *testing.T) {
	workspace := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.py"), []byte("print(1)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := createTestDirectoryLink(outside, filepath.Join(workspace, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "long.py"), []byte(strings.Repeat("x", maxScriptBytes+10)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"python3 missing.py", "python3 ../secret.py", "python3 " + filepath.Join(outside, "secret.py"), "python3 " + filepath.Join("linked", "secret.py")} {
		if evidence := ScriptEvidence(command, workspace); evidence == nil || evidence.Script != nil || len(evidence.Missing) != 1 {
			t.Errorf("%s: %+v", command, evidence)
		}
	}
	long := ScriptEvidence("python3 long.py", workspace)
	if long == nil || long.Script == nil || len(long.Script.Body) != maxScriptBytes || len(long.Missing) != 1 {
		t.Fatalf("long script: %+v", long)
	}
	for _, command := range []string{"git push", "python3", "python3 -c 'print(1)'", "node -e 1"} {
		if evidence := ScriptEvidence(command, workspace); evidence != nil {
			t.Errorf("%s attached %+v", command, evidence)
		}
	}
}

func TestScriptEvidenceCutsLongScriptsBetweenCharacters(t *testing.T) {
	workspace := t.TempDir()
	const tooLong = "long.py is longer than the evidence limit; the rest was not shown"
	for _, test := range []struct {
		name, script, body string
		missing            []string
	}{
		{
			name:    "limit inside the first byte of a character",
			script:  strings.Repeat("#", maxScriptBytes-1) + "€€",
			body:    strings.Repeat("#", maxScriptBytes-1),
			missing: []string{tooLong},
		},
		{
			name:    "limit before the last byte of a character",
			script:  strings.Repeat("#", maxScriptBytes-2) + "€€",
			body:    strings.Repeat("#", maxScriptBytes-2),
			missing: []string{tooLong},
		},
		{
			name:    "limit between two characters",
			script:  strings.Repeat("#", maxScriptBytes-3) + "€€",
			body:    strings.Repeat("#", maxScriptBytes-3) + "€",
			missing: []string{tooLong},
		},
		{
			name:    "limit inside a four-byte character",
			script:  strings.Repeat("#", maxScriptBytes-1) + "😀 done",
			body:    strings.Repeat("#", maxScriptBytes-1),
			missing: []string{tooLong},
		},
		{
			name:   "script that ends at the limit",
			script: strings.Repeat("#", maxScriptBytes-3) + "€",
			body:   strings.Repeat("#", maxScriptBytes-3) + "€",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(workspace, "long.py"), []byte(test.script), 0o600); err != nil {
				t.Fatal(err)
			}
			evidence := ScriptEvidence("python3 long.py", workspace)
			if evidence == nil || evidence.Script == nil {
				t.Fatalf("evidence = %+v, want the script", evidence)
			}
			if evidence.Script.Body != test.body {
				t.Errorf("body ends %q (%d bytes), want %q (%d bytes)", tail(evidence.Script.Body), len(evidence.Script.Body), tail(test.body), len(test.body))
			}
			if !slices.Equal(evidence.Missing, test.missing) {
				t.Errorf("missing = %q, want %q", evidence.Missing, test.missing)
			}
		})
	}
}

func TestScriptEvidenceRejectsBinaryAtTheLimit(t *testing.T) {
	workspace := t.TempDir()
	for name, content := range map[string]string{
		"stray byte before the limit":       strings.Repeat("#", maxScriptBytes-1) + "\xff" + strings.Repeat("#", 8),
		"lead byte without its character":   strings.Repeat("#", maxScriptBytes-1) + "\xe9" + strings.Repeat("#", 8),
		"character cut short in the file":   strings.Repeat("#", maxScriptBytes-2) + "\xe2\x82" + strings.Repeat("#", 8),
		"overlong form across the limit":    strings.Repeat("#", maxScriptBytes-1) + "\xe0\x80\x80" + strings.Repeat("#", 8),
		"surrogate half across the limit":   strings.Repeat("#", maxScriptBytes-1) + "\xed\xa0\x80" + strings.Repeat("#", 8),
		"continuation bytes only":           strings.Repeat("#", maxScriptBytes-2) + "\x82\xac" + strings.Repeat("#", 8),
		"continuation bytes over the limit": strings.Repeat("#", maxScriptBytes-3) + "\x82\x82\x82\x82" + strings.Repeat("#", 8),
		"binary start":                      "\xff\xfe" + strings.Repeat("#", maxScriptBytes),
	} {
		if err := os.WriteFile(filepath.Join(workspace, "blob.py"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		evidence := ScriptEvidence("python3 blob.py", workspace)
		if evidence == nil || evidence.Script != nil || !slices.Equal(evidence.Missing, []string{"blob.py could not be read as text"}) {
			t.Errorf("%s: evidence = %+v, want it reported as unreadable text", name, evidence)
		}
	}
}

// tail keeps a failure message readable for a 64 KiB script.
func tail(text string) string {
	return text[max(0, len(text)-8):]
}

func TestTrimKeepsTheNewestHistoryInOrder(t *testing.T) {
	var entries []TranscriptEntry
	for index := 0; index < maxTranscriptEntries+5; index++ {
		entries = append(entries, TranscriptEntry{Kind: "tool_result", Text: string(rune('a' + index%26))})
	}
	entries = append(entries, TranscriptEntry{Kind: "assistant", Text: strings.Repeat("€", maxAssistantRunes+1)})
	trimmed := Trim(entries)
	if len(trimmed) != maxTranscriptEntries {
		t.Fatalf("kept %d entries", len(trimmed))
	}
	last := trimmed[len(trimmed)-1]
	if last.Kind != "assistant" || !last.Truncated || len([]rune(last.Text)) != maxAssistantRunes {
		t.Fatalf("newest entry: %+v", last)
	}
	if trimmed[0] != entries[len(entries)-maxTranscriptEntries] {
		t.Fatalf("oldest kept entry: %+v", trimmed[0])
	}
	huge := []TranscriptEntry{{Kind: "assistant", Text: "old"}}
	for index := 0; index < 10; index++ {
		huge = append(huge, TranscriptEntry{Kind: "assistant", Text: strings.Repeat("x", maxAssistantRunes)})
	}
	if trimmed := Trim(huge); len(trimmed) != maxTranscriptTotalRune/maxAssistantRunes || trimmed[0].Text == "old" {
		t.Fatalf("total budget kept %d entries", len(trimmed))
	}
}
