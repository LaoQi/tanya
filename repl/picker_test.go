package repl

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

func testSessions(n int) []agent.SessionInfo {
	var list []agent.SessionInfo
	for i := 0; i < n; i++ {
		list = append(list, agent.SessionInfo{
			ID:      fmt.Sprintf("20260901-%06d", i),
			Summary: fmt.Sprintf("会话 %d", i),
			Msgs:    2,
		})
	}
	return list
}

func TestPickerCursorBounds(t *testing.T) {
	p := &sessionPicker{items: testSessions(3)}
	p.handle(readline.KeyEvent{Code: readline.KeyUp})
	if p.cursor != 0 {
		t.Error("顶部 Up 不应越界")
	}
	p.handle(readline.KeyEvent{Code: readline.KeyDown})
	p.handle(readline.KeyEvent{Code: readline.KeyDown})
	p.handle(readline.KeyEvent{Code: readline.KeyDown})
	if p.cursor != 2 {
		t.Error("底部 Down 不应越界")
	}
}

func TestPickerConfirmAndCancel(t *testing.T) {
	p := &sessionPicker{items: testSessions(3), cursor: 1}
	p.handle(readline.KeyEvent{Code: readline.KeyEnter})
	if !p.done || p.cancel {
		t.Error("Enter 应确认")
	}
	p2 := &sessionPicker{items: testSessions(3)}
	p2.handle(readline.KeyEvent{Code: readline.KeyCtrlD})
	if !p2.done || !p2.cancel {
		t.Error("Ctrl+D 应取消")
	}
	p3 := &sessionPicker{items: testSessions(3)}
	p3.handle(readline.KeyEvent{Code: readline.KeyRune, Rune: 'q'})
	if !p3.done || !p3.cancel {
		t.Error("q 应取消")
	}
}

func TestPickerRender(t *testing.T) {
	p := &sessionPicker{items: testSessions(2), cursor: 1, sem: testSem(), prof: ttyRich(), size: readline.Size{Cols: 80, Rows: 24}}
	var buf bytes.Buffer
	p.render(&buf)
	s := buf.String()
	if !strings.Contains(s, "选择会话（2/2，") {
		t.Errorf("标题应带位置指示: %q", s)
	}
	if !bytes.Contains(buf.Bytes(), []byte("\x1b[32m> \x1b[0m20260901-000001")) {
		t.Errorf("当前项应有高亮标记: %q", s)
	}
	var buf2 bytes.Buffer
	p.render(&buf2)
	if !bytes.Contains(buf2.Bytes(), []byte("\x1b[3A")) {
		t.Errorf("重绘应上移光标: %q", buf2.String())
	}
}

func TestPickerUsesWriter(t *testing.T) {
	list := testSessions(2)
	term := newFakeTerm(readline.KeyEvent{Code: readline.KeyDown}, readline.KeyEvent{Code: readline.KeyEnter})
	var buf syncBuf
	idx, ok, _ := pickSession(term, list, &buf, testSem(), ttyRich())
	if !ok || idx != 1 {
		t.Fatalf("应确认第 2 项: idx=%d ok=%v", idx, ok)
	}
	got := buf.String()
	if !strings.Contains(got, "选择会话") || !strings.Contains(got, list[1].ID) {
		t.Errorf("picker 应写入注入 writer: %q", got)
	}
}

// 只守「块不溢出屏幕 + 确实做了窗口化 + 位置指示对」，不守窗口具体几项：
// 项数取 visible() 的公式（Rows 减去标题与尾部余量），那是实现细节，改余量不该惊动测试。
func TestPickerWindowFitsRows(t *testing.T) {
	list := testSessions(40)
	size := readline.Size{Cols: 100, Rows: 32}
	p := &sessionPicker{items: list, sem: testSem(), prof: ttyRich(), size: size}
	var buf bytes.Buffer
	p.render(&buf)
	s := buf.String()
	if got := strings.Count(s, "\r\n"); got > size.Rows-1 {
		t.Errorf("块占 %d 行，超出屏幕可用 %d 行: %q", got, size.Rows-1, s)
	}
	if !strings.Contains(s, list[0].ID) {
		t.Errorf("窗口应从首项起: %q", s)
	}
	if strings.Contains(s, list[len(list)-1].ID) {
		t.Errorf("一屏装不下 40 项，窗口外项不应渲染: %q", s)
	}
	if !strings.Contains(s, "选择会话（1/40，") {
		t.Errorf("位置指示不符: %q", s)
	}
}

func TestPickerLinesTrackedAndBounded(t *testing.T) {
	for _, rows := range []int{3, 5, 12, 24, 32} {
		list := testSessions(rows * 2)
		p := &sessionPicker{items: list, sem: testSem(), prof: ttyRich(), size: readline.Size{Cols: 80, Rows: rows}}
		var buf bytes.Buffer
		p.render(&buf)
		wrote := strings.Count(buf.String(), "\r\n")
		if p.lines != wrote {
			t.Errorf("rows=%d 记账 %d ≠ 实际写入 %d", rows, p.lines, wrote)
		}
		if p.lines > rows-1 {
			t.Errorf("rows=%d 块占 %d 行，超出屏幕", rows, p.lines)
		}
		p.cursor = len(list) - 1
		buf.Reset()
		p.render(&buf)
		if !strings.HasPrefix(buf.String(), term.CursorUp(wrote)) {
			t.Errorf("rows=%d 上移量应为上次行数 %d: %q", rows, wrote, buf.String())
		}
		if p.lines > rows-1 {
			t.Errorf("rows=%d 跟随光标后块超屏: %d 行", rows, p.lines)
		}
	}
}

// 同样是契约版：窗口跟着光标走（光标项必在、窗口已滚离的另一端不在、不溢出屏幕），
// 不规定窗口恰好几项——那是 visible() 的公式，改余量不该让测试变红。
func TestPickerWindowFollowsCursor(t *testing.T) {
	list := testSessions(40)
	size := readline.Size{Cols: 100, Rows: 32}
	p := &sessionPicker{items: list, cursor: 35, sem: testSem(), prof: ttyRich(), size: size}
	var buf bytes.Buffer
	p.render(&buf)
	s := buf.String()
	if !strings.Contains(s, list[35].ID) {
		t.Errorf("窗口应包含光标项: %q", s)
	}
	if strings.Contains(s, list[0].ID) {
		t.Errorf("光标在末尾时窗口应已滚离首项: %q", s)
	}
	if got := strings.Count(s, "\r\n"); got > size.Rows-1 {
		t.Errorf("块占 %d 行，超出屏幕可用 %d 行: %q", got, size.Rows-1, s)
	}
	p.cursor = 0
	buf.Reset()
	p.render(&buf)
	s = buf.String()
	if !strings.Contains(s, list[0].ID) || strings.Contains(s, list[len(list)-1].ID) {
		t.Errorf("回到顶部时窗口应回到起始（首项在内、末尾项在外）: %q", s)
	}
}

func TestPickerAllItemsWhenSizeUnknown(t *testing.T) {
	p := &sessionPicker{items: testSessions(40), sem: testSem()}
	var buf bytes.Buffer
	p.render(&buf)
	if got := strings.Count(buf.String(), "\r\n"); got != len(p.items)+1 {
		t.Errorf("尺寸不可知时应全量渲染 %d 项 + 标题，实际 %d 行", len(p.items), got)
	}
}

func TestPickerRowTruncatedToCols(t *testing.T) {
	list := testSessions(3)
	list[0].Summary = strings.Repeat("宽", 40)
	p := &sessionPicker{items: list, sem: testSem(), prof: ttyRich(), size: readline.Size{Cols: 30, Rows: 24}}
	var buf bytes.Buffer
	p.render(&buf)
	for _, line := range strings.Split(buf.String(), "\r\n") {
		if line == "" {
			continue
		}
		if w := term.Width(term.Strip(line)); w > 29 {
			t.Errorf("行宽 %d 超出 cols-1: %q", w, line)
		}
	}
}

func TestSessSummarySingleLine(t *testing.T) {
	got := sessSummary(agent.SessionInfo{Summary: "a\x1b[2Jb\nc"})
	if strings.ContainsAny(got, "\x1b\n") {
		t.Errorf("摘要应折成单行并清洗控制序列: %q", got)
	}
	if got != "ab c" {
		t.Errorf("摘要文本应保留: %q", got)
	}
	if arch := sessSummary(agent.SessionInfo{Archived: true, Summary: "s\x1b[31m"}); strings.Contains(arch, "\x1b") || !strings.HasPrefix(arch, texts.SessArchMark) {
		t.Errorf("归档标记应保留且内容已清洗: %q", arch)
	}
}

type pickConsole struct {
	beginErr error
	events   []readline.Event
	sizes    []readline.Size
}

func (c *pickConsole) BeginRead() error                      { return c.beginErr }
func (c *pickConsole) EndRead()                              {}
func (c *pickConsole) Sane()                                 {}
func (c *pickConsole) Subscribe(func(readline.Event)) func() { return func() {} }

func (c *pickConsole) SubscribeKeys(func(readline.Event)) func() { return func() {} }

func (c *pickConsole) Size() (readline.Size, bool) {
	if len(c.sizes) == 0 {
		return readline.Size{}, false
	}
	s := c.sizes[0]
	if len(c.sizes) > 1 {
		c.sizes = c.sizes[1:]
	}
	return s, true
}

func (c *pickConsole) LendStdin() (readline.Lease, error) { return nil, readline.ErrUnsupported }

func (c *pickConsole) LendFull(*exec.Cmd, io.Writer) (readline.Lease, error) {
	return nil, readline.ErrUnsupported
}

func (c *pickConsole) ReadEvent() (readline.Event, error) {
	if len(c.events) == 0 {
		return readline.Event{}, io.EOF
	}
	ev := c.events[0]
	c.events = c.events[1:]
	return ev, nil
}

func keyEvent(code readline.KeyCode, r rune) readline.Event {
	return readline.Event{Kind: readline.EventKey, Key: readline.KeyEvent{Code: code, Rune: r}}
}

func TestPickSessionEmptyListFallsBack(t *testing.T) {
	var buf bytes.Buffer
	idx, ok, keys := pickSession(&pickConsole{}, nil, &buf, testSem(), ttyRich())
	if idx != -1 || ok || !keys {
		t.Fatalf("空列表应直接回落数字选择: idx=%d ok=%v keys=%v", idx, ok, keys)
	}
	if buf.Len() != 0 {
		t.Errorf("空列表不应渲染选择器: %q", buf.String())
	}
}

func TestPickSessionWithoutKeys(t *testing.T) {
	var buf bytes.Buffer
	idx, ok, keys := pickSession(&pickConsole{beginErr: readline.ErrUnsupported}, testSessions(3), &buf, testSem(), ttyRich())
	if idx != -1 || ok || keys {
		t.Fatalf("非逐键终端应回落数字选择: idx=%d ok=%v keys=%v", idx, ok, keys)
	}
	if buf.Len() != 0 {
		t.Errorf("回落路径不应渲染选择器: %q", buf.String())
	}
}

func TestPickSessionReadErrorAndInterrupt(t *testing.T) {
	cases := map[string]*pickConsole{
		"读尽": {},
		"中断": {events: []readline.Event{{Kind: readline.EventInterrupt}}},
	}
	for name, c := range cases {
		var buf bytes.Buffer
		idx, ok, keys := pickSession(c, testSessions(3), &buf, testSem(), ttyRich())
		if idx != -1 || ok || !keys {
			t.Errorf("%s: 应取消并保留按键能力: idx=%d ok=%v keys=%v", name, idx, ok, keys)
		}
	}
}

func TestPickSessionCancelKey(t *testing.T) {
	c := &pickConsole{events: []readline.Event{keyEvent(readline.KeyRune, 'q')}}
	var buf bytes.Buffer
	idx, ok, keys := pickSession(c, testSessions(3), &buf, testSem(), ttyRich())
	if idx != -1 || ok || !keys {
		t.Fatalf("q 应取消: idx=%d ok=%v keys=%v", idx, ok, keys)
	}
}

// 尺寸变化时必须先擦掉旧块、再在原位重绘：不走这条路则旧块留在屏上（100→60 列实测两份菜单）。
func TestPickSessionSizeChangeErasesOldBlock(t *testing.T) {
	c := &pickConsole{
		sizes: []readline.Size{{Cols: 100, Rows: 32}, {Cols: 60, Rows: 20}},
		events: []readline.Event{
			{Kind: readline.EventResize},
			keyEvent(readline.KeyDown, 0),
			keyEvent(readline.KeyEnter, 0),
		},
	}
	var buf bytes.Buffer
	idx, ok, keys := pickSession(c, testSessions(3), &buf, testSem(), ttyRich())
	if !ok || !keys || idx != 1 {
		t.Fatalf("idx=%d ok=%v keys=%v", idx, ok, keys)
	}
	frames := strings.Split(buf.String(), texts.PickTitle[:len("选择会话")])
	if len(frames)-1 != 3 {
		t.Fatalf("应有 3 帧（初始/尺寸变化/按键后），实际 %d 帧: %q", len(frames)-1, buf.String())
	}
	// 拆出的每一段都是「某次标题之后的输出」：frames[1] 属初始帧之后（= 尺寸变化帧的擦除部分），
	// frames[2] 属尺寸变化帧之后（= 按键帧的上移部分），frames[3] 是最后一次重绘的行内容。
	erase := frames[1]
	if !regexp.MustCompile(`\x1b\[[0-9]+A`).MatchString(erase) {
		t.Errorf("尺寸变化帧应先按重排行数上移回块首: %q", erase)
	}
	if strings.Count(erase, "\x1b[J") < 4 {
		t.Errorf("尺寸变化帧应逐行擦除旧块（4 行）: %q", erase)
	}
	if !strings.HasPrefix(frames[2], "（1/3，") {
		t.Errorf("尺寸变化后应重绘同一位置的菜单: %q", frames[2])
	}
}

// reflowedRows 是「旧块在新宽度下占几行」——变窄后行数变多，按旧行数上移会擦不全。
func TestPickerReflowedRows(t *testing.T) {
	p := &sessionPicker{
		items: testSessions(3),
		rows:  []string{"标题行", strings.Repeat("a", 100), strings.Repeat("a", 100)},
		lines: 3,
		size:  readline.Size{Cols: 100, Rows: 32},
	}
	if got := p.reflowedRows(); got != 3 {
		t.Errorf("100 列下每条 100 字符不折行，应为 3 行，实际 %d", got)
	}
	p.size = readline.Size{Cols: 40, Rows: 32}
	if got := p.reflowedRows(); got != 7 { // 标题 1 + 每行 100 字符按 40 列折成 3 行 ×2
		t.Errorf("40 列下应重排为 7 行，实际 %d", got)
	}
	p.size = readline.Size{Cols: 0, Rows: 0}
	if got := p.reflowedRows(); got != 3 {
		t.Errorf("宽度不可知时应退回 p.lines=3，实际 %d", got)
	}
}
