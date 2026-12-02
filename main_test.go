package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/LaoQi/battlelab/ctty"
	"github.com/LaoQi/tanya/cli"
	"github.com/LaoQi/tanya/config"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/texts"
)

func TestConfigExampleEmbedded(t *testing.T) {
	if strings.TrimSpace(configExampleFile) == "" {
		t.Fatal("嵌入的 config.example.yaml 为空")
	}
	if !strings.HasSuffix(configExampleFile, "\n") {
		t.Error("嵌入文本应以换行结尾")
	}
	if strings.Contains(configExampleFile, "\r") {
		t.Error("嵌入文本不应含 CR")
	}
}

func TestConfigExampleMatchesDefaults(t *testing.T) {
	var got config.Config
	if err := yaml.Unmarshal([]byte(configExampleFile), &got); err != nil {
		t.Fatalf("示例应可被 yaml 解析: %v", err)
	}
	want := config.Default()
	checks := []struct {
		key  string
		got  string
		want string
	}{
		{"base_url", got.BaseURL, want.BaseURL},
		{"api_key", got.APIKey, want.APIKey},
		{"model", got.Model, want.Model},
		{"temperature", strconv.FormatFloat(got.Temperature, 'g', -1, 64), strconv.FormatFloat(want.Temperature, 'g', -1, 64)},
		{"data_dir", expandTilde(got.DataDir), want.DataDir},
		{"log_file", expandTilde(got.LogFile), want.LogFile},
		{"session_mode", got.SessionMode, want.SessionMode},
		{"image_detail", got.ImageDetail, want.ImageDetail},
		{"image_max_bytes", strconv.Itoa(got.ImageMaxBytes), strconv.Itoa(want.ImageMaxBytes)},
		{"image_resize", strconv.FormatBool(got.ImageResize), strconv.FormatBool(want.ImageResize)},
		{"tool_output_lines", strconv.Itoa(got.ToolOutputLines), strconv.Itoa(want.ToolOutputLines)},
		{"max_retries", strconv.Itoa(got.MaxRetries), strconv.Itoa(want.MaxRetries)},
		{"shell", got.Shell, want.Shell},
		{"handoff_hint_tokens", strconv.Itoa(got.HandoffHintTokens), strconv.Itoa(want.HandoffHintTokens)},
	}
	covered := make(map[string]bool, len(checks))
	for _, c := range checks {
		covered[c.key] = true
		if c.got != c.want {
			t.Errorf("示例的 %s = %q，代码默认值 = %q", c.key, c.got, c.want)
		}
	}
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(configExampleFile), &node); err != nil {
		t.Fatalf("示例应可被 yaml 解析: %v", err)
	}
	if len(node.Content) == 0 || node.Content[0].Kind != yaml.MappingNode {
		t.Fatal("示例应为顶层 yaml 映射")
	}
	root := node.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if key := root.Content[i].Value; !covered[key] {
			t.Errorf("示例显式键 %q 未纳入默认值比对", key)
		}
	}
}

func expandTilde(p string) string {
	if !strings.HasPrefix(p, "~/") {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, p[2:])
}

func TestApplyModel(t *testing.T) {
	base := config.Default().Model
	cases := []struct{ name, in, want string }{
		{"空串不覆盖", "", base},
		{"纯空白不覆盖", "  \t ", base},
		{"有值覆盖", "gpt-5", "gpt-5"},
		{"去首尾空白", "  gpt-5  ", "gpt-5"},
	}
	for _, c := range cases {
		cfg := config.Default()
		cfg.ConfigPath = cfg.Path
		applyModel(cfg, c.in)
		if cfg.Model != c.want {
			t.Errorf("%s: Model = %q, want %q", c.name, cfg.Model, c.want)
		}
		if err := cfg.Validate(); err != nil {
			t.Errorf("%s: 覆盖后应通过校验: %v", c.name, err)
		}
	}
}

func TestApplyModelBeatsEnv(t *testing.T) {
	t.Setenv("TANYA_MODEL", "env-model")
	cfg, err := config.Load(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatalf("加载配置: %v", err)
	}
	if cfg.Model != "env-model" {
		t.Fatalf("env 应先于默认值生效: %q", cfg.Model)
	}
	applyModel(cfg, "cli-model")
	if cfg.Model != "cli-model" {
		t.Errorf("命令行应覆盖 env: %q", cfg.Model)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("覆盖后应通过校验: %v", err)
	}
}

func TestRootRefusalMatrix(t *testing.T) {
	refusedByDefault := ctty.IsRoot()
	cases := []struct {
		env     string
		refused bool
	}{
		{"", refusedByDefault},
		{"1", false},
		{"true", refusedByDefault},
		{"0", refusedByDefault},
	}
	for _, c := range cases {
		t.Setenv(envAllowRoot, c.env)
		err := rootRefusal()
		if (err != nil) != c.refused {
			t.Errorf("%s=%q: err = %v, want refused=%v", envAllowRoot, c.env, err, c.refused)
			continue
		}
		if err != nil && err.Error() != texts.MsgRootRefused {
			t.Errorf("%s=%q: 文案 = %q, want %q", envAllowRoot, c.env, err.Error(), texts.MsgRootRefused)
		}
	}
}

func TestEnvSectionNoCwdAndGolden(t *testing.T) {
	got := envSection()
	want := "# 环境\n" +
		"OS: " + runtime.GOOS + "/" + runtime.GOARCH + "\n" +
		"TIMEOUT: 默认 60s（interactive 时 300s），上限 900s\n" +
		"OUTPUT: stdout/stderr 头尾各 30KB，中间截断\n"
	if got != want {
		t.Errorf("envSection 全串不匹配:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "CWD:") {
		t.Error("env 头部不应含 CWD 行（agent 不再感知工作区）")
	}
}

func TestSystemPromptHasDestructiveOpGuard(t *testing.T) {
	for _, want := range []string{".tanya/", "sessions/", "archive/", "run/", "破坏性操作", "单独一步执行", "先查看再动手"} {
		if !strings.Contains(systemPromptFile, want) {
			t.Errorf("内置提示词缺少护栏片段 %q", want)
		}
	}
	if !strings.Contains(systemPromptFile, "只删除自己创建的东西") {
		return
	}
	t.Error("护栏不应使用所有权断言（已被行为指令取代）")
}

func TestSystemBaseAppendsEnvAfterPrompt(t *testing.T) {
	base := systemBase()
	if !strings.HasPrefix(base, strings.TrimRight(systemPromptFile, "\n")) {
		t.Error("内置提示词应在基座最前")
	}
	if !strings.Contains(base, "\n\n# 环境\n") {
		t.Errorf("环境段应紧随内置提示词之后: %q", base)
	}
}

type fakeConsole struct {
	stdin   readline.Lease
	stdinN  int
	stderr  error
	full    readline.Lease
	fullErr error
}

func (c *fakeConsole) BeginRead() error                      { return nil }
func (c *fakeConsole) EndRead()                              {}
func (c *fakeConsole) Sane()                                 {}
func (c *fakeConsole) ReadEvent() (readline.Event, error)    { return readline.Event{}, io.EOF }
func (c *fakeConsole) Subscribe(func(readline.Event)) func() { return func() {} }

func (c *fakeConsole) SubscribeKeys(func(readline.Event)) func() { return func() {} }
func (c *fakeConsole) Size() (readline.Size, bool)               { return readline.Size{}, false }
func (c *fakeConsole) LendStdin() (readline.Lease, error)        { c.stdinN++; return c.stdin, c.stderr }
func (c *fakeConsole) LendFull(*exec.Cmd, io.Writer) (readline.Lease, error) {
	return c.full, c.fullErr
}

type fakeLease struct{ f *os.File }

func (l fakeLease) Stdin() *os.File { return l.f }
func (l fakeLease) Release()        {}

func TestConsoleForShellAdapter(t *testing.T) {
	f, err := os.CreateTemp("", "tanya-adapter-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	c := consoleForShell{&fakeConsole{stdin: fakeLease{f}, full: fakeLease{f}}}
	lease, err := c.LendStdin()
	if err != nil || lease == nil {
		t.Fatalf("LendStdin 应透传租约: %v %v", lease, err)
	}
	if lease.Stdin() != f {
		t.Error("租约应交出同一 stdin 文件")
	}
	lease.Release()
	full, err := c.LendFull(nil, nil)
	if err != nil || full == nil || full.Stdin() != f {
		t.Fatalf("LendFull 应透传租约: %v %v", full, err)
	}

	want := errors.New("无控制终端")
	bad := consoleForShell{&fakeConsole{stderr: want, fullErr: want}}
	if l, err := bad.LendStdin(); l != nil || !errors.Is(err, want) {
		t.Errorf("借出失败应原样回传错误: %v %v", l, err)
	}
	if l, err := bad.LendFull(nil, nil); l != nil || !errors.Is(err, want) {
		t.Errorf("借出失败应原样回传错误: %v %v", l, err)
	}
}

func TestApplyWorkspace(t *testing.T) {
	base := t.TempDir()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	empty := ""
	if err := applyWorkspace(&empty); err != nil {
		t.Errorf("空值应直接返回: %v", err)
	}
	if err := applyWorkspace(nil); err != nil {
		t.Errorf("nil 应直接返回: %v", err)
	}

	if err := applyWorkspace(&base); err != nil {
		t.Fatalf("应切到目标目录: %v", err)
	}
	got, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(got) != filepath.Clean(base) {
		t.Errorf("cwd = %q, want %q", got, base)
	}

	bad := filepath.Join(base, "no-such-dir")
	if err := applyWorkspace(&bad); err == nil {
		t.Error("无效目录应报错")
	} else if !strings.Contains(err.Error(), bad) {
		t.Errorf("错误应包含目录名: %v", err)
	}
}

func TestHasSubcommand(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-p"}, false},
		{[]string{"hello"}, false},
		{[]string{"ask", "问题"}, true},
		{[]string{"-p", "ask", "问题"}, true},
		{[]string{"init"}, true},
		{[]string{"config"}, true},
		{[]string{"attach", "--list"}, true},
	}
	for _, c := range cases {
		if got := hasSubcommand(c.args); got != c.want {
			t.Errorf("hasSubcommand(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}

func TestLookupFlag(t *testing.T) {
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	cli.RegisterFlags(fs)
	if v, ok := lookupFlag(fs, cli.WorkspaceFlag); !ok || v != "" {
		t.Errorf("未给值时 = (%q, %v), want (\"\", true)", v, ok)
	}
	if _, ok := lookupFlag(fs, "no-such-flag"); ok {
		t.Error("未登记的选项应返回 false")
	}
}

// TestWorkspaceLongFlagSuppressesReinject 钉住 --workspace 与 -C 同权：
// 已用长名指定工作区时不应再注入一次（否则 argv 会出现两份目录）。
func TestWorkspaceLongFlagSuppressesReinject(t *testing.T) {
	if cli.WorkspaceLongFlag != "workspace" {
		t.Fatalf("长名应为 workspace，得到 %q", cli.WorkspaceLongFlag)
	}
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	cli.RegisterFlags(fs)
	if err := fs.Parse([]string{"--workspace", "/tmp/x"}); err != nil {
		t.Fatal(err)
	}
	if v, ok := lookupFlag(fs, cli.WorkspaceLongFlag); !ok || v != "/tmp/x" {
		t.Errorf("长名取值 = (%q, %v)", v, ok)
	}
	if v, ok := lookupFlag(fs, cli.WorkspaceFlag); !ok || v != "/tmp/x" {
		t.Errorf("长短名应共享同一变量，短名取值 = (%q, %v)", v, ok)
	}
}
