package cli

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/attach"
	"github.com/LaoQi/tanya/config"
)

func si(id string, mt time.Time, archived bool) agent.SessionInfo {
	return agent.SessionInfo{ID: id, ModTime: mt, Archived: archived}
}

func TestPickLastEmpty(t *testing.T) {
	if _, ok := PickLast(nil); ok {
		t.Error("空列表不应有候选")
	}
}

func TestPickLastArchivedOnly(t *testing.T) {
	now := time.Now()
	list := []agent.SessionInfo{
		si("20260101-000000", now.Add(-2*time.Hour), true),
		si("20260101-000001", now, true),
	}
	if got, ok := PickLast(list); ok {
		t.Errorf("归档项不参与候选，却选出了 %q", got.ID)
	}
}

// TestPickLastByModTime 钉住口径：最近使用按 mtime，而不是 id。
// 场景取自真实分叉——/load 老会话后续写，其 mtime 最新但 id 更小。
func TestPickLastByModTime(t *testing.T) {
	now := time.Now()
	list := []agent.SessionInfo{
		si("20261119-100000", now.Add(-24*time.Hour), false), // 新建的空会话
		si("20260918-100000", now, false),                    // 刚被续写的老会话
	}
	got, ok := PickLast(list)
	if !ok || got.ID != "20260918-100000" {
		t.Fatalf("应按 mtime 选老会话，得到 %q ok=%v", got.ID, ok)
	}
}

func TestPickLastTieBreaksByID(t *testing.T) {
	mt := time.Now()
	list := []agent.SessionInfo{
		si("20260101-000000", mt, false),
		si("20260101-000002", mt, false),
		si("20260101-000001", mt, false),
	}
	got, _ := PickLast(list)
	if got.ID != "20260101-000002" {
		t.Errorf("同 mtime 应取 id 最大者，得到 %q", got.ID)
	}
}

func TestPickLastSkipsArchivedEvenIfNewest(t *testing.T) {
	now := time.Now()
	list := []agent.SessionInfo{
		si("20260101-000000", now.Add(-time.Hour), false),
		si("20260101-000009", now, true),
	}
	got, ok := PickLast(list)
	if !ok || got.ID != "20260101-000000" {
		t.Fatalf("归档项更新也必须排除，得到 %q", got.ID)
	}
}

func TestSessionHolders(t *testing.T) {
	rows := []attach.Row{
		{Entry: attach.Entry{PID: 1, Session: "A"}, Alive: true},
		{Entry: attach.Entry{PID: 2, Session: "A"}, Alive: false}, // 陈旧
		{Entry: attach.Entry{PID: 3, Session: "B"}, Alive: true},
	}
	got := SessionHolders(rows, "A")
	if len(got) != 1 || got[0].PID != 1 {
		t.Fatalf("只应返回活体持有者 pid 1，得到 %+v", got)
	}
	if got := SessionHolders(rows, "C"); len(got) != 0 {
		t.Errorf("无人持有应为空，得到 %+v", got)
	}
	if got := SessionHolders(rows, ""); len(got) != 0 {
		t.Errorf("空 id 不应匹配任何实例，得到 %+v", got)
	}
}

// lastWorkspace 造一个空的本地工作区（会话落 <ws>/.tanya/sessions）。
func lastWorkspace(t *testing.T) (*config.Config, *agent.Agent) {
	t.Helper()
	ws := t.TempDir()
	t.Chdir(ws)
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.SessionMode = "local"
	cfg.ConfigPath = filepath.Join(cfg.DataDir, "config.yaml")
	a, err := agent.New(&cfg.Config)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, a
}

func TestResumeLastNoSessions(t *testing.T) {
	cfg, a := lastWorkspace(t)
	res, id, err := ResumeSession(&capturePrinter{}, &cfg.Config, a, nil)
	if err != nil || res != nil || id != "" {
		t.Fatalf("无会话应静默开新会话: res=%v id=%q err=%v", res, id, err)
	}
}

func TestResumeLastLoadsNewest(t *testing.T) {
	cfg, a := lastWorkspace(t)
	dir, ok := a.SessionDir()
	if !ok {
		t.Fatal("应有会话目录")
	}
	write := func(id string, age time.Duration) {
		path := filepath.Join(dir, id+".jsonl")
		if err := os.WriteFile(path, []byte(`{"role":"user","content":"x"}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := time.Now().Add(-age)
		if err := os.Chtimes(path, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	write("20261119-100000", time.Hour)   // 更新的 id
	write("20260918-100000", time.Minute) // 更新的 mtime

	res, id, err := ResumeSession(&capturePrinter{}, &cfg.Config, a, nil)
	if err != nil || res != nil {
		t.Fatalf("应直接载入: res=%v err=%v", res, err)
	}
	if id != "20260918-100000" {
		t.Fatalf("应按 mtime 选老 id 的会话，得到 %q", id)
	}
	if got := a.SessionID(); got != "20260918-100000" {
		t.Errorf("Agent 应已载入该会话，得到 %q", got)
	}
}

func TestResumeLastTakesOverHolder(t *testing.T) {
	cfg, a := lastWorkspace(t)
	dir, _ := a.SessionDir()
	sess := "20260918-100000"
	path := filepath.Join(dir, sess+".jsonl")
	if err := os.WriteFile(path, []byte(`{"role":"user","content":"x"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, _ := os.Getwd()
	h := serveAttachSession(t, ws, os.Getpid()+10000, sess, attach.Result{
		OK: true, File: path, Protocol: cfg.ApiProtocol, Session: sess, Workspace: ws,
	})
	res, id, err := ResumeSession(&capturePrinter{}, &cfg.Config, a, nil)
	if err != nil {
		t.Fatalf("接管应成功: %v", err)
	}
	if res == nil || res.File != path {
		t.Fatalf("应返回接管结果: %+v", res)
	}
	if id != "" {
		t.Errorf("接管时不应再走载入报告，得到 id=%q", id)
	}
	if n := atomic.LoadInt32(&h.n); n != 1 {
		t.Errorf("应发起一次接管，实际 %d", n)
	}
}

func TestResumeLastNoSaveHolderRefused(t *testing.T) {
	ws := t.TempDir()
	t.Chdir(ws)
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.SessionMode = "local"
	cfg.ConfigPath = filepath.Join(cfg.DataDir, "config.yaml")
	a, err := agent.New(&cfg.Config, agent.NoSave(true))
	if err != nil {
		t.Fatal(err)
	}
	sess := "20260918-100000"
	// -n 下 Agent.SessionDir() 按设计返回 false，用同口径的 SessionDirFor 算落点后手工备一个会话。
	dir := agent.SessionDirFor(&cfg.Config, ws)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sess+".jsonl"), []byte(`{"role":"user","content":"x"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	serveAttachSession(t, ws, os.Getpid()+10001, sess, attach.Result{OK: true, Protocol: cfg.ApiProtocol})
	rows, err := attach.Snapshot(agent.RunDirFor(&cfg.Config, ws))
	if err != nil {
		t.Fatal(err)
	}
	if len(SessionHolders(rows, sess)) != 1 {
		t.Fatalf("宿主注册项应可见: %+v", rows)
	}
	if _, _, err := ResumeSession(&capturePrinter{}, &cfg.Config, a, nil); err == nil || !strings.Contains(err.Error(), "落盘") {
		t.Errorf("-n 下命中持有者应报错: %v", err)
	}
}

func TestResumeLastManyHolders(t *testing.T) {
	cfg, a := lastWorkspace(t)
	dir, _ := a.SessionDir()
	sess := "20260918-100000"
	if err := os.WriteFile(filepath.Join(dir, sess+".jsonl"), []byte(`{"role":"user","content":"x"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, _ := os.Getwd()
	serveAttachSession(t, ws, os.Getpid()+10002, sess, attach.Result{OK: true, Protocol: cfg.ApiProtocol})
	serveAttachSession(t, ws, os.Getpid()+10003, sess, attach.Result{OK: true, Protocol: cfg.ApiProtocol})
	_, _, err := ResumeSession(&capturePrinter{}, &cfg.Config, a, nil)
	if err == nil || !strings.Contains(err.Error(), "2 个实例") {
		t.Fatalf("多持有者应报错列出: %v", err)
	}
}
