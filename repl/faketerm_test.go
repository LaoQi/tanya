package repl

import (
	"bytes"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/render/theme"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/cli"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/views/shell"
)

// syncBuf 让测试断言与心跳 goroutine 的写入互斥，-race 下安全。
type syncBuf struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	onWrite func([]byte)
}

func (b *syncBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	hook := b.onWrite
	b.mu.Unlock()
	if hook != nil {
		hook(p)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// writeCounter 记录写入次数与内容，用于断言"整块一次写完"。
type writeCounter struct {
	mu  sync.Mutex
	n   int
	b   bytes.Buffer
	rec []string
}

func (w *writeCounter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.n++
	w.rec = append(w.rec, string(p))
	return w.b.Write(p)
}

func (w *writeCounter) writes() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.rec...)
}

func (w *writeCounter) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.n
}

func (w *writeCounter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

func (b *syncBuf) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

// fakeTerm 是 repl 侧的 readline.Console 替身：按键序列驱动 Run，无需真实终端（模拟真 tty，逐键会话恒可用）。
// 常驻读者不在此模拟——SubscribeKeys 只登记回调，由用例用 push 主动投键。
type fakeTerm struct {
	mu       sync.Mutex
	keys     []readline.KeyEvent
	injected []readline.Event
	posts    []readline.EventKind
	drained  []readline.EventKind
	subFns   []func(readline.Event)
	wait     chan struct{}
	idx      int
	raw      bool
	noKeys   bool
	inKey    bool
	onKey    func()
	err      error
	sane     int
	subs     int
	keySubs  []func(readline.Event)
}

func newFakeTerm(keys ...readline.KeyEvent) *fakeTerm {
	return &fakeTerm{keys: keys}
}

func line(s string) readline.KeyEvent {
	return readline.KeyEvent{Code: readline.KeyLine, Text: s}
}

func (f *fakeTerm) BeginRead() error {
	if f.noKeys {
		return readline.ErrUnsupported
	}
	f.raw = true
	return nil
}

func (f *fakeTerm) EndRead() { f.raw = false }

func (f *fakeTerm) Sane() { f.raw = false; f.sane++ }

func (f *fakeTerm) Size() (readline.Size, bool) { return readline.Size{Cols: 80, Rows: 24}, true }

func (f *fakeTerm) Subscribe(fn func(readline.Event)) func() {
	f.mu.Lock()
	f.subs++
	f.subFns = append(f.subFns, fn)
	f.mu.Unlock()
	return func() {}
}

// Attachable/Post 让 fakeTerm 具备接管注入能力（与 readline.Poster 对应）。
func (f *fakeTerm) Attachable() bool { return true }

func (f *fakeTerm) Post(kind readline.EventKind) bool {
	f.mu.Lock()
	f.posts = append(f.posts, kind)
	f.injected = append(f.injected, readline.Event{Kind: kind})
	fns := append([]func(readline.Event){}, f.subFns...)
	f.mu.Unlock()
	for _, fn := range fns {
		if fn != nil {
			fn(readline.Event{Kind: kind})
		}
	}
	return true
}

func (f *fakeTerm) injectedKinds() []readline.EventKind {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]readline.EventKind{}, f.posts...)
}

// DrainInjected 清掉注入队列里指定类型的事件，只在确实移除时记录（与 readline.Drainer 对应）。
func (f *fakeTerm) DrainInjected(kind readline.EventKind) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kept := f.injected[:0]
	removed := false
	for _, ev := range f.injected {
		if ev.Kind == kind {
			removed = true
			continue
		}
		kept = append(kept, ev)
	}
	f.injected = kept
	if removed {
		f.drained = append(f.drained, kind)
	}
}

func (f *fakeTerm) drainedKinds() []readline.EventKind {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]readline.EventKind{}, f.drained...)
}

func (f *fakeTerm) SubscribeKeys(fn func(readline.Event)) func() {
	f.mu.Lock()
	f.keySubs = append(f.keySubs, fn)
	i := len(f.keySubs) - 1
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		if i < len(f.keySubs) {
			f.keySubs[i] = nil
		}
		f.mu.Unlock()
	}
}

// push 把事件投给当前按键订阅者（模拟常驻读者送键）；pushCtrlO 是热键用例的简写。
func (f *fakeTerm) push(ev readline.Event) {
	f.mu.Lock()
	fns := make([]func(readline.Event), len(f.keySubs))
	copy(fns, f.keySubs)
	f.mu.Unlock()
	for _, fn := range fns {
		if fn != nil {
			fn(ev)
		}
	}
}

func (f *fakeTerm) pushCtrlO() {
	f.push(readline.Event{Kind: readline.EventKey, Key: readline.KeyEvent{Code: readline.KeyCtrlO}})
}

func (f *fakeTerm) LendStdin() (readline.Lease, error) { return nil, readline.ErrUnsupported }

func (f *fakeTerm) LendFull(cmd *exec.Cmd, capture io.Writer) (readline.Lease, error) {
	return nil, readline.ErrUnsupported
}

// typed 生成 raw 模式下的一行输入按键序列（逐字符 + 回车）。
func typed(s string) []readline.KeyEvent {
	evs := make([]readline.KeyEvent, 0, len(s)+1)
	for _, r := range s {
		evs = append(evs, readline.KeyEvent{Code: readline.KeyRune, Rune: r})
	}
	return append(evs, readline.KeyEvent{Code: readline.KeyEnter})
}

func (f *fakeTerm) rewind() { f.idx = 0 }

func (f *fakeTerm) ReadEvent() (readline.Event, error) {
	for {
		f.mu.Lock()
		if len(f.injected) > 0 {
			ev := f.injected[0]
			f.injected = f.injected[1:]
			f.mu.Unlock()
			return ev, nil
		}
		wait := f.wait
		f.mu.Unlock()
		if f.idx < len(f.keys) || wait == nil {
			break
		}
		select {
		case <-wait:
		case <-time.After(2 * time.Millisecond):
		}
	}
	f.inKey = true
	defer func() { f.inKey = false }()
	if f.onKey != nil {
		f.onKey()
	}
	if f.idx >= len(f.keys) {
		if f.err != nil {
			return readline.Event{}, f.err
		}
		return readline.Event{}, io.EOF
	}
	ev := f.keys[f.idx]
	f.idx++
	if ev.Code == readline.KeyCtrlC {
		return readline.Event{Kind: readline.EventInterrupt}, nil
	}
	return readline.Event{Kind: readline.EventKey, Key: ev}, nil
}

// testViews 复刻 main 的装配（run_shell 自带视图，默认 shell 为内置解释器），
// 使 repl 侧既有渲染 golden 仍走真实视图；标题显示名即 `vbash$`。
func testViews() *present.Registry {
	r := present.NewRegistry()
	r.Register("run_shell", shellview.View("vbash"))
	return r
}

func newTestREPLAgent(t *testing.T, a *agent.Agent, dev readline.Console) (*REPL, *syncBuf, *syncBuf) {
	return newTestREPLAgentProf(t, a, dev, ttyRich())
}

// newTestREPLAgentProf 以给定终端 profile 构造（profile 由调用方显式给出，不再有进程级全局）。
func newTestREPLAgentProf(t *testing.T, a *agent.Agent, dev readline.Console, prof term.Profile) (*REPL, *syncBuf, *syncBuf) {
	t.Helper()
	out, errb := &syncBuf{}, &syncBuf{}
	st := NewStreams(out, errb, modeRich)
	r, err := NewREPL(a, "› ", WithStreams(st), WithProfile(prof), WithToolViews(testViews()), WithConsole(dev), WithAttachHost(cli.NewAttachHost))
	if err != nil {
		t.Fatal(err)
	}
	return r, out, errb
}

func newTestREPL(t *testing.T, dev readline.Console) (*REPL, *syncBuf, *syncBuf) {
	return newTestREPLAgentProf(t, nil, dev, ttyRich())
}

func newTestREPLNonTTY(t *testing.T, dev readline.Console) (*REPL, *syncBuf, *syncBuf) {
	return newTestREPLAgentProf(t, nil, dev, nonTTYProf)
}

// newTestREPLMode 以指定输出模式与 profile 构造。
func newTestREPLMode(t *testing.T, dev readline.Console, mode outMode, prof term.Profile) (*REPL, *syncBuf, *syncBuf) {
	t.Helper()
	out, errb := &syncBuf{}, &syncBuf{}
	st := NewStreams(out, errb, mode)
	r, err := NewREPL(nil, "› ", WithStreams(st), WithProfile(prof), WithToolViews(testViews()), WithConsole(dev))
	if err != nil {
		t.Fatal(err)
	}
	return r, out, errb
}

func TestFakeTermDrivesRun(t *testing.T) {
	term := newFakeTerm(line(""), line("exit"))
	r, out, _ := newTestREPL(t, term)
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "输入 /help 查看命令") {
		t.Errorf("欢迎屏应写入注入 writer: %q", got)
	}
	if n := strings.Count(got, "› "); n != 2 {
		t.Errorf("两轮输入应各写一次提示符，实际 %d: %q", n, got)
	}
	if term.raw {
		t.Error("非 raw 终端不应进入 raw 模式")
	}
}

func TestGuardNoEmitDuringInput(t *testing.T) {
	term := newFakeTerm(line("exit"))
	r, _, _ := newTestREPL(t, term)
	var emits int
	var violated bool
	r.st.out.guard = func() {
		emits++
		if term.inKey {
			violated = true
		}
	}
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if violated {
		t.Error("输入期不应有 emit 写入")
	}
	if emits == 0 {
		t.Error("guard 未被触发，断言机制失效")
	}
}

func TestGuardCatchesEmitDuringInput(t *testing.T) {
	term := newFakeTerm(line("exit"))
	r, _, _ := newTestREPL(t, term)
	var violated bool
	r.st.out.guard = func() {
		if term.inKey {
			violated = true
		}
	}
	term.onKey = func() { r.st.out.emit(KindContent, "噪音") }
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if !violated {
		t.Error("输入期写入应被 guard 捕获")
	}
}

func testSem() theme.Semantics { return Semantics("default", nil) }
