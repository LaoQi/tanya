package cli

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
	"github.com/LaoQi/tanya/texts"
)

func RunInit(out Out, sem theme.Semantics, prof term.Profile, cfg *agent.Config) error {
	if !ctty.Probe().StdinTTY {
		return runInit(out, sem, prof, cfg, nil)
	}
	tty, err := ctty.Open()
	if err != nil {
		return runInit(out, sem, prof, cfg, nil)
	}
	defer tty.Close()
	return runInit(out, sem, prof, cfg, tty)
}

func runInit(out Out, sem theme.Semantics, prof term.Profile, cfg *agent.Config, tty io.Reader) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	out.Print(fmt.Sprintf(texts.MsgInitHead, texts.HomePath(cwd)))
	var confirm func() bool
	if tty != nil {
		confirm = func() bool { return askIgnore(out, tty) }
	}
	rep, err := scaffoldWorkspace(cfg, scaffoldOptions{ConfirmIgnore: confirm})
	if err != nil {
		return err
	}
	printInit(out, sem, prof, rep, cfg.LocalDir)
	return nil
}

func askIgnore(out Out, tty io.Reader) bool {
	out.Print(texts.MsgInitAskIgnore)
	line, err := bufio.NewReader(tty).ReadString('\n')
	if line == "" && err != nil {
		out.Print("\n")
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y", "yes":
		return true
	default:
		return false
	}
}

func printInit(out Out, sem theme.Semantics, prof term.Profile, rep *scaffoldReport, localDir string) {
	for _, e := range rep.Entries {
		path := relPath(rep.Workspace, e.Path)
		switch e.Action {
		case scaffoldCreated:
			out.Print(fmt.Sprintf(texts.MsgInitEntryFmt, sem.Ok.With(prof).Sprint(texts.MsgInitTagNew), path))
		case scaffoldExists:
			out.Print(fmt.Sprintf(texts.MsgInitEntryFmt, sem.Dim.With(prof).Sprint(texts.MsgInitTagOld), path))
		default:
			out.Print(fmt.Sprintf(texts.MsgInitSkipFmt, sem.Dim.With(prof).Sprint(texts.MsgInitTagSkip), path, e.Reason))
		}
	}
	if rep.SessionDir != filepath.Join(rep.Workspace, localDir, "sessions") {
		out.Print(fmt.Sprintf(texts.MsgInitSessionFmt, texts.HomePath(rep.SessionDir)))
	}
}

func relPath(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return texts.HomePath(path)
	}
	return rel
}
