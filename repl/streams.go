package repl

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

// outMode 是输出模式：rich 全开；plain 只留正文与命令反馈（供父代理作为子代理调用）；
// plain+verbose 在 plain 基础上恢复工具块与状态行的纯文本形态。
type outMode uint8

const (
	modeRich outMode = iota
	modePlain
	modePlainVerbose
)

func ParseMode(plain, verbose bool) (outMode, error) {
	if verbose && !plain {
		return modeRich, errors.New(texts.MsgVerboseRequiresPlain)
	}
	switch {
	case !plain:
		return modeRich, nil
	case verbose:
		return modePlainVerbose, nil
	default:
		return modePlain, nil
	}
}

// SingleShot 把 CLI 输出模式调整为单发（ask）默认档：rich 降到 plain+verbose，
// 显式 plain/plain+verbose（更窄或等价）保持不动。
func SingleShot(mode outMode) outMode {
	if mode == modeRich {
		return modePlainVerbose
	}
	return mode
}

func (m outMode) plain() bool { return m != modeRich }
func (m outMode) decor() bool { return m == modeRich }

// visSet 是可输出的 Kind 集合。
type visSet uint16

var allKinds = []Kind{KindContent, KindReasoning, KindToolBlock, KindToolStatus, KindNotice, KindDecor, KindError, KindStatus}

func allVisible() visSet { return visOf(allKinds...) }

func visOf(kinds ...Kind) visSet {
	var v visSet
	for _, k := range kinds {
		v |= 1 << k
	}
	return v
}

// 可见集三档：stderr 不参与屏蔽（诊断不被静默）。
func (m outMode) outVis() visSet {
	switch m {
	case modePlain:
		return visOf(KindContent, KindNotice)
	case modePlainVerbose:
		return visOf(KindContent, KindNotice, KindToolBlock, KindToolStatus)
	default:
		return allVisible()
	}
}

func (v visSet) has(k Kind) bool { return v&(1<<k) != 0 }

// output 是 repl 内唯一的写出口：持有 writer、按 Kind 门禁、保证单次写入原子、提供测试钩子。
// Write 是无门禁通道（raw 期自绘：Editor、picker），emit 与 atomic 是带 guard 的常规通道。
type output struct {
	mu    sync.Mutex
	w     io.Writer
	vis   visSet
	nl    bool
	guard func()
	// logf 是诊断日志出口（nil 表示不落盘）：只记错误通道，warning 由调用点显式记。
	// 仅在 REPL 启动前由 SetLogSink 写入一次，之后只读，不参与锁。
	logf func(level, source, msg string)
}

func newOutput(w io.Writer, vis visSet) *output {
	return &output{w: w, vis: vis}
}

// atLineStart 报告上一次写入是否以换行结尾。
func (o *output) atLineStart() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.nl
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n, err := o.w.Write(p)
	if n > 0 {
		o.nl = p[n-1] == '\n'
	}
	return n, err
}

func (o *output) allows(kind Kind) bool { return o.vis.has(kind) }

// emitText 是内容通道：插入点文本属外部内容（模型输出、用户输入、服务端数据），
// 落屏前清洗 ESC 与控制字符。自生成的样式文本仍走 emit —— 清洗会一并抹掉自产 SGR。
func (o *output) emitText(kind Kind, s string) {
	o.emit(kind, term.Sanitize(s, false))
}

// errLine 按标准错误行格式输出，并清洗错误文本：错误信息可能内嵌服务端返回体、路径等外部内容。
func errLine(err error) string { return errLineText(err.Error()) }

func errLineText(s string) string {
	return fmt.Sprintf(texts.MsgErrLineFmt+"\n", term.Sanitize(s, false))
}

func (o *output) emit(kind Kind, s string) {
	if s == "" || !o.allows(kind) {
		return
	}
	if kind == KindError && o.logf != nil {
		o.logf("ERROR", "repl", s)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.guard != nil {
		o.guard()
	}
	io.WriteString(o.w, s)
	o.nl = strings.HasSuffix(s, "\n")
}

// atomic 在持锁状态下完成整块输出；回调内只允许写参数 w，不得再调用 output 方法（自锁）。
func (o *output) atomic(kind Kind, f func(w io.Writer)) {
	if !o.allows(kind) {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.guard != nil {
		o.guard()
	}
	f(o.w)
}

func (o *output) setWriter(w io.Writer) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.w = w
}

// streams 是两条独立互斥的输出流：out 承载正文与反馈，err 承载错误与诊断。
type streams struct {
	out  *output
	err  *output
	mode outMode
}

func NewStreams(stdout, stderr io.Writer, mode outMode) *streams {
	return &streams{out: newOutput(stdout, mode.outVis()), err: newOutput(stderr, allVisible()), mode: mode}
}

func (s *streams) decor() bool { return s.mode.decor() }

// SetLogSink 注入诊断日志出口：错误通道的每条 KindError 落盘（warning 由调用点显式记）。
// 只在 REPL 启动前调用（此时单线程），不参与输出锁。
func (s *streams) SetLogSink(fn func(level, source, msg string)) {
	s.out.logf = fn
	s.err.logf = fn
}

// warn 记一条 WARN 到诊断日志：只落盘、不改屏幕输出（warning 不是独立的 Kind，
// 由调用点在渲染同一处显式记，保证「屏幕上看到的提示」与「日志里的记录」一一对应）。
func (s *streams) warn(source, msg string) {
	if s.out.logf != nil {
		s.out.logf("WARN", source, msg)
	}
}

// Print/Content/End/Fail 是 main 包可用的语义化出口（Kind 与模式不导出包外）。
func (s *streams) Print(text string)   { s.out.emit(KindNotice, text) }
func (s *streams) Content(text string) { s.out.emit(KindContent, text) }

// End 收尾：rich 沿用无条件补换行；plain 下仅在缺少行尾换行时补，保证 stdout 严格等于答案加一个换行。
func (s *streams) End() {
	if s.mode.plain() && s.out.atLineStart() {
		return
	}
	s.out.emit(KindContent, "\n")
}

func (s *streams) Fail(format string, args ...any) {
	s.err.emit(KindError, fmt.Sprintf(format, args...))
}

// FailErr 按标准错误行格式输出错误并清洗错误文本：错误信息可能内嵌服务端返回体、路径等外部内容。
// prefix 为自生成前缀（如 ask 失败时补齐半行正文的换行），不参与清洗。
func (s *streams) FailErr(prefix string, err error) {
	s.err.emit(KindError, prefix+errLine(err))
}
