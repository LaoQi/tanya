package repl

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaoQi/battlelab/agent"

	"github.com/LaoQi/battlelab/ctty"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/render/theme"
	"github.com/LaoQi/tanya/workspace"
)

func RunInit(st *streams, sem theme.Semantics, prof term.Profile, cfg *agent.Config) error {
	if !ctty.Probe().StdinTTY {
		return runInit(st, sem, prof, cfg, nil)
	}
	tty, err := ctty.Open()
	if err != nil {
		return runInit(st, sem, prof, cfg, nil)
	}
	defer tty.Close()
	return runInit(st, sem, prof, cfg, tty)
}

func runInit(st *streams, sem theme.Semantics, prof term.Profile, cfg *agent.Config, tty io.Reader) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	st.Print(fmt.Sprintf(MsgInitHead, homePath(cwd)))
	var confirm func() bool
	if tty != nil {
		confirm = func() bool { return askIgnore(st, tty) }
	}
	rep, err := workspace.InitWorkspace(cfg, workspace.InitOptions{ConfirmIgnore: confirm})
	if err != nil {
		return err
	}
	printInit(st, sem, prof, rep, cfg.LocalDir)
	return nil
}

func askIgnore(st *streams, tty io.Reader) bool {
	st.Print(MsgInitAskIgnore)
	line, err := bufio.NewReader(tty).ReadString('\n')
	if line == "" && err != nil {
		st.Print("\n")
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y", "yes":
		return true
	default:
		return false
	}
}

func printInit(st *streams, sem theme.Semantics, prof term.Profile, rep *workspace.InitReport, localDir string) {
	for _, e := range rep.Entries {
		path := relPath(rep.Workspace, e.Path)
		switch e.Action {
		case workspace.InitCreated:
			st.Print(fmt.Sprintf(MsgInitEntryFmt, sem.Ok.With(prof).Sprint(MsgInitTagNew), path))
		case workspace.InitExists:
			st.Print(fmt.Sprintf(MsgInitEntryFmt, sem.Dim.With(prof).Sprint(MsgInitTagOld), path))
		default:
			st.Print(fmt.Sprintf(MsgInitSkipFmt, sem.Dim.With(prof).Sprint(MsgInitTagSkip), path, e.Reason))
		}
	}
	if rep.SessionDir != filepath.Join(rep.Workspace, localDir, "sessions") {
		st.Print(fmt.Sprintf(MsgInitSessionFmt, homePath(rep.SessionDir)))
	}
}

func relPath(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return homePath(path)
	}
	return rel
}
