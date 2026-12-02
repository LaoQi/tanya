package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/texts"
)

func isolateHomeWorkdir(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	return initWorkdir(t)
}

func initConfig(t *testing.T) *agent.Config {
	t.Helper()
	dir := t.TempDir()
	return &agent.Config{
		BaseURL:          "https://api.openai.com/v1",
		Model:            "deepseek-v4-flash",
		UserAgent:        "tanya/dev",
		ApiProtocol:      "responses",
		SessionMode:      "auto",
		LocalDir:         ".tanya",
		DataDir:          filepath.Join(dir, "global"),
		ConfigPath:       filepath.Join(dir, "config.yaml"),
		AutoArchive:      true,
		ArchiveThreshold: agent.DefaultArchiveThreshold,
		ArchiveKeep:      agent.DefaultArchiveKeep,
	}
}

func scaffoldEntryOf(t *testing.T, rep *scaffoldReport, rel string) scaffoldEntry {
	t.Helper()
	path := filepath.Join(rep.Workspace, filepath.FromSlash(rel))
	for _, e := range rep.Entries {
		if e.Path == path {
			return e
		}
	}
	t.Fatalf("报告缺少条目 %s: %+v", rel, rep.Entries)
	return scaffoldEntry{}
}

func initYes() scaffoldOptions { return scaffoldOptions{ConfirmIgnore: func() bool { return true }} }

func TestInitWorkspaceFresh(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rep, err := scaffoldWorkspace(initConfig(t), initYes())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Workspace != cwd {
		t.Errorf("工作区: %q want %q", rep.Workspace, cwd)
	}
	if rep.SessionDir != filepath.Join(cwd, ".tanya", "sessions") {
		t.Errorf("会话目录应落在新建的工作区标记内: %q", rep.SessionDir)
	}
	for _, rel := range []string{".tanya/sessions", ".tanya/README", ".tanya/.gitignore", "AGENTS.md"} {
		if e := scaffoldEntryOf(t, rep, rel); e.Action != scaffoldCreated {
			t.Errorf("%s 应新建: %+v", rel, e)
		}
	}
	if fi, err := os.Stat(filepath.Join(cwd, ".tanya", "sessions")); err != nil || !fi.IsDir() {
		t.Errorf(".tanya/sessions 应为目录: %v %v", fi, err)
	}
	b, err := os.ReadFile(filepath.Join(cwd, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "# "+filepath.Base(cwd)+"\n") {
		t.Errorf("骨架应以目录名为标题: %q", string(b))
	}
	if !strings.Contains(string(b), "## 项目说明") || !strings.Contains(string(b), "## 构建与测试") {
		t.Errorf("骨架缺少小节: %q", string(b))
	}
	ig, err := os.ReadFile(filepath.Join(cwd, ".tanya", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(ig) != ignoreFileContent {
		t.Errorf("忽略文件内容: %q", string(ig))
	}
}

func TestInitWorkspaceIdempotent(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	cfg := initConfig(t)
	first, err := scaffoldWorkspace(cfg, initYes())
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(cwd, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := scaffoldWorkspace(cfg, initYes())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rep.Entries {
		if e.Action != scaffoldExists {
			t.Errorf("二次运行应全部跳过创建: %+v", e)
		}
	}
	after, err := os.ReadFile(filepath.Join(cwd, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("二次运行不应改写 AGENTS.md")
	}
	if first.SessionDir != rep.SessionDir {
		t.Errorf("会话目录应稳定: %q → %q", first.SessionDir, rep.SessionDir)
	}
}

func TestInitKeepsExistingAgents(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	if err := os.WriteFile(filepath.Join(cwd, "AGENTS.md"), []byte("哨兵\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := scaffoldWorkspace(initConfig(t), initYes())
	if err != nil {
		t.Fatal(err)
	}
	if e := scaffoldEntryOf(t, rep, "AGENTS.md"); e.Action != scaffoldExists {
		t.Errorf("已有 AGENTS.md 应只报告: %+v", e)
	}
	b, err := os.ReadFile(filepath.Join(cwd, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "哨兵\n" {
		t.Errorf("已有内容不得改动: %q", string(b))
	}
	if e := scaffoldEntryOf(t, rep, ".tanya/sessions"); e.Action != scaffoldCreated {
		t.Errorf("仍应建立工作区标记: %+v", e)
	}
}

func TestInitIgnoreDefaultCreate(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	rep, err := scaffoldWorkspace(initConfig(t), scaffoldOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if e := scaffoldEntryOf(t, rep, ".tanya/.gitignore"); e.Action != scaffoldCreated {
		t.Errorf("没有确认回调（非交互）时应直接新建: %+v", e)
	}
	b, err := os.ReadFile(filepath.Join(cwd, ".tanya", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != ignoreFileContent {
		t.Errorf("忽略文件内容: %q", string(b))
	}
}

func TestInitIgnoreDeclined(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	rep, err := scaffoldWorkspace(initConfig(t), scaffoldOptions{ConfirmIgnore: func() bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	e := scaffoldEntryOf(t, rep, ".tanya/.gitignore")
	if e.Action != scaffoldSkipped || e.Reason != texts.MsgInitSkipDeclined {
		t.Errorf("应报告跳过与原因: %+v", e)
	}
	if _, err := os.Stat(filepath.Join(cwd, ".tanya", ".gitignore")); !os.IsNotExist(err) {
		t.Errorf("拒绝后不应落盘: %v", err)
	}
}

func TestInitPartialWorkspace(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	if err := os.MkdirAll(filepath.Join(cwd, ".tanya", "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	rep, err := scaffoldWorkspace(initConfig(t), initYes())
	if err != nil {
		t.Fatal(err)
	}
	if e := scaffoldEntryOf(t, rep, ".tanya/sessions"); e.Action != scaffoldExists {
		t.Errorf("已有会话目录应只报告: %+v", e)
	}
	if e := scaffoldEntryOf(t, rep, "AGENTS.md"); e.Action != scaffoldCreated {
		t.Errorf("缺 AGENTS.md 时应补齐: %+v", e)
	}
}

func TestInitFailOnBlockedPaths(t *testing.T) {
	cases := []struct {
		name string
		rel  string
		want string
		dir  bool
	}{
		{"AGENTS.md 是目录", "AGENTS.md", texts.MsgInitNotFile, true},
		{"sessions 是文件", ".tanya/sessions", texts.MsgInitNotDir, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			isolateHomeWorkdir(t)
			cwd, _ := os.Getwd()
			path := filepath.Join(cwd, filepath.FromSlash(c.rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			var err error
			if c.dir {
				err = os.Mkdir(path, 0o755)
			} else {
				err = os.WriteFile(path, []byte("x"), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			_, err = scaffoldWorkspace(initConfig(t), initYes())
			if err == nil {
				t.Fatal("应报错")
			}
			if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误应指明路径与原因: %v", err)
			}
		})
	}
}

func TestInitThenNewUsesLocalSession(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	cfg := initConfig(t)
	if _, err := scaffoldWorkspace(cfg, initYes()); err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dir, ok := a.SessionDir()
	if want := filepath.Join(cwd, ".tanya", "sessions"); !ok || dir != want {
		t.Errorf("init 后 auto 应落本地工作区: got %q ok=%v want %q", dir, ok, want)
	}
	if p := a.Workspace(); p != cwd {
		t.Errorf("工作区: %q want %q", p, cwd)
	}
}

func TestInitExplicitGlobalKeepsMarker(t *testing.T) {
	isolateHomeWorkdir(t)
	cfg := initConfig(t)
	cfg.SessionMode = "global"
	rep, err := scaffoldWorkspace(cfg, initYes())
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(cfg.DataDir, "workspaces"); !strings.HasPrefix(rep.SessionDir, want) ||
		!strings.HasSuffix(rep.SessionDir, "sessions") {
		t.Errorf("显式 global 应如实报告落点: %q（应在 %s 下）", rep.SessionDir, want)
	}
	if e := scaffoldEntryOf(t, rep, ".tanya/sessions"); e.Action != scaffoldCreated {
		t.Errorf("工作区标记仍应创建: %+v", e)
	}
}

func TestInitReadmeContent(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	rep, err := scaffoldWorkspace(initConfig(t), initYes())
	if err != nil {
		t.Fatal(err)
	}
	if e := scaffoldEntryOf(t, rep, ".tanya/README"); e.Action != scaffoldCreated {
		t.Errorf(".tanya/README 应新建: %+v", e)
	}
	b, err := os.ReadFile(filepath.Join(cwd, ".tanya", "README"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tanya", "请勿删除", "sessions/", "archive/", "run/"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("README 缺少 %q:\n%s", want, b)
		}
	}
	if _, err := os.Stat(filepath.Join(cwd, ".tanya", "README.md")); !os.IsNotExist(err) {
		t.Error("不应创建 README.md（文件名固定为 README）")
	}
}

func TestInitReadmeNotOverwritten(t *testing.T) {
	isolateHomeWorkdir(t)
	cwd, _ := os.Getwd()
	if err := os.MkdirAll(filepath.Join(cwd, ".tanya"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cwd, ".tanya", "README")
	if err := os.WriteFile(path, []byte("用户自定内容\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := scaffoldWorkspace(initConfig(t), initYes())
	if err != nil {
		t.Fatal(err)
	}
	if e := scaffoldEntryOf(t, rep, ".tanya/README"); e.Action != scaffoldExists {
		t.Errorf("既有 README 应跳过: %+v", e)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "用户自定内容\n" {
		t.Errorf("不应改写既有 README: %q", b)
	}
}
