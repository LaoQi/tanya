package repl

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaoQi/tanya/config"
	"github.com/LaoQi/tanya/workspace"
)

func initWorkdir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return dir
}

func initStreams(t *testing.T, mode outMode) (*streams, *syncBuf, *syncBuf) {
	t.Helper()
	out, errb := &syncBuf{}, &syncBuf{}
	return NewStreams(out, errb, mode), out, errb
}

func runInitStrip(t *testing.T, mode outMode, tty string) (string, error) {
	t.Helper()
	return runInitStripTweak(t, mode, tty, nil)
}

func runInitStripTweak(t *testing.T, mode outMode, tty string, tweak func(*config.Config)) (string, error) {
	t.Helper()
	st, out, _ := initStreams(t, mode)
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if tweak != nil {
		tweak(cfg)
	}
	var r io.Reader
	if tty != "" {
		r = strings.NewReader(tty)
	}
	err = runInit(st, testSem(), plainProf, &cfg.Config, r)
	return out.String(), err
}

func initRel(parts ...string) string {
	return filepath.Join(append([]string{".tanya"}, parts...)...)
}

func TestRunInitReportInteractiveYes(t *testing.T) {
	dir := initWorkdir(t)
	got, err := runInitStrip(t, modeRich, "y\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "初始化工作区 "+homePath(dir)+"\n") {
		t.Errorf("报告应以工作区开头:\n%s", got)
	}
	for _, want := range []string{
		MsgInitAskIgnore,
		MsgInitTagNew + "  " + initRel("sessions") + "\n",
		MsgInitTagNew + "  " + initRel(".gitignore") + "\n",
		MsgInitTagNew + "  AGENTS.md\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("报告缺少 %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"会话目录", "下一步", "会话与历史", "项目说明骨架"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("报告不应含 %q:\n%s", unwanted, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".tanya", ".gitignore")); err != nil {
		t.Errorf("确认后应写入忽略文件: %v", err)
	}
}

func TestRunInitReportNonInteractive(t *testing.T) {
	dir := initWorkdir(t)
	got, err := runInitStrip(t, modeRich, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, MsgInitAskIgnore) {
		t.Errorf("非交互不应提问:\n%s", got)
	}
	if want := MsgInitTagNew + "  " + initRel(".gitignore"); !strings.Contains(got, want) {
		t.Errorf("非交互应直接新建忽略文件:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tanya", ".gitignore")); err != nil {
		t.Errorf("非交互应写入忽略文件: %v", err)
	}
	if want := MsgInitTagNew + "  AGENTS.md\n"; !strings.Contains(got, want) {
		t.Errorf("报告缺少 %q:\n%s", want, got)
	}
	if strings.Contains(got, "下一步") {
		t.Errorf("报告不应含下一步提示:\n%s", got)
	}
}

func TestRunInitEnterDefaultsYes(t *testing.T) {
	dir := initWorkdir(t)
	got, err := runInitStrip(t, modeRich, "\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := MsgInitTagNew + "  " + initRel(".gitignore"); !strings.Contains(got, want) {
		t.Errorf("回车应视为同意并新建忽略文件:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tanya", ".gitignore")); err != nil {
		t.Errorf("回车后应写入忽略文件: %v", err)
	}
}

func TestRunInitDeclined(t *testing.T) {
	dir := initWorkdir(t)
	for _, in := range []string{"n\n", "no\n"} {
		got, err := runInitStrip(t, modeRich, in)
		if err != nil {
			t.Fatal(err)
		}
		if want := MsgInitTagSkip + "  " + initRel(".gitignore") + "  " + workspace.MsgInitSkipDeclined; !strings.Contains(got, want) {
			t.Errorf("%q 应视为拒绝:\n%s", in, got)
		}
		if _, err := os.Stat(filepath.Join(dir, ".tanya", ".gitignore")); !os.IsNotExist(err) {
			t.Errorf("拒绝后不应写入忽略文件: %v", err)
		}
	}
}

func TestRunInitEOFDeclined(t *testing.T) {
	dir := initWorkdir(t)
	st, out, _ := initStreams(t, modeRich)
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if err := runInit(st, testSem(), plainProf, &cfg.Config, strings.NewReader("")); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if want := MsgInitTagSkip + "  " + initRel(".gitignore") + "  " + workspace.MsgInitSkipDeclined; !strings.Contains(got, want) {
		t.Errorf("EOF 应视为拒绝:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tanya", ".gitignore")); !os.IsNotExist(err) {
		t.Errorf("EOF 后不应写入忽略文件: %v", err)
	}
}

func TestRunInitIdempotent(t *testing.T) {
	initWorkdir(t)
	if _, err := runInitStrip(t, modeRich, "y\n"); err != nil {
		t.Fatal(err)
	}
	again, err := runInitStrip(t, modeRich, "y\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(again, MsgInitTagNew) {
		t.Errorf("二次运行不应有新建项:\n%s", again)
	}
	if strings.Contains(again, MsgInitAskIgnore) {
		t.Errorf("忽略文件已存在时不应再提问:\n%s", again)
	}
	for _, want := range []string{
		MsgInitTagOld + "  " + initRel("sessions"),
		MsgInitTagOld + "  " + initRel(".gitignore"),
		MsgInitTagOld + "  AGENTS.md",
	} {
		if !strings.Contains(again, want) {
			t.Errorf("二次运行缺少 %q:\n%s", want, again)
		}
	}
}

func TestRunInitGlobalReportsSessionDir(t *testing.T) {
	dir := initWorkdir(t)
	got, err := runInitStripTweak(t, modeRich, "y\n", func(c *config.Config) {
		c.SessionMode = "global"
		c.DataDir = t.TempDir()
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "  会话目录 ") {
		t.Errorf("非本地落点应如实报告会话目录:\n%s", got)
	}
	if strings.Contains(got, "  会话目录 "+homePath(filepath.Join(dir, ".tanya", "sessions"))) {
		t.Errorf("global 落点不应报成本地会话目录:\n%s", got)
	}
	if !strings.Contains(got, MsgInitTagNew+"  AGENTS.md") {
		t.Errorf("报告缺少条目:\n%s", got)
	}
}

func TestRunInitPlainKeepsReport(t *testing.T) {
	initWorkdir(t)
	got, err := runInitStrip(t, modePlain, "n\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, MsgInitTagNew+"  "+initRel("sessions")) {
		t.Errorf("plain 下报告仍应可见:\n%s", got)
	}
	if strings.ContainsAny(got, "\x1b") {
		t.Errorf("plain 不应含转义: %q", got)
	}
}

func TestRunInitFailsOnBlockedPath(t *testing.T) {
	dir := initWorkdir(t)
	if err := os.Mkdir(filepath.Join(dir, "AGENTS.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runInitStrip(t, modeRich, "n\n"); err == nil {
		t.Fatal("应报错")
	}
}
