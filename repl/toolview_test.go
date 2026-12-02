package repl

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/render/theme"
	"github.com/LaoQi/tanya/texts"
)

// renderToolEnd 还原一次完整工具块：ToolStart 的着色标题 + 追加式正文与状态行。

// testCommandPrefix 是 run_shell 自带视图的命令行前缀（见 tools/shell/view），
// 本文件用它断言「标题组合 + 视图正文」的成品形态。
const testCommandPrefix = "  $ "

func renderToolEnd(prof term.Profile, sem theme.Semantics, name, args string, res agent.ToolResult, width, maxLines int) string {
	return sem.Dim.With(prof).Frame(RenderToolStart(name, args, testViews(), width)) + RenderToolEndAppend(sem, prof, name, res, testViews(), width, maxLines)
}

func TestRenderToolStart(t *testing.T) {
	got := RenderToolStart("run_shell", `{"command":"ls -la","timeout":60}`, testViews(), 80)
	if !strings.Contains(got, "▸ vbash$") || !strings.Contains(got, "ls -la") {
		t.Errorf("got %q", got)
	}
	if strings.Contains(got, "⋯") {
		t.Errorf("追加语义下不应有进行中标记: %q", got)
	}
	if !strings.HasPrefix(got, "\n") || !strings.HasSuffix(got, "\n") {
		t.Errorf("应有前后空行包裹: %q", got)
	}
}

func TestRenderToolStartBadJSON(t *testing.T) {
	got := RenderToolStart("run_shell", `{bad`, testViews(), 80)
	if !strings.Contains(got, `{bad`) {
		t.Errorf("解析失败应原样显示: %q", got)
	}
}

func TestRenderToolEndShortOutput(t *testing.T) {
	res := agent.ToolResult{Output: &agent.Output{
		Streams:  []agent.Stream{{Chunks: []agent.Chunk{{Data: "line1\nline2\nline3\n"}}}},
		Duration: 250 * time.Millisecond,
		ExitCode: 0,
	}}
	got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{"command":"ls"}`, res, 80, 20)
	if !strings.Contains(got, "line1") || !strings.Contains(got, "line3") {
		t.Errorf("got %q", got)
	}
	if !strings.Contains(got, "↳ exit 0 · 250ms · 3 行") {
		t.Errorf("成功也应有完整状态行: %q", got)
	}
}

func TestRenderToolEndLongOutput(t *testing.T) {
	var sb strings.Builder
	for i := 1; i <= 30; i++ {
		sb.WriteString("L" + strings.Repeat("x", i) + "\n")
	}
	res := agent.ToolResult{Output: &agent.Output{
		Streams: []agent.Stream{{Chunks: []agent.Chunk{{Data: sb.String()}}}},
	}}
	got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{"command":"seq"}`, res, 80, 20)
	if strings.Contains(got, "L4x\n") || strings.Contains(got, "L28") {
		t.Errorf("中段行应被省略: %q", got)
	}
	if !strings.Contains(got, "Lx\n") || !strings.Contains(got, strings.Repeat("x", 29)) {
		t.Errorf("应保留首行 Lx 与末行 L+29x: %q", got)
	}
	if !strings.Contains(got, "共 30 行") {
		t.Errorf("应含总数提示: %q", got)
	}
}

func TestRenderToolEndFailStatus(t *testing.T) {
	res := agent.ToolResult{Output: &agent.Output{
		Streams:  []agent.Stream{{Stderr: true, Chunks: []agent.Chunk{{Data: "oops"}}}},
		ExitCode: 2,
	}}
	got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{"command":"false"}`, res, 80, 20)
	if !strings.Contains(got, "2| oops") {
		t.Errorf("stderr 应带 2| 标记: %q", got)
	}
	if !strings.Contains(got, "exit 2") {
		t.Errorf("应有退出码状态: %q", got)
	}
}

func TestRenderToolEndTimeoutInterrupt(t *testing.T) {
	res := agent.ToolResult{Output: &agent.Output{TimedOut: true, Duration: 3 * time.Second}}
	got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{"command":"sleep"}`, res, 80, 20)
	if !strings.Contains(got, "执行超时") || !strings.Contains(got, "3.0s") {
		t.Errorf("got %q", got)
	}
	res2 := agent.ToolResult{Output: &agent.Output{Interrupted: true}}
	if got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{}`, res2, 80, 20); !strings.Contains(got, "已中断") {
		t.Errorf("got %q", got)
	}
	res3 := agent.ToolResult{Output: &agent.Output{Interrupted: true, NotStarted: true}}
	if got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{}`, res3, 80, 20); !strings.Contains(got, "未执行") {
		t.Errorf("got %q", got)
	}
}

func TestRenderToolEndTruncateLongLine(t *testing.T) {
	res := agent.ToolResult{Output: &agent.Output{
		Streams: []agent.Stream{{Chunks: []agent.Chunk{{Data: strings.Repeat("a", 200) + "\n"}}}},
	}}
	got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{"command":"cat"}`, res, 80, 20)
	if n := strings.Count(got, "\n"); n != 4 {
		t.Errorf("应为前导空行+标题+正文+状态行 4 行，实际 %d: %q", n, got)
	}
	if !strings.Contains(got, "~") {
		t.Errorf("超长行应以 ~ 结尾截断: %q", got)
	}
}

func TestRenderToolEndBuiltin(t *testing.T) {
	res := agent.ToolResult{Text: "1700000000 +0800 CST"}
	got := renderToolEnd(ttyRich(), testSem(), "get_time", `{}`, res, 80, 20)
	if !strings.Contains(got, "▸ get_time") || !strings.Contains(got, "1700000000") {
		t.Errorf("got %q", got)
	}
	if strings.Contains(got, "{}") {
		t.Errorf("非 shell 工具不应显示空参数: %q", got)
	}
}

func TestRenderToolEndOutputFallback(t *testing.T) {
	got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{"command":"x"}`, agent.ToolResult{Text: "纯文本结果"}, 80, 20)
	if !strings.Contains(got, "纯文本结果") {
		t.Errorf("无结构化结果时应回落文本渲染: %q", got)
	}
}

func TestRenderToolEndBuiltinError(t *testing.T) {
	res := agent.ToolResult{Text: "error: 除数为零"}
	got := renderToolEnd(ttyRich(), testSem(), "calc", `{"expression":"1/0"}`, res, 80, 20)
	if !strings.Contains(got, "error: 除数为零") {
		t.Errorf("got %q", got)
	}
}

func TestRenderToolEndTruncationMarker(t *testing.T) {
	res := agent.ToolResult{Output: &agent.Output{
		Streams: []agent.Stream{{Chunks: []agent.Chunk{
			{Data: "head\n"},
			{Data: "tail\n", Truncated: 9999},
		}}},
	}}
	got := renderToolEnd(ttyRich(), testSem(), "run_shell", `{}`, res, 80, 20)
	if !strings.Contains(got, "中间省略 9999 字节") {
		t.Errorf("应显示中间截断标记: %q", got)
	}
}

func TestTermFactsWidth(t *testing.T) {
	if w := (TermFacts{}).Width(); w != defaultToolWidth {
		t.Errorf("无尺寸应回落 %d: %d", defaultToolWidth, w)
	}
	if w := (TermFacts{Cols: 0, ColsOK: true}).Width(); w != defaultToolWidth {
		t.Errorf("零宽应回落 %d: %d", defaultToolWidth, w)
	}
	if w := (TermFacts{Cols: 120, ColsOK: true}).Width(); w != 120 {
		t.Errorf("注入宽度应生效: %d", w)
	}
}

func TestSemanticColors(t *testing.T) {
	if got := testSem().Dim.With(ttyRich()).Sprint("abc"); got != "\x1b[90mabc\x1b[0m" {
		t.Errorf("Dim 应包暗灰: %q", got)
	}
	if got := testSem().Info.With(ttyRich()).Sprint("abc"); got != "\x1b[94mabc\x1b[0m" {
		t.Errorf("Info 应包亮蓝: %q", got)
	}
	if got := testSem().Warn.With(ttyRich()).Sprint("abc"); got != "\x1b[33mabc\x1b[0m" {
		t.Errorf("Warn 应包橙黄: %q", got)
	}
}

func TestRenderResponseInfoFull(t *testing.T) {
	info := agent.ResponseInfo{
		Duration: 24500 * time.Millisecond,
		Usage: &agent.Usage{
			PromptTokens:     12300,
			CompletionTokens: 1200,
			CacheHitTokens:   10045,
		},
		ContextTokens: 12300,
	}
	got := RenderResponseInfo(info, 800*time.Millisecond, 80)
	// 1200 tokens / (24.5s - 0.8s) = 50.6t/s：速度的分母剔除首字等待
	for _, want := range []string{"↳", "TTFT 800ms", "24.5s", "50.6t/s", "12.3k/+1.2k", "缓存 81.67%"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q: %q", want, got)
		}
	}
	for _, bad := range []string{"TTFC", "prompt ", "completion "} {
		if strings.Contains(got, bad) {
			t.Errorf("不应再出现 %q: %q", bad, got)
		}
	}
	// 段序固定：首字延迟 → 总耗时 → 输出速度 → prompt/+completion → 缓存率
	last := -1
	for _, seg := range []string{"TTFT", "24.5s", "t/s", "12.3k/+1.2k", "缓存"} {
		i := strings.Index(got, seg)
		if i < 0 {
			t.Fatalf("缺少段 %q: %q", seg, got)
		}
		if i < last {
			t.Errorf("段 %q 位置错乱: %q", seg, got)
		}
		last = i
	}
}

func TestRenderResponseInfoEstimate(t *testing.T) {
	info := agent.ResponseInfo{Duration: 1500 * time.Millisecond, ContextTokens: 800}
	got := RenderResponseInfo(info, 0, 80)
	if !strings.Contains(got, "上下文 ~800") {
		t.Errorf("无 usage 应显示本地估算: %q", got)
	}
	if strings.Contains(got, "t/s") || strings.Contains(got, "+") || strings.Contains(got, "缓存") {
		t.Errorf("无 usage 不应显示速度/token 对/缓存: %q", got)
	}
}

func TestRenderResponseInfoErrorPath(t *testing.T) {
	got := RenderResponseInfo(agent.ResponseInfo{Duration: 500 * time.Millisecond}, 0, 80)
	if !strings.Contains(got, "↳ 500ms") {
		t.Errorf("出错路径应仅显示耗时: %q", got)
	}
	if got := RenderResponseInfo(agent.ResponseInfo{}, 0, 80); got != "" {
		t.Errorf("全空 info 应无输出: %q", got)
	}
}

func TestRenderToolBlocksNoWrap(t *testing.T) {
	long := `{"command":"go build ./... && go vet ./... && go test ./repl/ ./style/ ./readline/ ./agent/ -count=1 2>&1 | tail -40"}`
	res := agent.ToolResult{Output: &agent.Output{
		Streams:  []agent.Stream{{Chunks: []agent.Chunk{{Data: strings.Repeat("输出内容宽字符测试", 30) + "\n"}}}},
		Duration: 250 * time.Millisecond,
		ExitCode: 0,
	}}
	for _, tc := range []struct {
		name string
		out  string
	}{
		{"start", RenderToolStart("run_shell", long, testViews(), 80)},
		{"end", renderToolEnd(ttyRich(), testSem(), "run_shell", long, res, 80, 20)},
	} {
		for _, l := range strings.Split(strings.TrimSuffix(tc.out, "\n"), "\n") {
			l = strings.ReplaceAll(l, "\r", "")
			if w := term.Width(l); w > 80 {
				t.Errorf("%s 行宽 %d 超出终端 80 列，折行会破坏块边界: %q", tc.name, w, l)
			}
		}
	}
}

func TestRenderResponseInfoTPS(t *testing.T) {
	// 无 TTFT：窗口退化为整个请求耗时
	info := agent.ResponseInfo{Duration: 2 * time.Second, Usage: &agent.Usage{PromptTokens: 1000, CompletionTokens: 200}}
	if got := RenderResponseInfo(info, 0, 80); !strings.Contains(got, "100.0t/s") {
		t.Errorf("无 TTFT 应以总耗时作分母: %q", got)
	}
	// TTFT 占满整个请求（首帧即结束）：窗口非正，同样退化为总耗时
	info = agent.ResponseInfo{Duration: time.Second, Usage: &agent.Usage{PromptTokens: 1000, CompletionTokens: 50}}
	if got := RenderResponseInfo(info, time.Second, 80); !strings.Contains(got, "50.0t/s") {
		t.Errorf("窗口非正应以总耗时作分母: %q", got)
	}
	// 无输出：既不给速度也不给 `+`
	info = agent.ResponseInfo{Duration: time.Second, Usage: &agent.Usage{PromptTokens: 1000}}
	got := RenderResponseInfo(info, 0, 80)
	if strings.Contains(got, "t/s") || strings.Contains(got, "+") {
		t.Errorf("completion=0 不应显示速度与 +: %q", got)
	}
	// 无耗时：没有分母，不给速度
	info = agent.ResponseInfo{Usage: &agent.Usage{PromptTokens: 1000, CompletionTokens: 100}}
	if got := RenderResponseInfo(info, 0, 80); strings.Contains(got, "t/s") {
		t.Errorf("无耗时不显示速度: %q", got)
	}
}

func TestToolViewStatusHeartbeat(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	var buf syncBuf
	view := NewToolView(NewStreams(&buf, &syncBuf{}, modeRich), prof, testSem(), func() int { return 80 }, 20, testViews())
	view.heart.interval = 2 * time.Millisecond
	view.heart.span = 3
	view.heart.now = stepClock(3 * time.Second)
	view.Handle(agent.Event{Kind: agent.EventRequestStart})
	if !strings.Contains(buf.String(), texts.MsgStatusWaiting+" 0s") {
		t.Errorf("请求开始应打印带起始秒数的等待行: %q", buf.String())
	}
	waitUntil(t, "等待行换行", func() bool {
		return strings.Contains(term.Strip(buf.String()), texts.MsgStatusWaiting+" 3s")
	})
	view.Handle(agent.Event{Kind: agent.EventReasoning, Text: "想"})
	waitUntil(t, "切到思考行", func() bool {
		return strings.Contains(term.Strip(buf.String()), texts.MsgStatusThinking+" ")
	})
	view.Handle(agent.Event{Kind: agent.EventReasoning, Text: "想"})
	view.Handle(agent.Event{Kind: agent.EventResponse, Response: agent.ResponseInfo{Duration: time.Second}})
	out := buf.String()
	if !strings.Contains(term.Strip(out), texts.MsgStatusWaiting) || !strings.Contains(term.Strip(out), texts.MsgStatusThinking) {
		t.Errorf("等待行与思考行都应出现: %q", out)
	}
	if !strings.HasSuffix(term.Strip(out), "\n") {
		t.Errorf("停止心跳应收尾当前行: %q", out)
	}
	assertNoCursorControl(t, out)
}

func TestToolViewStopEndsHeartbeat(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	var buf syncBuf
	view := NewToolView(NewStreams(&buf, &syncBuf{}, modeRich), prof, testSem(), func() int { return 80 }, 20, testViews())
	view.heart.interval = 2 * time.Millisecond
	view.Handle(agent.Event{Kind: agent.EventRequestStart})
	waitUntil(t, "出现点", func() bool { return strings.Contains(term.Strip(buf.String()), ".") })
	view.Stop()
	first := buf.String()
	time.Sleep(30 * time.Millisecond)
	if got := buf.String(); got != first {
		t.Errorf("Stop 后不应再有心跳输出: %q -> %q", first, got)
	}
	view.Content(KindContent, "答案\n")
	if got := term.Strip(buf.String()); !strings.HasSuffix(strings.TrimSuffix(got, "答案\n"), "\n") {
		t.Errorf("状态行未收尾，正文粘连: %q", got)
	}
}

func TestToolViewInteractive(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	var buf syncBuf
	view := NewToolView(NewStreams(&buf, &syncBuf{}, modeRich), prof, testSem(), func() int { return 80 }, 20, testViews())
	view.heart.interval = 10 * time.Millisecond
	view.Handle(agent.Event{Kind: agent.EventToolStart, ToolName: "run_shell", ToolArgs: `{"command":"sudo -S true"}`, Interactive: true})
	time.Sleep(30 * time.Millisecond)
	view.Handle(agent.Event{Kind: agent.EventToolEnd, ToolName: "run_shell", ToolArgs: `{"command":"sudo -S true"}`, Interactive: true, Result: agent.ToolResult{Output: &agent.Output{ExitCode: 1}}})
	out := buf.String()
	if !strings.Contains(out, "等待终端输入") {
		t.Errorf("交互模式应打印引导行: %q", out)
	}
	if out == "" {
		t.Fatal("输出为空则负向断言会静默通过")
	}
	if strings.Contains(out, "执行中") {
		t.Errorf("交互模式不应发心跳: %q", out)
	}
	if strings.Contains(out, "\x1b[1A") {
		t.Errorf("交互模式不应上移重绘: %q", out)
	}
	if n := strings.Count(out, "▸ vbash$"); n != 1 {
		t.Errorf("标题应只出现一次，实际 %d 次: %q", n, out)
	}
}

func TestToolViewNonInteractive(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	var buf syncBuf
	view := NewToolView(NewStreams(&buf, &syncBuf{}, modeRich), prof, testSem(), func() int { return 80 }, 20, testViews())
	view.heart.interval = 10 * time.Millisecond
	view.Handle(agent.Event{Kind: agent.EventToolStart, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`})
	time.Sleep(30 * time.Millisecond)
	view.Handle(agent.Event{Kind: agent.EventToolEnd, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`, Result: agent.ToolResult{Output: &agent.Output{ExitCode: 0}}})
	out := buf.String()
	if out == "" {
		t.Fatal("输出为空则负向断言会静默通过")
	}
	if strings.Contains(out, "等待终端输入") {
		t.Errorf("非交互模式不应打印引导行: %q", out)
	}
	if !strings.Contains(out, texts.MsgStatusRunning+" 0s") {
		t.Errorf("非交互模式应发心跳: %q", out)
	}
	if strings.Contains(out, "\x1b[1A") {
		t.Errorf("追加语义不应上移重绘: %q", out)
	}
	if n := strings.Count(out, "▸ vbash$"); n != 1 {
		t.Errorf("标题应只出现一次，实际 %d 次: %q", n, out)
	}
}

func TestRenderToolEndAppendNoTitle(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.Level16}
	res := agent.ToolResult{Output: &agent.Output{
		Streams:  []agent.Stream{{Chunks: []agent.Chunk{{Data: "hi\n"}}}},
		Duration: 2 * time.Millisecond,
	}}
	got := RenderToolEndAppend(testSem(), prof, "run_shell", res, testViews(), 80, 20)
	if strings.Contains(got, "▸") {
		t.Errorf("追加式 ToolEnd 不应重复标题: %q", got)
	}
	plain := term.Strip(got)
	if !strings.HasPrefix(plain, "  hi\n") {
		t.Errorf("正文块应紧跟 ToolStart 输出（无前导空行）: %q", plain)
	}
	if !strings.Contains(plain, "↳ exit 0 · 2ms · 1 行") {
		t.Errorf("状态行应保留: %q", plain)
	}
	if got == "" {
		t.Fatal("输出为空则负向断言会静默通过")
	}
}

func TestRenderToolEndAppendKeepsCwdTitleOnlyOnce(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.Level16}
	args := `{"command":"ls -la","cwd":"/tmp/abc"}`
	res := agent.ToolResult{Text: "ok"}
	start := RenderToolStart("run_shell", args, testViews(), 80)
	end := RenderToolEndAppend(testSem(), prof, "run_shell", res, testViews(), 80, 20)
	if n := strings.Count(start+end, "cwd: /tmp/abc"); n != 1 {
		t.Errorf("cwd 行应只在 ToolStart 出现一次，实际 %d 次: %q", n, start+end)
	}
	if strings.Contains(end, "▸") {
		t.Errorf("追加式 ToolEnd 不应含标题行: %q", end)
	}
}

func TestRenderToolEndANSIDirectView(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.Level16}
	res := agent.ToolResult{Output: &agent.Output{
		Streams:  []agent.Stream{{Chunks: []agent.Chunk{{Data: "logo\n\x1b[90m版本行\x1b[0m\n"}}}},
		Duration: 100 * time.Millisecond,
	}}
	got := renderToolEnd(prof, testSem(), "run_shell", `{"command":"printf"}`, res, 80, 20)
	if !strings.Contains(got, "  \x1b[90m版本行\x1b[0m\n") {
		t.Errorf("直显区应保留 SGR 原色: %q", got)
	}
	if !strings.Contains(got, "\x1b[90m\n▸ vbash$") {
		t.Errorf("标题行仍应 Dim 框定: %q", got)
	}
	pi := strings.Index(got, "版本行")
	si := strings.Index(got, "↳ exit 0")
	if pi < 0 || si < 0 || si < pi {
		t.Errorf("状态行应显式后置于直显区: %q", got)
	}
}

func TestRenderToolEndPlainBlockIntegrity(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.Level16}
	res := agent.ToolResult{Output: &agent.Output{
		Streams:  []agent.Stream{{Chunks: []agent.Chunk{{Data: "a\x1b[2Kb\rc\n"}}}},
		Duration: 100 * time.Millisecond,
	}}
	got := renderToolEnd(prof, testSem(), "run_shell", `{"command":"echo"}`, res, 80, 20)
	if strings.Contains(got, "\x1b[2K") || strings.Contains(got, "\r") {
		t.Errorf("布局序列与 C0 应被清洗: %q", got)
	}
	if strings.Count(got, "\x1b[90m") != 2 {
		t.Errorf("标题与正文各一次 Dim 开启: %q", got)
	}
	if strings.Count(got, "\x1b[0m") != 3 {
		t.Errorf("两处 Dim 与一处 Info 各一次闭合: %q", got)
	}
	if !strings.Contains(got, "\x1b[90m\n▸ vbash$") && !strings.Contains(got, "\x1b[90m▸ vbash$") {
		t.Errorf("块级包裹应覆盖标题与输出: %q", got)
	}
}

func TestRenderToolEndNonTTYNoEscape(t *testing.T) {
	prof := term.Profile{TTY: false, Colors: term.LevelNone}
	res := agent.ToolResult{Output: &agent.Output{
		Streams:  []agent.Stream{{Chunks: []agent.Chunk{{Data: "\x1b[31mred\x1b[0m\n"}}}},
		Duration: 100 * time.Millisecond,
	}}
	got := renderToolEnd(prof, testSem(), "run_shell", `{"command":"echo"}`, res, 80, 20)
	if strings.Contains(got, "\x1b") {
		t.Errorf("非 TTY 输出不应含转义: %q", got)
	}
}

func TestRenderToolEndSGRMixedStderr(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.Level16}
	res := agent.ToolResult{Output: &agent.Output{
		Streams: []agent.Stream{
			{Chunks: []agent.Chunk{{Data: "plain\n"}}},
			{Stderr: true, Chunks: []agent.Chunk{{Data: "\x1b[91merr\x1b[0m\n"}}},
		},
		Duration: 100 * time.Millisecond,
	}}
	got := renderToolEnd(prof, testSem(), "run_shell", `{}`, res, 80, 20)
	if !strings.Contains(got, "2| \x1b[91merr\x1b[0m\n") {
		t.Errorf("stderr 标记行彩色应直显保留: %q", got)
	}
}

// TestShellArgsViewKeepsMultiline 多行命令的折行只切不改：正文行去掉 `  $ ` 前缀后拼回原命令。

// TestRenderToolStartTimeout 锁住 timeout 行：显式指定才显示，且与 cwd 一样把命令挤进块形态。

func TestRenderToolStartTimeout(t *testing.T) {
	cases := []struct {
		label string
		args  string
		want  string
	}{
		{"显式 timeout 转块", `{"command":"sleep 5","timeout":90}`, "\n▸ vbash$\n  timeout: 90s\n  $ sleep 5\n"},
		{"cwd 与 timeout 各一行", `{"command":"ls","cwd":"/tmp","timeout":30}`, "\n▸ vbash$\n  cwd: /tmp\n  timeout: 30s\n  $ ls\n"},
		{"零值 timeout 不显示", `{"command":"ls -la","timeout":0}`, "\n▸ vbash$ ls -la\n"},
		{"默认省略保持内联", `{"command":"ls -la"}`, "\n▸ vbash$ ls -la\n"},
	}
	for _, c := range cases {
		if got := RenderToolStart("run_shell", c.args, testViews(), 80); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}

// TestRenderToolStartNonShellArgs 锁住通用键值参数区：内联 `key: value`、多参数 ` · ` 连接、块形态逐项一行。

func TestRenderToolStartNonShellArgs(t *testing.T) {
	cases := []struct {
		label, name, args, want string
	}{
		{"空参数只显示工具名", "get_time", `{}`, "\n▸ get_time\n"},
		{"单参数内联", "calc", `{"expression":"(1+2)*3/4"}`, "\n▸ calc expression: (1+2)*3/4\n"},
		{"多参数内联", "agent_custom", `{"action":"set","key":"model","value":"gpt-5"}`, "\n▸ agent_custom action: set · key: model · value: gpt-5\n"},
		{"数组值顿号连接", "get_env", `{"names":["HOME","PATH"]}`, "\n▸ get_env names: HOME, PATH\n"},
		{"空串值显式", "calc", `{"expression":""}`, "\n▸ calc expression: \"\"\n"},
		{"对象值紧凑 JSON", "calc", `{"expression":{"a":1}}`, "\n▸ calc expression: {\"a\":1}\n"},
		{"布尔与数字原样", "agent_custom", `{"action":"get","flag":true,"n":3}`, "\n▸ agent_custom action: get · flag: true · n: 3\n"},
	}
	for _, c := range cases {
		if got := RenderToolStart(c.name, c.args, testViews(), 80); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}

	// 超宽内联候选转块：首行工具名、其后每个参数一行（值本身超出时再按宽度折行）。
	long := `{"action":"set","key":"model","value":"` + strings.Repeat("m", 80) + `"}`
	got := term.Strip(RenderToolStart("agent_custom", long, testViews(), 80))
	lines := strings.Split(strings.Trim(got, "\n"), "\n")
	if len(lines) < 3 || lines[0] != "▸ agent_custom" || !strings.HasPrefix(lines[1], toolArgsPrefix+"action: set") {
		t.Fatalf("超宽参数应转块形态逐项一行: %q", lines)
	}
	joined := ""
	for _, l := range lines[1:] {
		joined += strings.TrimPrefix(l, toolArgsPrefix)
	}
	if want := "action: setkey: modelvalue: " + strings.Repeat("m", 80); joined != want {
		t.Errorf("折行只切不改: got %q, want %q", joined, want)
	}
	for _, l := range lines {
		if w := term.Width(l); w > 80 {
			t.Errorf("行宽 %d 越界 80: %q", w, l)
		}
	}
}

// TestRenderToolStartNonShellMultiline 多行值转块形态：逐行折行、只切不改，且每行不超终端宽度。

func TestRenderToolStartNonShellMultiline(t *testing.T) {
	got := term.Strip(RenderToolStart("agent_custom", `{"key":"a\nb"}`, testViews(), 80))
	if want := "\n▸ agent_custom\n  key: a\n  b\n"; got != want {
		t.Errorf("多行值应转块形态: got %q, want %q", got, want)
	}
	long := `{"expression":"` + strings.Repeat("中", 200) + `"}`
	lines := strings.Split(strings.Trim(RenderToolStart("calc", long, testViews(), 40), "\n"), "\n")
	if len(lines) < 3 || lines[0] != "▸ calc" {
		t.Fatalf("超长值应折行成块形态: %q", lines)
	}
	for _, l := range lines[1:] {
		if w := term.Width(l); w > 40 {
			t.Errorf("行宽 %d 越界 40: %q", w, l)
		}
		if !strings.HasPrefix(l, toolArgsPrefix) {
			t.Errorf("正文行应带 %q 前缀: %q", toolArgsPrefix, l)
		}
	}
}

// TestRenderToolStartNonShellBadJSON 坏 JSON 回退原样展示（不静默丢参数），且内联/块形态都不越界。

func TestRenderToolStartNonShellBadJSON(t *testing.T) {
	if got := RenderToolStart("calc", `{bad`, testViews(), 80); got != "\n▸ calc {bad\n" {
		t.Errorf("坏 JSON 应原样内联: %q", got)
	}
	long := "{" + strings.Repeat("z", 120)
	lines := strings.Split(strings.Trim(RenderToolStart("calc", long, testViews(), 40), "\n"), "\n")
	for _, l := range lines {
		if w := term.Width(l); w > 40 {
			t.Errorf("行宽 %d 越界 40: %q", w, l)
		}
	}
}

// TestRenderToolStartNonShellArgsOmitted 通用参数行数上限：保留头尾、中段换成参数专用省略文案。

func TestRenderToolStartNonShellArgsOmitted(t *testing.T) {
	// 反引号里的 \n 是字面两字符，恰为 JSON 转义换行：值解析后是 20 行，走 generic 键值渲染的省略路径。
	args := `{"key":"` + strings.Repeat(`x\n`, 20) + `"}`
	got := term.Strip(RenderToolStart("agent_custom", args, testViews(), 80))
	body := strings.Split(strings.Trim(got, "\n"), "\n")[1:]
	if len(body) != present.MaxLines {
		t.Fatalf("参数行数应为上限 %d，实际 %d: %q", present.MaxLines, len(body), body)
	}
	want := toolArgsPrefix + fmt.Sprintf(texts.MsgArgsOmittedFmt, 20-present.HeadLines-present.TailLines)
	if body[present.HeadLines] != want {
		t.Errorf("省略行 = %q, want %q", body[present.HeadLines], want)
	}
	if !strings.Contains(got, "完整参数见 /history") {
		t.Errorf("非 shell 工具应提示完整参数: %q", got)
	}

	// 窄终端下省略行同样按可用宽截断：加前缀后不越终端（回归：曾按终端总宽截断，越界 2 列）。
	narrow := strings.Split(strings.Trim(term.Strip(RenderToolStart("agent_custom", args, testViews(), 26)), "\n"), "\n")
	if len(narrow) < 2 {
		t.Fatalf("窄终端应仍有标题与省略行: %q", narrow)
	}
	for _, l := range narrow {
		if w := term.Width(l); w > 26 {
			t.Errorf("窄终端行宽 %d 越界 26: %q", w, l)
		}
	}

	// 坏 JSON 走 plainArgsView 兜底：省略行同样不越界。
	bad := "{" + strings.Repeat("z\n", 20)
	for _, l := range strings.Split(strings.Trim(term.Strip(RenderToolStart("calc", bad, testViews(), 26)), "\n"), "\n") {
		if w := term.Width(l); w > 26 {
			t.Errorf("坏 JSON 窄终端行宽 %d 越界 26: %q", w, l)
		}
	}
	if !strings.Contains(term.Strip(RenderToolStart("calc", bad, testViews(), 80)), "完整参数见 /history") {
		t.Error("坏 JSON 的省略行应使用参数专用文案")
	}
}

// TestParseArgPairsKeepsOrder 键序按模型给的原顺序（map 会按字母序重排）。

func TestParseArgPairsKeepsOrder(t *testing.T) {
	pairs, ok := parseArgPairs(`{"zeta":1,"alpha":2,"mid":"x"}`)
	if !ok {
		t.Fatal("合法 JSON 应解析成功")
	}
	var keys []string
	for _, p := range pairs {
		keys = append(keys, p.key)
	}
	if strings.Join(keys, ",") != "zeta,alpha,mid" {
		t.Errorf("键序应保持原文顺序: %q", keys)
	}
	if pairs[2].value != "x" {
		t.Errorf("值应解出: %q", pairs[2].value)
	}
	if _, ok := parseArgPairs(`[1,2]`); ok {
		t.Error("顶层非对象应判失败")
	}
	if _, ok := parseArgPairs(`{bad`); ok {
		t.Error("坏 JSON 应判失败")
	}
	if _, ok := parseArgPairs(`{"a":1} 尾随内容`); ok {
		t.Error("收尾 } 后还有内容应判失败（与 Unmarshal 口径一致，避免显示正常而执行报错）")
	}
}

func TestRenderToolStartCwd(t *testing.T) {
	got := RenderToolStart("run_shell", `{"command":"ls -la","cwd":"/tmp/abc"}`, testViews(), 80)
	if !strings.HasPrefix(got, "\n▸ vbash$\n  cwd: /tmp/abc\n  $ ls -la\n") {
		t.Errorf("应为首行工具名、cwd 与命令各占一行: %q", got)
	}
	end := RenderToolEndAppend(testSem(), ttyRich(), "run_shell", agent.ToolResult{Text: "ok"}, testViews(), 80, 20)
	if strings.Contains(end, "▸ vbash$") || strings.Contains(end, "cwd: /tmp/abc") {
		t.Errorf("追加式收尾不应重复标题与 cwd 行: %q", end)
	}
	if n := strings.Count(got+end, "cwd: /tmp/abc"); n != 1 {
		t.Errorf("cwd 行应只出现一次，实际 %d 次", n)
	}
	plain := RenderToolStart("run_shell", `{"command":"ls -la"}`, testViews(), 80)
	if want := "\n▸ vbash$ ls -la\n"; plain != want {
		t.Errorf("got %q, want %q", plain, want)
	}
	if strings.Contains(plain, "cwd") {
		t.Errorf("未指定 cwd 不应出现 cwd 行: %q", plain)
	}
}

func TestRenderToolStartCwdWidth(t *testing.T) {
	long := `{"command":"` + strings.Repeat("y", 300) + `","cwd":"` + strings.Repeat("/seg", 50) + `"}`
	lines := strings.Split(strings.Trim(RenderToolStart("run_shell", long, testViews(), 80), "\n"), "\n")
	if len(lines) < 3 || lines[0] != "▸ vbash$" || !strings.HasPrefix(lines[1], "  cwd: ") {
		t.Fatalf("显式 cwd 应为「工具名 / cwd / 命令区」块形态: %q", lines)
	}
	for _, line := range lines {
		if w := term.Width(line); w > 80 {
			t.Errorf("块内行宽 %d 越界: %q", w, line)
		}
	}
}

// TestRenderToolStartInline 锁住内联形态：命令单行且与工具名同行放得下时保持旧版逐字节形态。

func TestRenderToolStartInline(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
	}{
		{"短命令", "ls -la"},
		{"恰好占满剩余宽度", strings.Repeat("z", 80-3-len("vbash$")-1)},
	}
	for _, c := range cases {
		args, _ := json.Marshal(map[string]string{"command": c.cmd})
		got := RenderToolStart("run_shell", string(args), testViews(), 80)
		if want := "\n▸ vbash$ " + c.cmd + "\n"; got != want {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
	}
}

// TestRenderToolStartBlockShape 锁住块形态：命令放不下（超宽或原本多行）时转块——首行只有工具名，
// 命令逐行 `  $ ` 前缀、按显示宽度折行，折行只切不改内容，且每行不超终端宽度。

func TestRenderToolStartBlockShape(t *testing.T) {
	cmds := []string{
		strings.Repeat("x", 500),
		"echo a\necho b",
		strings.Repeat("中", 100),
		"cd /tmp && ls\n" + strings.Repeat("y", 300),
		strings.Repeat("z", 80-3-len("vbash$")) + "w",
	}
	for _, cmd := range cmds {
		args, _ := json.Marshal(map[string]string{"command": cmd})
		lines := strings.Split(strings.Trim(term.Strip(RenderToolStart("run_shell", string(args), testViews(), 80)), "\n"), "\n")
		if lines[0] != "▸ vbash$" {
			t.Errorf("块形态首行应只有工具名: %q", lines[0])
		}
		var body []string
		for _, l := range lines[1:] {
			if !strings.HasPrefix(l, testCommandPrefix) {
				t.Errorf("命令行应带 %q 前缀: %q", testCommandPrefix, l)
				continue
			}
			if w := term.Width(l); w > 80 {
				t.Errorf("命令行宽度 %d 越界: %q", w, l)
			}
			body = append(body, strings.TrimPrefix(l, testCommandPrefix))
		}
		if joined := strings.Join(body, ""); joined != strings.ReplaceAll(cmd, "\n", "") {
			t.Errorf("折行改写了命令内容:\n got %q\nwant %q", joined, strings.ReplaceAll(cmd, "\n", ""))
		}
	}
}

// TestRenderToolStartCommandOmitted 锁住命令行数上限：超上限保留头尾、中段换成省略提示。

// TestRenderToolStartTabsExpanded 锁住制表符摊平：宽度表把 \t 当单列，不摊平则折行位置与显示不符。

func TestRenderToolStartTabsExpanded(t *testing.T) {
	args, _ := json.Marshal(map[string]string{"command": "if x; then\n\techo tab\nfi"})
	got := term.Strip(RenderToolStart("run_shell", string(args), testViews(), 80))
	if strings.ContainsRune(got, '\t') {
		t.Errorf("命令行不应含制表符: %q", got)
	}
	if want := "  $ " + strings.Repeat(" ", present.TabWidth) + "echo tab"; !strings.Contains(got, want+"\n") {
		t.Errorf("制表符应摊平成 %d 空格: %q", present.TabWidth, got)
	}
	// 摊平后宽度计算才准：tab 命令在窄终端里也必须每行不越界
	for _, line := range strings.Split(strings.Trim(term.Strip(RenderToolStart("run_shell", string(args), testViews(), 24)), "\n"), "\n") {
		if w := term.Width(line); w > 24 {
			t.Errorf("窄终端行宽 %d 越界: %q", w, line)
		}
	}
}

func TestToolBlockTitleSingleSpaceAndWidth(t *testing.T) {
	cases := []struct {
		name string
		cmd  string
		want string
	}{
		{"内联", "ls -la", "▸ vbash$ ls -la"},
		{"超长转块", strings.Repeat("z", 300), "▸ vbash$"},
		{"多行转块", "cat <<'EOF'\nbody\nEOF", "▸ vbash$"},
	}
	for _, c := range cases {
		args, _ := json.Marshal(map[string]string{"command": c.cmd})
		got := strings.Trim(term.Strip(renderToolEnd(ttyRich(), testSem(), "run_shell", string(args), agent.ToolResult{Text: "ok"}, 80, 20)), "\n")
		line, _, _ := strings.Cut(got, "\n")
		if line != c.want {
			t.Errorf("%s: 标题行 = %q, want %q", c.name, line, c.want)
		}
		for _, l := range strings.Split(got, "\n") {
			if w := term.Width(l); w > 80 {
				t.Errorf("%s: 行宽 %d 超过终端 80 列: %q", c.name, w, l)
			}
		}
	}
}

func TestToolBlockSingleWrite(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	var wc writeCounter
	view := NewToolView(NewStreams(&wc, &syncBuf{}, modeRich), prof, testSem(), func() int { return 80 }, 20, testViews())
	view.Handle(agent.Event{Kind: agent.EventToolStart, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`})
	before := wc.count()
	view.Handle(agent.Event{Kind: agent.EventToolEnd, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`,
		Result: agent.ToolResult{Output: &agent.Output{Streams: []agent.Stream{{Chunks: []agent.Chunk{{Data: "hi\n"}}}}, ExitCode: 0}}})
	writes := wc.writes()[before:]
	if len(writes) == 0 || writes[0] != "\n" {
		t.Fatalf("收尾应先补一个换行收尾心跳行，实际 %q", writes)
	}
	var blocks []string
	for _, w := range writes[1:] {
		if w != "\n" {
			blocks = append(blocks, w)
		}
	}
	if len(blocks) != 1 {
		t.Errorf("工具收尾正文块应一次写完，实际 %d 次: %q", len(blocks), writes)
	}
	if len(blocks) == 1 && (!strings.Contains(blocks[0], "↳ exit 0") || !strings.Contains(blocks[0], "hi")) {
		t.Errorf("块内容不完整: %q", blocks[0])
	}
	got := wc.String()
	if !strings.Contains(got, "▸ vbash$ echo hi") || !strings.Contains(got, "↳ exit 0") || !strings.Contains(got, "hi") {
		t.Errorf("块内容不完整: %q", got)
	}
}

func TestToolViewStateFields(t *testing.T) {
	prof := term.Profile{TTY: true, Colors: term.LevelNone}
	var buf syncBuf
	st := NewStreams(&buf, &syncBuf{}, modeRich)
	view := NewToolView(st, prof, testSem(), func() int { return 80 }, 20, testViews())
	if view.st != st || view.maxLines != 20 || !view.prof.TTY || view.width() != 80 {
		t.Errorf("构造应把 writer/profile/宽度/行数写成字段: %+v", view)
	}
	view.Handle(agent.Event{Kind: agent.EventToolStart, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`})
	view.Handle(agent.Event{Kind: agent.EventToolEnd, ToolName: "run_shell", ToolArgs: `{"command":"echo hi"}`,
		Result: agent.ToolResult{Output: &agent.Output{Streams: []agent.Stream{{Chunks: []agent.Chunk{{Data: "hi\n"}}}}, ExitCode: 0}}})
	if !view.justEnded || view.dirty {
		t.Errorf("工具块结束应置 justEnded 并清 dirty: justEnded=%v dirty=%v", view.justEnded, view.dirty)
	}
	if !strings.Contains(buf.String(), "▸ vbash$") {
		t.Errorf("TTY 下应输出工具块: %q", buf.String())
	}
	if strings.Contains(buf.String(), "\x1b[1A") {
		t.Errorf("追加语义不应上移重绘: %q", buf.String())
	}
	view.Content(KindContent, "答案")
	if view.justEnded || !view.dirty {
		t.Errorf("无换行结尾的正文应保持 dirty: justEnded=%v dirty=%v", view.justEnded, view.dirty)
	}
	view.Content(KindContent, "结束\n")
	if view.dirty {
		t.Error("以换行结尾的正文应清 dirty")
	}
	if !strings.Contains(buf.String(), "\n答案结束\n") {
		t.Errorf("justEnded 时应先补空行再写正文: %q", buf.String())
	}
}

func TestToolViewContentSemantics(t *testing.T) {
	prof := term.Profile{TTY: false, Colors: term.LevelNone}
	var buf syncBuf
	view := NewToolView(NewStreams(&buf, &syncBuf{}, modeRich), prof, testSem(), func() int { return 80 }, 20, testViews())
	view.Content(KindContent, "")
	if buf.String() != "" {
		t.Errorf("空文本不应输出: %q", buf.String())
	}
	view.Content(KindNotice, "提示\n")
	if buf.String() != "提示\n" {
		t.Errorf("Content 应按给定 Kind 输出: %q", buf.String())
	}
	view.Content(KindContent, "续写")
	if buf.String() != "提示\n续写" {
		t.Errorf("无 justEnded 时不应补空行: %q", buf.String())
	}
}

func TestToolStatusLineSanitized(t *testing.T) {
	var out syncBuf
	st := NewStreams(&out, &syncBuf{}, modePlainVerbose)
	view := NewToolView(st, plainProf, testSem(), func() int { return 80 }, 20, testViews())
	res := agent.ToolResult{Output: &agent.Output{Err: "cwd 不存在或不是目录: /tmp/\x1b[2Kx"}}
	view.Handle(agent.Event{Kind: agent.EventToolEnd, ToolName: "run_shell", ToolArgs: `{}`, Result: res})
	got := out.String()
	if strings.Contains(got, "\x1b[2K") {
		t.Errorf("状态行泄露捕获序列: %q", got)
	}
	if !strings.Contains(got, "↳ 错误: cwd 不存在或不是目录: /tmp/x") {
		t.Errorf("状态行缺错误文本: %q", got)
	}
}

// TestThirdPartyToolView 锁住可插拔性：注册了自带视图的工具走它，未注册的走通用回落。
func TestThirdPartyToolView(t *testing.T) {
	views := present.NewRegistry()
	views.Register("lookup", present.ToolView{
		Args: func(args string, width int) (present.ArgsView, bool) {
			return present.ArgsView{Inline: "Q=" + args}, true
		},
		Result: func(_ string, output any, width, maxLines int) (present.View, bool) {
			out, ok := output.(*agent.Output)
			if !ok || out == nil {
				return present.View{}, false
			}
			return present.View{Body: fmt.Sprintf("  [custom] exit %d\n", out.ExitCode), Status: "custom"}, true
		},
	})

	if got := RenderToolStart("lookup", `{"q":"x"}`, views, 80); !strings.Contains(got, "Q=") {
		t.Errorf("注册的工具应走自带参数视图: %q", got)
	}
	if got := RenderToolStart("calc", `{"expression":"1+1"}`, views, 80); !strings.Contains(got, "expression: 1+1") {
		t.Errorf("未注册的工具应走通用键值渲染: %q", got)
	}

	block := RenderToolEndAppend(testSem(), ttyRich(), "lookup", agent.ToolResult{Text: "plain", Output: &agent.Output{ExitCode: 3}}, views, 80, 20)
	if !strings.Contains(block, "[custom] exit 3") || !strings.Contains(block, "custom") {
		t.Errorf("注册的工具应走自带结果视图: %q", block)
	}
	fallback := RenderToolEndAppend(testSem(), ttyRich(), "lookup", agent.ToolResult{Text: "plain text"}, views, 80, 20)
	if !strings.Contains(fallback, "plain text") || strings.Contains(fallback, "[custom]") {
		t.Errorf("自带视图不处理时应回落通用文本: %q", fallback)
	}
}

func TestToolViewComputesTTFT(t *testing.T) {
	var out syncBuf
	st := NewStreams(&out, &syncBuf{}, modeRich)
	view := NewToolView(st, term.Profile{TTY: false, Colors: term.LevelNone}, testSem(), func() int { return 80 }, 20, testViews())
	base := time.Now()
	clock := base
	view.timing.now = func() time.Time { return clock }

	view.Handle(agent.Event{Kind: agent.EventRequestStart})
	clock = base.Add(200 * time.Millisecond)
	view.Handle(agent.Event{Kind: agent.EventReasoning, Text: "想"})
	clock = base.Add(700 * time.Millisecond)
	view.Handle(agent.Event{Kind: agent.EventContent, Text: "答"})
	clock = base.Add(900 * time.Millisecond)
	view.Handle(agent.Event{Kind: agent.EventResponse, Response: agent.ResponseInfo{Duration: 900 * time.Millisecond}})

	got := out.String()
	for _, want := range []string{"TTFT 200ms", "900ms"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %q: %q", want, got)
		}
	}

	out.Reset()
	clock = base.Add(time.Second)
	view.Handle(agent.Event{Kind: agent.EventRequestStart})
	clock = base.Add(1100 * time.Millisecond)
	view.Handle(agent.Event{Kind: agent.EventContent, Text: "再来"})
	clock = base.Add(1500 * time.Millisecond)
	view.Handle(agent.Event{Kind: agent.EventResponse, Response: agent.ResponseInfo{Duration: 500 * time.Millisecond}})

	second := out.String()
	if !strings.Contains(second, "TTFT 100ms") {
		t.Errorf("新请求应重置计时: %q", second)
	}
}

func TestToolViewNoTimingWithoutRequestStart(t *testing.T) {
	var out syncBuf
	st := NewStreams(&out, &syncBuf{}, modeRich)
	view := NewToolView(st, term.Profile{TTY: false, Colors: term.LevelNone}, testSem(), func() int { return 80 }, 20, testViews())
	view.Handle(agent.Event{Kind: agent.EventContent, Text: "答"})
	view.Handle(agent.Event{Kind: agent.EventResponse, Response: agent.ResponseInfo{Duration: 400 * time.Millisecond}})
	got := out.String()
	if strings.Contains(got, "TTFT") {
		t.Errorf("未收到请求开始事件时不应有首字延迟: %q", got)
	}
	if !strings.Contains(got, "400ms") {
		t.Errorf("仍应显示 agent 报告的耗时: %q", got)
	}
}

func TestToolViewRetryNotice(t *testing.T) {
	var buf syncBuf
	view := NewToolView(NewStreams(&buf, &syncBuf{}, modeRich), ttyRich(), testSem(), func() int { return 80 }, 20, testViews())
	view.heart.interval = 2 * time.Millisecond
	view.Handle(agent.Event{Kind: agent.EventRequestStart})
	body := "上游返回的完整错误体 " + strings.Repeat("x", 160) + "\n第二行原文"
	view.Handle(agent.Event{Kind: agent.EventRetry, Retry: agent.RetryInfo{
		Attempt: 1, Max: 2, Delay: 500 * time.Millisecond, Err: "API 错误 503: " + body,
	}})
	out := term.Strip(buf.String())
	if !strings.Contains(out, "API 错误 503: "+body) {
		t.Errorf("错误原文应完整上屏、不裁剪: %q", out)
	}
	if !strings.Contains(out, body+"\n"+fmt.Sprintf(texts.MsgRetryNoticeFmt, "500ms", 1, 2)) {
		t.Errorf("重试计划应在错误信息的下一行: %q", out)
	}
	waitUntil(t, "重试后恢复等待心跳", func() bool {
		return strings.Count(term.Strip(buf.String()), texts.MsgStatusWaiting) >= 2
	})
	view.Stop()
	assertNoCursorControl(t, buf.String())
}

func TestToolViewRetryNoticeHiddenInPlain(t *testing.T) {
	var buf syncBuf
	view := NewToolView(NewStreams(&buf, &syncBuf{}, modePlain), term.Profile{}, testSem(), func() int { return 80 }, 20, testViews())
	view.Handle(agent.Event{Kind: agent.EventRetry, Retry: agent.RetryInfo{Attempt: 1, Max: 2, Delay: time.Second, Err: "API 错误 503: boom"}})
	if buf.String() != "" {
		t.Errorf("plain 档不应输出重试提示: %q", buf.String())
	}
}

func TestRenderRetryNoticeSanitizesError(t *testing.T) {
	got := RenderRetryNotice(agent.RetryInfo{Attempt: 2, Max: 2, Delay: 2 * time.Second, Err: "boom\x1b[31m红\x07\n"})
	if strings.ContainsRune(got, 0x1b) || strings.ContainsRune(got, 0x07) {
		t.Errorf("错误原文应清洗控制序列: %q", got)
	}
	if !strings.Contains(got, "2.0s 后重试（第 2/2 次）") {
		t.Errorf("应格式化重试计划: %q", got)
	}
}

// TestToolTitleFromView 锁住标题显示名：视图的 Title 顶替工具名（内联与块形态都换），
// 未注册视图或无 Title 时回落工具名，Title 中的控制序列落屏前被清洗。
func TestToolTitleFromView(t *testing.T) {
	views := present.NewRegistry()
	views.Register("sh_like", present.ToolView{
		Title: "bash$",
		Args: func(args string, width int) (present.ArgsView, bool) {
			return present.ArgsView{Inline: args}, true
		},
	})
	if got, want := RenderToolStart("sh_like", "ls -la", views, 80), "\n▸ bash$ ls -la\n"; got != want {
		t.Errorf("内联标题应换成视图 Title: got %q, want %q", got, want)
	}
	block := RenderToolStart("sh_like", strings.Repeat("y", 300), views, 80)
	if lines := strings.Split(strings.Trim(block, "\n"), "\n"); len(lines) < 1 || lines[0] != "▸ bash$" {
		t.Errorf("块形态首行应为视图 Title: %q", lines)
	}
	if got, want := RenderToolStart("calc", `{"expression":"1+1"}`, views, 80), "\n▸ calc expression: 1+1\n"; got != want {
		t.Errorf("未注册视图应回落工具名: got %q, want %q", got, want)
	}
	views.Register("no_title", present.ToolView{Args: func(args string, width int) (present.ArgsView, bool) {
		return present.ArgsView{Inline: args}, true
	}})
	if got, want := RenderToolStart("no_title", "x", views, 80), "\n▸ no_title x\n"; got != want {
		t.Errorf("Title 为空应回落工具名: got %q, want %q", got, want)
	}
	views.Register("evil_title", present.ToolView{Title: "vb\x1b[2Kash$", Args: func(args string, width int) (present.ArgsView, bool) {
		return present.ArgsView{Inline: args}, true
	}})
	if got := RenderToolStart("evil_title", "ls", views, 80); strings.Contains(got, "\x1b[2K") || !strings.Contains(got, "vbash$") {
		t.Errorf("标题应清洗控制序列: %q", got)
	}
}

// TestToolTitleTruncated 锁住超宽标题按终端宽度截断，不让标题行越界。
func TestToolTitleTruncated(t *testing.T) {
	views := present.NewRegistry()
	views.Register("long_title", present.ToolView{Title: strings.Repeat("w", 200)})
	line, _, _ := strings.Cut(strings.Trim(RenderToolStart("long_title", "{}", views, 40), "\n"), "\n")
	if w := term.Width(line); w > 40 {
		t.Errorf("标题行宽 %d 越界: %q", w, line)
	}
	if !strings.HasPrefix(line, "▸ ww") {
		t.Errorf("应保留标题前缀: %q", line)
	}
}

// TestToolViewRetryLogsWarn 锁住重试提示的诊断落盘：屏幕上看到的提示与日志里的记录一一对应，
// plain 档不上屏（重试提示被模式屏蔽）时同样要落盘——那是事后排障最需要的一条。
func TestToolViewRetryLogsWarn(t *testing.T) {
	for _, mode := range []outMode{modeRich, modePlain} {
		var logs []string
		st := NewStreams(&syncBuf{}, &syncBuf{}, mode)
		st.SetLogSink(func(level, source, msg string) { logs = append(logs, level+" "+source+" "+msg) })
		view := NewToolView(st, term.Profile{}, testSem(), func() int { return 80 }, 20, testViews())
		view.Handle(agent.Event{Kind: agent.EventRetry, Retry: agent.RetryInfo{Attempt: 1, Max: 3, Delay: 2 * time.Second, Err: "API 错误 503: boom"}})
		view.Stop()
		if len(logs) != 1 {
			t.Fatalf("模式 %v：重试应记一条 WARN，实际 %d 条: %v", mode, len(logs), logs)
		}
		if !strings.HasPrefix(logs[0], "WARN agent 请求重试 1/3（2.0s 后）: API 错误 503: boom") {
			t.Errorf("模式 %v：落盘内容不符: %q", mode, logs[0])
		}
	}
}

// TestStreamsErrorLogsToSink 锁住错误通道的自动落盘：每条 KindError 一行 ERROR，
// plain 档同样记（错误在 plain 也上屏）。
func TestStreamsErrorLogsToSink(t *testing.T) {
	var logs []string
	st := NewStreams(&syncBuf{}, &syncBuf{}, modePlain)
	st.SetLogSink(func(level, source, msg string) { logs = append(logs, level+" "+source+" "+msg) })
	st.FailErr("", errors.New("连接失败"))
	if len(logs) != 1 || !strings.HasPrefix(logs[0], "ERROR repl 错误: 连接失败") {
		t.Errorf("KindError 应落盘一行 ERROR，实际: %v", logs)
	}
}
