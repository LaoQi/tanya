package repl

import (
	"errors"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/render/theme"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/battlelab/tools/shell"
	"github.com/LaoQi/tanya/texts"
)

func TestTurnSepTimeOnly(t *testing.T) {
	out := turnSep(term.Profile{TTY: true, Colors: term.Level16}, testSem(), 0, 0)
	plain := term.Strip(out)
	if !regexp.MustCompile(`^\n──── \d{2}:\d{2}:\d{2}\n$`).MatchString(plain) {
		t.Errorf("回合分隔线格式不符: %q", plain)
	}
	if !strings.HasPrefix(out, "\n\x1b[32m") || !strings.HasSuffix(out, "\x1b[0m\n") {
		t.Errorf("回合分隔线应整体 Ok 包裹且有前导尾随换行: %q", out)
	}
	if strings.Contains(plain, "回合") {
		t.Errorf("无耗时时不应出现耗时字段: %q", plain)
	}
}

func TestTurnSepWithDuration(t *testing.T) {
	plain := term.Strip(turnSep(term.Profile{TTY: true, Colors: term.Level16}, testSem(), 12*time.Second+400*time.Millisecond, 0))
	if !regexp.MustCompile(`^\n──── \d{2}:\d{2}:\d{2} · 回合 12\.4s\n$`).MatchString(plain) {
		t.Errorf("带耗时分隔线格式不符: %q", plain)
	}
}

func TestTurnSepNoColor(t *testing.T) {
	out := turnSep(term.Profile{TTY: true, Colors: term.LevelNone}, testSem(), time.Second, 0)
	if strings.Contains(out, "\x1b[") {
		t.Errorf("无色环境不应出现 SGR: %q", out)
	}
	if !regexp.MustCompile(`^\n──── \d{2}:\d{2}:\d{2} · 回合 1\.0s\n$`).MatchString(out) {
		t.Errorf("无色环境文本格式不符: %q", out)
	}
}

func TestTurnSepNonTTYBypass(t *testing.T) {
	nonTTY := term.Profile{TTY: false, Colors: term.LevelNone}
	if out := turnSep(nonTTY, testSem(), 0, 0); out != "" {
		t.Errorf("非 TTY 不应打印分隔线: %q", out)
	}
	if out := turnSep(nonTTY, testSem(), 3*time.Second, 0); out != "" {
		t.Errorf("非 TTY 不应打印带耗时分隔线: %q", out)
	}
}

// TestTurnSepFullWidth 锁住满宽形态：整行恰好 cols-1 列——宽度按显示列计算
// （时间戳含 CJK，按 rune/字节算会多出 2 列并触发终端折行）。
func TestTurnSepFullWidth(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	plain := term.Strip(turnSep(prof, testSem(), 12*time.Second+400*time.Millisecond, 100))
	if !strings.HasPrefix(plain, "\n") || !strings.HasSuffix(plain, "\n") {
		t.Fatalf("分隔线应有前导尾随换行: %q", plain)
	}
	line := strings.Trim(plain, "\n")
	if strings.ContainsRune(line, '\n') {
		t.Fatalf("满宽分隔线应为单行: %q", line)
	}
	if w := term.Width(line); w != 99 {
		t.Errorf("满宽分隔线应恰好 99 列（cols-1），实际 %d: %q", w, line)
	}
	if !regexp.MustCompile(`^──── \d{2}:\d{2}:\d{2} · 回合 12\.4s ─+$`).MatchString(line) {
		t.Errorf("形态应为「前导横线 + 文字 + 横线补到行尾」: %q", line)
	}
}

// TestTurnSepFullWidthAcrossCols 遍历常见列数，断言永不超出 cols-1（写满最后一列会 pending-wrap）。
func TestTurnSepFullWidthAcrossCols(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.Level16}
	for _, cols := range []int{1, 10, 20, 40, 60, 100, 268} {
		line := strings.Trim(term.Strip(turnSep(prof, testSem(), 5*time.Second, cols)), "\n")
		if strings.ContainsRune(line, '\n') {
			t.Errorf("cols=%d 分隔线应为单行: %q", cols, line)
		}
		if w := term.Width(line); w > cols-1 {
			t.Errorf("cols=%d 分隔线超宽（%d 列 > %d）: %q", cols, w, cols-1, line)
		}
	}
}

// TestTurnSepFullWidthSingleLine 锁住「时间戳 + 横线」不产生额外折行：整块只有首尾两个换行。
func TestTurnSepFullWidthSingleLine(t *testing.T) {
	out := turnSep(term.Profile{TTY: true, Colors: term.Level16}, testSem(), 0, 80)
	if n := strings.Count(out, "\n"); n != 2 {
		t.Errorf("满宽分隔线应只有首尾换行，实际 %d 个: %q", n, out)
	}
}

// TestTurnSepKeepsTextIntact 锁住「横线只补在文字之后」的核心收益：终端窄到必须截断时，
// 被截掉的是行尾横线，前导横线与时间戳、耗时完整保留——文字不会被切、也不会被 pending-wrap 挤走。
func TestTurnSepKeepsTextIntact(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	re := regexp.MustCompile(`^──── \d{2}:\d{2}:\d{2} · 回合 12\.4s`)
	for _, cols := range []int{30, 40, 60, 268} {
		line := strings.Trim(term.Strip(turnSep(prof, testSem(), 12*time.Second+400*time.Millisecond, cols)), "\n")
		if !re.MatchString(line) {
			t.Errorf("cols=%d 文字应完整保留在行首: %q", cols, line)
		}
		if w := term.Width(line); w > cols-1 {
			t.Errorf("cols=%d 超宽 %d 列: %q", cols, w, line)
		}
	}
}

func TestTurnDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{0, "0ms"},
		{900 * time.Millisecond, "900ms"},
		{time.Second, "1.0s"},
		{12*time.Second + 400*time.Millisecond, "12.4s"},
		{63 * time.Second, "1m03s"},
		{754 * time.Second, "12m34s"},
		{time.Hour + 2*time.Minute, "1h02m"},
	}
	for _, c := range cases {
		if got := turnDuration(c.in); got != c.want {
			t.Errorf("turnDuration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTurnGapOnce(t *testing.T) {
	r, buf, _ := newTestREPL(t, newFakeTerm())
	turn := r.beginTurn(nil)
	turn.Handle(agent.Event{Kind: agent.EventReasoning})
	turn.Handle(agent.Event{Kind: agent.EventReasoning})
	if buf.String() != "\n" {
		t.Errorf("首个事件前应恰好补一个空行且无其他输出: %q", buf.String())
	}
	turn.Handle(agent.Event{Kind: agent.EventToolStart, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`})
	turn.Handle(agent.Event{Kind: agent.EventToolEnd, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`,
		Result: agent.ToolResult{Meta: &shell.Result{Command: "echo hi", ExitCode: 0}}})
	if !strings.Contains(buf.String(), "▸ vbash$") || !strings.Contains(buf.String(), "↳ exit 0") {
		t.Errorf("事件应送达工具视图: %q", buf.String())
	}
}

// TestTurnEndStopsHeartbeat 锁住等待期被打断（无 content / 无工具事件）时的收口：
// turn.End 必须停掉心跳，否则它会一直写到下一次请求、糊掉提示符。
func TestTurnEndStopsHeartbeat(t *testing.T) {
	r, out, errb := newTestREPL(t, newFakeTerm())
	r.view.heart.interval = 2 * time.Millisecond
	turn := r.beginTurn(nil)
	turn.Handle(agent.Event{Kind: agent.EventRequestStart})
	waitUntil(t, "出现点", func() bool { return strings.Contains(term.Strip(out.String()), ".") })
	turn.End(errors.New("boom"))
	after := out.String()
	if !strings.HasSuffix(term.Strip(after), "\n") {
		t.Errorf("回合收尾应收尾状态行: %q", after)
	}
	time.Sleep(30 * time.Millisecond)
	if got := out.String(); got != after {
		t.Errorf("回合结束后心跳仍在写: %q -> %q", after, got)
	}
	if !strings.Contains(errb.String(), "boom") {
		t.Errorf("错误应写 stderr: %q", errb.String())
	}
}

func TestTurnNonTTYNoGap(t *testing.T) {
	r, buf, _ := newTestREPLNonTTY(t, newFakeTerm())
	turn := r.beginTurn(nil)
	turn.Handle(agent.Event{Kind: agent.EventReasoning})
	turn.Handle(agent.Event{Kind: agent.EventReasoning})
	if buf.String() != "" {
		t.Errorf("非 TTY 不应补空行: %q", buf.String())
	}
}

func TestTurnNoGapOnZeroEventTurn(t *testing.T) {
	r, buf, _ := newTestREPL(t, newFakeTerm())
	r.beginTurn(nil).End(errors.New("立即失败"))
	if n := strings.Count(buf.String(), "\n"); n != 2 {
		t.Errorf("零事件回合只应有分隔线自身的两个换行（补空行会与它叠成双空行），实际 %d 个: %q", n, buf.String())
	}
}

func TestFlowContextCarriers(t *testing.T) {
	r, _, _ := newTestREPL(t, newFakeTerm())
	t1 := r.beginTurn(nil)
	if !t1.f.prof.TTY || t1.f.md == nil || t1.f.st != r.st {
		t.Errorf("flow 应携带 prof/md/st: %+v", t1.f)
	}
	t2 := r.beginTurn(nil)
	if t1.f.md == t2.f.md {
		t.Error("每回合应派发独立的 markdown 缓冲")
	}
	if !t2.f.mdEnabled() {
		t.Error("TTY + rich 下 mdEnabled 应为真")
	}
	s, ok := theme.Lookup("vivid")
	if !ok {
		t.Fatal("缺少 vivid 主题")
	}
	r.applyTheme(s)
	t3 := r.beginTurn(nil)
	if t3.f.rend != r.rend {
		t.Error("回合应取当前渲染器（/theme 后同步）")
	}
}

func TestTurnEndSettlesMarkdown(t *testing.T) {
	r, buf, _ := newTestREPLNonTTY(t, newFakeTerm())
	turn := r.beginTurn(nil)
	turn.f.md.Write("滞留尾行")
	if buf.String() != "" {
		t.Errorf("End 之前不应输出尾行: %q", buf.String())
	}
	turn.End(nil)
	if !strings.Contains(buf.String(), "滞留尾行") {
		t.Errorf("End 应结算 markdown 尾行: %q", buf.String())
	}
}

func TestTurnInterruptAndErrorPaths(t *testing.T) {
	r, out, errb := newTestREPLNonTTY(t, newFakeTerm())
	r.beginTurn(nil).End(&agent.InterruptError{})
	if !strings.Contains(errb.String(), texts.MsgInterruptBare) {
		t.Errorf("裸中断应写 stderr: %q", errb.String())
	}
	r2, _, errb2 := newTestREPLNonTTY(t, newFakeTerm())
	r2.beginTurn(nil).End(&agent.InterruptError{Kept: true})
	if !strings.Contains(errb2.String(), texts.MsgInterruptKept) {
		t.Errorf("保留式中断应写 stderr: %q", errb2.String())
	}
	r3, out3, errb3 := newTestREPLNonTTY(t, newFakeTerm())
	r3.beginTurn(nil).End(errors.New("boom"))
	if !strings.Contains(errb3.String(), "错误: boom") {
		t.Errorf("普通错误应写 stderr: %q", errb3.String())
	}
	if out.String() != "" || out3.String() != "" {
		t.Errorf("错误不应写 stdout: %q / %q", out.String(), out3.String())
	}
}
