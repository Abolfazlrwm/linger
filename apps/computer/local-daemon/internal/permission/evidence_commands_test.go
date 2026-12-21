package permission

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScriptEvidenceTellsScriptsFromModulesAndSubcommands(t *testing.T) {
	workspace := t.TempDir()
	for _, name := range []string{"send.py", "send.ts", "tool"} {
		if err := os.WriteFile(filepath.Join(workspace, name), []byte("// "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, command := range []string{
		"python3 -m pytest tests/",
		"python -m pip install requests",
		"python3 -u -m http.server 8000",
		"python3 -mpytest tests/",
		"bun run test/unit",
		"bun install",
		"bun add left-pad",
		"bun test",
		"bun run build",
		"deno task dev",
		"deno test --allow-read",
		"deno fmt",
	} {
		if evidence := ScriptEvidence(command, workspace); evidence != nil {
			t.Errorf("%s: evidence = %+v, want none", command, evidence)
		}
	}
	for command, script := range map[string]string{
		"python3 send.py --to boss":       "send.py",
		"bun run send.ts --to boss":       "send.ts",
		"bun send.ts":                     "send.ts",
		"bun run --watch send.ts":         "send.ts",
		"deno run send.ts":                "send.ts",
		"deno run --allow-net send.ts":    "send.ts",
		"deno --allow-net run -A send.ts": "send.ts",
		"deno run --ext=ts ./tool":        "./tool",
		"bun run ./tool":                  "./tool",
	} {
		evidence := ScriptEvidence(command, workspace)
		if evidence == nil || evidence.Script == nil || evidence.Script.Path != script || len(evidence.Missing) != 0 {
			t.Errorf("%s: evidence = %+v, want %s attached", command, evidence, script)
		}
	}
	for command, missing := range map[string]string{
		"bun run gone.ts":             "gone.ts could not be read",
		"deno run gone.ts":            "gone.ts could not be read",
		"deno run --ext=ts ../secret": "../secret is outside the workspace and was not read",
	} {
		evidence := ScriptEvidence(command, workspace)
		if evidence == nil || evidence.Script != nil || !slices.Equal(evidence.Missing, []string{missing}) {
			t.Errorf("%s: evidence = %+v, want %q", command, evidence, missing)
		}
	}
}
