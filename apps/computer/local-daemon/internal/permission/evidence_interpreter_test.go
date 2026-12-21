package permission

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScriptEvidenceKnowsInterpreterNamesOfEveryPlatform(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "send.py"), []byte("print('send')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{
		"py send.py",
		"py -3 send.py",
		"py -3.12 send.py",
		"python.exe send.py",
		"Python.exe send.py",
		"python3.exe send.py",
		"python3.12 send.py",
		"python3.13t send.py",
		"python2 send.py",
		`"python.exe" send.py`,
		"/usr/local/bin/python3.12 send.py",
		"node.exe send.py",
		"bun.exe send.py",
	} {
		evidence := ScriptEvidence(command, workspace)
		if evidence == nil || evidence.Script == nil || evidence.Script.Path != "send.py" || len(evidence.Missing) != 0 {
			t.Errorf("%s: evidence = %+v, want send.py attached", command, evidence)
		}
	}
	for _, command := range []string{
		"pyright send.py",
		"python3-config send.py",
		"python3.12-config send.py",
		"pytest send.py",
		"nodemon send.py",
		"bash.exe.bak send.py",
	} {
		if evidence := ScriptEvidence(command, workspace); evidence != nil {
			t.Errorf("%s: evidence = %+v, want none for a program that is not an interpreter", command, evidence)
		}
	}
}

func TestInterpreterName(t *testing.T) {
	for program, want := range map[string]string{
		"python":       "python",
		"python3":      "python",
		"py":           "python",
		"PY.EXE":       "python",
		"python3.12":   "python",
		"python3.13t":  "python",
		"node.exe":     "node",
		"/usr/bin/zsh": "zsh",
		"pythonw":      "pythonw",
		"python3.":     "python3.",
	} {
		if got := interpreterName(program); got != want {
			t.Errorf("interpreterName(%q) = %q, want %q", program, got, want)
		}
	}
}
