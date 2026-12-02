package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/battlelab/ctty"
	"github.com/LaoQi/battlelab/tools"
	"github.com/LaoQi/battlelab/tools/shell"
	"github.com/LaoQi/battlelab/vbash"

	"github.com/LaoQi/tanya/attach"
	"github.com/LaoQi/tanya/config"
	"github.com/LaoQi/tanya/diag"
	"github.com/LaoQi/tanya/notify"
	"github.com/LaoQi/tanya/procarg"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/repl"
	"github.com/LaoQi/tanya/views/shell"
)

var (
	version   = "dev"
	buildTime = ""

	// appLog 是诊断日志出口（nil = 未开启，方法对 nil 安全）：warning 由各调用点显式记，
	// 错误通道的每条 KindError 经 streams 的 log 出口自动落盘。
	appLog *diag.Logger
)

const envAllowRoot = "TANYA_ALLOW_ROOT"

//go:embed system_prompt.md
var systemPromptFile string

//go:embed config.example.yaml
var configExampleFile string

type cliFlags struct {
	showVersion *bool
	workspace   *string
	configPath  *string
	sessionMode *string
	model       *string
	noSave      *bool
	plain       *bool
	verbose     *bool
	resume      *bool
}

// registerFlags 登记全部命令行选项（main 与用法测试共用同一份定义）。
func registerFlags(fs *flag.FlagSet) *cliFlags {
	f := &cliFlags{}
	f.showVersion = fs.Bool("v", false, repl.FlagVersion)
	fs.BoolVar(f.showVersion, "version", false, repl.FlagVersion)
	f.workspace = fs.String(procarg.Flag, "", repl.FlagWorkspace)
	fs.StringVar(f.workspace, "workspace", "", repl.FlagWorkspace)
	f.configPath = fs.String("c", "", repl.FlagConfig)
	fs.StringVar(f.configPath, "config", "", repl.FlagConfig)
	f.sessionMode = fs.String("session-mode", "", repl.FlagMode)
	f.model = fs.String("model", "", repl.FlagModel)
	f.noSave = fs.Bool("n", false, repl.FlagNoSave)
	fs.BoolVar(f.noSave, "no-save", false, repl.FlagNoSave)
	f.plain = fs.Bool("p", false, repl.FlagPlain)
	fs.BoolVar(f.plain, "plain", false, repl.FlagPlain)
	f.verbose = fs.Bool("verbose", false, repl.FlagVerbose)
	f.resume = fs.Bool("r", false, repl.FlagResume)
	fs.BoolVar(f.resume, "resume", false, repl.FlagResume)
	return f
}

func main() {
	// 崩溃落盘要早于一切业务代码：还没读到配置时也要保证 panic 留下 traceback，
	// log_file: off 会在读到配置后由 logSetup 撤销。
	//
	// 被 run_shell 自举为「会话宿主」的进程进入宿主循环、不返回（独立会话首进程，持有借出的 pty
	// 并 fork 各条命令），所以这里先给它开；普通启动要等两件事之后再开：
	// maybeReinject 会以同一 pid re-exec 一次（早开会每次启动留两条 header），
	// applyWorkspace 会 chdir（header 里的 cwd 要记生效工作区而不是启动目录）。
	defCrash := filepath.Join(filepath.Dir(config.DefaultLogFile()), diag.CrashName)
	if shell.IsSessionHost() {
		setupCrash(defCrash)
	}
	shell.RunSessionHostIfRequested()
	flag.CommandLine.Init("tanya", flag.ExitOnError)
	maybeReinject()
	f := registerFlags(flag.CommandLine)
	flag.Usage = func() { writeUsage(os.Stderr) }
	flag.Parse()
	ctty.EnsureUTF8()
	defer ctty.RestoreUTF8()
	if err := applyWorkspace(f.workspace); err != nil {
		fmt.Fprintf(os.Stderr, repl.MsgErrLineFmt+"\n", err)
		exitNow(1)
	}
	if cwd, err := os.Getwd(); err == nil {
		logCtx.setWorkspace(cwd)
	}
	setupCrash(defCrash)

	cmd, rest := repl.ParseCommand(flag.Args())
	if err := validateResumeFlag(cmd, *f.resume); err != nil {
		fmt.Fprintf(os.Stderr, repl.MsgErrLineFmt+"\n", err)
		exitNow(1)
	}
	mode, err := repl.ParseMode(*f.plain, *f.verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, repl.MsgErrLineFmt+"\n", err)
		exitNow(1)
	}
	if cmd == repl.CmdAsk {
		mode = repl.SingleShot(mode)
	}
	st := repl.NewStreams(os.Stdout, os.Stderr, mode)

	if err := rootRefusal(); err != nil {
		st.FailErr("", err)
		exitNow(1)
	}

	if *f.showVersion {
		st.Print(fmt.Sprintf("tanya %s\n", version))
		return
	}
	if cmd == repl.CmdHelp {
		if rest == "" {
			st.Print(repl.HelpHead)
			return
		}
		if rest == "options" {
			var b strings.Builder
			b.WriteString(repl.HelpOptionsHead)
			writeUsageRows(&b, true)
			st.Print(b.String())
			return
		}
		page, ok := repl.HelpPage(rest)
		if !ok {
			st.FailErr("", fmt.Errorf(repl.MsgHelpUnknownFmt, rest))
			exitNow(1)
		}
		st.Print(page)
		return
	}
	if cmd == repl.CmdConfig {
		if rest != "" {
			st.Fail(repl.MsgConfigUsage)
			exitNow(1)
		}
		repl.RunConfig(st, configExampleFile)
		return
	}
	if cmd == repl.CmdAsk && rest == "" {
		st.Fail(repl.MsgAskUsage)
		exitNow(1)
	}
	if cmd == repl.CmdInit && rest != "" {
		st.Fail(repl.MsgInitUsage)
		exitNow(1)
	}

	repl.Version = version
	repl.BuildTime = buildTime
	config.Version = version

	cfg, err := config.Load(*f.configPath)
	if err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	appLog = logSetup(cfg)
	if appLog != nil {
		defer appLog.Close()
		st.SetLogSink(appLog.Log)
	}
	if err := repl.ValidateTheme(cfg.Theme); err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	sem := repl.Semantics(cfg.Theme, cfg.Palette)
	facts := ctty.Probe()
	if !facts.SizeOK && facts.StdoutTTY {
		appLog.Warn("term", "终端尺寸探测失败，按默认宽度渲染")
	}
	prof := term.DetectProfile(facts.StdoutTTY, facts.VT)
	switch cfg.Colors {
	case "on":
		if prof.Colors == term.LevelNone {
			prof.Colors = term.Level16
		}
	case "off":
		prof.Colors = term.LevelNone
	}
	if *f.plain {
		prof.Colors = term.LevelNone
	}
	if *f.sessionMode != "" {
		cfg.SessionMode = *f.sessionMode
	}
	applyModel(cfg, *f.model)
	var takeover *attach.Result
	if cmd == repl.CmdAttach {
		if *f.noSave {
			st.FailErr("", errors.New(repl.MsgAttachNoSave))
			exitNow(1)
		}
		args, err := repl.ParseAttachArgs(rest)
		if err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		res, listed, err := runAttach(cfg, args, st)
		if err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		if listed {
			return
		}
		takeover = res
	}
	if cmd == repl.CmdInit {
		if err := repl.RunInit(st, sem, prof, &cfg.Config); err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		return
	}
	shell.ProtectTerminalSignals()
	ctty.WatchSignals()
	inv, err := shell.Resolve(cfg.Shell)
	if err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	home, _ := os.UserHomeDir()
	var a *agent.Agent
	con := readline.NewConsole()
	var fence *vbash.Fence
	if shell.IsBuiltin(cfg.Shell) {
		vbash.EnableSubreaper()
		fence = vbash.NewFence()
		defer fence.Reap()
	}
	list, err := tools.Standard(tools.Options{
		ShellOverride: cfg.Shell,
		Home:          home,
		Workspace:     func() string { return a.Workspace() },
		Console:       consoleForShell{con},
		Environ:       os.Environ,
		Fence:         fence,
		ImageMaxBytes: cfg.ImageMaxBytes,
		ImageResize:   cfg.ImageResize,
		ImageDetail:   cfg.ImageDetail,
	})
	if err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	var hint *repl.HandoffHint
	var hooks []agent.Hook
	if cfg.HandoffHintTokens > 0 {
		hint = repl.NewHandoffHint(cfg.HandoffHintTokens)
		hooks = append(hooks, hint)
	}
	a, err = agent.New(&cfg.Config,
		agent.NoSave(*f.noSave),
		agent.WithTools(list...),
		agent.WithSystemPrompt(systemBase()),
		agent.WithGlobalAgentsPath(config.GlobalAgentsPath()),
		agent.WithAttachOps(attachOps{runDir: func() (string, bool) { return a.RunDir() }}),
		agent.WithHooks(hooks...))
	if err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	logCtx.setAgent(a)
	var resumeID string
	if *f.resume && cmd == repl.CmdREPL {
		res, id, err := resumeSession(cfg, a, st)
		if err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		if res != nil {
			takeover = res
		}
		resumeID = id
		if takeover != nil {
			resumeID = ""
		}
	}
	if takeover != nil {
		if err := a.AdoptSession(takeover.File); err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		if takeover.Model != "" {
			_ = a.SetModel(takeover.Model)
		}
		if takeover.Effort != "" {
			_ = a.SetReasoningEffort(takeover.Effort)
		}
	}
	termFacts := repl.TermFacts{Cols: facts.Cols, ColsOK: facts.SizeOK}
	views := present.NewRegistry()
	views.Register("run_shell", shellview.View(inv.Name))
	sink := repl.NewToolView(st, prof, sem, repl.LiveWidth(con, termFacts), cfg.ToolOutputLines, views)

	if cmd == repl.CmdAsk {
		ctx, done := repl.InterruptContext(con)
		err := a.Ask(ctx, rest, sink.Handle)
		done()
		if err != nil {
			if ctty.Exiting() {
				exitNow(ctty.ExitStatus())
			}
			st.FailErr("\n", err)
			exitNow(1)
		}
		st.End()
		if code := ctty.ExitStatus(); code != 0 {
			exitNow(code)
		}
		return
	}

	notifier, err := buildNotifier(cfg.UI, inv, notifyRunOptions(a.Workspace, home, fence))
	if err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	opts := []repl.Option{repl.WithStreams(st), repl.WithProfile(prof), repl.WithToolViews(views), repl.WithTermFacts(termFacts), repl.WithTheme(cfg.Theme, cfg.Palette), repl.WithShowReasoning(cfg.ShowReasoning), repl.WithNotifier(notifier), repl.WithToolOutputLines(cfg.ToolOutputLines), repl.WithHandoffHint(hint), repl.WithConsole(con)}
	if takeover != nil {
		opts = append(opts, repl.WithTakeover(*takeover))
	}
	if resumeID != "" {
		opts = append(opts, repl.WithResume(resumeID))
	}
	r, err := repl.NewREPL(a, "", opts...)
	if err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	defer r.Close()
	if err := r.Run(); err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	if code := ctty.ExitStatus(); code != 0 {
		exitNow(code)
	}
}

// crashHeader 是 crash.log 里每次启动的分隔行：崩溃栈紧随其后，靠它区分是哪个实例崩的。
func crashHeader() string {
	cwd, _ := os.Getwd()
	return fmt.Sprintf("=== tanya %s pid=%d cwd=%s started=%s ===", version, os.Getpid(), cwd, time.Now().Format(time.RFC3339))
}

// crashPath 是已生效的 crash.log 路径（空 = 未启用）：启动时先按默认路径开一次，
// logSetup 拿到配置后若路径相同就不再重开，避免同一次启动写两条 header。
var crashPath string

// setupCrash 让崩溃落盘指向 path；失败静默（保留上一次生效的设置）。
func setupCrash(path string) {
	if path == crashPath {
		return
	}
	crashPath = path
	_ = diag.SetupCrash(path, crashHeader())
}

// logSetup 按配置决定诊断日志与崩溃落盘：log_file: off 一并关掉 crash.log；
// 打不开就静默降级（返回 nil，保留启动时的默认 crash.log），日志不得影响主流程。
func logSetup(cfg *config.Config) *diag.Logger {
	if strings.EqualFold(strings.TrimSpace(cfg.LogFile), diag.Off) {
		crashPath = ""
		diag.DisableCrash()
		return nil
	}
	setupCrash(filepath.Join(filepath.Dir(cfg.LogFile), diag.CrashName))
	lg, err := diag.Open(cfg.LogFile)
	if err != nil {
		return nil
	}
	lg.SetContext(logCtx.snapshot)
	return lg
}

// logContext 是诊断日志的定位列（工作区 + 当前会话）：工作区在 chdir 后固定，
// 会话随 /new、/load、/fork、交接、接管变化——故按行现取 agent 的 SessionID。
type logContext struct {
	mu    sync.Mutex
	ws    string
	agent *agent.Agent
}

func (c *logContext) setWorkspace(dir string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ws = dir
}

func (c *logContext) setAgent(a *agent.Agent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.agent = a
}

func (c *logContext) snapshot() diag.Context {
	c.mu.Lock()
	a, ws := c.agent, c.ws
	c.mu.Unlock()
	ctx := diag.Context{Workspace: ws}
	if a != nil {
		ctx.Session = a.SessionID()
	}
	return ctx
}

var logCtx = &logContext{}

// printer 是 main 需要的输出面（repl.streams 的 Print）。
type printer interface{ Print(text string) }

// runAttach 在当前工作区发现目标实例并请求接管；listed 为真表示只是列出（不接管）。
func runAttach(cfg *config.Config, args repl.AttachArgs, st printer) (*attach.Result, bool, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, false, err
	}
	dir := agent.RunDirFor(&cfg.Config, cwd)
	if args.Prune {
		rep, err := attach.Prune(dir)
		if err != nil {
			return nil, false, err
		}
		logPrune(rep)
		printAttachPrune(st, rep)
		return nil, true, nil
	}
	rows, err := attach.Snapshot(dir)
	if err != nil {
		return nil, false, err
	}
	alive := make([]attach.Entry, 0, len(rows))
	for _, r := range rows {
		if r.Alive {
			alive = append(alive, r.Entry)
		}
	}
	if args.List {
		printAttachList(st, dir, rows)
		return nil, true, nil
	}
	var target attach.Entry
	switch {
	case args.PID > 0:
		found := false
		for _, e := range alive {
			if e.PID == args.PID {
				target, found = e, true
				break
			}
		}
		if !found {
			for _, r := range rows {
				if r.Entry.PID == args.PID {
					return nil, false, fmt.Errorf(repl.MsgAttachStaleFmt, args.PID)
				}
			}
			return nil, false, fmt.Errorf(repl.MsgAttachNoPIDFmt, args.PID)
		}
	case len(alive) == 1:
		target = alive[0]
	case len(alive) == 0:
		return nil, false, errors.New(repl.MsgAttachNone)
	default:
		printAttachList(st, dir, rows)
		return nil, false, fmt.Errorf(repl.MsgAttachManyFmt, len(alive))
	}
	res, err := takeOver(target, args.Force, st)
	if err != nil {
		return nil, false, err
	}
	if !res.OK {
		return nil, false, fmt.Errorf(repl.MsgAttachRefusedFmt, attachRefused(res.Code))
	}
	if res.Protocol != cfg.ApiProtocol {
		return nil, false, fmt.Errorf(repl.MsgAttachProtocolFmt, res.Protocol, cfg.ApiProtocol)
	}
	if res.File == "" {
		return nil, false, errors.New(repl.MsgAttachNoSessionFmt)
	}
	return &res, false, nil
}

// attachWaitRefresh 是等待接管期间刷新进度行的周期（var 便于测试缩短）。
var attachWaitRefresh = 5 * time.Second

// takeOver 发起接管并等待结果：目标忙碌时按本地注册项刷新进度，^C 取消等待（关闭连接）。
func takeOver(target attach.Entry, force bool, st printer) (attach.Result, error) {
	c, err := attach.Open(target)
	if err != nil {
		return attach.Result{}, err
	}
	defer c.Close()
	ctty.WatchSignals()
	done := make(chan struct{})
	var res attach.Result
	var terr error
	go func() {
		defer close(done)
		res, terr = c.Takeover(force)
	}()
	var tick <-chan time.Time
	if !force {
		if target.State == attach.StateBusy {
			st.Print(repl.MsgAttachWaiting)
		}
		t := time.NewTicker(attachWaitRefresh)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-done:
			return res, terr
		case <-tick:
			e, err := c.State()
			if err != nil || e.State != attach.StateBusy || e.TurnStarted.IsZero() {
				continue
			}
			st.Print(fmt.Sprintf(repl.MsgAttachWaitingFmt, shortDur(time.Since(e.TurnStarted))))
		case <-ctty.Interrupted():
			st.Print(repl.MsgAttachCanceled)
			c.Close()
			<-done
			return attach.Result{}, errors.New(repl.MsgAttachCanceled)
		}
	}
}

func attachRefused(code string) string {
	switch code {
	case attach.CodeNoSave:
		return "对方处于不落盘模式"
	case attach.CodeReadOnly:
		return "对方是归档只读会话，请在其上 /fork"
	case attach.CodeInProgress:
		return "对方已有接管请求在处理"
	case attach.CodeNoSession:
		return "对方没有可接管的会话"
	case attach.CodeIOError:
		return "对方写入会话失败，接管未成立"
	case attach.CodeVersion:
		return "协议版本不匹配"
	case attach.CodeBadRequest:
		return "对方输入设备不支持接管注入"
	}
	return code
}

// attachOps 把 attach 发现域能力交给 agent_custom（agent 侧不感知 attach）；
// 工作区经闭包活取，/switch 后自动跟随。
type attachOps struct {
	runDir func() (string, bool)
}

func (o attachOps) dir() (string, error) {
	dir, ok := o.runDir()
	if !ok || dir == "" {
		return "", errors.New(repl.MsgAttachPruneNoSave)
	}
	return dir, nil
}

func (o attachOps) List() (string, error) {
	dir, err := o.dir()
	if err != nil {
		return "", err
	}
	rows, err := attach.Snapshot(dir)
	if err != nil {
		return "", err
	}
	return attachListText(dir, rows), nil
}

func (o attachOps) Prune() (string, error) {
	dir, err := o.dir()
	if err != nil {
		return "", err
	}
	rep, err := attach.Prune(dir)
	if err != nil {
		return "", err
	}
	logPrune(rep)
	return attachPruneText(rep), nil
}

func printAttachList(st printer, dir string, rows []attach.Row) {
	st.Print(attachListText(dir, rows))
}

// attachListText 渲染运行实例列表（CLI --list 与 agent_custom get attach 共用同一份文本）。
func attachListText(dir string, rows []attach.Row) string {
	var b strings.Builder
	fmt.Fprintf(&b, repl.MsgAttachListHead, dir)
	if len(rows) == 0 {
		b.WriteString(repl.MsgAttachListNone)
		return b.String()
	}
	b.WriteString(repl.MsgAttachHeader)
	for _, r := range rows {
		fmt.Fprintf(&b, repl.MsgAttachRowFmt, r.Entry.PID, padCol(r.Entry.TTY, 7), padCol(attachStateLabel(r), 12), term.Truncate(attachTitle(r.Entry), 60))
	}
	return b.String()
}

func attachStateLabel(r attach.Row) string {
	if !r.Alive {
		return repl.MsgAttachListStale
	}
	switch r.Entry.State {
	case attach.StateBusy:
		if !r.Entry.TurnStarted.IsZero() {
			return "执行中 " + shortDur(time.Since(r.Entry.TurnStarted))
		}
		return "执行中"
	case attach.StateReadOnly:
		return "归档只读"
	}
	return "空闲"
}

func attachTitle(e attach.Entry) string {
	if e.Title == "" {
		return e.Session
	}
	if e.Session == "" {
		return e.Title
	}
	return e.Title + " · " + e.Session
}

// logPrune 把清理结果记进诊断日志：屏幕报告只在本进程可见，
// 事后要回答「谁在什么时候清了实例」靠这条记录。
func logPrune(rep attach.PruneReport) {
	if len(rep.Removed) == 0 {
		return
	}
	appLog.Warn("attach", fmt.Sprintf("清理陈旧实例 %d 条: %s", len(rep.Removed), rep.Dir))
}

func printAttachPrune(st printer, rep attach.PruneReport) {
	st.Print(attachPruneText(rep))
}

// attachPruneText 渲染清理报告（CLI --prune 与 agent_custom prune attach 共用）。
func attachPruneText(rep attach.PruneReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, repl.MsgAttachPruneHead, rep.Dir)
	if len(rep.Removed) == 0 && len(rep.Kept) == 0 {
		b.WriteString(repl.MsgAttachPruneNone)
		return b.String()
	}
	if len(rep.Removed) == 0 {
		b.WriteString(repl.MsgAttachPruneNone)
	}
	for _, it := range rep.Removed {
		fmt.Fprintf(&b, repl.MsgAttachPruneRowFmt, it.PID, padCol(attachKindLabel(it.Kind), 12), attachItemDesc(it))
	}
	for _, it := range rep.Kept {
		fmt.Fprintf(&b, repl.MsgAttachPruneKeptFmt, it.PID, padCol(attachKeptLabel(it.Kind), 12), attachItemDesc(it))
	}
	fmt.Fprintf(&b, repl.MsgAttachPruneTailFmt, len(rep.Removed), len(rep.Kept))
	return b.String()
}

func attachKindLabel(kind string) string {
	switch kind {
	case attach.KindEntry:
		return "陈旧注册"
	case attach.KindSock:
		return "孤儿 socket"
	case attach.KindCorrupt:
		return "损坏注册项"
	case attach.KindTmp:
		return "临时残渣"
	}
	return kind
}

func attachKeptLabel(kind string) string {
	switch kind {
	case attach.KindEntry:
		return "运行实例"
	case attach.KindSock:
		return "socket 有响应"
	case attach.KindCorrupt:
		return "损坏项有响应"
	}
	return kind
}

func attachItemDesc(it attach.PrunedItem) string {
	parts := make([]string, 0, 2)
	if s := attachTitle(attach.Entry{Title: it.Title, Session: it.Session}); s != "" {
		parts = append(parts, s)
	}
	if it.Sock != "" {
		parts = append(parts, it.Sock)
	}
	return strings.Join(parts, "  ")
}

func padCol(s string, w int) string {
	if d := w - term.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func shortDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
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

// maybeReinject 在仅有 REPL 模式且未给 -C 时，把当前工作区写进 argv 后重启自身，
// 使 ps 显示的命令行可直接复跑。子命令、已给 -C、非 Linux 平台、exec 失败一律不动。
func maybeReinject() {
	if hasSubcommand(os.Args[1:]) {
		return
	}
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	registerFlags(fs)
	if err := fs.Parse(os.Args[1:]); err != nil {
		return
	}
	if v, ok := lookupFlag(fs, procarg.Flag); ok && v != "" {
		return
	}
	if v, ok := lookupFlag(fs, procarg.LongFlag); ok && v != "" {
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	procarg.Reinject(cwd)
}

// hasSubcommand 报告命令行是否以子命令起头：这些模式不做 argv 注入。
func hasSubcommand(args []string) bool {
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	registerFlags(fs)
	if err := fs.Parse(args); err != nil {
		return false
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return false
	}
	cmd, _ := repl.ParseCommand(rest)
	return cmd != repl.CmdREPL
}

// lookupFlag 读取探测用 FlagSet 里的字符串选项；未登记时返回 false。
func lookupFlag(fs *flag.FlagSet, name string) (string, bool) {
	f := fs.Lookup(name)
	if f == nil {
		return "", false
	}
	return f.Value.String(), true
}

// applyWorkspace 让 -C 真正生效：启动时切到该目录一次，此后全程不再 chdir。
func applyWorkspace(dir *string) error {
	if dir == nil || *dir == "" {
		return nil
	}
	if err := os.Chdir(*dir); err != nil {
		return fmt.Errorf(repl.MsgBadWorkspaceDirFmt, *dir, err)
	}
	return nil
}

func applyModel(cfg *config.Config, v string) {
	if m := strings.TrimSpace(v); m != "" {
		cfg.Model = m
	}
}

// systemBase 组装注入 agent 的系统提示基座：内置提示词 + 环境段（平台与执行契约）。
func systemBase() string {
	return systemPromptFile + "\n\n" + envSection()
}

// envSection 是 agent 初始化头部的环境段，由 main 组装并随基座注入。
// shell 名与可用程序已在 run_shell 的工具描述里（含 vbash 的能力边界），不在此重复。
func envSection() string {
	var b strings.Builder
	b.WriteString("# 环境\n")
	fmt.Fprintf(&b, "OS: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "TIMEOUT: 默认 %ds（interactive 时 %ds），上限 %ds\n", shell.TimeoutSec, shell.InteractiveTimeoutSec, shell.TimeoutLimit)
	fmt.Fprintf(&b, "OUTPUT: stdout/stderr 头尾各 %dKB，中间截断\n", shell.MaxOutput/1000)
	return b.String()
}

// usageRow 是帮助屏的一行：spec 是写法（常用者合并长短名、不常用者只写长名）与占位符，
// short 是 -h 精简屏的描述（认得出来即可），long 是 `tanya help` 完整屏的描述（带默认值与口径）。
type usageRow struct{ spec, short, long string }

// usageRows 是帮助屏的选项清单（手排）：**只有长名的排前面、长短名成对的排后面**，组内保持原有顺序。
// 与 registerFlags 的对应关系由 main_test 的「每个已登记选项都出现在用法里」守护。
var usageRows = []usageRow{
	{"--session-mode <mode>", repl.FlagMode, repl.FlagModeLong},
	{"--model <name>", repl.FlagModel, repl.FlagModelLong},
	{"--verbose", repl.FlagVerbose, repl.FlagVerboseLong},
	{"-c, --config <path>", repl.FlagConfig, repl.FlagConfigLong},
	{"-C, --workspace <dir>", repl.FlagWorkspace, repl.FlagWorkspaceLong},
	{"-n, --no-save", repl.FlagNoSave, repl.FlagNoSaveLong},
	{"-p, --plain", repl.FlagPlain, repl.FlagPlainLong},
	{"-r, --resume", repl.FlagResume, repl.FlagResumeLong},
	{"-v, --version", repl.FlagVersion, repl.FlagVersionLong},
}

// writeUsage 打印 -h 精简屏：repl.UsageHead 的模式段 + 选项段的短描述。
func writeUsage(w io.Writer) {
	fmt.Fprint(w, repl.UsageHead)
	writeUsageRows(w, false)
}

// writeUsageRows 打印选项段（spec 按显示宽度对齐）：full 为真取长描述（`tanya help options`），
// 否则取短描述（-h 精简屏）。
func writeUsageRows(w io.Writer, full bool) {
	col := 0
	for _, r := range usageRows {
		if n := term.Width(r.spec); n > col {
			col = n
		}
	}
	col += 2
	for _, r := range usageRows {
		desc := r.short
		if full {
			desc = r.long
		}
		pad := col - term.Width(r.spec)
		if pad < 1 {
			pad = 1
		}
		fmt.Fprintf(w, "  %s%s%s\n", r.spec, strings.Repeat(" ", pad), desc)
	}
}

// notifyRunOptions 是 notify_cmd 的执行上下文：与 run_shell 同源——同一工作区（随 /switch 跟随）、
// 同一环境、同一进程围栏，因此内置解释器下后台作业同样受退出收割保护。
func notifyRunOptions(workspace func() string, home string, fence *vbash.Fence) func() shell.RunOptions {
	return func() shell.RunOptions {
		dir := workspace()
		if dir == "" {
			dir, _ = os.Getwd()
		}
		return shell.RunOptions{Dir: dir, Home: home, Env: os.Environ(), Fence: fence}
	}
}

// buildNotifier 按配置组装通知行为（bell / OSC 9 / 外部程序，各自独立开关），全关时为 nil。
func buildNotifier(ui config.UI, inv shell.Invocation, run func() shell.RunOptions) (repl.Notifier, error) {
	var list []repl.Notifier
	if ui.Bell {
		list = append(list, repl.BellNotifier())
	}
	if ui.NotifyOSC {
		list = append(list, repl.OSCNotifier())
	}
	if ui.NotifyCmd != "" {
		n, err := notify.NewCommand(inv, run, ui.NotifyCmd)
		if err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return repl.Notifiers(list...), nil
}

func rootRefusal() error {
	if os.Getenv(envAllowRoot) == "1" || !ctty.IsRoot() {
		return nil
	}
	return errors.New(repl.MsgRootRefused)
}

func exitNow(code int) {
	ctty.RestoreUTF8()
	os.Exit(code)
}

type consoleForShell struct{ con readline.Console }

func (c consoleForShell) LendStdin() (shell.Lease, error) {
	l, err := c.con.LendStdin()
	if l == nil {
		return nil, err
	}
	return l.(shell.Lease), err
}

func (c consoleForShell) LendFull(cmd *exec.Cmd, capture io.Writer) (shell.Lease, error) {
	l, err := c.con.LendFull(cmd, capture)
	if l == nil {
		return nil, err
	}
	return l.(shell.Lease), err
}

// validateResumeFlag 校验 --resume 的适用模式：它是启动即载入会话的 REPL 行为，
// 与 ask/init/config/attach/help 五种子命令互斥（子命令不做 REPL 启动，attach 本身就指定了接管目标）。
func validateResumeFlag(cmd repl.Cmd, resume bool) error {
	if !resume {
		return nil
	}
	if cmd == repl.CmdREPL {
		return nil
	}
	return errors.New(repl.FlagResumeMode)
}

// resumeSession 实现 --resume：先定会话（mtime 最新的活动会话），再查它是否被别的实例持有。
// 无候选返回空 id（开新会话）；被持有则走 attach 路径接管，返回接管结果。
func resumeSession(cfg *config.Config, a *agent.Agent, st printer) (*attach.Result, string, error) {
	list, err := a.ListSessions()
	if err != nil {
		return nil, "", err
	}
	target, ok := repl.PickLast(list)
	if !ok {
		return nil, "", nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	rows, err := attach.Snapshot(agent.RunDirFor(&cfg.Config, cwd))
	if err != nil {
		return nil, "", err
	}
	holders := repl.SessionHolders(rows, target.ID)
	switch len(holders) {
	case 0:
		if err := a.LoadSession(target.ID); err != nil {
			return nil, "", err
		}
		return nil, target.ID, nil
	case 1:
	default:
		return nil, "", fmt.Errorf(repl.FlagResumeManyFmt, target.ID, len(holders))
	}
	if a.NoSave() {
		return nil, "", fmt.Errorf(repl.FlagResumeNoSaveFmt, target.ID)
	}
	res, listed, err := runAttach(cfg, repl.AttachArgs{PID: holders[0].PID}, st)
	if err != nil {
		// 竞态：快照时还活着、到接管时已退出。此时没有并发写者，与「无人持有」同态，
		// 回落直接载入而不是让用户重跑一次命令。
		if !attach.Alive(holders[0]) {
			if lerr := a.LoadSession(target.ID); lerr != nil {
				return nil, "", lerr
			}
			st.Print(fmt.Sprintf(repl.FlagResumeGoneFmt+"\n", target.ID))
			return nil, target.ID, nil
		}
		return nil, "", err
	}
	if listed || res == nil {
		return nil, "", errors.New(repl.MsgAttachNone)
	}
	return res, "", nil
}
