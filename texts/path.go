package texts

import (
	"os"
	"path/filepath"
	"strings"
)

func HomePath(p string) string {
	home, _ := os.UserHomeDir()
	if home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}
