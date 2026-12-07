package repl

import (
	"errors"
	"strings"

	"github.com/LaoQi/tanya/render"
	"github.com/LaoQi/tanya/render/ir"
	"github.com/LaoQi/tanya/render/markdown"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/render/theme"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/texts"
)

// Kind 标记每次输出的类别，是噪音门禁与测试断言的把手（不导出包外、不进 agent.Event）。
type Kind uint8

const (
	KindContent    Kind = iota + 1 // assistant 正文（流式 + 回放）
	KindReasoning                  // 思维链（仅 rich 档且开关打开时上屏）
	KindToolBlock                  // 工具标题/正文块（含其结构性空行）
	KindToolStatus                 // 工具状态行与响应状态行（↳ …）
	KindNotice                     // 信息性文案：命令反馈、回放列表
	KindDecor                      // 纯装饰：欢迎屏、回合分隔线
	KindError                      // 错误与中断提示
	KindStatus                     // 过程状态行（等待/执行心跳）
)

// flow 是一次回合的渲染上下文：REPL 只在构造时快照 profile，渲染器与 markdown 缓冲按回合派生。
type flow struct {
	st   *streams
	prof term.Profile
	sem  theme.Semantics
	md   *markdown.MarkdownBuf
	rend render.Renderer
}

func (f *flow) emit(kind Kind, s string) { f.st.out.emit(kind, s) }

func (f *flow) mdEnabled() bool { return f.prof.TTY && f.st.decor() }

// turn 承载一次对话回合：懒补首行空行、结算 markdown、收尾文案与分隔线。
type turn struct {
	r     *REPL
	f     *flow
	start time.Time
	done  func()
	gap   bool

	reasonBuf   *markdown.MarkdownBuf
	reasonOpen  bool
	reasonStart time.Time
	segActive   bool
	width       int
	timing      respTiming
}

const markdownInputLimit = 1 << 20

func (r *REPL) beginTurn(done func()) *turn {
	width := r.view.width()
	md := markdown.NewMarkdownBuf()
	md.SetWidth(width)
	md.SetInputLimit(markdownInputLimit)
	reason := markdown.NewMarkdownBuf()
	reason.SetWidth(width)
	reason.SetInputLimit(markdownInputLimit)
	return &turn{
		r:     r,
		start: time.Now(),
		done:  done,
		width: width,
		f: &flow{
			st:   r.st,
			prof: r.prof,
			sem:  r.sem,
			md:   md,
			rend: r.rend,
		},
		reasonBuf: reason,
		timing:    respTiming{now: time.Now},
	}
}

func (t *turn) Handle(e agent.Event) {
	t.timing.observe(e.Kind)
	if !t.gap {
		t.gap = true
		if t.f.prof.TTY {
			t.f.emit(KindDecor, "\n")
		}
	}
	switch e.Kind {
	case agent.EventReasoning:
		t.segActive = true
		if t.reasonOn() {
			t.writeReasoning(e.Text)
			return
		}
		t.reasonBuf.Write(e.Text)
		t.r.view.Handle(e)
	case agent.EventReasoningEnd:
		t.endReasonSeg()
	case agent.EventContent:
		t.endReasonSeg()
		t.writeContent(e.Text)
	case agent.EventToolStart:
		t.endReasonSeg()
		t.settleMd()
		t.r.view.Handle(e)
	case agent.EventResponse:
		t.endReasonSeg()
		t.settleMd()
		t.r.view.Response(e.Response, t.timing.ttft)
	default:
		t.r.view.Handle(e)
	}
}

// hint 渲染钩子在回合内投来的一行（提示行 / 注入失败的错误行）：先收掉等待心跳，
// 写完再接上，避免状态行与提示行互相覆盖。
//
// 提示行整行套 Warn 语义色（它是要人注意的提醒），失败行套 Error 色；换行留在样式之外，
// reset 序列不会落到下一行行首。Frame 顺带清洗外部内容——失败行的错误信息可能内嵌服务端
// 返回体，出错路径同样要抹掉 ESC 与控制字符。
func (t *turn) hint(l hintLine) {
	t.r.view.Stop()
	body := strings.TrimSuffix(l.text, "\n")
	nl := l.text[len(body):] // 至多一个换行，留在样式之外
	if l.isErr {
		t.f.st.err.emit(KindError, t.f.sem.Error.With(t.f.prof).Frame(body)+nl)
	} else {
		t.f.emit(KindNotice, t.f.sem.Warn.With(t.f.prof).Frame(body)+nl)
	}
	t.r.view.Waiting()
}

// reasonOn 报告思维链是否上屏：开关打开且当前输出档可显示（见 reasonVisible）。
func (t *turn) reasonOn() bool {
	return t.r.showReasoning && t.r.reasonVisible()
}

// writeReasoning 渲染思维链 delta：首个 delta 停掉等待心跳并打开分隔块，
// 其余 delta 走与正文同一 markdown 管线（逐块上屏，畸形影响由缓冲看门狗限制在局部）。
func (t *turn) writeReasoning(s string) {
	if s == "" {
		return
	}
	t.r.view.Stop()
	if !t.reasonOpen {
		t.reasonOpen = true
		t.reasonStart = time.Now()
		t.r.print(reasonSep(t.f.sem, t.r.prof, texts.MsgReasonHead, 0), KindReasoning)
	}
	for _, blk := range t.reasonBuf.Write(s) {
		t.r.print(t.f.rend.Block(blk), KindReasoning)
	}
}

// flushReason 收尾思维链（幂等）：结算残留块并补带时长的下分隔符，正文随后紧接下一行。
func (t *turn) flushReason() {
	if !t.reasonOpen {
		return
	}
	for _, blk := range t.reasonBuf.Close() {
		t.r.print(t.f.rend.Block(blk), KindReasoning)
	}
	t.r.print(reasonSep(t.f.sem, t.r.prof, texts.MsgReasonTail, time.Since(t.reasonStart)), KindReasoning)
	t.reasonOpen = false
}

func (t *turn) endReasonSeg() {
	t.flushReason()
	if t.segActive {
		t.segActive = false
		t.resetReasonBuf()
	}
}

func (t *turn) resetReasonBuf() {
	buf := markdown.NewMarkdownBuf()
	buf.SetWidth(t.width)
	buf.SetInputLimit(markdownInputLimit)
	t.reasonBuf = buf
}

func (t *turn) Hotkey(k readline.KeyEvent) {
	if k.Code != readline.KeyCtrlO {
		return
	}
	was := t.reasonOn()
	t.r.showReasoning = !t.r.showReasoning
	now := t.reasonOn()
	switch {
	case !was && now:
		if t.segActive && t.reasonBuf.InputLen() > 0 {
			t.replayReason()
			return
		}
		t.f.emit(KindNotice, texts.MsgReasonOnNext)
	case was && !now:
		if t.reasonOpen {
			t.flushReason()
			return
		}
		t.f.emit(KindNotice, texts.MsgReasoningOff)
	}
}

func (t *turn) replayReason() {
	t.r.view.Stop()
	t.reasonOpen = true
	t.reasonStart = time.Now()
	t.r.print(reasonSep(t.f.sem, t.r.prof, texts.MsgReasonHead, 0), KindReasoning)
	for _, blk := range t.reasonBuf.Rewind() {
		t.r.print(t.f.rend.Block(blk), KindReasoning)
	}
	for _, blk := range t.reasonBuf.Close() {
		t.r.print(t.f.rend.Block(blk), KindReasoning)
	}
}

func (t *turn) writeContent(s string) {
	if !t.f.mdEnabled() {
		t.r.print(term.Sanitize(s, false), KindContent)
		return
	}
	for _, blk := range t.f.md.Write(s) {
		t.r.print(t.f.rend.Block(blk), KindContent)
	}
}

func (t *turn) settleMd() {
	for _, blk := range t.f.md.Close() {
		t.r.print(t.f.rend.Block(blk), KindContent)
	}
}

// abandon 是回合被移交时的收尾：停心跳、结算已上屏的缓冲，不打印任何回合结论或分隔线。
func (t *turn) abandon() {
	t.r.view.Stop()
	t.flushReason()
	t.settleMd()
	if t.done != nil {
		t.done()
	}
}

func (t *turn) End(err error) {
	dur := time.Since(t.start)
	t.r.view.Stop()
	t.flushReason()
	t.settleMd()
	if t.done != nil {
		t.done()
	}
	var ie *agent.InterruptError
	interrupted := errors.As(err, &ie)
	if err != nil {
		if interrupted {
			if ie.Kept {
				t.f.st.err.emit(KindError, texts.MsgInterruptKept)
			} else {
				t.f.st.err.emit(KindError, texts.MsgInterruptBare)
			}
		} else {
			t.r.failErr(err)
		}
	}
	t.f.emit(KindDecor, turnSep(t.f.prof, t.f.sem, dur, t.r.view.width()))
}

// mdBlocks 把整段文本按 markdown 管线解析为块（回放等一次性展示用，不复用回合缓冲）。
func mdBlocks(text string, cols int) []ir.Block {
	buf := markdown.NewMarkdownBuf()
	buf.SetWidth(cols)
	var blks []ir.Block
	blks = append(blks, buf.Write(text)...)
	blks = append(blks, buf.Close()...)
	return blks
}
