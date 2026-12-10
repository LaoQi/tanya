package repl

import (
	"context"
	"errors"
	"fmt"
	"github.com/LaoQi/tanya/render"
	"github.com/LaoQi/tanya/render/ir"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/render/theme"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/texts"
	"github.com/LaoQi/tanya/types"
)

const DefaultToolOutputLines = 20

type REPL struct {
	agent         *agent.Agent
	ed            *readline.Editor
	con           readline.Console
	keys          bool
	showReasoning bool
	st            *streams
	prof          term.Profile
	sch           theme.Scheme
	sem           theme.Semantics
	palette       map[string]string
	promptTpl     string
	prompt        render.Template
	view          *toolView
	rend          render.Renderer
	notifier      Notifier
	started       time.Time
	nextPending   bool
	nextInput     string
	hint          *HandoffHint
	plan          *PlanMode
	resumeID      string

	attachSrv     types.Server
	attachHost    types.Host
	attachNew     types.HostFactory
	attachTTY     string
	attachStarted time.Time
	takeMu        sync.Mutex
	takeState     attachState
	takeH         *handover
	takeGone      int
	takeover      *types.Result
	turnMu        sync.Mutex
	turnCancel    context.CancelFunc
	seamOn        bool
	seamRound     int
	seamDone      bool
}

type options struct {
	st        *streams
	prof      term.Profile
	views     *present.Registry
	con       readline.Console
	facts     TermFacts
	factsSet  bool
	themeName string
	palette   map[string]string
	reasoning bool
	notifier  Notifier
	takeover  *types.Result
	attachNew types.HostFactory
	resumeID  string
	maxLines  int
	hint      *HandoffHint
	plan      *PlanMode
	input     *bool
}

type Option func(*options)

// WithToolViews 注入工具自带视图注册表（装配期一次合成、运行期冻结，nil 即全部走通用回落）。
func WithToolViews(views *present.Registry) Option {
	return func(o *options) { o.views = views }
}

func WithProfile(p term.Profile) Option {
	return func(o *options) { o.prof = p }
}

func WithStreams(st *streams) Option {
	return func(o *options) { o.st = st }
}

func WithConsole(con readline.Console) Option {
	return func(o *options) { o.con = con }
}

func WithShowReasoning(on bool) Option {
	return func(o *options) { o.reasoning = on }
}

func WithNotifier(n Notifier) Option {
	return func(o *options) { o.notifier = n }
}

func WithTermFacts(f TermFacts) Option {
	return func(o *options) { o.facts, o.factsSet = f, true }
}

func WithTheme(name string, palette map[string]string) Option {
	return func(o *options) { o.themeName, o.palette = name, palette }
}

// WithTakeover 注入接管结果：本进程是从另一实例接管的会话，启动时报告一行。
func WithTakeover(res types.Result) Option {
	return func(o *options) { o.takeover = &res }
}

// WithAttachHost 注入运行实例设施工厂：按 run 目录构造 Host（不注入则不注册、不可被接管）。
func WithAttachHost(f types.HostFactory) Option {
	return func(o *options) { o.attachNew = f }
}

// WithResume 注入 -r/--resume 命中的会话 id：启动时报告「已载入会话 X」，
// 且必须在自动归档之前（Run 里紧跟欢迎屏）。
func WithResume(id string) Option {
	return func(o *options) { o.resumeID = id }
}

func WithToolOutputLines(n int) Option {
	return func(o *options) { o.maxLines = n }
}

// WithPlanMode 注入 plan 模式（nil = 本进程不提供 plan：agent_custom 无该键、
// 提示符无 [plan] 标记、也不做任何注入）。
func WithPlanMode(p *PlanMode) Option {
	return func(o *options) { o.plan = p }
}

// WithInputCapable 注入「能否交互输入」的启动期探测结果（main 单点判定）：
// 不给时 NewREPL 自行探测；plan 模式的装配以同一结果为准，避免两处判据漂移。
func WithInputCapable(on bool) Option {
	return func(o *options) { o.input = &on }
}

// WithHandoffHint 注入上下文交接提醒钩子（nil = 关闭；钩子须同时注册给 agent.WithHooks）。
// REPL 负责给它接上回合渲染通道，屏幕提示行因此与事件同序。
func WithHandoffHint(h *HandoffHint) Option {
	return func(o *options) { o.hint = h }
}

// Semantics 按主题名与 palette 覆盖计算语义色集合；主题名非法时回落 default。
func Semantics(name string, palette map[string]string) theme.Semantics {
	sch, ok := theme.Lookup(name)
	if !ok {
		sch, _ = theme.Lookup("default")
	}
	return theme.Apply(sch.Sem, palette)
}

// ValidateTheme 校验主题名（配置校验归表现层，agent 不依赖 theme）。
func ValidateTheme(name string) error {
	if !theme.Has(name) {
		return fmt.Errorf(texts.MsgBadTheme, name, strings.Join(theme.Names(), "/"))
	}
	return nil
}

func NewREPL(a *agent.Agent, promptTpl string, opts ...Option) (*REPL, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if o.st == nil {
		o.st = NewStreams(os.Stdout, os.Stderr, modeRich)
	}
	con := o.con
	if con == nil {
		con = readline.NewConsole()
	}
	keys := false
	if o.input != nil {
		keys = *o.input
	} else {
		keys = con.BeginRead() == nil
		if keys {
			con.EndRead()
		}
	}
	ed := readline.NewEditor(con)
	ed.SetOutput(o.st.out)
	c := &completer{listSessions: a.ListSessions, listModels: a.ListModels, workspaceDir: a.Workspace}
	if a != nil {
		c.historyLen = func() int { return len(a.History()) }
	}
	ed.SetComplete(c.complete)
	ed.SetGhost(c.suggest)
	name := o.themeName
	if name == "" {
		name = "default"
	}
	sch, ok := theme.Lookup(name)
	if !ok {
		sch, _ = theme.Lookup("default")
	}
	sem := theme.Apply(sch.Sem, o.palette)
	if promptTpl == "" {
		promptTpl = sch.Prompt
	}
	tpl, err := render.ParseTemplate(promptTpl, sem)
	if err != nil {
		return nil, err
	}
	r := &REPL{agent: a, ed: ed, con: con, keys: keys, showReasoning: o.reasoning, notifier: o.notifier, st: o.st, takeover: o.takeover, attachNew: o.attachNew, resumeID: o.resumeID, hint: o.hint, plan: o.plan, promptTpl: promptTpl, prompt: tpl, sch: sch, sem: sem, palette: o.palette}
	r.prof = o.prof
	r.rend = render.NewThemedRenderer(r.prof, sch.MD)
	ed.SetStyles(sem.Dim.With(r.prof), sem.Accent.With(r.prof))
	maxLines := o.maxLines
	if maxLines < 1 {
		maxLines = DefaultToolOutputLines
	}
	facts := o.facts
	if !o.factsSet {
		if s, ok := con.Size(); ok && s.Cols > 0 {
			facts = TermFacts{Cols: s.Cols, ColsOK: true}
		}
	}
	r.view = NewToolView(o.st, r.prof, r.sem, LiveWidth(con, facts), maxLines, o.views)
	return r, nil
}

func (r *REPL) print(text string, kind Kind) {
	r.view.Content(kind, text)
}

// failErr/failText 是标准错误行的唯一动词：错误信息可能内嵌服务端返回体、路径等外部内容，
// 一律经 errLine/errLineText 清洗，不再出现裸 fmt.Sprintf(texts.MsgErrLineFmt...) 样板。
func (r *REPL) failErr(err error) {
	r.st.err.emit(KindError, errLine(err))
}

func (r *REPL) failText(s string) {
	r.st.err.emit(KindError, errLineText(s))
}

// notify 是注意力通知的唯一出口：门禁（并非交互富档 TTY 会话、未装配行为）之外一律静默，
// 行为本身由 Notifier 决定，不在这里判 TTY 之外的平台细节。
func (r *REPL) notify(n Notification) {
	if r.notifier == nil || !r.prof.TTY || !r.st.decor() {
		return
	}
	if payload, ok := payloadOf(n); ok {
		r.notifier.Notify(payload)
	}
}

func (r *REPL) mdEnabled() bool {
	return r.prof.TTY && r.st.decor()
}

// turnSepMinRail 是满宽横线的最小长度：终端过窄（或宽度异常）时不铺线，退回固定短线形态。
const turnSepMinRail = 4

// termCols 返回终端实际列数；尺寸不可知（非 TTY、管道、Size 失败）时返回 0，
// 调用方据此保持原样输出——不按宽度猜、也不替终端折行。
func (r *REPL) termCols() int {
	if r.con == nil {
		return 0
	}
	if s, ok := r.con.Size(); ok && s.Cols > 0 {
		return s.Cols
	}
	return 0
}

// turnSep 渲染回合分隔线：**文字前留定长横线做 padding、其后横线补到行尾**
// （cols <= 0 或宽度不够时退回固定短线 `──── 15:04:05`）。横线补在文字之后而非之前，
// 是刻意的：宽度有偏差时 term.Truncate 只截行尾横线，时间戳与耗时既不会被切、
// 也不会被终端 pending-wrap 推到下一行。宽度按显示列计算（时间戳含 CJK，
// 不能按 rune/字节），并留一列余量——写满最后一列同样会触发 pending-wrap。
func turnSep(prof term.Profile, sem theme.Semantics, d time.Duration, cols int) string {
	if !prof.TTY {
		return ""
	}
	text := time.Now().Format("15:04:05")
	if d > 0 {
		text += fmt.Sprintf(texts.TurnSepDurFmt, turnDuration(d))
	}
	line := fmt.Sprintf(texts.TurnSepTimeFmt, text)
	if cols > 0 {
		target := cols - 1
		if n := target - term.Width(line) - 1; n >= turnSepMinRail {
			line = line + " " + strings.Repeat("─", n)
		}
		line = term.Truncate(line, target)
	}
	return "\n" + sem.Ok.With(prof).Sprint(line) + "\n"
}

func turnDuration(d time.Duration) string {
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d/time.Hour), int(d/time.Minute)%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm%02ds", int(d/time.Minute), int(d/time.Second)%60)
	case d >= time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dms", d.Milliseconds())
}

func (r *REPL) resolveVars() func(string) (string, bool) {
	var st agent.Stats
	var loaded bool
	load := func() agent.Stats {
		if !loaded {
			st = r.agent.Stats()
			loaded = true
		}
		return st
	}
	return func(name string) (string, bool) {
		switch name {
		case "cwd":
			return r.cwdLabel(), true
		case "model":
			return r.agent.Model(), true
		case "effort":
			return r.agent.ReasoningEffort(), true
		case "usage":
			return usageText(load()), true
		case "cache":
			return cacheText(load()), true
		case "cache_rate":
			return cacheRateText(load()), true
		case "usage_total":
			return usageTotalText(load()), true
		case "cache_total":
			return cacheTotalText(load()), true
		case "cache_rate_total":
			return cacheRateTotalText(load()), true
		case "usage_summary":
			return summaryText(load()), true
		}
		return "", false
	}
}

func (r *REPL) Close() {}

func (r *REPL) noSaveWarn() string {
	if r.agent == nil || !r.agent.NoSave() {
		return ""
	}
	return r.sem.Warn.With(r.prof).Sprint(texts.MsgNoSaveWarn) + "\n"
}

func (r *REPL) Run() error {
	r.started = time.Now()
	r.st.out.emit(KindDecor, texts.Welcome(Version, BuildTime)+r.noSaveWarn())
	if r.takeover != nil {
		r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgAttachTakenOverFmt, r.takeover.Session, texts.HomePath(r.takeover.Workspace)))
	}
	if r.resumeID != "" {
		r.st.out.emit(KindNotice, r.loadNotice(r.resumeID))
		r.warnLegacyPrompt()
	}
	r.autoArchivePrompt()
	r.startAttach()
	defer r.stopAttach()
	if r.takeover != nil && r.takeover.MidTurn {
		r.st.out.emit(KindNotice, texts.MsgAttachResume)
		r.continueTurn()
	}
	for {
		if r.seamDone || r.settleTakeover() {
			return nil
		}
		prompt := r.prompt.Render(r.prof, r.resolveVars())
		if r.plan != nil && r.plan.Active() {
			prompt = r.sem.Warn.With(r.prof).Sprint(texts.MsgPlanMark) + prompt
		}
		line, err := r.ed.Readline(prompt)
		if errors.Is(err, readline.ErrTakeover) {
			if r.settleTakeover() {
				return nil
			}
			continue
		}
		if err == readline.ErrInterrupt {
			continue
		}
		if err == io.EOF || errors.Is(err, readline.ErrExited) {
			return r.quit()
		}
		if err != nil {
			return err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if isExitLine(line) {
			return r.quit()
		}
		if isSlashCommand(line) {
			if r.handleCommand(line) {
				return r.quit()
			}
			r.st.out.emit(KindDecor, turnSep(r.prof, r.sem, 0, r.view.width()))
			continue
		}
		if text, ok := dialogueText(line); ok {
			if text == "" {
				r.st.out.emit(KindNotice, texts.MsgDialogueEmpty)
				continue
			}
			if r.blockArchiveReadOnly() {
				continue
			}
			r.ask(text)
			continue
		}
		if r.blockArchiveReadOnly() {
			continue
		}
		r.ask(line)
	}
}

func (r *REPL) refOptions() RefOptions {
	return RefOptions{Workspace: r.cwdBase}
}

func (r *REPL) cwdBase() string {
	if r.agent != nil {
		if ws := r.agent.Workspace(); ws != "" {
			return ws
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}

func (r *REPL) ask(q string) {
	if refs := ParseRefs(q, r.refOptions()); len(refs) > 0 {
		r.st.out.emit(KindDecor, r.sem.Dim.With(r.prof).Frame(refsText(refs))+"\n")
	}
	r.runPrompt(q, false)
}

func (r *REPL) continueTurn() { r.runPrompt("", true) }

func (r *REPL) runPrompt(in string, cont bool) {
	if r.hint != nil && r.nextPending {
		// /next 命令轮把本会话的提醒标成已用（用户已下交接令，再提醒没有意义）。
		// 交接后的续跑轮不抑制：那一轮可能是任意长的工具回合，整轮静默会把达阈提醒一起吞掉。
		r.hint.suppress()
	}
	r.con.Sane()
	ctx, done := InterruptContext(r.con)
	tctx, cancel := context.WithCancel(ctx)
	r.setTurnCancel(cancel)
	t := r.beginTurn(done)
	r.setBusy(true)
	err := r.runTurn(tctx, in, t, cont)
	r.clearTurnCancel()
	cancel()
	if errors.Is(err, errSeamHandover) {
		t.abandon()
		return
	}
	t.End(err)
	r.afterTurn()
	r.setBusy(false)
}

func (r *REPL) afterTurn() {
	if r.agent == nil {
		return
	}
	h, ok := r.agent.TakeHandoff()
	if !ok {
		return
	}
	fromNext := r.nextPending
	input := ""
	if fromNext {
		r.nextPending, input = false, r.nextInput
		r.nextInput = ""
	}
	if h.Failed {
		r.failText(fmt.Sprintf(texts.MsgHandoffFailedFmt, h.Err, texts.HomePath(h.Workspace)))
		return
	}
	r.st.out.emit(KindDecor, handoffText(farewellInfo{
		session:  h.OldID,
		duration: time.Since(r.started),
		stats:    h.OldStats,
		file:     h.OldFile,
		noSave:   h.NoSave,
	}, h))
	r.started = time.Now()
	if h.Workspace != h.OldWorkspace {
		r.rebindAttach()
	}
	r.st.out.emit(KindDecor, turnSep(r.prof, r.sem, 0, r.view.width()))
	switch {
	case input != "":
		r.ask(input)
	case fromNext:
	case h.Continue:
		r.continueTurn()
	}
}

func handoffText(info farewellInfo, h agent.Handoff) string {
	out := farewellText(info) + fmt.Sprintf(texts.MsgHandoffBlockFmt, h.NewID, strings.Count(h.Summary, "\n")+1)
	if h.Workspace != h.OldWorkspace {
		out += fmt.Sprintf(texts.MsgHandoffWsFmt, texts.HomePath(h.OldWorkspace), texts.HomePath(h.Workspace))
	}
	return out
}

func (r *REPL) handleNext(args []string) {
	if r.agent == nil {
		return
	}
	if id, ok := r.agent.ArchiveReadOnly(); ok {
		r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgHandoffReadOnlyFmt, id))
		return
	}
	r.nextInput = strings.TrimSpace(strings.Join(args, " "))
	r.nextPending = true
	r.ask(agent.MsgHandoffPrompt)
	if r.nextPending {
		r.nextPending, r.nextInput = false, ""
		r.st.out.emit(KindNotice, texts.MsgHandoffNone)
	}
}

func InterruptContext(con readline.Console) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	unsub := con.Subscribe(func(ev readline.Event) {
		if ev.Kind == readline.EventInterrupt {
			cancel()
		}
	})
	finished := make(chan struct{})
	go func() {
		<-ctx.Done()
		close(finished)
	}()
	return ctx, func() {
		cancel()
		unsub()
		<-finished
	}
}

func (r *REPL) handleCommand(line string) bool {
	parts := strings.Fields(line)
	switch parts[0] {
	case "/exit", "/quit":
		return true
	case "/help":
		r.st.out.emit(KindNotice, texts.HelpText)
	case "/new":
		r.agent.NewSession()
		r.st.out.emit(KindNotice, texts.MsgNewSession)
		r.refreshState()
	case "/switch":
		r.handleSwitch(parts[1:])
	case "/load":
		if len(parts) >= 2 {
			if err := r.agent.LoadSession(parts[1]); err != nil {
				r.failErr(err)
			} else {
				r.st.out.emit(KindNotice, r.loadNotice(parts[1]))
				r.warnLegacyPrompt()
				r.refreshState()
			}
			break
		}
		r.loadSessionInteractive()
	case "/archive":
		r.handleArchive(parts[1:])
	case "/fork":
		r.handleFork()
	case "/next":
		r.handleNext(parts[1:])
	case "/stat":
		r.st.out.emitText(KindNotice, statInfo(r.agent.Stats())+"\n")
	case "/history":
		r.showHistory(parts[1:])
	case "/export":
		r.handleExport(parts[1:])
	case "/model":
		if len(parts) < 2 {
			r.st.out.emitText(KindNotice, fmt.Sprintf(texts.MsgCurModel, r.agent.Model()))
			models, err := r.agent.ListModels()
			if err != nil {
				r.st.err.emitText(KindError, fmt.Sprintf(texts.MsgModelsFail, err))
				break
			}
			if len(models) == 0 {
				r.st.out.emit(KindNotice, texts.MsgModelsEmpty)
				break
			}
			var b strings.Builder
			b.WriteString(texts.MsgModelsHead)
			for _, m := range models {
				mark := texts.MsgMarkPlain
				if m == r.agent.Model() {
					mark = texts.MsgMarkCurrent
				}
				fmt.Fprintf(&b, "%s%s\n", mark, term.OneLine(m))
			}
			r.st.out.emit(KindNotice, b.String())
			break
		}
		if err := r.agent.SetModel(parts[1]); err != nil {
			r.failErr(err)
		}
	case "/think":
		r.handleThink(parts[1:])
	case "/reasoning":
		r.handleReasoning(parts[1:])
	case "/theme":
		r.handleTheme(parts[1:])
	}
	return false
}

func (r *REPL) blockArchiveReadOnly() bool {
	if r.agent == nil {
		return false
	}
	id, ok := r.agent.ArchiveReadOnly()
	if !ok {
		return false
	}
	r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgArchiveReadOnlyFmt, id))
	return true
}

func (r *REPL) loadNotice(id string) string {
	if aid, ok := r.agent.ArchiveReadOnly(); ok && aid == id {
		return fmt.Sprintf(texts.MsgLoadArchived, id)
	}
	return fmt.Sprintf(texts.MsgLoadedSess, id)
}

func (r *REPL) archiveInteractive() bool {
	return r.agent != nil && r.keys && r.prof.TTY && !r.st.mode.plain()
}

func (r *REPL) readConfirm(prompt string) (string, error) {
	r.ed.SetHistoryFilter(func(string) bool { return false })
	defer r.ed.SetHistoryFilter(nil)
	return r.ed.Readline(prompt)
}

func (r *REPL) handleArchive(args []string) {
	if !r.archiveInteractive() {
		r.st.out.emit(KindNotice, texts.MsgArchiveOnlyTTY)
		return
	}
	arg := strings.TrimSpace(strings.Join(args, " "))
	opt, err := ParseArchiveArg(arg, r.agent.AutoArchiveKeep())
	if err != nil {
		r.failErr(err)
		return
	}
	r.archiveFlow(opt, arg)
}

func (r *REPL) handleFork() {
	if r.agent == nil {
		return
	}
	inherited := len(r.agent.History())
	id, err := r.agent.Fork()
	if err != nil {
		r.failErr(err)
		return
	}
	out := fmt.Sprintf(texts.MsgForkDone, id, inherited)
	if r.agent.NoSave() {
		out += texts.MsgForkNoSave
	}
	r.st.out.emit(KindNotice, out)
	r.refreshState()
}

func (r *REPL) handleExport(args []string) {
	if r.agent == nil {
		return
	}
	if len(args) == 0 {
		r.st.out.emit(KindNotice, texts.MsgExportUsage)
		return
	}
	if len(args) > 1 {
		r.st.err.emit(KindError, texts.MsgExportTooManyArgs)
		return
	}
	path := args[0]
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.agent.Workspace(), path)
	}
	n, err := r.agent.ExportSession(path)
	if err != nil {
		r.failErr(err)
		return
	}
	r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgExportDone, n, texts.HomePath(path)))
}

func (r *REPL) handleSwitch(args []string) {
	if r.agent == nil {
		return
	}
	from := r.agent.Workspace()
	if len(args) == 0 {
		r.st.out.emitText(KindNotice, fmt.Sprintf(texts.MsgSwitchUsage, texts.HomePath(from)))
		return
	}
	retired := r.farewellData()
	if err := r.agent.SwitchWorkspace(strings.Join(args, " ")); err != nil {
		r.failErr(err)
		return
	}
	to := r.agent.Workspace()
	out := fmt.Sprintf(texts.MsgSwitchDone, texts.HomePath(from), texts.HomePath(to))
	if dir, ok := r.agent.SessionDir(); ok {
		out += fmt.Sprintf(texts.MsgSwitchDir, texts.HomePath(dir))
	}
	r.st.out.emit(KindDecor, farewellText(retired))
	r.st.out.emitText(KindNotice, out)
	r.started = time.Now()
	r.rebindAttach()
}

func (r *REPL) handleTheme(args []string) {
	if len(args) == 0 {
		var b strings.Builder
		fmt.Fprintf(&b, texts.MsgCurTheme, r.sch.Name)
		b.WriteString(texts.MsgThemeHead)
		for _, n := range theme.Names() {
			mark := texts.MsgMarkPlain
			if n == r.sch.Name {
				mark = texts.MsgMarkCurrent
			}
			if s, ok := theme.Lookup(n); ok {
				fmt.Fprintf(&b, "%s%s  %s\n", mark, s.Name, s.Desc)
			}
		}
		r.st.out.emit(KindNotice, b.String())
		return
	}
	s, ok := theme.Lookup(args[0])
	if !ok {
		bad := fmt.Sprintf(texts.MsgBadTheme, args[0], strings.Join(theme.Names(), "/"))
		r.failText(bad)
		return
	}
	r.applyTheme(s)
	r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgThemeSet, s.Name, s.Desc))
	r.printThemeSample()
}

func (r *REPL) printThemeSample() {
	if r.prof.Colors == term.LevelNone {
		return
	}
	line := func(text string) []ir.Inline {
		return []ir.Inline{ir.Span{Text: text}}
	}
	blocks := []ir.Block{
		ir.Heading{Level: 1, Inlines: line("一级标题")},
		ir.Heading{Level: 2, Inlines: line("二级标题")},
		ir.Heading{Level: 3, Inlines: line("三级标题")},
		ir.Paragraph{Inlines: []ir.Inline{ir.Span{Text: "正文段落，"}, ir.CodeSpan{Text: "行内代码"}, ir.Span{Text: "与结尾。"}}},
		ir.CodeBlock{Lines: []string{"代码块内容"}},
		ir.Table{
			Aligns: []ir.Align{ir.AlignLeft, ir.AlignRight},
			Widths: []int{6, 4},
			Rows: []ir.TableRow{
				{Cells: [][]ir.Inline{line("表格头"), line("数值")}, Header: true},
				{Cells: [][]ir.Inline{line("示例行"), line("42")}},
			},
			Top:    true,
			Bottom: true,
		},
	}
	var b strings.Builder
	for _, blk := range blocks {
		b.WriteString(r.rend.Block(blk))
	}
	prompt := r.prompt.Render(r.prof, func(name string) (string, bool) {
		switch name {
		case "cwd":
			return "~/proj", true
		case "model":
			return "model", true
		case "effort":
			return "high", true
		case "usage_summary":
			return "1.2k", true
		}
		return "", false
	})
	b.WriteString(prompt)
	b.WriteString("\n")
	p := r.prof
	b.WriteString(r.sem.Dim.With(p).Sprint("工具行 ") + r.sem.Info.With(p).Sprint("状态行 ") + r.sem.Warn.With(p).Sprint("等待中 ") + r.sem.Think.With(p).Sprint("思考中 ") + r.sem.Run.With(p).Sprint("执行中 ") + r.sem.Ok.With(p).Sprint("成功 ") + r.sem.Error.With(p).Sprint("错误") + "\n")
	r.st.out.emit(KindNotice, b.String())
}

// applyTheme 把语义色、渲染器与提示符切到给定主题（palette 覆盖重放）。
func (r *REPL) applyTheme(s theme.Scheme) {
	r.sch = s
	r.sem = theme.Apply(s.Sem, r.palette)
	r.promptTpl = s.Prompt
	r.prompt, _ = render.ParseTemplate(s.Prompt, r.sem)
	r.rend = render.NewThemedRenderer(r.prof, s.MD)
	r.ed.SetStyles(r.sem.Dim.With(r.prof), r.sem.Accent.With(r.prof))
	r.view.setSemantics(r.sem)
}

func (r *REPL) handleThink(args []string) {
	if len(args) == 0 {
		if cur := r.agent.ReasoningEffort(); cur == "" {
			r.st.out.emit(KindNotice, texts.MsgThinkUnset)
		} else {
			r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgCurEffort, cur))
		}
		return
	}
	if err := r.agent.SetReasoningEffort(args[0]); err != nil {
		r.failErr(err)
		return
	}
	if cur := r.agent.ReasoningEffort(); cur == "" {
		r.st.out.emit(KindNotice, texts.MsgEffortOff)
	} else {
		r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgEffortSet, cur))
	}
}

func (r *REPL) showHistory(args []string) {
	msgs := r.agent.History()
	if len(msgs) == 0 {
		r.st.out.emit(KindNotice, texts.MsgNoHistoryMsg)
		return
	}
	if len(args) > 0 {
		if args[0] == "all" {
			r.printHistoryFullRange(msgs, 0, "")
			return
		}
		n, err := strconv.Atoi(args[0])
		if err != nil || n > len(msgs) {
			r.st.err.emit(KindError, fmt.Sprintf(texts.MsgInvalidIndex, len(msgs), len(msgs)))
			return
		}
		switch {
		case n > 0:
			r.printHistoryFull(n, msgs[n-1])
		case n == 0:
			r.printHistoryFull(len(msgs), msgs[len(msgs)-1])
		default:
			k := min(-n, len(msgs))
			start := len(msgs) - k
			r.printHistoryFullRange(msgs[start:], start, historyTotalHead(k, len(msgs)))
		}
		return
	}
	r.printHistoryList(msgs)
}

// printHistoryList 输出无参列表形态（每项一行、按终端列宽截断）：序号为绝对序号，
// 便于接着 /history <n> 看全文。
func (r *REPL) printHistoryList(msgs []agent.Message) {
	var b strings.Builder
	fmt.Fprintf(&b, texts.MsgTotalMsgs, len(msgs))
	cols := r.termCols()
	for i, m := range msgs {
		b.WriteString(historyLine(i+1, m, cols))
		b.WriteString("\n")
	}
	r.st.out.emit(KindNotice, b.String())
}

// printHistoryFullRange 逐条完整渲染 msgs：start 为首项在完整历史中的下标（序号恒为绝对序号），
// head 非空时先打头行，条目之间空一行。
func (r *REPL) printHistoryFullRange(msgs []agent.Message, start int, head string) {
	if head != "" {
		r.st.out.emit(KindNotice, head)
	}
	for i, m := range msgs {
		if i > 0 {
			r.st.out.emit(KindNotice, "\n")
		}
		r.printHistoryFull(start+i+1, m)
	}
}

// historyTotalHead 给完整渲染的头行文案：片段短于总数时标注只显示了最近若干条。
func historyTotalHead(shown, total int) string {
	if shown < total {
		return fmt.Sprintf(texts.MsgTotalMsgsTailFmt, total, shown)
	}
	return fmt.Sprintf(texts.MsgTotalMsgs, total)
}

func historyLabel(m agent.Message) string {
	if m.Role == "tool" && m.Name != "" {
		return m.Name
	}
	return m.Role
}

func historyText(m agent.Message) string {
	if len(m.Images) > 0 {
		if text := strings.TrimSpace(m.Content); text != "" {
			return imagesText(m.Images) + " " + text
		}
		return imagesText(m.Images)
	}
	if m.Role == "assistant" && m.Content == "" && len(m.ToolCalls) > 0 {
		names := make([]string, len(m.ToolCalls))
		for i, tc := range m.ToolCalls {
			names[i] = tc.Function.Name
		}
		return fmt.Sprintf(texts.MsgCallLabel, strings.Join(names, ", "))
	}
	return m.Content
}

// historyStamp 返回消息的落盘时间（`15:04:05`），供 /history 显示。
// 老会话没有 `_ts`（零值）时返回空串：不渲染占位、也不把零值显示成 1970，
// 于是旧会话的 /history 输出与改造前逐字一致。
func historyStamp(m agent.Message) string {
	if m.TS <= 0 {
		return ""
	}
	return time.UnixMilli(m.TS).Format("15:04:05")
}

func historyThinkText(m agent.Message) string {
	var b strings.Builder
	for _, item := range m.ReasoningItems {
		b.WriteString(item.Content)
	}
	return b.String()
}

// historyLine 渲染 /history 列表的一项：截断按终端显示列（cols <= 0 不截断），
// 列表一项一行，宽度不可知时保持原样而不是按 rune 猜。
func historyLine(n int, m agent.Message, cols int) string {
	text := term.OneLine(historyText(m))
	line := fmt.Sprintf("%3d %-9s %s", n, historyLabel(m), text)
	if stamp := historyStamp(m); stamp != "" {
		line = fmt.Sprintf("%3d %s %-9s %s", n, stamp, historyLabel(m), text)
	}
	if cols > 0 {
		line = term.Truncate(line, cols-1)
	}
	return line
}

func (r *REPL) printHistoryFull(n int, m agent.Message) {
	r.printHistoryHead(n, m)
	r.printHistoryReasoning(m)
	if m.Role == "assistant" && m.Content != "" {
		r.printRendered(m.Content)
	} else if text := historyText(m); text != "" {
		if m.Role == "tool" {
			r.st.out.emit(KindToolBlock, r.sem.Dim.With(r.prof).Frame(text)+"\n")
		} else {
			r.st.out.emitText(KindNotice, text+"\n")
		}
	}
	for _, tc := range m.ToolCalls {
		r.st.out.emitText(KindToolBlock, fmt.Sprintf("→ %s %s\n", tc.Function.Name, tc.Function.Arguments))
	}
}

func (r *REPL) printHistoryReasoning(m agent.Message) {
	text := historyThinkText(m)
	if strings.TrimSpace(text) == "" {
		return
	}
	if !r.mdEnabled() {
		r.st.out.emit(KindNotice, texts.ReasonRuleLeft+texts.MsgReasonHead+texts.ReasonRuleRight+"\n")
		r.st.out.emitText(KindNotice, text+"\n")
		return
	}
	r.print(reasonSep(r.sem, r.prof, texts.MsgReasonHead, 0), KindReasoning)
	for _, blk := range mdBlocks(text, r.view.width()) {
		r.print(r.rend.Block(blk), KindReasoning)
	}
	r.print(reasonSep(r.sem, r.prof, texts.MsgReasonTail, 0), KindReasoning)
}

// printHistoryHead 把消息头（#N 角色）按一级标题渲染——`#` 与序号连写不构成 markdown 标题语法，
// 因此不走 markdown 解析，直接构造 ir.Heading IR。
func (r *REPL) printHistoryHead(n int, m agent.Message) {
	head := fmt.Sprintf("#%d %s", n, historyLabel(m))
	if stamp := historyStamp(m); stamp != "" {
		head += " · " + stamp
	}
	if !r.mdEnabled() {
		r.st.out.emit(KindNotice, head+"\n")
		return
	}
	st := r.sem.Warn
	if m.Role == "user" {
		st = r.sem.Ok
	}
	r.print(r.rend.Block(ir.Heading{Level: 1, Inlines: []ir.Inline{ir.Span{Style: st, Text: head}}}), KindNotice)
}

// printRendered 把整段文本按与 AI 输出一致的管线渲染（TTY + rich 走渲染，其余旁路），供历史回放等一次性展示使用。
func (r *REPL) printRendered(text string) {
	if !r.mdEnabled() {
		r.st.out.emitText(KindContent, text+"\n")
		return
	}
	for _, blk := range mdBlocks(text, r.view.width()) {
		r.print(r.rend.Block(blk), KindContent)
	}
}

func (r *REPL) loadSessionInteractive() {
	list, err := r.agent.ListSessions()
	if err != nil {
		r.failErr(err)
		return
	}
	if len(list) == 0 {
		r.st.out.emit(KindNotice, texts.MsgNoSessions)
		return
	}
	idx, ok, keys := pickSession(r.con, list, r.st.out, r.sem, r.prof)
	if !keys {
		idx, ok = pickByNumber(list, r.st.out, r.termCols())
	}
	if !ok || idx < 0 {
		r.st.out.emit(KindNotice, texts.MsgCancelled)
		return
	}
	if err := r.agent.LoadSession(list[idx].ID); err != nil {
		r.failErr(err)
		return
	}
	r.st.out.emit(KindNotice, r.loadNotice(list[idx].ID))
	r.warnLegacyPrompt()
	r.refreshState()
}

func (r *REPL) warnLegacyPrompt() {
	if r.agent.LegacyPrompt() {
		r.st.out.emit(KindNotice, texts.MsgLegacyHint)
	}
}
