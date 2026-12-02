package main

import (
	"context"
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

	"github.com/LaoQi/tanya/cli"
	"github.com/LaoQi/tanya/config"
	"github.com/LaoQi/tanya/diag"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/repl"
	"github.com/LaoQi/tanya/repl/notify"
	"github.com/LaoQi/tanya/texts"
	"github.com/LaoQi/tanya/types"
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
	f := cli.RegisterFlags(flag.CommandLine)
	flag.Usage = func() { cli.WriteUsage(os.Stderr) }
	flag.Parse()
	ctty.EnsureUTF8()
	defer ctty.RestoreUTF8()
	if err := applyWorkspace(f.Workspace); err != nil {
		fmt.Fprintf(os.Stderr, texts.MsgErrLineFmt+"\n", err)
		exitNow(1)
	}
	if cwd, err := os.Getwd(); err == nil {
		logCtx.setWorkspace(cwd)
	}
	setupCrash(defCrash)

	cmd, rest := cli.ParseCommand(flag.Args())
	if err := cli.ValidateResumeFlag(cmd, *f.Resume); err != nil {
		fmt.Fprintf(os.Stderr, texts.MsgErrLineFmt+"\n", err)
		exitNow(1)
	}
	mode, err := repl.ParseMode(*f.Plain, *f.Verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, texts.MsgErrLineFmt+"\n", err)
		exitNow(1)
	}
	if cmd == cli.CmdAsk {
		mode = repl.SingleShot(mode)
	}
	st := repl.NewStreams(os.Stdout, os.Stderr, mode)

	if err := rootRefusal(); err != nil {
		st.FailErr("", err)
		exitNow(1)
	}

	if *f.ShowVersion {
		st.Print(fmt.Sprintf("tanya %s\n", version))
		return
	}
	if cmd == cli.CmdHelp {
		if err := cli.PrintHelp(st, rest); err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		return
	}
	if cmd == cli.CmdConfig {
		if rest != "" {
			st.Fail(texts.MsgConfigUsage)
			exitNow(1)
		}
		cli.RunConfig(st, configExampleFile)
		return
	}
	if cmd == cli.CmdAsk && rest == "" {
		st.Fail(texts.MsgAskUsage)
		exitNow(1)
	}
	if cmd == cli.CmdInit && rest != "" {
		st.Fail(texts.MsgInitUsage)
		exitNow(1)
	}

	repl.Version = version
	repl.BuildTime = buildTime
	config.Version = version

	cfg, err := config.Load(*f.ConfigPath)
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
	if *f.Plain {
		prof.Colors = term.LevelNone
	}
	if *f.SessionMode != "" {
		cfg.SessionMode = *f.SessionMode
	}
	applyModel(cfg, *f.Model)
	var takeover *types.Result
	if cmd == cli.CmdAttach {
		if *f.NoSave {
			st.FailErr("", errors.New(texts.MsgAttachNoSave))
			exitNow(1)
		}
		args, err := cli.ParseAttachArgs(rest)
		if err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		res, listed, err := cli.RunAttach(st, &cfg.Config, args, appLog.Warn)
		if err != nil {
			st.FailErr("", err)
			exitNow(1)
		}
		if listed {
			return
		}
		takeover = res
	}
	if cmd == cli.CmdInit {
		if err := cli.RunInit(st, sem, prof, &cfg.Config); err != nil {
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
		agent.NoSave(*f.NoSave),
		agent.WithTools(list...),
		agent.WithSystemPrompt(systemBase()),
		agent.WithGlobalAgentsPath(config.GlobalAgentsPath()),
		agent.WithAttachOps(cli.NewAttachOps(func() (string, bool) { return a.RunDir() }, appLog.Warn)),
		agent.WithHooks(hooks...))
	if err != nil {
		st.FailErr("", err)
		exitNow(1)
	}
	logCtx.setAgent(a)
	var resumeID string
	if *f.Resume && cmd == cli.CmdREPL {
		res, id, err := cli.ResumeSession(st, &cfg.Config, a, appLog.Warn)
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

	if cmd == cli.CmdAsk {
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
	opts := []repl.Option{repl.WithStreams(st), repl.WithProfile(prof), repl.WithToolViews(views), repl.WithTermFacts(termFacts), repl.WithTheme(cfg.Theme, cfg.Palette), repl.WithShowReasoning(cfg.ShowReasoning), repl.WithNotifier(notifier), repl.WithToolOutputLines(cfg.ToolOutputLines), repl.WithHandoffHint(hint), repl.WithConsole(con), repl.WithAttachHost(cli.NewAttachHost)}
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

// maybeReinject 在仅有 REPL 模式且未给 -C 时，把当前工作区写进 argv 后重启自身，
// 使 ps 显示的命令行可直接复跑。子命令、已给 -C、非 Linux 平台、exec 失败一律不动。
func maybeReinject() {
	if hasSubcommand(os.Args[1:]) {
		return
	}
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cli.RegisterFlags(fs)
	if err := fs.Parse(os.Args[1:]); err != nil {
		return
	}
	if v, ok := lookupFlag(fs, cli.WorkspaceFlag); ok && v != "" {
		return
	}
	if v, ok := lookupFlag(fs, cli.WorkspaceLongFlag); ok && v != "" {
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	cli.Reinject(cwd)
}

// hasSubcommand 报告命令行是否以子命令起头：这些模式不做 argv 注入。
func hasSubcommand(args []string) bool {
	fs := flag.NewFlagSet("tanya", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cli.RegisterFlags(fs)
	if err := fs.Parse(args); err != nil {
		return false
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return false
	}
	cmd, _ := cli.ParseCommand(rest)
	return cmd != cli.CmdREPL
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
		return fmt.Errorf(texts.MsgBadWorkspaceDirFmt, *dir, err)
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

// notifyRunner 把通知脚本交给与 run_shell 同一个 shell 执行：stdio 接空设备，不借用终端。
func notifyRunner(inv shell.Invocation, opts func() shell.RunOptions) func(context.Context, string) error {
	return func(ctx context.Context, script string) error {
		o := opts()
		o.Stdin = nil
		o.Stdout = io.Discard
		o.Stderr = io.Discard
		return inv.Run(ctx, script, o)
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
		n, err := notify.NewCommand(ui.NotifyCmd, notifyRunner(inv, run), inv.Quote)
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
	return errors.New(texts.MsgRootRefused)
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
