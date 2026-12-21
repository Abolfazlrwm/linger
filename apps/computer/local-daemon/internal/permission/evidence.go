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

// commandWords splits a command at blanks outside quotes and drops the
// quotes, so a quoted path with spaces stays one word. It expands nothing and
// reads no escapes, which keeps a Windows path as written. A quote that never
// closes runs to the end, so the words before it are still found.
func commandWords(command string) []string {
	var words []string
	var word strings.Builder
	inWord := false
	quote := byte(0)
	for i := 0; i < len(command); i++ {
		switch c := command[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, inWord = c, true
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words
}

// ScriptEvidence attaches the script a shell command runs, so the judge sees
// what `python send.py` actually does. It recognizes only the plain
// "<interpreter> [flags] <file>" shape, with or without quotes around a word;
// anything else attaches nothing and the judge works from the command alone.
// A named script that cannot be read from the workspace is reported missing.
func ScriptEvidence(command, workspace string) *Evidence {
	fields := commandWords(command)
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
		script = field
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
	if err != nil || !utf8.Valid(body) {
		return &Evidence{Missing: []string{script + " could not be read as text"}}
	}
	sum := sha256.Sum256(body)
	evidence := &Evidence{Script: &Script{Path: script, SHA256: hex.EncodeToString(sum[:])}}
	if len(body) > maxScriptBytes {
		body = body[:maxScriptBytes]
		evidence.Missing = []string{script + " is longer than the evidence limit; the rest was not shown"}
	}
	evidence.Script.Body = string(body)
	return evidence
}
