package repl

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

func newPlanAgentAt(t *testing.T, dir, baseURL string, p *PlanMode) *agent.Agent {
	t.Helper()
	cfg := &agent.Config{
		BaseURL:          baseURL,
		APIKey:           "test-key",
		Model:            "test-model",
		UserAgent:        "tanya/dev",
		ConfigPath:       "/tmp/tanya-test-config.yaml",
		ApiProtocol:      "chat",
		DataDir:          dir,
		SessionMode:      "global",
		ArchiveThreshold: agent.DefaultArchiveThreshold,
		ArchiveKeep:      agent.DefaultArchiveKeep,
	}
	a, err := agent.New(cfg, agent.WithHooks(p), agent.WithControlKeys(p.ControlKey()))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func newPlanREPL(t *testing.T, a *agent.Agent, dev readline.Console, p *PlanMode) (*REPL, *syncBuf, *syncBuf) {
	t.Helper()
	out, errb := &syncBuf{}, &syncBuf{}
	r, err := NewREPL(a, "› ", WithStreams(NewStreams(out, errb, modeRich)), WithProfile(ttyRich()),
		WithToolViews(testViews()), WithConsole(dev), WithPlanMode(p))
	if err != nil {
		t.Fatal(err)
	}
	return r, out, errb
}

func historyHas(a *agent.Agent, prefix string) bool {
	for _, m := range a.History() {
		if strings.HasPrefix(m.Content, prefix) {
			return true
		}
	}
	return false
}

func lastHistory(t *testing.T, a *agent.Agent) agent.Message {
	t.Helper()
	h := a.History()
	if len(h) == 0 {
		t.Fatal("历史为空")
	}
	return h[len(h)-1]
}

func TestPlanModeControlKeyRoundTrip(t *testing.T) {
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), "http://127.0.0.1:1", p)
	key := p.ControlKey()

	if got := key.Read(a); got != texts.MsgPlanGetOff {
		t.Errorf("初始应关闭: %q", got)
	}
	out, err := key.Write(a, "on")
	if err != nil || out != texts.MsgPlanOnDone {
		t.Fatalf("开启: out=%q err=%v", out, err)
	}
	if !p.Active() || !strings.HasPrefix(lastHistory(t, a).Content, texts.MsgPlanNoticeOnPrefix) {
		t.Errorf("开启应写入入口事实行: %+v", lastHistory(t, a))
	}
	if got := key.Read(a); got != texts.MsgPlanGetOn {
		t.Errorf("开启后 get: %q", got)
	}
	if out, _ := key.Write(a, "on"); out != texts.MsgPlanAlreadyOn {
		t.Errorf("重复开启应幂等: %q", out)
	}
	if _, err := key.Write(a, "bogus"); err == nil || err.Error() != texts.MsgPlanBadValue {
		t.Errorf("非法值应报错: %v", err)
	}
}

func TestPlanModeGuardNeedsConfirm(t *testing.T) {
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), "http://127.0.0.1:1", p)
	key := p.ControlKey()
	ctx := context.Background()
	if _, err := key.Write(a, "on"); err != nil {
		t.Fatal(err)
	}

	if err := key.Guard(ctx, a, "off"); err == nil || err.Error() != texts.MsgPlanNoConfirm {
		t.Errorf("无确认通道应拒绝: %v", err)
	}
	if !p.Active() {
		t.Error("拒绝后应保持开启")
	}

	calls := 0
	p.render(func(string) (bool, error) { calls++; return false, nil })
	if err := key.Guard(ctx, a, "off"); err == nil || err.Error() != texts.MsgPlanDeclined {
		t.Errorf("用户取消应拒绝: %v", err)
	}
	if err := key.Guard(ctx, a, "off"); err == nil || err.Error() != texts.MsgPlanAskOnce {
		t.Errorf("同回合应不再询问: %v", err)
	}
	if calls != 1 {
		t.Errorf("同回合只应询问一次: %d", calls)
	}

	p.render(func(string) (bool, error) { return true, nil })
	if err := key.Guard(ctx, a, "off"); err != nil {
		t.Errorf("确认后应放行: %v", err)
	}
	if out, err := key.Write(a, "off"); err != nil || out != texts.MsgPlanOffDone {
		t.Errorf("关闭: out=%q err=%v", out, err)
	}
	if p.Active() || !strings.HasPrefix(lastHistory(t, a).Content, texts.MsgPlanNoticeOffPrefix) {
		t.Error("关闭应写入退出事实行")
	}
	if err := key.Guard(ctx, a, "off"); err != nil {
		t.Errorf("已关闭时关闭无需确认: %v", err)
	}
}

func TestPlanConfirmLine(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{"y", true},
		{"YES", true},
		{"n", false},
		{"", false},
		{"yes please", false},
	}
	for _, c := range cases {
		r, _, _ := newTestREPL(t, newFakeTerm(line(c.line)))
		got, err := r.planConfirm(texts.MsgPlanConfirmPrompt)
		if err != nil {
			t.Fatalf("line=%q: %v", c.line, err)
		}
		if got != c.want {
			t.Errorf("line=%q: got %v want %v", c.line, got, c.want)
		}
	}
}

func TestPlanModeBeforeRequestInjects(t *testing.T) {
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), newHintServer(t).URL, p)
	r, _, _ := newPlanREPL(t, a, newFakeTerm(), p)
	p.set(true)

	r.ask("开始")
	if got := lastHistory(t, a).Content; got != "好" {
		t.Fatalf("末条应为回答: %q", got)
	}
	notices := planNotices(a.History())
	if len(notices) != 1 || !strings.HasPrefix(notices[0], texts.MsgPlanNoticeOnPrefix) {
		t.Fatalf("首轮应注入完整入口指令: %v", notices)
	}

	r.ask("继续")
	notices = planNotices(a.History())
	if len(notices) != 2 || notices[1] != texts.MsgPlanNoticeRemind {
		t.Fatalf("次轮应注入一行提醒: %v", notices)
	}
}

func planNotices(hist []agent.Message) []string {
	var out []string
	for _, m := range hist {
		if strings.HasPrefix(m.Content, "系统提示：") {
			out = append(out, m.Content)
		}
	}
	return out
}

func TestPlanModeDerivesFromLoadedHistory(t *testing.T) {
	dir := t.TempDir()
	p1 := NewPlanMode()
	a1 := newPlanAgentAt(t, dir, "http://127.0.0.1:1", p1)
	if _, err := p1.ControlKey().Write(a1, "on"); err != nil {
		t.Fatal(err)
	}
	id := a1.SessionID()

	p2 := NewPlanMode()
	a2 := newPlanAgentAt(t, dir, "http://127.0.0.1:1", p2)
	if err := a2.LoadSession(id); err != nil {
		t.Fatal(err)
	}
	if !p2.Active() {
		t.Error("载入带入口事实行的会话应推导为开启")
	}

	if _, err := p2.ControlKey().Write(a2, "off"); err != nil {
		t.Fatal(err)
	}
	p3 := NewPlanMode()
	a3 := newPlanAgentAt(t, dir, "http://127.0.0.1:1", p3)
	if err := a3.LoadSession(id); err != nil {
		t.Fatal(err)
	}
	if p3.Active() {
		t.Error("载入带退出事实行的会话应推导为关闭")
	}
}

func TestPlanModeNewSessionResets(t *testing.T) {
	dir := t.TempDir()
	p := NewPlanMode()
	a := newPlanAgentAt(t, dir, "http://127.0.0.1:1", p)
	if _, err := p.ControlKey().Write(a, "on"); err != nil {
		t.Fatal(err)
	}
	a.NewSession()
	if p.Active() {
		t.Error("/new 之后应复位为关闭")
	}
}

func TestPlanModeHandoffKeepsState(t *testing.T) {
	var n atomic.Int32
	srv := newNextServer(t, &n, func(w http.ResponseWriter) {
		sseToolArgs(w, "call-1", "next_session", `{"summary":"做了 A","continue":false}`)
	})
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), srv.URL, p)
	if _, err := p.ControlKey().Write(a, "on"); err != nil {
		t.Fatal(err)
	}
	r, _, _ := newPlanREPL(t, a, newFakeTerm(), p)

	r.handleCommand("/next")

	if !p.Active() {
		t.Error("交接后应保持开启")
	}
	if !historyHas(a, texts.MsgPlanNoticeOnPrefix) {
		t.Errorf("新历史应补注入入口指令: %+v", a.History())
	}
}

func TestPlanModeToolTurnNoticeAfterToolResult(t *testing.T) {
	var n atomic.Int32
	srv := newNextServer(t, &n, func(w http.ResponseWriter) {
		sseToolArgs(w, "call_1", "agent_custom", `{"action":"set","key":"plan","value":"on"}`)
	})
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), srv.URL, p)
	r, _, _ := newPlanREPL(t, a, newFakeTerm(), p)

	r.ask("先规划方案")

	h := a.History()
	var roles []string
	for _, m := range h {
		roles = append(roles, m.Role)
	}
	if got, want := strings.Join(roles, ","), "user,assistant,tool,user,assistant"; got != want {
		t.Fatalf("历史顺序 = %s，期望 %s（事实行应在 tool 结果之后）", got, want)
	}
	if !strings.HasPrefix(h[3].Content, texts.MsgPlanNoticeOnPrefix) {
		t.Errorf("tool 结果之后应是入口事实行: %q", h[3].Content)
	}
	if !p.Active() {
		t.Error("应已开启")
	}
}

func TestPlanModeConfirmTurnCloses(t *testing.T) {
	var n atomic.Int32
	srv := newNextServer(t, &n, func(w http.ResponseWriter) {
		sseToolArgs(w, "call-1", "agent_custom", `{"action":"set","key":"plan","value":"off"}`)
	})
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), srv.URL, p)
	if _, err := p.ControlKey().Write(a, "on"); err != nil {
		t.Fatal(err)
	}
	r, out, errb := newPlanREPL(t, a, newFakeTerm(line("y")), p)

	r.ask("开始实施")

	if p.Active() {
		t.Error("用户确认后应关闭")
	}
	if !historyHas(a, texts.MsgPlanNoticeOffPrefix) {
		t.Errorf("应写入退出事实行: %+v", a.History())
	}
	if got := term.Strip(out.String()); !strings.Contains(got, texts.MsgPlanConfirmPrompt) {
		t.Errorf("应显示确认提示行: %q", got)
	}
	if errb.String() != "" {
		t.Errorf("不应有错误输出: %q", errb.String())
	}
}

func TestPlanModeConfirmTurnInterrupt(t *testing.T) {
	var n atomic.Int32
	srv := newNextServer(t, &n, func(w http.ResponseWriter) {
		sseToolArgs(w, "call-1", "agent_custom", `{"action":"set","key":"plan","value":"off"}`)
	})
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), srv.URL, p)
	if _, err := p.ControlKey().Write(a, "on"); err != nil {
		t.Fatal(err)
	}
	r, out, _ := newPlanREPL(t, a, newFakeTerm(readline.KeyEvent{Code: readline.KeyCtrlC}), p)

	r.ask("开始实施")

	if !p.Active() {
		t.Error("中断确认后应保持开启")
	}
	if historyHas(a, texts.MsgPlanNoticeOffPrefix) {
		t.Error("中断不应写入退出事实行")
	}
	if got := term.Strip(out.String()); !strings.Contains(got, texts.MsgPlanConfirmPrompt) {
		t.Errorf("应显示确认提示行: %q", got)
	}
}

func TestPlanModeConfirmTurnDeclined(t *testing.T) {
	var n atomic.Int32
	srv := newNextServer(t, &n, func(w http.ResponseWriter) {
		sseToolArgs(w, "call-1", "agent_custom", `{"action":"set","key":"plan","value":"off"}`)
	})
	p := NewPlanMode()
	a := newPlanAgentAt(t, t.TempDir(), srv.URL, p)
	if _, err := p.ControlKey().Write(a, "on"); err != nil {
		t.Fatal(err)
	}
	r, _, _ := newPlanREPL(t, a, newFakeTerm(line("n")), p)

	r.ask("开始实施")

	if !p.Active() {
		t.Error("用户取消后应保持开启")
	}
	var toolResult string
	for _, m := range a.History() {
		if m.Role == "tool" {
			toolResult = m.Content
		}
	}
	if !strings.Contains(toolResult, texts.MsgPlanDeclined) {
		t.Errorf("工具结果应说明被拒: %q", toolResult)
	}
}
