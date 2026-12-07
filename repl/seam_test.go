package repl

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/cli"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

func newLiveAgent(t *testing.T, baseURL string, tools ...agent.Tool) *agent.Agent {
	t.Helper()
	cfg := &agent.Config{
		BaseURL:          baseURL,
		APIKey:           "test-key",
		Model:            "test-model",
		UserAgent:        "tanya/dev",
		ConfigPath:       "/tmp/tanya-test-config.yaml",
		ApiProtocol:      "chat",
		DataDir:          t.TempDir(),
		SessionMode:      "global",
		ArchiveThreshold: agent.DefaultArchiveThreshold,
		ArchiveKeep:      agent.DefaultArchiveKeep,
	}
	a, err := agent.New(cfg, agent.WithTools(tools...))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// seamServer 造两轮 SSE：首轮要一个 blocking 工具，次轮产出正文。
func seamServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var reqs atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if reqs.Add(1) == 1 {
			sseToolCall(w, "call-1", "block")
		} else {
			sseChunk(w, map[string]any{"content": "第二轮正文"})
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv, &reqs
}

// blockingTool 让首轮工具停住，模拟「回合正在执行」的窗口。
func blockingTool() (agent.Tool, <-chan struct{}, func()) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var in, out sync.Once
	tool := agent.NewTool("block", "阻塞", `{"type":"object"}`,
		func(ctx context.Context, args string) agent.ToolResult {
			in.Do(func() { close(entered) })
			<-release
			return agent.ToolResult{Text: "done"}
		})
	return tool, entered, func() { out.Do(func() { close(release) }) }
}

// readSessionFile 解析会话 jsonl（每行一条消息）。
func readSessionFile(t *testing.T, path string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读会话文件: %v", err)
	}
	var msgs []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("会话行不是 JSON: %q", line)
		}
		msgs = append(msgs, m)
	}
	return msgs
}

func busyEntry(t *testing.T, a *agent.Agent) cli.Entry {
	t.Helper()
	var e cli.Entry
	waitFor(t, 5*time.Second, func() bool {
		dir, ok := a.RunDir()
		if !ok {
			return false
		}
		list, err := cli.List(dir)
		if err != nil || len(list) != 1 {
			return false
		}
		e = list[0]
		return e.State == cli.StateBusy
	})
	return e
}

func waitRelease(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("等待工具开始执行超时")
	}
}

// 回合内的请求间隙即可移交：非 force 不再等整回合结束。
func TestTakeoverSeamHandsOverMidTurn(t *testing.T) {
	srv, reqs := seamServer(t)
	tool, entered, release := blockingTool()
	t.Cleanup(release)
	a := newLiveAgent(t, srv.URL, tool)
	dev := newFakeTerm(line("跑长任务"), line("exit"))
	r, out, _ := newTestREPLAgent(t, a, dev)
	runDone := make(chan error, 1)
	go func() { runDone <- r.Run() }()

	e := busyEntry(t, a)
	waitRelease(t, entered)

	c, err := cli.Open(e)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer c.Close()
	res := make(chan cli.Result, 1)
	go func() {
		got, err := c.Takeover(false)
		if err != nil {
			got = cli.Result{Code: err.Error()}
		}
		res <- got
	}()
	waitFor(t, 2*time.Second, r.takeoverPending)
	if kinds := dev.injectedKinds(); len(kinds) != 0 {
		t.Fatalf("忙碌期不应注入输入事件: %v", kinds)
	}

	release()
	var got cli.Result
	select {
	case got = <-res:
	case <-time.After(5 * time.Second):
		t.Fatal("请求间隙未完成移交")
	}
	if !got.OK || !got.MidTurn {
		t.Fatalf("应在间隙移交且标记 MidTurn: %+v", got)
	}
	if got.Messages != 4 {
		t.Fatalf("移交时历史应含 user/assistant/tool/事实行: %+v", got)
	}
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("移交后 Run 应正常退出: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("移交后 Run 未退出")
	}
	if !r.seamDone {
		t.Error("应记录间隙移交")
	}
	if n := reqs.Load(); n != 1 {
		t.Fatalf("间隙移交后不应再发出下一轮请求，实际请求数 %d", n)
	}
	if s := term.Strip(out.String()); !strings.Contains(s, fmt.Sprintf(texts.MsgAttachSeamFmt, 1)) {
		t.Errorf("应报告在第 1 轮请求间隙移交: %q", s)
	}

	msgs := readSessionFile(t, got.File)
	if last := msgs[len(msgs)-1]; last["role"] != "user" || last["content"] != agent.MsgTakenOverNotice {
		t.Fatalf("会话末尾应为接管事实行: %+v", last)
	}
	tools := 0
	for _, m := range msgs {
		if m["role"] == "tool" {
			tools++
		}
	}
	if tools != 1 {
		t.Fatalf("移交边界上工具结果应已齐（1 条），实际 %d", tools)
	}
}

// 间隙前对端撤销：挂起被摘除，回合继续跑到自然结束、会话零改写。
func TestTakeoverSeamCancelRollsBack(t *testing.T) {
	srv, _ := seamServer(t)
	tool, entered, release := blockingTool()
	t.Cleanup(release)
	a := newLiveAgent(t, srv.URL, tool)
	dev := newFakeTerm(line("跑长任务"), line("exit"))
	r, out, _ := newTestREPLAgent(t, a, dev)
	runDone := make(chan error, 1)
	go func() { runDone <- r.Run() }()

	e := busyEntry(t, a)
	waitRelease(t, entered)

	c, err := cli.Open(e)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	go func() { _, _ = c.Takeover(false) }()
	waitFor(t, 2*time.Second, r.takeoverPending)
	c.Close()
	waitFor(t, 2*time.Second, func() bool { return !r.takeoverPending() })

	release()
	waitFor(t, 5*time.Second, func() bool {
		return strings.Contains(term.Strip(out.String()), "第二轮正文")
	})
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("取消后应继续运行至退出: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("回合未正常结束")
	}
	s := term.Strip(out.String())
	if !strings.Contains(s, texts.MsgAttachCanceled) {
		t.Errorf("应提示接管请求已取消: %q", s)
	}
	if strings.Contains(s, fmt.Sprintf(texts.MsgAttachSeamFmt, 1)) {
		t.Errorf("取消不应报告移交: %q", s)
	}
	if r.seamDone {
		t.Error("取消不应记录间隙移交")
	}
	file := a.SessionFile()
	if file == "" {
		t.Fatal("应有会话文件")
	}
	msgs := readSessionFile(t, file)
	for _, m := range msgs {
		if m["content"] == agent.MsgTakenOverNotice {
			t.Fatalf("取消不应写接管事实行: %+v", m)
		}
	}
	if last := msgs[len(msgs)-1]; last["role"] != "assistant" {
		t.Fatalf("会话末尾应为第二轮回答: %+v", last)
	}
}

// 接管方在回合中途接手：先续跑未完成的回合，再进提示符。
func TestTakeoverMidTurnResumes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		sseChunk(w, map[string]any{"content": "续跑完成"})
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)

	src := t.TempDir()
	file := src + "/20260101-100000.jsonl"
	seed := strings.Join([]string{
		`{"role":"system","content":"sys"}`,
		`{"role":"user","content":"跑长任务"}`,
		`{"role":"assistant","tool_calls":[{"id":"call-1","type":"function","function":{"name":"block","arguments":"{}"}}]}`,
		`{"role":"tool","tool_call_id":"call-1","name":"block","content":"done"}`,
		`{"role":"user","content":"[会话已由另一进程接管]"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(file, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newLiveAgent(t, srv.URL)
	if err := a.AdoptSession(file); err != nil {
		t.Fatalf("AdoptSession: %v", err)
	}
	dev := newFakeTerm(line("exit"))
	out, errb := &syncBuf{}, &syncBuf{}
	r, err := NewREPL(a, "› ", WithStreams(NewStreams(out, errb, modeRich)), WithProfile(ttyRich()), WithToolViews(testViews()), WithConsole(dev), WithAttachHost(cli.NewAttachHost), WithTakeover(cli.Result{OK: true, File: file, MidTurn: true}))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	s := term.Strip(out.String())
	if !strings.Contains(s, texts.MsgAttachResume) {
		t.Errorf("应提示续跑未完成回合: %q", s)
	}
	if !strings.Contains(s, "续跑完成") {
		t.Errorf("应续跑并产出回答: %q", s)
	}
	msgs := readSessionFile(t, file)
	if last := msgs[len(msgs)-1]; last["role"] != "assistant" || last["content"] != "续跑完成" {
		t.Fatalf("续跑结果应落盘为会话末尾: %+v", last)
	}
}
