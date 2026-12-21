package permission

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// maxScriptBytes bounds the script a command runs that is attached as
// evidence; a longer script is cut and marked so the judge stays cautious.
const maxScriptBytes = 64 << 10

var scriptInterpreters = map[string]bool{
	"python": true, "python3": true, "node": true, "bash": true, "sh": true, "zsh": true,
	"ruby": true, "perl": true, "deno": true, "bun": true, "tsx": true, "ts-node": true,
}

// ScriptEvidence attaches the script a shell command runs, so the judge sees
// what `python send.py` actually does. It recognizes only the plain
// "<interpreter> [flags] <file>" shape; anything else attaches nothing and the
// judge works from the command alone. A named script that cannot be read from
// the workspace is reported missing.
func ScriptEvidence(command, workspace string) *Evidence {
	fields := strings.Fields(command)
	if len(fields) < 2 || !scriptInterpreters[filepath.Base(fields[0])] {
		return nil
	}
	script := ""
	for _, field := range fields[1:] {
		if strings.HasPrefix(field, "-") {
			if field == "-c" || field == "-e" || field == "--eval" {
				return nil
			}
			continue
		}
		script = strings.Trim(field, `"'`)
		break
	}
	if script == "" || workspace == "" {
		return nil
	}
	path := script
	if !filepath.IsAbs(path) {
		path = filepath.Join(workspace, path)
	}
	path = filepath.Clean(path)
	relative, err := filepath.Rel(workspace, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return &Evidence{Missing: []string{script + " is outside the workspace and was not read"}}
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return &Evidence{Missing: []string{script + " could not be read"}}
	}
	defer root.Close()
	file, err := root.Open(relative)
	if err != nil {
		return &Evidence{Missing: []string{script + " could not be read"}}
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maxScriptBytes+1))
	if err != nil {
		return &Evidence{Missing: []string{script + " could not be read as text"}}
	}
	sum := sha256.Sum256(body)
	evidence := &Evidence{Script: &Script{Path: script, SHA256: hex.EncodeToString(sum[:])}}
	if len(body) > maxScriptBytes {
		cut, ok := cutBetweenRunes(body, maxScriptBytes)
		if !ok {
			return &Evidence{Missing: []string{script + " could not be read as text"}}
		}
		body = body[:cut]
		evidence.Missing = []string{script + " is longer than the evidence limit; the rest was not shown"}
	}
	if !utf8.Valid(body) {
		return &Evidence{Missing: []string{script + " could not be read as text"}}
	}
	evidence.Script.Body = string(body)
	return evidence
}

// cutBetweenRunes returns where text, which is longer than limit, can end
// within limit bytes without splitting a character. The byte past the limit
// tells a character the limit splits from bytes that only look like its
// start: ok is false for those, so text that is not UTF-8 is never trimmed
// into something that passes as text.
func cutBetweenRunes(text []byte, limit int) (cut int, ok bool) {
	cut = limit
	for cut > 0 && limit-cut < utf8.UTFMax-1 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	if cut == limit {
		return limit, true
	}
	split := text[cut : limit+1]
	return cut, !utf8.FullRune(split) || utf8.Valid(split)
}
