package diag

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const envCrashChild = "DIAG_CRASH_CHILD"

// TestMain 让子进程在进入测试框架前就 panic：testing 会 recover 测试函数内的
// panic，走不到 runtime 的崩溃路径，必须在 m.Run 之前崩。
func TestMain(m *testing.M) {
	if path := os.Getenv(envCrashChild); path != "" {
		if err := SetupCrash(path, "=== child header ==="); err != nil {
			fmt.Fprintln(os.Stderr, "setup crash:", err)
			os.Exit(3)
		}
		panic("diag-test-boom")
	}
	os.Exit(m.Run())
}

func TestLogLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tanya.log")
	lg, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	lg.now = func() time.Time { return time.Date(2026, 12, 1, 2, 9, 9, 0, time.UTC) }
	lg.pid = func() int { return 4242 }
	lg.Warn("config", "palette 项 \"foo\" 未知，已忽略")
	lg.Error("repl", "回合失败: 上游 502")
	lg.Warn("multi", "第一行\n第二行")
	lg.Error("tail", "错误: 无效主题\n")
	lg.Warn("head", "\n带前导换行")
	if err := lg.Close(); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	// 未注入定位信息时：ws 与 session 都记 -（pid 恒有，测试替换成定值）
	want := []string{
		"2026-12-01T02:09:09Z WARN  config   pid=4242 ws=- session=- palette 项 \"foo\" 未知，已忽略",
		"2026-12-01T02:09:09Z ERROR repl     pid=4242 ws=- session=- 回合失败: 上游 502",
		`2026-12-01T02:09:09Z WARN  multi    pid=4242 ws=- session=- 第一行\n第二行`,
		"2026-12-01T02:09:09Z ERROR tail     pid=4242 ws=- session=- 错误: 无效主题",
		"2026-12-01T02:09:09Z WARN  head     pid=4242 ws=- session=- 带前导换行",
	}
	for _, w := range want {
		if !strings.Contains(got, w+"\n") {
			t.Errorf("缺少行 %q；实际:\n%s", w, got)
		}
	}
	if n := strings.Count(got, "\n"); n != len(want) {
		t.Errorf("行数 %d，期望 %d（多行消息必须压成一条）:\n%s", n, len(want), got)
	}
}

func TestNilLoggerAndClosed(t *testing.T) {
	var nilLg *Logger
	nilLg.Warn("x", "y") // 不得 panic
	nilLg.Close()

	lg, err := Open(filepath.Join(t.TempDir(), "a.log"))
	if err != nil {
		t.Fatal(err)
	}
	lg.Close()
	lg.Warn("x", "关闭后写") // 不得 panic，也不得写出任何东西
}

func TestWriteFailureDisablesSilently(t *testing.T) {
	lg, err := Open(filepath.Join(t.TempDir(), "b.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err := lg.f.Close(); err != nil { // 绕过 Close，让 Write 失败
		t.Fatal(err)
	}
	lg.Warn("x", "第一次失败")
	if !lg.disabled {
		t.Error("写失败后应自禁用")
	}
	lg.Warn("x", "再次调用") // 不得 panic
}

func TestOpenBadDir(t *testing.T) {
	if _, err := Open(filepath.Join("/proc", "diag-should-fail", "tanya.log")); err == nil {
		t.Fatal("不可写的父目录应报错")
	}
}

func TestOneLine(t *testing.T) {
	cases := map[string]string{
		"a\nb":   `a\nb`,
		"a\r\nb": `a\nb`,
		"a\rb":   "ab",
		"单行":     "单行",
		"a\n\nb": `a\n\nb`,
		"":       "",
		"tail\n": `tail\n`,
	}
	for in, want := range cases {
		if got := OneLine(in); got != want {
			t.Errorf("OneLine(%q) = %q, want %q", in, got, want)
		}
	}
}

// panic 落盘：任意 goroutine 的未捕获 panic 都要进 crash.log（这里在 TestMain 里崩）。
func TestSetupCrashCapturesPanic(t *testing.T) {
	path := filepath.Join(t.TempDir(), CrashName)
	cmd := exec.Command(os.Args[0], "-test.run=TestSetupCrashCapturesPanic")
	cmd.Env = append(os.Environ(), envCrashChild+"="+path)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("子进程应因 panic 非零退出，实际成功；输出:\n%s", out)
	}
	b, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatalf("crash.log 未生成: %v；子进程输出:\n%s", rerr, out)
	}
	got := string(b)
	for _, want := range []string{"=== child header ===", "panic: diag-test-boom", "goroutine "} {
		if !strings.Contains(got, want) {
			t.Errorf("crash.log 缺少 %q；实际:\n%s", want, got)
		}
	}
	st, serr := os.Stat(path)
	if serr != nil {
		t.Fatal(serr)
	}
	if perm := st.Mode().Perm(); perm != 0o600 {
		t.Errorf("crash.log 权限 %o，期望 600", perm)
	}
}

// TestContextColumns 锁住定位列：ws 与 session 每次写盘现取（会话会切换），
// 空值记 -、路径里的空格转下划线（列按 token 切分）。
func TestContextColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tanya.log")
	lg, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	lg.now = func() time.Time { return time.Date(2026, 12, 1, 2, 9, 9, 0, time.UTC) }
	lg.pid = func() int { return 7 }
	session := "20261201-020909"
	lg.SetContext(func() Context { return Context{Workspace: "/home/user/my project", Session: session} })
	lg.Warn("agent", "请求重试 1/2（500ms 后）: API 错误 503")
	session = "20261201-021500"
	lg.Error("repl", "错误: 连接失败")
	lg.Close()

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	want := []string{
		"2026-12-01T02:09:09Z WARN  agent    pid=7 ws=/home/user/my_project session=20261201-020909 请求重试 1/2（500ms 后）: API 错误 503",
		"2026-12-01T02:09:09Z ERROR repl     pid=7 ws=/home/user/my_project session=20261201-021500 错误: 连接失败",
	}
	for _, w := range want {
		if !strings.Contains(got, w+"\n") {
			t.Errorf("缺少行 %q；实际:\n%s", w, got)
		}
	}
}
