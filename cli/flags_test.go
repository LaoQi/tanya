package cli

import (
	"bytes"
	"flag"
	"strings"
	"testing"

	"github.com/LaoQi/tanya/texts"
)

func TestUsageStartsWithHead(t *testing.T) {
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	RegisterFlags(fs)
	var buf bytes.Buffer
	WriteUsage(&buf)
	if got := buf.String(); !strings.HasPrefix(got, texts.UsageHead) {
		t.Errorf("用法应以 UsageHead 开头:\n%s", got)
	}
}

func TestUsageListsAllFlags(t *testing.T) {
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	RegisterFlags(fs)
	var buf bytes.Buffer
	WriteUsage(&buf)
	got := buf.String()
	fs.VisitAll(func(f *flag.Flag) {
		if !strings.Contains(got, "-"+f.Name) {
			t.Errorf("用法应列出选项 -%s:\n%s", f.Name, got)
		}
	})
}

func TestWorkspaceFlagRegistered(t *testing.T) {
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	f := RegisterFlags(fs)
	if f.Workspace == nil {
		t.Fatal("应登记工作区选项")
	}
	if fs.Lookup(WorkspaceFlag) == nil {
		t.Fatalf("应登记 -%s", WorkspaceFlag)
	}
	var buf bytes.Buffer
	WriteUsage(&buf)
	if !strings.Contains(buf.String(), "-"+WorkspaceFlag) {
		t.Errorf("用法应列出 -%s:\n%s", WorkspaceFlag, buf.String())
	}
}

func TestValidateResumeFlag(t *testing.T) {
	cases := []struct {
		cmd    Cmd
		resume bool
		ok     bool
	}{
		{CmdREPL, true, true},
		{CmdInit, true, false},
		{CmdAsk, true, false},
		{CmdConfig, true, false},
		{CmdAttach, true, false},
		{CmdAsk, false, true},
	}
	for _, c := range cases {
		err := ValidateResumeFlag(c.cmd, c.resume)
		if (err == nil) != c.ok {
			t.Errorf("ValidateResumeFlag(%v, %v) err=%v, want ok=%v", c.cmd, c.resume, err, c.ok)
		}
	}
	if err := ValidateResumeFlag(CmdAsk, true); err == nil || !strings.Contains(err.Error(), texts.FlagResumeMode) {
		t.Errorf("互斥文案不符: %v", err)
	}
}

func TestResumeFlagRegistered(t *testing.T) {
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	f := RegisterFlags(fs)
	if f.Resume == nil {
		t.Fatal("应登记 -r/--resume")
	}
	for _, name := range []string{"resume", "config", "workspace", "session-mode", "version", "no-save", "plain", "verbose", "model"} {
		if fs.Lookup(name) == nil {
			t.Errorf("应登记长名 %q", name)
		}
	}
	// 常用选项保留短名；session-mode 不常用故只留长名。
	for _, name := range []string{"c", "C", "n", "p", "r", "v"} {
		if fs.Lookup(name) == nil {
			t.Errorf("常用选项应保留短名 %q", name)
		}
	}
	if fs.Lookup("m") != nil {
		t.Error("session-mode 不常用，不应再有 -m 短名")
	}
	var buf bytes.Buffer
	WriteUsage(&buf)
	got := buf.String()
	for _, name := range []string{"-r, --resume", "--config", "--workspace", "--session-mode", "--version"} {
		if !strings.Contains(got, name) {
			t.Errorf("用法应列出 %s:\n%s", name, got)
		}
	}
}
