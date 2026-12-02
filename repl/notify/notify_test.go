package notify

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func mustCommand(t *testing.T, tmpl string, run func(context.Context, string) error) *Command {
	t.Helper()
	c, err := NewCommand(tmpl, run, testQuote)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func captureCommand(t *testing.T, tmpl string) (*Command, *[]string, chan struct{}) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	done := make(chan struct{}, 8)
	c := mustCommand(t, tmpl, func(_ context.Context, script string) error {
		mu.Lock()
		got = append(got, script)
		mu.Unlock()
		done <- struct{}{}
		return nil
	})
	return c, &got, done
}

func newTestCommand(t *testing.T, tmpl string) (*Command, error) {
	t.Helper()
	return NewCommand(tmpl, func(context.Context, string) error { return nil }, testQuote)
}

func waitNotify(t *testing.T, done chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("通知命令未执行")
	}
}

func TestCommandArgv(t *testing.T) {
	c, got, done := captureCommand(t, "notify-send -a {title} {content}")
	c.Notify(Notification{Title: "tanya", Content: "回合失败 · 12.3s", Kind: "failed"})
	waitNotify(t, done)
	want := "notify-send -a 'tanya' '回合失败 · 12.3s'"
	if script := (*got)[0]; script != want {
		t.Errorf("命令不符:\n got %q\nwant %q", script, want)
	}
}

func TestCommandKindPlaceholder(t *testing.T) {
	c, got, done := captureCommand(t, "hook {kind} {content}")
	c.Notify(Notification{Title: "tanya", Content: "run_shell 等待输入", Kind: "input"})
	waitNotify(t, done)
	if script := (*got)[0]; script != "hook 'input' 'run_shell 等待输入'" {
		t.Errorf("类别占位符不符: %q", script)
	}
}

func TestCommandSingleFlight(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var calls int32
	c := mustCommand(t, "hook {kind}", func(context.Context, string) error {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(entered)
			<-release
		}
		return nil
	})
	c.Notify(Notification{Kind: "done"})
	<-entered
	c.Notify(Notification{Kind: "done"})
	c.Notify(Notification{Kind: "input"})
	time.Sleep(50 * time.Millisecond)
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("单飞应丢弃并发通知，实际执行 %d 次", n)
	}
	close(release)
	deadline := time.Now().Add(3 * time.Second)
	for atomic.LoadInt32(&calls) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("首次结束后未释放单飞名额，调用数仍为 %d", atomic.LoadInt32(&calls))
		}
		c.Notify(Notification{Kind: "done"})
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCommandTimeout(t *testing.T) {
	seen := make(chan error, 1)
	c := mustCommand(t, "hook {kind}", func(ctx context.Context, _ string) error {
		<-ctx.Done()
		seen <- ctx.Err()
		return ctx.Err()
	})
	c.timeout = 20 * time.Millisecond
	c.Notify(Notification{Kind: "done"})
	select {
	case err := <-seen:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("超时应取消上下文: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("超时未生效")
	}
}

func TestCommandTemplateValidation(t *testing.T) {
	bad := []string{"notify-send {body}", "notify-send {title", "notify-send title}", `notify-send "{title}"`, "notify-send '{content}'"}
	for _, tmpl := range bad {
		if _, err := newTestCommand(t, tmpl); err == nil {
			t.Errorf("模板应被拒绝: %q", tmpl)
		}
	}
	for _, tmpl := range []string{"notify-send {title} {content}", "notify-send --text=tanya:{content}", "hook {kind}"} {
		if _, err := newTestCommand(t, tmpl); err != nil {
			t.Errorf("合法模板被拒绝 %q: %v", tmpl, err)
		}
	}
}
