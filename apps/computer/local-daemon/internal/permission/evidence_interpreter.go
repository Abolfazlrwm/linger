package permission

import (
	"path/filepath"
	"regexp"
	"strings"
)

// versionedPython matches the names a Python install also puts on the path,
// such as python3.12 or python3.12t.
var versionedPython = regexp.MustCompile(`^python[23](?:\.\d+t?)?$`)

// interpreterName returns the name scriptInterpreters knows for the program a
// command starts: the base name without a Windows .exe suffix and in lower
// case, the Windows launcher py as python, and a versioned Python as python.
func interpreterName(program string) string {
	name := strings.ToLower(filepath.Base(strings.Trim(program, `"'`)))
	name = strings.TrimSuffix(name, ".exe")
	if name == "py" || versionedPython.MatchString(name) {
		return "python"
	}
	return name
}
