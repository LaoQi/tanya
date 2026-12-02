//go:build linux

package tests

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LaoQi/battlelab/tools/shell"
	"github.com/LaoQi/tanya/repl/notify"
)

// notifyRunner 与 main.notifyRunner 同口径：经同一个 shell 执行脚本，stdio 接空设备、不借用终端。
func notifyRunner(inv shell.Invocation, opts func() shell.RunOptions) func(context.Context, string) error {
	return func(ctx context.Context, script string) error {
		o := opts()
		o.Stdin = nil
		o.Stdout = io.Discard
		o.Stderr = io.Discard
		return inv.Run(ctx, script, o)
	}
}

// TestNotifyCmdRunsThroughBuiltinShell 锁住 main 的接线：notify 注入的执行入口与引号规则在
// 内置解释器下真的跑起来，且脚本里的占位符按该 shell 的规则成字面量。
func TestNotifyCmdRunsThroughBuiltinShell(t *testing.T) {
	inv, err := shell.Resolve(shell.BuiltinShellName)
	if err != nil {
		t.Fatalf("解析内置解释器失败: %v", err)
	}
	if !inv.Builtin {
		t.Fatal("shell 配置为 vbash 时应解析为内置解释器")
	}
	dir := t.TempDir()
	c, err := notify.NewCommand("printf 'ran:%s' {kind} > ran.txt", notifyRunner(inv, func() shell.RunOptions {
		return shell.RunOptions{Dir: dir, Env: []string{"PATH=" + os.Getenv("PATH")}}
	}), inv.Quote)
	if err != nil {
		t.Fatal(err)
	}
	c.Notify(notify.Notification{Title: "tanya", Content: "x", Kind: "done"})
	deadline := time.Now().Add(3 * time.Second)
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "ran.txt")); err == nil {
			if strings.TrimSpace(string(b)) != "ran:done" {
				t.Errorf("内置解释器执行结果不符: %q", b)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("通知命令未在 3s 内经内置解释器执行")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestNotifyCmdBuiltinNeedsNoHostShell 锁住内置解释器下不需要宿主 argv，占位符仍按 posix 规则成字面量。
func TestNotifyCmdBuiltinNeedsNoHostShell(t *testing.T) {
	inv, err := shell.Resolve(shell.BuiltinShellName)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.Argv) != 0 {
		t.Fatalf("内置解释器不应回落宿主 argv: %q", inv.Argv)
	}
	done := make(chan string, 1)
	c, err := notify.NewCommand("hook {kind}", func(_ context.Context, script string) error {
		done <- script
		return nil
	}, inv.Quote)
	if err != nil {
		t.Fatal(err)
	}
	c.Notify(notify.Notification{Kind: "input"})
	select {
	case script := <-done:
		if script != "hook 'input'" {
			t.Errorf("render 不符: %q", script)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("通知命令未执行")
	}
}
