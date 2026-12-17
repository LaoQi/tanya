# tanya 核心设计

> 归属（2026-10-22）：`agent`/`tools`/`ctty` 的实现与设计文档已迁至 `battlelab` 仓（见该仓 `docs/`）；本文中描述这三部分的章节（LLM 接入、回合循环、工具、会话与归档、交接、事件、prompt 缓存、控制终端原语、run_shell、read_image）代码路径按 battlelab 仓阅读，`repl`/`readline`/`render`/`cli`/`types`/`config` 仍在本仓。

## 定位

极简命令行 AI Agent，Go 编写，无 GUI/WebUI/TUI。单二进制，交互式 REPL + 单发模式。

## 架构

```
main.go            package main：入口、flag 子命令、ask 单发
config/            package config：CLI 完整配置（agent.Config inline + UI 段 inline + Path），yaml 加载、TANYA_* env 覆盖、值域校验
cli/               package cli：命令行层与一次性子命令（flag 表 `Flags`/`RegisterFlags` 与用法、`Cmd`/`ParseCommand`/`AttachArgs`、`help`/`init`/`config` 实现、attach 执行体 `RunAttach`/`AttachOps`、`-r` 的 `ResumeSession`/`PickLast`/`SessionHolders`），与 `repl` 互不 import；输出面为窄接口 `cli.Out`
repl/              package repl：REPL 循环、斜杠命令、补全、工具块排版（标题组合 + 参数区注入 + 结果区按 `Output` 事实渲染）、状态行心跳（除 run_shell 的标题/参数区外不认识具体工具，自带视图经 `present.Registry` 注入）
agent/             package agent：全部核心逻辑（config / llm / llm_http / agent / tools 协议与注册表 / prompt / session / session_archive / stats / control）；零内部依赖
tools/             package tools：外置工具集（根包 tools.Standard 装配标准集与顺序）+ tools/shell（run_shell：profile 解析、普通/交互执行、平台分片）+ tools/image（read_image：模型主动读图，路径解析/格式校验/区域裁剪/缩放，返回文本与 `ToolResult.Images`）+ tools/builtin（get_time/get_env/calc）
readline/          package readline：终端输入层（Console 仲裁 + device 设备面 + 租约），editor / keys / 借出与终端自愈
ctty/              package ctty：控制终端原语（/dev/tty 打开、termios 读写、模式复位与光标锚点、SIGTTIN/SIGTTOU 忽略、SIGTSTP 吞没、运行期信号）与终端探测（Facts：isatty/尺寸/VT），白名单 linux/darwin/windows，零依赖叶子；**不含前台组原语**（2026-09-27 下线，见 `docs/terminal-console.md`）
render/            package render：渲染管线（IR → ANSI：Renderer、提示符模板），可 import 其下子包
render/style/      样式词汇与编码（SGR 唯一产地）
render/term/       终端原语（ANSI 词法/清洗、宽度/截断、光标控制、能力档案；零依赖叶子）
render/ir/         渲染 IR（Block/Inline）
render/theme/      配色（语义色/方案/markdown 样式集/palette；无全局可变状态）
render/markdown/   流式 markdown 解析
render/markup/     内联标记解析
设计见 docs/render-pipeline.md 与 docs/style-split.md
```

设计取舍：

- **不做细粒度拆包**：代码总量小，按包分职责即可
- **注册只在构造期、运行期冻结**：工具经 `Tool` 接口（`agent/tools.go`）自述名/描述/参数并提供执行；工具集 = 调用方注入（`agent.WithTools`，保序在前）+ agent 自带的 `agent_custom`（恒末位），在 `agent.New` 装配期一次合成、之后不可变（无运行期注册 API、无插件）。注册**仅作契约**：不校验重名，`lookup` 首个匹配胜出（注入项在前故可遮蔽 `agent_custom`）。`toolRegistry.lookup` 线性扫描（N 小、实测快于 map，不做索引）。**工具实现全在 `tools` 包**（`run_shell` / `read_image` + 三件套），agent 只带自己的自省工具，故「哪些工具、什么顺序」完全由装配点（`tools.Standard`）决定
- **依赖仅 2 个**：`gopkg.in/yaml.v3`（配置）、`golang.org/x/sys`（`unix` 做 termios/pty、`windows` 做控制台探测）；终端输入层与富文本管线自研
- **颜色铁律**：SGR 与 CSI 仅 `render/style`、`render/term` 产生（业务代码不得出现裸 `\x1b`，readline 的光标操作也走 `term.Cursor*`）；同一 IR 按终端能力档案（`term.Profile`）降级，无色终端自动纯文本。档案由 `main` 单点探测（`ctty.Probe()`）后注入：**渲染类判定看 stdout 是否终端、输入类看 stdin**，见 `docs/terminal-caps.md`

事实归属（不设共享暴露层）——这些结论不再重复讨论：

- **进程事实**：`cwd`（启动目录，全程不 `os.Chdir`；`-C` 只在启动时切一次，详见《`-C <目录>` 与进程可见性》）；家目录与工作区基准在 `main` 装配一次、注入 `tools/shell`（`tools.ShellConfig.Home` / `Workspace func() string`，见 battlelab 的 `docs/shell-tool.md`）；`/switch` 换工作区时由 `Agent.loadWorkspace` 重建派生态（system 提示、会话存储），进程 cwd 不变，**注入的工具不重建**——`run_shell` 的默认目录经 `Workspace` 回调活取 `Agent.Workspace()`，故换区自动跟随
- **`ctx` 属请求层**：只承担取消/超时，不承载进程事实（`repl.Run()` 不收 ctx；每回合由 `InterruptContext()` 现造，以 `context.Background()` 为根）
- **tty 与颜色能力由消费方独占**：`term.Profile` 由 `term.DetectProfile` 计算、只有 `term` 保留进程级默认档案（终端能力是名副其实的进程事实）；语义色 `theme.Semantics` 为值传递（repl 持有当前方案、readline 经 `SetStyles` 注入，见 `docs/style-split.md`）；终端尺寸是实时值（`ToolWidth` 以函数传递）；终端持有者与模式自愈归 `readline` 的 `Console`（唯一持有者 + `Sane()` 纯模式复原）；`ctty.Supported` 是编译期平台常量；`/dev/tty` 打开、termios、模式复位/光标锚点、`SIGTTIN/SIGTTOU` 忽略等**控制终端原语**统一在零依赖叶子包 `ctty`（battlelab 的 `docs/ctty.md`），而「谁持终端、何时切模式、`^C` 归谁」的策略收在 `readline` 的 Console 层（2026-09-27 起 `repl` 只消费事件流与租约，不再持有任何终端策略；前台组概念整体退出设计，见 `docs/terminal-console.md`）

## 启动安全检查

启动最前端拒绝以 root 运行：`main` 构造 `repl.Streams` 之后、任何子命令分支（`-v`/`config`/`ask`/`init`/REPL）之前调用 `main.rootRefusal()`，判定 `ctty.IsRoot()`——posix（`linux || darwin`）取 `os.Geteuid() == 0`，故 `sudo` 与 setuid 安装同样被拦；Windows 及其余平台无 uid 语义，恒 false（不检查）。命中时报 `repl.MsgRootRefused` 单行错误并以 1 退出，走 `st.FailErr` 即只落 stderr、stdout 保持干净。策略是**一律拒绝**、不设子命令豁免：拦截点在入口单点，将来新增子命令不会漏（代价是 `-v`/`config` 这类无副作用子命令在 root 下也不可用）。`-h`/`--help` 与非法选项不受影响——`flag.Parse` 在检查之前已分别以 0 / 2 退出。

逃生舱为环境变量 `TANYA_ALLOW_ROOT`，**只认精确值 `1`**（`main.envAllowRoot`，其它值如 `true`/`yes`/非空串均不放行），放行静默、不打提示，也不进配置文件、无 REPL 命令（容器里默认 root 的场合靠它显式松绑）。检查刻意留在 `main` 而非 `agent`：策略只作用于 CLI 入口，把 `agent` 当库用时不做权限判断。

## `-C <目录>` 与进程可见性（`cli` 的 reinject 分片，2026-11-04）

多实例并行时，`ps` 默认只能看到 `tanya` 一行，无法区分进程对应哪个工作区。tanya 在启动时把工作区写进自己的 argv：

```
$ ps -eo pid,args
 531013 tanya -C /home/user/proj-a
 531062 tanya -C /home/user/proj-b
```

- **`-C` 是真实生效的参数**：启动时 `os.Chdir(dir)` 一次，此后全程不再 chdir（「进程 cwd 恒为启动目录」不变量不变）。`agent.New` 的 `os.Getwd()` 自然读到目标目录，**battlelab 侧零改动**；`/switch` 不改 cwd，故 `-C` 表示**启动目录**而非当前工作区。
- **注入时机**：`main` 在 `flag.Parse()` **之前**调 `cli.Reinject(cwd)`，成功即 `syscall.Exec` 重启自身（pid 不变，镜像原地替换）。仅 **REPL 模式**注入；`ask`/`init`/`config`/`attach` 不注入——避免无谓 re-exec，也避免干扰 `tanya config | diff -` 这类管道用法。
- **判据只看 `-C` 是否为空**（幂等）：不用 env 标记——`os.Unsetenv` 后 `/proc/self/environ` 仍残留且被子进程继承。
- **参数透传用 `os.Args[1:]`**：用 `fs.Args()` 会丢掉已解析的 flag（实测 `-p` 丢失）。
- **exec 目标用 `os.Executable()`**（内部即 `readlink("/proc/self/exe")`）：直接传 `"/proc/self/exe"` 会让 `comm` 变成 `exe`。
- **`-c` 相对路径先固化**：chdir 之前把相对配置路径转成绝对，否则 `-C /proj -c my.yaml` 会在目标目录下找错文件。
- **失败一律静默**：取不到 cwd/exe、exec 失败、非 Linux 平台 → 按原名继续运行，绝不因改名挡住启动；无逃生开关（用户口径：失败就失败了）。
- **平台分片**：能力只服务 tanya，**不进 battlelab**。`cli/reinject_linux.go`（`//go:build linux`，`os.Executable` + `syscall.Exec`）+ `cli/reinject_stub.go`（`//go:build !linux`，恒返回 false）。`main.go` 内不出现 `syscall`/`runtime.GOOS`/build tag。
- **`flag.CommandLine.Init("tanya", ...)`**：显式命名，避免注入后 `FlagSet.Name()` 取到变长的 argv0、把 usage 印成「用法: tanya[...] [选项]」。
- **已知不做**：改 `comm`（`PR_SET_NAME` 上限 15 字节且只作用于调用线程——Go 的 main goroutine 阻塞在 `read` 时会被 runtime 迁移到其他线程，改名静默失效）；写会话 id 进 argv（会话在启动后才生成，且运行期更新需反复原地覆写 argv 槽位，收益不足）。

## 运行模式

- `tanya`：交互 REPL，维护内存 messages 历史，SSE 逐 token 流式输出
- `tanya ask "问题"`：单发，输出后退出。单发默认走 plain+verbose 档（`repl.SingleShot` 在 CLI 模式为 rich 时降到 `modePlainVerbose`；显式 `-p` 更窄则保持不动）：无状态行与心跳、无光标控制（工具块追加式）、正文原样直出，颜色仍按终端能力保留，`End()` 按 plain 语义"缺行尾换行才补"
- `tanya init`：新工作区脚手架，建 `<cwd>/.tanya/sessions/`、建 `<cwd>/.tanya/.gitignore`（内容 `*`，交互终端里先问一句）、缺口时建 `<cwd>/AGENTS.md` 骨架，**建完即退出**（不进入 REPL，见下节）
- `tanya config`：把内置默认配置示例原样打到 stdout（见下节）
- `tanya attach`：接管同一工作区里正在运行的实例（对方平滑退出、本进程接手该会话），选项写在子命令之后（裸 pid `N` 或 `--pid N` / `--force` / `--list`，`cli.ParseAttachArgs`）——本进程的常规启动流程照旧，只是先完成发现与接管，再把会话接管过来（见《接管运行中的实例》）
- 全局参数：**常用者有短名、长名两种写法**——`-c`/`--config <path>` 指定配置文件、`-C`/`--workspace <dir>` 指定工作区（见《`-C <目录>`》）、`-n`/`--no-save` 只读会话（见《会话与上下文》存储小节）、`-p`/`--plain` 输出档、`-r`/`--resume` 启动即恢复最近会话（见《`-r`/`--resume`》）、`-v`/`--version` 显示版本；**不常用者只有长名**——`--session-mode local/global/auto` 会话存储模式、`--model <name>` 覆盖本次运行的模型、`--verbose`（须与 `--plain` 同用，故无短名）
- **参数形态约定（2026-11-20 收敛）**：**常用的**给短名，在 `cli.RegisterFlags` 里与长名成对注册（`fs.Bool` + `fs.BoolVar` / `fs.String` + `fs.StringVar` 指向同一变量）；**不常用的只留长名**，单注册一处。常用度依据真实使用量（文档与历史会话里的实际调用），不凭感觉：`-c`/`-C`/`-n`/`-p`/`-v` 频繁手敲，`--session-mode` 在文档仅 3 处、历史会话零使用，故 `-m` 短名已撤销。`flag` 包把 `--x` 归一为 `-x`，故**已注册名**的两种横线写法都能跑（`-config` 也可用）——这是 `flag` 固有行为、不作为宣传口径，帮助屏与文档一律按「短名单横线、长名双横线」书写；`attach` 子命令的 `cli.ParseAttachArgs` 走同一规则（`splitAttachArg` 去横线后按名字匹配，故 `-list`/`--list`、`-pid=1`/`--pid=1` 等价）。帮助屏不再是 `flag.PrintDefaults` 的逐条输出（那会把成对注册的同一选项打成两行、长短名也不成对），改由 `cli.usageRows` 手排：同选项合并成一行 `-c, --config <path>`、描述列按显示宽度对齐，`cli.WriteUsage` 只拼 `texts.UsageHead` 与该表
- 模型来源优先级：`--model` > env `TANYA_MODEL` > 配置文件 `model`。`main.applyModel(cfg, v)` 在 `config.Load` 之后、`cli.CmdInit` 与 `agent.New` 之前生效（与 `--session-mode` 覆盖 `cfg.SessionMode` 同一段），故 REPL / `ask` / `init` 三入口一致；`v` 经 `strings.TrimSpace` 后为空即视为未指定、保持下层取值（与 `-c ""` 走默认路径同风格），非空值不预校验（与 `/model`、`agent_custom set model` 一致，有效性由 `Config.Validate()` 与首次请求暴露）。只改进程内配置、不写配置文件，运行期仍可被 `/model` 覆盖；`--session-mode` 已占「模式」语义，故本选项无短形式（`-model` 与 `--model` 等价）
- 用法文本按需查、不铺全：**`-h`/`--help`**（选项解析出错时同款）走 `texts.UsageHead`（用法行 + 六个入口的模式段 + `选项:` 标题）拼接 `cli.usageRows` 的 `short` 描述，一屏认得出来即可；**`tanya help`** 无参只打 `texts.HelpHead`——用法行 + 六个子命令名与一句话，不铺细节；**`tanya help <子命令>`** 打 `texts.HelpPage(name)` 的整页说明（`ask`/`init`/`config`/`attach`/`help` 五页在 `texts/usage.go`），**`tanya help options`** 打选项段的 `long` 描述（`cli.WriteUsageRows(w, true)`）——默认值、影响面与实现解释只在这两处，按需单查；未知名字报 `MsgHelpUnknownFmt` 并以 1 退出。
  `flag.Usage` 在 `flag.Parse` 前指向 `-h` 档（输出走 stderr，`-h`/`--help` 由 flag 包以 0 退出）；`tanya help` 走 stdout、退出 0，分支排在 `config.Load` 之前——不读配置、不探测终端，配置坏了也照样能看。选项段的排序口径：**只有长名的在前、长短名成对的在后**（组内保持原序，读的人先看到「不常用/进阶」的一组）。选项定义抽到 `cli.RegisterFlags(fs)`，`main` 的 `flag.CommandLine` 与用法测试的独立 FlagSet 共用同一份清单。模式段的描述列按**显示宽度**手排（CJK 记 2 列，源码列宽与终端列宽不等），`texts/usage_test.go` 以 `term.Width` 断言模式行描述起始列一致，`repl/messages_test.go` 断言 `ParseCommand` 认识的子命令在用法里都有行；`cli/flags_test.go` 断言输出以 `texts.UsageHead` 开头且每个已登记选项名都出现（新增选项不会漏进帮助）。`ask`/`init`/`config`/`help` 参数出错时仍只报各自的 `Msg*Usage` 单行，不打印整份用法
- Ctrl+C 中断进行中的请求（context 取消，导致 API 错误直接暴露）：REPL 与 `ask` 单发统一走 `signal.Notify(SIGINT)`（`repl.InterruptContext`），要求终端 `ISIG` 开启——readline 侧每回合开始前做终端状态自愈（`Console.Sane()`）保证该项成立；**命令执行期间终端前台恒在 tanya**（普通命令 stdin 为空设备、不借终端，见《run_shell》），故 `^C` 一律落在 tanya 的中断面：即取消本回合并杀子进程组（借出期 `interactive: true` 则由子进程独占 `^C`）

### ask 单发（外部调用向）

`ask` 的设计目标是**给机器用**：父代理、脚本、CI 拿它当一次函数调用，输出会被解析而不是给人看。因此它默认降到 plain+verbose 档（无装饰、无状态行与心跳、无光标控制），并**刻意不参与交互向的注意力反馈**——通知只服务于 REPL 对话回合与 `interactive` 工具等待输入（见《终端通知》），CLI `ask` 子命令既不装配通知行为、也不可达其触发点（`main.go` 的 `CmdAsk` 分支直接 `a.Ask`，不构造 `turn`；REPL 内的对话回合不受此限，照常参与通知）。「输出杂音最小化」是硬口径：新增任何「人机对话才需要」的表现层特性都不作用于 `ask`。

### init 模式（`cli/init.go` + `cli/scaffold.go`）

新工作区（通常既无 `.tanya/` 也无 `AGENTS.md`）的一次性脚手架，口径与 `ask`/`config` 同类：**命令做完即退出**，不进入 REPL、不建 run 注册、不开会话。想开工就是再运行一次 `tanya`。只作用于启动目录，不做项目探测、不调模型、不碰 `~/.config/tanya/*`。

- 四项动作，逐项幂等、永不覆盖既有文件，顺序固定：建 `<cwd>/.tanya/sessions/`（0755）→ 建 `<cwd>/.tanya/README`（目录用途说明，0644）→ 缺 `AGENTS.md` 时建骨架（`# <目录名>` + `## 项目说明` + `## 构建与测试` 两小节 + 生成标记注释，0644）→ 建 `<cwd>/.tanya/.gitignore`（`*\n`，0644）。**骨架排在忽略文件之前**：询问可能在终端里等应答，被 `^C`/超时打断时骨架仍完整（事故现场：`.tanya/` 有了、`AGENTS.md` 没有）
- `.tanya/README` 的用途：把目录可辨识性做进工作区（内容述明由 tanya 创建、勿删，并列出 `sessions/`/`archive/`/`run/` 各存什么）——事故的直接诱因是 agent 把无说明的 `.tanya/` 误认作自己的实验脚手架，属**预防**手段（不治抢救能力，那由「落盘不做静默重建」与 `/export` 承担）；用 `ensureInitFile` 建、既有文件一律不覆盖（用户可自行改写）；与 `.tanya/` 标记一致，`global`/`--session-mode global` 下亦照建（会话实际落全局 data_dir，但工作区标记仍在）
- 与启动流程的关系：`main` 在配置与 `--session-mode` 覆盖之后调用 `cli.RunInit`，成功即 `return`（不再走 `shell.Resolve`/`agent.New`/`REPL.Run`）。`.tanya/` 既是会话落点、也是 `session_mode: auto` 的判定依据（`resolveSessionDir` 的 `isDir(cwd/.tanya)`），故**下一次** `tanya` 启动才据此落本地工作区，首个会话写入 `<cwd>/.tanya/sessions/`，`promptBuilder` 也在那时读到新生成的 AGENTS.md（进入该系统快照）
- 忽略文件的询问条件：**stdin 是终端**（`ctty.Probe().StdinTTY`）且 `/dev/tty` 可打开才问（`是否…？[Y/n]`，**空行/直接回车默认同意**，`y`/`yes` 为真，`n`/`no` 与其它输入为拒；读到 EOF 且无内容（如 `^D`）亦为拒，避免无输入时误建）。非交互（`</dev/null`、管道调用、agent 的 `run_shell`、Windows stub）**不问、直接建**——`*` 忽略没有风险，脚本拿到的就是完整脚手架；不用「`/dev/tty` 能否打开」判定，因为带控制终端但无人应答的调用（`run_shell`）会在提问处永久挂住。用户拒绝为 `MsgInitSkipDeclined`，既有 `.gitignore` 时不提问
- 报告：`cli.RunInit` 编排（头行 → 询问 → `scaffoldWorkspace` → 条目行 → 需要时的会话目录行），走 `out.Print`（仅 `Print` 一个方法，plain 下仍可见），标记着色只用 `sem.Ok`/`sem.Dim`。**每行只留信息本身**：条目是「标记 + 路径」，不带说明列（`scaffoldEntry` 因此没有 `Note` 字段）；被拒绝的忽略文件行带一句补建命令（`MsgInitSkipDeclined`）；报告末尾**不再有「下一步」提示**——建完即退、再跑一次 `tanya` 是显然的下一步。条目路径相对工作区显示，头行与会话目录经 `texts.HomePath` 做 `~` 归约（不用提示符的 `shortPath` 缩写，避免报错路径被压缩）；`SessionDir` 取自 `agent.SessionDirFor(cfg, cwd)`，与 `agent.New` 同函数同输入，**仅当它不等于 `<工作区>/<LocalDir>/sessions` 时才打该行**——此时第一行的 `.tanya/sessions` 已说清落点，再报一遍是同义重复；显式 `--session-mode global` 或自定义 `data_dir` 时如实报告 global 落点（`.tanya/` 标记照建）
- 失败即中止：任一项创建失败（`AGENTS.md` 是目录、`sessions` 是文件、写入出错）返回 `MsgInitFailFmt` 错误，`main` 打印后以 1 退出；幂等使重试安全
- CLI：`tanya init` 无参数（带多余参数报 `MsgInitUsage`）；REPL 选项（`-n`/`-p`/`--model` 等）对它无作用；`-r` 与 init **互斥**（`cli.ValidateResumeFlag`：子命令不启动 REPL）；`cli.ParseCommand` 统一解析 `ask`/`init`/`config`，未知首 token 保持旧行为（忽略并进 REPL）

### config 子命令（`cli/config.go`）

默认配置示例原文在仓库根 `config.example.yaml`，`main` 经 `//go:embed` 编译期嵌入（与 `system_prompt.md` 同法，仍是单二进制），`cli.RunConfig` 原样写到 stdout（`st.Print` / KindNotice，rich 与 plain 两档同样可见，文本末缺换行则补一个），**不加任何提示行**——输出与仓库里的示例逐字节一致，`tanya config > ~/.config/tanya/config.yaml` 落盘即是一份带注释的可用配置。

- 执行位置：`main` 在 `-v` 之后、`config.Load` 之前分支返回——不读配置文件、不探测终端、不装信号，配置文件损坏或缺失、无控制终端、被重定向时同样可用；无参数（带多余参数报 `MsgConfigUsage`、以 1 退出，对齐 `init`）
- 不提供写文件开关（覆盖语义与目录创建规则不值当）、不与 `init` 联动自动生成 `config.yaml`、不探测已有配置；需要落盘就是 shell 重定向
- 示例中的显式键是「文档也是默认值」，由根包 `main_test.go` 与 `config.Default()` 逐项比对守护（全部显式键含 `api_key`，`data_dir` 允许 `~` 写法、比对前展开，另以 `yaml.Node` 取示例顶层键集合断言无漏比对的新增显式键）；示例里注释掉的项（`api_protocol`/`theme`/`auto_archive` 等）保持代码默认值，不参与比对

### `-r`/`--resume`：启动即恢复最近会话（`cli.ResumeSession` + `cli.PickLast`，2026-11-20）

一次命令接上上次的上下文，省掉「启动 → `/load` → 选中」三步。**候选口径**：当前工作区的**活动会话**（归档卷不参与——卷内 entry 的 `ModTime` 取自 zip entry，与活动文件不同源，且载入后是只读态），按 **`ModTime` 降序**、同 mtime 再按 id 降序取第一个（`cli.PickLast`）。

- **为什么按 mtime 而不是 id**：id 是「最近**创建**」，mtime 是「最近**动过**」。`/load` 回到老会话续聊、或 `attach` 接管后继续之后，两者立刻分叉（实测：新会话 id 更大、老会话 mtime 更新）；`-r` 的语义是「回到上次干活的地方」，故取 mtime。代价是与 `/load` 列表（id 降序）顺序不一致，属已知取舍。
- **零额外探测开销**：`ModTime` 是 `sessionStore.refreshActive` 里 `e.Info()` 的副产品，本来就要取（它还是缓存失效键 `{mtime,size}` 的一半）；`SessionInfo.ModTime` 早已填好。实测排序增量在 200 会话时 39 µs（按 id 为 6 µs），相对启动期既有全量扫描（66 ms）可忽略。
- **三条出口**：①无候选 → 静默开新会话（不报错、不打提示）；②目标无活体持有者 → `Agent.LoadSession` 载入；③目标被另一实例持有 → **走现有 attach 路径接管**（`runAttach` 带 `--pid`），对方平滑退出、本进程续写同一文件。
- **顺序不变量**：先定会话、再查持有者。反过来（先排除有实例的再取最新）会选错——A 拿着旧会话 S1、S2 更新但无人持有时应载入 S2，而非接管 A。
- **报告时机**：载入时由 `Run` 在欢迎屏之后、`autoArchivePrompt()` **之前**打 `已载入会话 <id>`（`WithResume` 注入 id）——先载入再自动归档，恢复的会话才稳定落在 `Exclude` 面上；接管时复用既有 `MsgAttachTakenOverFmt`（「已接管会话 X（来自另一进程 · 工作区）」），不再追加载入行。
- **互斥与边角**：`-r`/`--resume` 只适用于交互 REPL（与 `ask`/`init`/`config`/`attach` 四种子命令互斥，`cli.ValidateResumeFlag`；`init` 建完即退、不启动 REPL，故不存在「先脚手架再载入」的组合）；`-r -n` 且目标被持有 → 报错（接管必须落盘）；持有者多于一个 → 报错列出（对齐 attach「不自动选择」的既有纪律）；**竞态回落**：快照判定有持有者、到接管时对方已退出（`cli.Alive` 为假）→ 直接载入并提示一行（此时无并发写者，与「无人持有」同态），其余接管错误照常抛出。
- **不改 battlelab**：`SessionInfo.ModTime`、`ListSessions`、`RunDirFor`、`cli.Snapshot` 全部现成，改动集中在 `main` 与 `repl`。

## LLM 接入

双协议并存，由 `api_protocol` 配置选择（默认 `responses`，env `TANYA_API_PROTOCOL` 可覆盖，非法值启动报错）：

### chat 协议（llm.go `chatStream`）

OpenAI 兼容 Chat Completions API（`/chat/completions`，SSE 流式），一套代码兼容 OpenAI/DeepSeek/GLM/Ollama/vLLM。

请求体固定字段：`model` / `messages` / `temperature` / `tools` / `stream` / `stream_options`；`reasoning_effort`（OpenAI 标准思考等级，minimal/low/medium/high/max）仅配置或 `/think` 设置后携带，`omitempty` 缺省不发送。设置 `reasoning_effort` 后 `temperature` 不发送（指针 + omitempty，兼容 o 系/gpt-5 仅支持 `temperature=1`），chat 与 responses 两协议一致。厂商私有思考参数（GLM `thinking`、Qwen `enable_thinking` 等）不支持。

思维链按 DeepSeek 思考模式文档处理：响应侧 `delta.reasoning_content` 增量累积为单条 `ReasoningItem`（`ID` 空）随会话落盘（`reasoning_items` 字段）；请求侧 `chatWireMessages` 把 `ReasoningItems` 顺序拼接折叠为 assistant 消息顶层 `reasoning_content` 回传（带 `tools` 时官方要求历史推理链完整回传，缺失属未定义行为），wire 上不出现 `reasoning_items`，历史无思维链的轮次省略该字段。第三方端点对缺失 `reasoning_content` 的宽容度不一，四场景探测脚本见 `scripts/chat_reason_probe.py`（自建透传网关实测四种形状均 200，未执行该硬校验）。

流式空闲超时（llm_http.go `streamSSE`，两协议共用）：SSE 流以 `io.TeeReader` 喂狗，任何字节到达即重置计时器，**60s 无数据**取消派生 ctx 并返回 `MsgStreamIdle` 错误（与用户中断严格区分——中断仍走 `context.Canceled` 进 `[中断]` 分支，空闲超时走错误事实行）；`http.Client` 本身不设整体超时（长回复合法）。

流式解析要点：`data:` 行逐条解析 JSON chunk；content 直接拼接并经回调输出；tool_calls 按 `index` 分组做增量合并（id/type/name 覆盖、arguments 拼接），`[DONE]` 结束。`stream_options.include_usage` 捕获 usage（`completion_tokens_details.reasoning_tokens` 经 `Usage.normalize()` 归一为 `Usage.ReasoningTokens`，与 responses 口径对齐）；流结束记总耗时，存于 `Message.Duration`（`json:"-"` 不落盘）。**首字延迟不在 `agent` 侧记录**（2026-09-28）：它可由事件流重建，属渲染侧现算的派生量，见《状态行》与 battlelab 的 `docs/agent-event-seams.md`。

### 请求重试（库侧 `Client.Request` + `llm_http.go`）

`max_retries`（默认 2，`0` 关闭，`TANYA_MAX_RETRIES` 可覆盖，tanya 侧上限 20、越界回落默认）是**一次请求**的失败重试次数，重试包在 `Client.Request` 外层（chat / responses 共用同一个循环；`Request` 内部的单次发送叫 `exchange`），每次尝试 = 一次完整请求（建连 + 状态码 + 流读取）。`do()` 与 `ListModels` 不参与，避免两层重试相乘；`/model` 列表保持既有「失败不重试」口径。

- **重试**：传输层错误（建连失败、连接重置、`unexpected EOF`、`MsgReadStream`）、`MsgStreamIdle`（流式空闲超时）、HTTP `408`/`425`/`429`/`5xx`
- **不重试**：`ctx` 取消/超时（用户中断立即返回）、其余 4xx（`400`/`401`/`403`/`404` 等）、上游语义失败（`response.failed`/`response.completed` 带 error/`error` 事件，用 `semanticError` 标记）、**已经 emit 过 `EventContent`/`EventReasoning`/`EventToolCall` 的任何失败**——已上屏内容无法回滚，重放会让用户看到重复输出
- **退避**：500ms 起指数翻倍、封顶 8s；HTTP 响应带 `Retry-After`（秒数或 HTTP-date）时取它、封顶 60s；等待走 `select ctx.Done() / timer`，`^C` 立刻中断
- **可观测**：每次重试发 `EventRetry`（`RetryInfo{Attempt, Max, Delay, Err}`），`Err` 是完整的上游错误原文（不裁剪）；`repl` 渲染成两行——上一行错误原文、下一行 `500ms 后重试（第 1/2 次）`，属于过程信息（`KindToolStatus`，`-p` 纯文本档不输出），心跳在提示后以 `» 等待响应` 续上。`EventRequestStart` 不重复发，故 TTFT 把重试等待一并计入（它就是用户的等待时间）

#### 流中断（`unexpected EOF` / `MsgReadStream`）的边界

`unexpected EOF` 是 HTTP body 未正常结束（上游或中间代理掐断长连接、连接重置、上游重启）。60s 空闲超时管不到它——那是「静默」检测，代理的「总时长掐断」只能在上游/代理侧调大超时，不在本仓口径内。

- **无产出**（首字节之前就断）：纯传输层错误，按 `max_retries` 重试。2026-10-23 用「`Content-Length` 声明大于实际写入」造的真实 `unexpected EOF` 验过：两次断流 + 一次成功 = 3 次请求，两次 `EventRetry` 的 `Err` 都是「读取流失败」
- **已有产出**（模型说到一半）：**不重试**——已流式上屏的内容无法回滚，重放会重复输出并重复计费
- **已产出的半截内容随错误入 history 并落盘**（2026-12-10）：`Client.Request` 失败时把已累积的正文与思考作为部分 `Message` 一并返回（`chatStream` 的 `partialChat` / `responsesStream` 的 `partialResponses`；无内容时返回 nil），`runTurn` 在 `err != nil` 时追加进 history 但**不落盘**，`ask` 在错误出口**一次性** `save()`——写入发生在错误时、不在流式期间（append-only 文件无法回滚被重试作废的尝试，落盘点必须唯一）。残缺 `tool_calls` 一律丢弃：没有对应 `tool` 消息的 `tool_calls` 会让下一请求被上游拒绝，错误提示行已说明本轮中止；无产出的连接期失败同口径，`user` 消息保留后追加 `[本轮因错误中止：…]`。部分消息的 `Usage` 不计数（不完整）。
- **「续接重试」仍不做**（2026-10-23 裁定、2026-12-10 复核不变）：把半截当 assistant 前缀让模型接着写，模型不保证不重复、双协议差异大、额外计费。
- 2026-10-23 曾按「半截内容不进 history、靠重新提问恢复」实施，前提是该错误低频；2026-12-10 因真实网络中断把用户输入整条丢掉而重新启动，改为上述口径

### responses 协议（llm_responses.go `responsesStream`）

OpenAI Responses API 兼容格式（`/responses`），**以 DeepSeek Responses API 标准为参照**（OpenAI 兼容但不完整遵守 OpenAI：不支持/不依赖 `include`、`encrypted_content`），切换核心动机是思维链保持：

- **请求构造**：`messages[0]`(system) → 顶层 `instructions`；历史 `Message` 确定性映射为 input items——user/assistant 文本 → `message` item（content 分段 `input_text`/`output_text`）、assistant `tool_calls` → `function_call` item、tool 结果 → `function_call_output` item、assistant `ReasoningItems` → `reasoning` item（**双写**：正文同时放 `content[].reasoning_text` 与 `summary[].summary_text` 各一份同文，`id` 非空时原样带回，不带 `status`/`encrypted_content`；输出在关联的 function_call/message 之前；`Content` 为空的 reasoning item 跳过不回传）。工具定义为内部 chat 嵌套形状，此处拍平为 `{type:"function",name,description,parameters}`。`reasoning_effort` → `reasoning.effort`；设置后 `temperature` 不发送（同 chat 协议）。
- **固定参数**：`store: false`。不携带 `include` / `encrypted_content`（DeepSeek 不支持）。
- **思维链两种形态（上游按厂商分派，必须都收）**：同一份终态 reasoning item，正文可能在 `content[].reasoning_text`（**明文形态**：GLM / DeepSeek / LongCat），也可能在 `summary[].summary_text`（**摘要形态**：Kimi / 火山方舟 / opencode），另一侧通常为空数组。流式事件名随之分派：`response.reasoning_text.*` 对应明文，`response.reasoning_summary_text.*` 对应摘要（外加 `response.reasoning_summary_part.*` 段内边界，不参与收尾）。
- **流式解析**：只解析 `data:` 行按 JSON `type` 分发。`response.output_text.delta` 驱动 onDelta 并置 `hasDelta`；最终 Message 以 `response.completed`（及 `response.incomplete`）事件的 `response.output[]` 终态构建——`message` 拼接 Content（收到过 text delta 则整体跳过，未收到才从 message items 拼接 output_text 补齐）、`function_call` → ToolCalls（call_id/args 整体取用）、`reasoning` → `ReasoningItems`（`id` + 正文；正文**优先取明文** `reasoning_text`——它比摘要完整——明文侧为空才回落 `summary_text`）。终态缺 reasoning item 但收到过 delta 时，用 delta 的本地累积兜底补一条（否则这次思考既不落盘也不回传）；累积按明文/摘要两桶分开，兜底时明文优先、只有摘要桶非空才用摘要（混发两派时不会拼成一段）。`response.failed`/`error` 事件返回错误。
- **usage 映射**：`input_tokens`→PromptTokens、`output_tokens`→CompletionTokens、`input_tokens_details.cached_tokens`→`CacheHit()` 既有通道、`output_tokens_details.reasoning_tokens`→`Usage.ReasoningTokens`。
- **404 提示**：第三方端点不支持时错误文案附带切换 `api_protocol: chat` 的指引。

**思维链回传（内容保真，形态与供应商无关）**：reasoning `content` 随会话 jsonl 明文持久化，后续请求**原样回传**（取 `response.completed` 终态、不做任何截断/改写/规范化）。回传 item 的形态取各家 input schema 的并集：正文**双写**到 `content[].reasoning_text` 与 `summary[].summary_text`（同一份正文），上游 `id` 原样带回，不带 `status`。并集之外的键靠上游宽容（智谱 input schema 没有 `summary`/`id`，实测忽略不拒收；`summary: []` 自 v0.5.1 起就已在发，同一假设）。各家只读其一（`content` 优先），双写不双计费（7 条线实测 `input_tokens` 与「仅 content」一致）；唯一硬约束是 `summary` 键恒在且为数组（缺失时 Opencode 线报 `input[].summary: expected an array`），LongCat 两侧都空才 400，故空正文条目整条跳过。曾按「来源形态」分侧回传（`FromSummary` / jsonl 键 `from_summary`，2026-11-23 引入、次日撤回）：前提「错侧会被拒收 / 会丢语义」被实测推翻，且各家读哪一侧本身有噪声，双写后不再依赖这个知识；旧 jsonl 里的 `from_summary` 键被忽略、无需迁移。兼容面实测与决策记录见 battlelab `docs/reasoning-replay.md`。

回传 reasoning 的收益不在缓存（实测回传与不回传的 `cached_tokens` 相同，前缀缓存命中与否与此无关）。「思考延续」这一说法在 2026-11-24 复核中未获支持：完整回传 / 不回传 / 上传空占位三档的 `reasoning_tokens` 分别为 23–55 / 19–30 / 4–9，差别不显著，只有**空占位**明显更低——即「空 reasoning item 比不回传更糟」。故空正文条目跳过不回传，本项按「正确性」而非「省 token」来守。同线会话的双写不改变 `input_tokens`；跨线会话里摘要来源的条目在只读 `content` 的线上（智谱原生）从不可读变为全价计入。jsonl 序列化 HTML 转义（`\u00xx`）只在磁盘表示，读回还原，不影响请求构造。

### 协议无关约束

- `Message` 为内部规范格式（含 `ReasoningItems`），会话 jsonl 直接持久化，旧会话（无 reasoning 字段）双协议均可回放
- `ReasoningItems` 为两协议共用的内部思维链表示：responses 回传为独立 reasoning item（`ID` 空时省略 `id` 字段，兼容 chat 侧落盘的思维链），chat 回传为 assistant 消息的 `reasoning_content` 字符串（多 item 顺序拼接）
- `/models` 列表（GET `/models`）与协议无关，按 id 排序返回，供 `/model` 命令与补全
- HTTP/SSE 公共骨架（`llm_http.go`）：`endpoint`/`newRequest`/`do`/`streamSSE`/`scanSSE` 为两协议共用——POST + 四 header、状态码非 200 时读 4096 字节 body 包成类型化 `httpError`（`Error()` 即 `MsgAPIStatus` 格式）、`data:` 前缀与 `[DONE]` 终止、scanner 错误包 `MsgReadStream`。协议差异只剩 URL 路径、请求体结构、事件分派与 404 hint（responses 独有，在 `responsesStream` 里以 `errors.As` 判定后转换）

### 出站 UA（自报家门，2026-09-28）

默认 `User-Agent` = `tanya/<版本> (+https://github.com/LaoQi/tanya)`。格式源唯一在 `agent.UserAgent(version)`（两个常量 `UserAgentProduct`=`tanya` / `UserAgentURL`=仓库地址 + `fmt.Sprintf("%s/%s (+%s)", …)`，**无 `DefaultUserAgent` 常量**，避免第二处「默认」漂移）；`<版本>` 由 `main` 经 `config.Version` 注入，与 `repl.Version` / `-v` 同源（即 `Makefile`/`install.sh` 的 `git describe --tags --always --dirty`；未注入即 `dev`，仓库无 tag 时是提交短哈希，如 `fe930f1-dirty`）。发送点唯一：`llm_http.go` 的 `newRequest` 对每个出站请求（含 `GET /models`）写同一个头。`user_agent` / `TANYA_USER_AGENT` 显式设置后原样发送，不再套该格式。

- **格式依据 RFC 9110 §10.1.5（`User-Agent`）**：`User-Agent = product *( RWS ( product / comment ) )`、`product = token ["/" product-version]`，注释按 §5.6.5 用括号包裹；该节同时规定「除非被显式配置为不发，UA SHOULD 出现在每个请求上」。`tanya/<版本> (+<仓库 URL>)` 即「一个 product + 一个注释」的最小合规写法（`+URL` 是注释里标识产品的惯用约定，作用是自报家门可溯源）。
- **参考实现：DeepSeek Harness（dsh，`deepseek-ai/deepseek-harness`）**：`packages/llm/llm/src/attribution.ts` 的 `userAgent(identity)` 返回 `${product}/${version} (+${url})`，`attributionHeaders()` 把同一份 identity 分发给全部 provider 适配器，默认 identity 为 `{product: "deepseek-harness", version: <读 packages/llm/llm/package.json>, url: <仓库地址>}`。其设计文档 `.agents/notes/implemented/architecture/2026-06-21-mandatory-app-attribution-headers.md` 的四条裁定是本条的参照：① **只放公开产品事实**（产品名、版本、仓库 URL），禁 secret / 本地路径 / session id / prompt 文本 / 用户标识，且任何 per-request 因素（模型、提示词、会话、cwd、机器身份）不得影响这些字段；② **版本不手抄**——dsh 从包 manifest 读；Go 无 manifest，等价物即 `-ldflags -X` 注入 `config.Version`，`agent` 因此仍不感知版本、只提供格式构造器；③ **不把 provider 私有头当通用约定**——它显式拒绝实现 OpenRouter 的 App Attribution（`HTTP-Referer` / `X-OpenRouter-Title` / `X-Title` / `X-OpenRouter-Categories`），理由是那是 OpenRouter 的产品面契约、不是 IETF 或 OpenAI 兼容层标准，且会被直连端点、测试服务器与代理长期记录；④ `From`（RFC 9110 §10.1.2，操作员邮箱）可留待将来显式配置，但不得凭空编造。
- **与 dsh 的差异**：dsh 的 identity 强制且不可关闭（白标只能经函数参数覆盖），tanya 保留 `user_agent` / `TANYA_USER_AGENT` 覆盖口——`agent` 作库用时调用方本就要自填 `agent.Config.UserAgent`（`Validate()` 要求非空），把默认值锁死只会多一层约束。
- **已观察的其它形态（仅对照，未采纳）**：`pi/0.85.0 (linux; node/v22.14.0; x64)`（product/version + 括号内平台与运行时，即 tanya 2026-09-28 前的伪装值：合规，但注释里放环境信息对服务端诊断价值有限、且暗示默认值随宿主变化）；Anthropic JS SDK 的 `Anthropic/JS <sdk 版本>`（Stainless 生成物按 `constructor.name + "/JS " + version` 构造，另配 `x-stainless-*` 旁路头——SDK 级身份，标识库而非应用）；opencode 不设产品 UA，身份只走 `x-opencode-project` / `-session` / `-ticket` 侧头。
- **不做的**：不伪造他方身份（伪装口径 2026-09-28 取消）；默认值不带平台/运行时动态段（必须编译期静态：`config.example.yaml` 编译期嵌入且与 `config.Default()` 有比对测试，`agent` 零依赖不读运行时环境）；不发 `From`；不按 provider 特化（无 endpoint → UA 的映射，直连与网关同一份身份）。

## Agent Loop

```
用户输入 → 追加 history → 请求 LLM（流式）
  → 无 tool_calls：输出即为回答，结束
  → 有 tool_calls：逐个 dispatch 执行 → tool 结果回填 history → 再次请求
```

本地不设轮数上限，依赖模型终止。每轮请求发事件：`EventRequestStart`（请求前）/ `EventResponse`（响应后，含出错路径，携带 `ResponseInfo`：Duration/Usage/ContextTokens）；回合结束另有 **`EventTurnEnd`**（载荷 `TurnInfo`：Duration/Failed/Interrupted），由 `Ask` 在唯一出口发出，覆盖成功/失败/中断三条路径。事件词汇表见 `agent/event.go`；渲染侧与旁路消费者都以 `agent.EventSink` 接收，多消费者用 **`agent.Sinks(...)`** 组合（装配期固定、同步串行、顺序即因果；消费者不得阻塞、不得 panic 逃逸、不得反向调用 `agent`；无运行期订阅/退订）。**事件只装事实**：`Duration` 的起点只有 `Ask`/LLM 层知道，故属事实；TTFT 可由事件流重建，属派生量，由渲染侧现算。新增事件必须同批带上消费者——`EventUsage` 因零消费者已删，`EventToolCall` 保留并注明是并行工具的预留，见 battlelab 的 `docs/agent-event-seams.md`。思维链段边界由 **`EventReasoningEnd`** 显式上报（2026-09-27，P2）：chat 在 reasoning→content/tool_call 切换处与流结束处补发，responses 另接 `response.reasoning_text.done` / `response.reasoning_summary_text.done` / `response.output_item.done`（`item.type == "reasoning"`）；**空段不发**（`reasonOpen` 门禁），故该事件可安全用于「段已收尾」判定。`response.reasoning_summary_part.done` **刻意不接**——part 是段内边界（一个 summary 可含多个 part），收尾由 `_text.done` / `item.done` 覆盖。

回合非正常结束（`Ask`，按"有无产出"分派，产出 = 本回合出现过完整 assistant/tool 消息）：

- 用户中断（`ctx` 取消）：有产出 → 保留全部产出并追加 user 提示 `[用户已中断本轮请求]` 后落盘；无产出 → 回滚到回合起点
- 其它错误：**一律保留**（2026-12-10）——有产出保留产出、无产出仅保留本轮 user 消息，随后追加 user 提示 `[本轮因错误中止：<错误摘要>]`（摘要 200 rune 截断）后落盘；不再回滚。`Continue` 无产出失败时没有 user 输入可留，只追加提示行
- 终止提示为 user 角色、仅陈述事实不含引导词；写入 history 后不可变（append-only 落盘），保证请求前缀稳定与 prompt cache 命中；**错误出口**的 `save()` 失败并入返回错误（`MsgErrorSaveFmt`，屏幕与诊断日志可见），中断出口仍静默（不改变中断错误类型），`saved` 游标未推进时下次成功回合补齐
- 中断返回 `*InterruptError{Kept}`（REPL 据此区分"已保留/未保留"文案），错误路径返回原错误；已完成的工具步骤（含被 SIGINT 终止的 run_shell，其结果照常回填）随产出一并保留，续接时模型可回溯此前实施

## 工具

工具统一经 `Tool` 接口（`agent/tools.go`）声明：`Name()` 给名字、`Definition()` 给描述与参数 schema（即 wire 上的 function 定义）、`Invoke()` 给执行——**描述、参数与执行同处一个实现**，不再有独立清单文件。结果类型 `ToolResult{Text string; Output *Output; Images []ImageRef}`：`Text` 回写 history 的 tool 消息，`Output` 是表现层消费的结构化执行事实（`tools/types` 的 `Output`/`Stream`/`Chunk`——输出流、退出码、耗时、结束原因；`run_shell` 在工具边界转换后填它，排版与文案一律留在表现层），`Images` 聚合成一条 user 图像消息。`Output` 为 `nil` 时表现层回落 `textView(res.Text)`——核心不读 `Output` 的字段，只转交。可选能力接口 `Interactive`（终端独占标记，供 `runTurn` 在 `EventToolStart/End` 提前置 `Interactive`；曾短暂声明过 `EnvReporter`，随 B2 环境段移交 `main` 删除，见《系统提示头部（env 段）》）；外部以 `agent.NewTool` 构造闭包式工具、`agent.NewToolDef` 装配结构体式工具的 `Definition`。`tools.Standard` 装配出的清单经 `agent.WithTools` 交给 `Agent`：**注入项保序在前，`next_session` 与 `agent_custom` 由库恒排末两位（后者最末）**，顺序即请求体 `tools` 段顺序（运行期保持稳定可保住前缀缓存，见 battlelab 的 `docs/cache-probe.md`）；库在每次请求里把清单放进 `LLMRequest.Tools` 带出（`Client` 只留链路、不持有工具集，这是 v0.8.0 的解耦）。`Agent.dispatch` 退化为查表，未命中回 `MsgUnknownTool`。需要终端直通的工具可额外实现窄接口 `Interactive`（当前仅 `run_shell`），供 `runTurn` 在 `EventToolStart/End` 上提前标记 `Interactive`。代价是 `run_shell` 的参数被解析两次——`interactiveOf`（`runTurn` 取 `Interactive`）与 `Invoke` 各一次；这是「参数对通用 `Tool` 接口不透明」与「`EventToolStart` 必须在执行前携带参数派生字段」两条约束相交的**有意保留**结果（实测单次 678ns，对比一次 `bash -c true` 1.26ms 可忽略），不是待办。

### interactive 标记的流向

`interactive` 是**工具自述、核心只标、表现层消费**的一条单向链路，agent 不解释该标记的含义（不得据此改变执行逻辑）：

1. **产生**：`Interactive` 接口（`agent/tools.go`）可选实现——`run_shell` 解析 `argsJSON` 返回 `args.Interactive`（模型在参数里写的 `"interactive": true`），其余工具不实现即恒 false。
2. **取值**：`runTurn` 在 `EventToolStart` **之前**调 `interactiveOf(tool, tc.Function.Arguments)`（`agent/agent.go`），据此让同一布尔随 `EventToolStart` 与 `EventToolEnd` 两个事件下发（`Event.Interactive`，`agent/event.go`）。代价是参数被解析两次（`interactiveOf` 与 `Invoke`），见本条上文。
3. **消费（全在 `repl`，三处 + 一处通知）**：
   - `toolview.Handle` 的 `EventToolStart`：interactive 时在标题行下打印 `MsgInteractiveHint`（`⏎ 等待终端输入…`），并**不起**执行中状态行心跳（终端即将借出，心跳会污染/误导）；非 interactive 才 `heart.start`。
   - `toolview.Handle` 的 `EventToolEnd`：interactive 的正文块前补一个空行（给"在下方直接应答"留视觉空间）。
   - `flow.turn.Handle` 在 `EventToolStart` 上调 `notifyNeedInput`：`e.Interactive` 为真即以 `Notification{Reason: NotifyNeedInput, Tool: e.ToolName}` 触发注意力通知（`payloadOf` 压单行、`kind=input`，经 `Notifier` fan-out；不探测子进程真实读取 stdin 的时刻，静默阻塞如 `cat` 的虚报接受）。
4. **不参与**：`ask` 单发路径（不构造 `turn`）、命令文本猜测（早期 sudo/ssh 关键词兜底已移除）——是否 interactive 完全由模型显式声明。

### run_shell（`tools/shell/tool.go` 组件 + `tools/shell/shell.go` 叶子）

- 参数：`command`（必填）、`cwd`（可选，命令执行目录，默认当前工作区）、`timeout`（默认 60s，上限 900s）、`interactive`（布尔，默认 false）
- 执行目录：默认取**当前工作区**（`tools.ShellConfig.Workspace func() string` 每次 `Invoke` 现取，`main` 传 `func() string { return a.Workspace() }`，故 `/switch` 后自动跟随；回调为 nil 或返回空串时退回进程 cwd），`cwd` 参数是单次覆盖——显式时设 `cmd.Dir`（不改进程 cwd），解析规则为 `~`/`~/x` 展开家目录、相对路径按工作区基准合成（家目录由 `tools.ShellConfig.Home` 注入；缺基准时相对路径直接失败而非退回环境 cwd），随后 `os.Stat` 校验——不存在或非目录直接快速失败（`MsgBadCwd`，不启动进程）。只有显式指定才回填 `Result.Cwd`（绝对路径）并让 `String()` 首行输出 `cwd: <路径>`，默认目录不改变输出形状。桥接与回退两条路径均生效（`Bridge.Prepare` 只改 `SysProcAttr`/标准流/`Env`，不覆盖 `cmd.Dir`）
- 波浪号边界（不宣传的默认契约）：只处理 `~` 与 `~/x`（`~` 展开家目录，基准由 `tools.ShellConfig.Home` 注入）；`~user` 与 Windows 风格 `~\x` 一律不展开——按相对路径解析并因不存在直接报 `MsgBadCwd`（快速失败，不误执行）。`run_shell` 工具描述与 `cwd` 参数描述均不提 `~`（避免引导模型使用）；env 段 `CWD:` 行的 `~/...` 只是完整路径的显示缩写，不是路径语法引导
- 交互模式（`interactive: true`）：仅由模型显式声明，**不做命令文本猜测**（早期版本有 sudo/ssh 关键词兜底，review 后移除）。声明后 repl 侧不发状态行心跳、标题行下打印引导行、结束用追加式渲染（避免 `CursorUp` 擦掉用户输入回显）；`timeout` 缺省时默认放宽至 300s（显式值优先，上限仍 900s）。执行走 `Console.LendFull`：**Linux** 在独立 pty 中运行（见下条），提示与输出实时可见；**Windows** 为控制台继承直通——`CONIN$` 作子进程 stdin 可直接应答、输出直上屏（不接 capture，工具结果无 stdout），运行期 `IgnoreCtrlEvents` 掩蔽本进程 ^C（Ctrl+Break 不受掩蔽，保留为紧急中断），详见 `docs/terminal-caps.md` §8.6。**借不出即报错**（`ErrNoLend` → `error: interactive 不支持（无法借出终端）`），不再回退普通前台执行（2026-09-27 S5：普通路径的 stdin 已是空设备、前台移交已下线，回退只会让子进程拿到空 stdin 后失败或挂到超时）
- 交互式 pty 桥接（`readline/lease_linux.go` 实现 + `tools/shell/bridge.go` 接口，linux 专用；决策与背景见 `docs/interactive-tty.md`、分层见 `docs/terminal-console.md`）：解决"交互程序拿不到输入"（`/dev/tty` 直通导致 `ttyname(0)` 退化为 `/dev/tty`、pinentry 等无 ctty 程序无法按路径打开）。流程 `Prepare`（分配 pty、`Setsid+Setctty+Ctty=0`、三条标准流全接 slave、`GPG_TTY`/`SSH_TTY` 覆盖为 slave 路径）→ `Attach`（真实 tty 切 raw、初始尺寸复制到 master、启动双向泵）→ `cmd.Start()` → `cmd.Wait()` → `Release()`（`stop()`：恢复 termios、关闭 master/slave 与 tty、泵收尾 drain 后 `capture.finish()`）
  - 契约：master 输出**同时**写真实 tty（用户实时可见）与 `capture`（Writer，调用方决定去向）。本处 capture 即 `streamCapture` → `Result.Stdout`，交互模式为**单流**（`Stderr` 空，`2|` 区分失效）；`streamCapture` 头尾截断与 `Result` 字段语义不变
  - 子进程成为独立会话首进程、ctty 为 pty slave，真实 tty 前台组始终是 tanya，**不再需要 `TIOCSPGRP` 移交**；`^C` 经泵作为字节进入 pty，由 slave 行规程投递 `SIGINT` 给子进程前台组，tanya 不拦截
  - **会话归属（2026-11-10 改口径）**：`shell: vbash` 的 interactive 路径传给 `LendFull` 的是**哨兵 `exec.Cmd`**（`Prepare` 在它身上设的 `Setsid+Setctty` 不产生进程），真正成为会话首进程的是 battlelab 自举的**会话宿主进程**——它持有这台 pts、fork 各条外部命令，并按**作业**（一条管道）建进程组、把作业组设为该 pts 的前台组（2026-12-08 改：此前每条命令各自建组、各自 `tcsetpgrp`，管道非末段的交互程序会落在后台组读不到终端）。原因是一个 pts 同时只能属于一个会话：早先每条命令各自 `setsid`，并发管道第二段抢同一 pts 得 `EPERM`（`echo x | cat | cat` 报 `Permission denied`）；授终端的判据也从「子进程 stdin 是不是 slave」换成解释器给的**前台标记**（于是 `sudo ... < /dev/null` 也能取终端）。`^C` 的投递路径不变：字节进 pty → slave 行规程 → 宿主管辖下的前台组。见 battlelab 的 `docs/shell-tool.md` §17.1
  - 已知语义差异：`Setsid` 后子进程组为孤儿进程组，内核按 POSIX 丢弃停止信号，**`^Z` 在桥接下不挂起子进程**（无效按键，`^C` 正常）；S5 后全局不做挂起检测——`Ctrl+Z` 到 tanya 自身由 `ProtectJobSignals` 吞没（无响应、不挂死），子进程被显式停住即静默等到超时强杀（`docs/terminal-console.md` §8 #4）
  - 泵用 `poll` + 自管道唤醒（`stop()` 关写端令两向阻塞读退出），保证 stop 不悬挂、不漏读残留输出；写侧 `O_NONBLOCK` + `POLLOUT` 防子进程不消费时卡死
  - 接口契约：**单次使用、非并发**——`Prepare → Attach → stop` 各一次；实例带 busy/attached 守卫（互斥量），并发或重复调用一律返回 `ErrUnsupported`（S5 起表现为 `ErrNoLend` 报错，不再回退），避免 pty/泵泄漏；上一轮 `Release` 后同一实例可复用（`TestRunShellFullRealTTYReuse`）
  - 借出失败面（一律 `ErrNoLend` 报错，无回退）：无控制终端（`ctty.Open` 失败）/ pty 分配失败 / `SetNonblock` 失败 / `Attach` 失败 / 非 Linux（`lease_unsupported.go` 返回 `ErrUnsupported`）/ 未注入 Console（`nullConsole`）
  - 终端状态自愈（`Console.Sane()`，2026-09-27）：REPL 每回合开始前调用——posix 幂等置回 `ISIG`/`ICANON`/`ECHO`/`IEXTEN`/`ICRNL`/`IXON`/`OPOST`/`ONLCR`（终端被任何外部程序留成 raw 时，下一回合即可自愈），windows 复原开终端时保存的 console mode，pipe 设备 no-op。**不含前台组夺回**（该机制已整体下线）：tanya 自始至终是终端前台作业，启动时 `ProtectJobSignals` 已吞掉 SIGTSTP/SIGTTIN/SIGTTOU，外部抢占不再自愈抢回
  - 结果语义：被信号终止的子进程按 shell 惯例记 `128 + signum`（`^C` → `exit 130`、`SIGKILL` → `137`），不再是 `-1`（`platform.ExitCode`，posix 取 `WaitStatus.Signaled()`）
  - 刻意简化（`docs/interactive-tty.md` §7 登记，评审直接引用关闭）：`^C` 计数双杀、中断结果标记、输出清洗、`SIGWINCH` 转发（尽力而为，失败不报错）、桥接期显示对齐
- 实现：按 `profile` 组装命令（posix `<path> -c`、powershell `<path> -NoProfile -NonInteractive -Command`、cmd `<path> /d /s /c`；interactive: true 时两条交互路径均过滤 powershell 的 `-NonInteractive`——该模式下 Read-Host 直接抛错，非交互运行不受影响），捕获 stdout/stderr/退出码/耗时（`Result` 结构化返回：Command/Cwd/Stdout/Stderr chunks/Err/ExitCode/TimedOut/Interrupted/NotStarted/Duration）
- 中断语义：运行中被 ctx 取消 → `Interrupted`，结果追加 `error: 已中断（进程已终止，输出可能不完整）`；ctx 已取消导致命令未能启动 → `Interrupted+NotStarted`，追加 `error: 已中断（命令未执行）`（不再把裸 `context canceled` 交给模型）；toolview 状态行分别为 `已中断`/`未执行`，已捕获的首尾输出照常保留
- 平台抽象（`tools/shell/platform.go`，无 tag）：`shellPlatform{GOOS, Candidates, ConfigureGroup, KillGroup, ProtectSignals, ExitCode, Programs, Capabilities, DecodeOutput}` 一张表承载全部平台差异（候选链、进程/信号/退出码语义、可用程序清单与工具描述的能力句——run_shell 描述随平台切换；Windows 清单同时含 coreutils/Git for Windows/msys2 可能提供的 unix 工具与 Windows 原生程序，仍是探测到才列出，不会暗示不存在的工具链），按可实现目标平台一文件装配——`platform_posix.go`（`linux || darwin`）承载共享实现（候选链、程序清单、能力句、进程组、信号防护、退出码），`platform_linux.go`（`linux`）与 `platform_darwin.go`（`darwin`）各自装配表（两者的差异只剩平台名；挂起探测已于 2026-09-27 S5 下线）、`platform_windows.go`（`windows`）、`platform_stub.go`（其余平台，仅保证可编译）；各分片一律经无 tag 文件的 `fillDefaults` 装配，nil 函数字段落到安全默认（no-op 进程组配置、默认杀进程、默认退出码、空能力句、恒等 `DecodeOutput`——windows 分片填入代码页兜底转码，见《输出捕获》），`GOOS` 空则填 `runtime.GOOS`（平台名的唯一引用点，分片不再各自声明），漏字段不再等到调用点才崩；`ProtectTerminalSignals`（`sync.Once` 包装，导出供 `main` 启动时调用）同在无 tag 文件，`TestPlatformComplete` 继续守卫候选链非空与程序清单无空串（这两个字段不做兜底：候选链空即启动报错，程序清单空即无清单）。取代原先按方法散落的 `shell_unix`/`shell_other`/`shell_proc_*`/`shell_candidates_*` 七文件与三套 tag 口径
- 工具描述拼装（`Tool.toolDesc` → `describeShell(plat, profile, programs)`，与平台无关、可注入任意平台值）：平台名取自 `plat.GOOS`（不再单独传 `runtime.GOOS`，与能力句、程序清单同源同一张表；`TestPlatformComplete` 断言其等于运行时 GOOS）：`在 <GOOS> <name> 中执行命令（<语法提示>），返回 stdout/stderr/退出码。` + cwd 契约句（当前工作区执行、无需 `cd`、需要其它目录用 `cwd` 参数，2026-09-16 前移至能力句之前） + 平台能力句（`platform.Capabilities`，按平台与 `profile.Kind` 给差异：posix 的文本工具链/「交互式程序必须显式 `interactive: true`，普通命令 stdin 不接终端」/`128+signum` 退出码；windows 的 PowerShell 对象管道或 cmd 内建/「交互式 stdin 接控制台、输入输出直上屏」/无 `/dev/tty`/unix 工具链以「可用程序」清单为准——coreutils、Git for Windows 或 msys2 装上就有，探测不到就不提）+ 用途句（系统操作首选）+ `可用程序: ...`
- shell 解析（`shell.New`，`tools.Standard` 构造时一次性解析并定格）：
  - 优先级：配置覆盖（`config.yaml shell:` / env `TANYA_SHELL`，名字或绝对路径，任意 shell 名允许，未知 basename 按 posix `-c` 处理）> 平台自动探测
  - 自动探测：候选链取自平台抽象 `platform.Candidates`（posix = `bash` → `sh` → `ash`；windows = `pwsh` → `powershell`；stub 平台保底同一 posix 链），遍历算法 `firstAvailable` 平台无关、候选可注入，测试不必依赖当前 GOOS；windows 无 PowerShell 7 时兜底 Windows PowerShell 5.1（不回退 cmd，两者均按 `-NoProfile -NonInteractive -Command` 调用）
  - 全部落空（含配置的 shell 不存在）：解析返回错误（`MsgNoShellFmt`/`MsgShellOverrideFmt`，含候选清单与配置提示），`tools.Standard` 立即透传，`main.go` 打印后以 1 退出——无降级路径，`Tool.profile` 在其后恒非 nil，profile 的非空成为不变量（`main` 的装配失败即退出，故 `run_shell` 在 `main` 路径上恒定注册、env 段恒定输出 SHELL/TIMEOUT/OUTPUT 行）
- **vbash 接线（2026-11-09 改口径）**：内置解释器不是一个独立开关，而是 `shell` 配置项的一个取值（`shell: vbash`，与 `bash`/`zsh`/`pwsh` 同级；`DefaultShell = "vbash"`），`main` 只把它当 `tools.ShellConfig.Override` 透传，并额外传 `Environ: os.Environ`（`vbash` 是纯库不读 `os.Environ`，缺失则装配期报错）。要点：①`shell.IsBuiltin(cfg.Shell)` 为真时 `main` 启动 subreaper 并建 `vbash.Fence`，退出路径统一 `Reap`；②普通与 interactive 的**前台**外部命令交**会话宿主进程**执行（宿主自建虚拟 pty 并为其会话首进程，各命令只建进程组并按需 `tcsetpgrp`，父子间走 stdio 帧协议——`main` 入口第一步调 `shell.RunSessionHostIfRequested()`，漏接则整次调用在执行脚本前报无法借出终端）；**后台**外部命令（2026-12-18，battlelab v0.9.6 起）由 tanya 进程直接启动，不占本轮虚拟 tty、可跨轮存活、由 `Fence` 登记收割，默认 stdin 为空；interactive 只影响呈现（借 `LendFull` 经 `ttyRelay` 双向泵真实终端与虚拟 tty，桥为哑管道、回显归虚拟 tty，sudo/ssh 关回显端到端生效）；③不支持的构造（`case`/`[[ ]]`/`(( ))` 语句/数组/`select`/`coproc`，Windows 另含进程替换）**直接报错、不回落系统 shell**（`vbash-plan.md` D9），描述里已把这些列清并给出替代写法；④已知语义差异见 battlelab 的 `docs/vbash-capability.md` §3.3。写 `shell: bash`（或 `zsh`、绝对路径）即回到系统 shell 子进程，`SHELL:` 环境段诚实反映当前执行器

- 程序探测：profile 就绪后对 `platform.Programs` 逐个 LookPath（posix：ls/cat/head/tail/grep/rg/fd/sed/awk/find/sort/wc/cut/tr/xargs/git/curl/wget/go/node/python；windows：ls/cat/head/tail/grep/sed/awk/wc/cut/tr/xargs/diff/tee/uniq＋rg/fd/git/curl/wget/tar/ssh/go/node/python＋where/findstr；stub 平台为空；windows 清单刻意不含 `find`/`sort`——System32 同名程序是字符串搜索/代码页排序，语义与 GNU 版不同，探测到会误导模型），存在的拼入 run_shell 工具描述 `可用程序: ...`，仅在工具描述出现，不重复注入 env 段
- 输出捕获：stdout/stderr 各保留头 30000 字节 + 尾 30000 字节（`streamCapture` 滚动窗口），中间字节计数丢弃，模型仍可见首尾内容；`finish()` 时经 `toUTF8` 出仓——字节整体是合法 UTF-8 即原样直通（posix 恒等、零开销），否则路由到 `platform.DecodeOutput` 兜底转码（windows：按 `ctty.FallbackCP()` 给出的快照代码页经 `MultiByteToWideChar → WideCharToMultiByte(CP_UTF8)` 转换，截断缝上的半个多字节字符落 U+FFFD 而非整体失败；背景与策略见 `docs/terminal-caps.md` B4）。middle==0 的头尾连续片段拼接为单缓冲后整体解码，避免多字节序列被 head/tail 边界切断。**切点对齐 rune 边界**（`runeBoundary`/`rollTail`）：head 满额时尾部残缺的多字节序列（最多回退 3 字节）整体移交给 tail 开头——不丢字节、内容连续；tail 滚动丢弃前一半时切点从 `MaxOutput/2` 起在 3 字节窗口内找序列首字节，找不到（二进制/已损坏编码）退回硬切保持旧行为，`middle` 按实际丢弃字节计数。字节上限语义不变（只挪切点、不改容量），修掉的是「按字节硬切劈开汉字」——半个汉字落盘 `json.Marshal` 后变 U+FFFD，属静默数据损坏（历史会话里已观测到紧邻 CJK 的 U+FFFD）
- 组件化（battlelab 的 `docs/shell-tool.md`）：`Tool` 是 shell 执行层唯一所有者，`profile`/`programs`/`home`/`console` 在装配期定格、之后只读（`workspace` 是活取回调，只读的是「怎么取」而非取到的值），`run` 每调用状态全在栈上（可重入）；唯一需要串行的仍是「借出终端」这一步（实例级 `ttyMu` 覆盖 `LendStdin`/`LendFull`——真实终端/pty 泵进程内只有一份）。组件内不读环境（无 `os.Getwd`/`os.UserHomeDir`/`exec.LookPath`/`runtime.GOOS`，`LookPath` 可按需注入以便测试），装配点（`tools.Standard`）各读一次注入。包级可变状态（`shellRuntime*`/`shellLookPath`/`ttyBridgeMu`+`ttyBridgeCur`）已删除；`describeShell`/`runShellParams` 为纯函数（组件内不读 GOOS：平台名来自构造期定格的平台表）；工具清单由 `tools.Standard`（顺序契约）装配、经 `agent.WithTools` 交给 `Agent`，库在每次请求里以 `LLMRequest.Tools` 带出（请求组装不读包级清单）
- 实测契约（sudo 两模式对照，2026-09-27 校准）：`sudo` **默认模式**自开 `/dev/tty` 完成提示与密码输入，普通 run_shell 下它已不是终端前台、stdin 又是空设备 → 读 tty 通常立得 `EIO` 失败（漏标 `interactive` 的典型症状，实测 `read -r x < /dev/tty` 报 `输入/输出错误`、瞬时返回、不挂死——子进程继承 tanya 的 `SIGTTIN/SIGTTOU=Ignore`，内核把非前台读直接折成 `EIO`）；**这条 `EIO` 的前提是该处置被继承到底**——链中程序恢复默认处置即改判为停止挂住（实测 `timeout 3 head -c1 /dev/tty` 挂满 3s、`rc=124`；GNU `timeout` 默认模式把子进程 `SigIgn` 由 `0x300000` 变 `0x4`），此时静默等到工具超时强杀或用户 `^C`；**应显式 `interactive: true`**，此时命令的提示实时可见、密码不回显，仅最终错误走 stderr 回流；`sudo -S` 强制从 stdin 读密码属另一路（提示改写 stderr、被捕获），交互命令应避免 `-S` 类强制 stdin 选项。**2026-11-16 会话宿主架构后（vbash 默认路径）**：外部命令跑在宿主的虚拟 tty 会话里且是前台组——写 `/dev/tty` 的提示进虚拟 tty、不上屏不进结果（实测）；读 `/dev/tty` 是合法前台读，只是无人喂输入，挂到工具超时被组杀（实测 `head -c1 < /dev/tty` 挂满超时），上述 EIO/信号继承语义保留给 `shell: bash` 等系统 shell 路径
- 执行期 stdin 与 `^C` 归属（2026-09-27 S5 定稿，谓词与理由见 `docs/terminal-console.md` §4/§6）：普通命令经 `Console.LendStdin` 借出，**stdin = `os.DevNull`**、不做任何前台移交，tanya 自始至终是终端前台作业。借此定下两条 `^C` 规则：①**tanya 持有期**（无租约、或普通命令执行期）`^C` 归一为 `Interrupt` 事件 → 取消本回合 → 工具按中断语义杀子进程组（`exec -a … sleep 300` 实测：`↳ 已中断 · 229ms`、`pgrep` 零残留、回合继续）；②**借出期**（`interactive: true`）`^C` 归子进程（posix 由 pty 行规程投递，windows 掩蔽后子进程独占）。子进程读写**真实控制终端**（`/dev/tty`）在 tanya 恒前台的前提下不会被抢走的只是「前台组」，读写仍可能成功——但普通命令既不接终端 stdin、也不由 tanya 代答，凡需应答一律 `interactive: true`；`^Z` 不设检测（tanya 自身吞没，借出期子进程被停即等超时强杀）
- **终端锚点与复原（2026-09-15 引入，2026-09-16 二次修订，2026-09-27 收进租约，2026-10-10 跟随）**：普通命令的租约 `LendStdin` 在借出前经 `ctty.Open` 打开控制终端、`ctty.GetTermios` 快照输入模式并 `ctty.SaveCursor` 存锚点，`Release` 时按「termios 复原 → `ctty.ResetModes` → `ctty.RestoreCursor`」收尾（覆盖正常退出、超时 SIGKILL、`^C` 中断三条路径），无控制终端（打开失败 / 非 tty）时整段跳过、只交空设备 stdin。**门控变化**：不再有 `IsForeground` 检查（前台组原语已删，tanya 恒前台），也没有「没存过锚点就不恢复」的历史分支——存锚点失败即整段不接管。修订缘由（历史）：两次早期结论（「常规路径只复原 termios，因为子进程 stdout/stderr 走管道」「ResetModes 只在桥接 release 发且不含 `CSI r`」）都基于被证伪的前提——子进程继承 stdout 后写终端转义照样改屏幕状态（探针 `clean-tty-scrollregion`/`clean-tty-modes`）；而 `DECRST 1049` 在主屏也会按 DECRC 恢复保存槽，使桥接 release 后工具块正文从屏幕顶部开始画（探针 `clean-interactive-release`）。**锚点跟随（2026-10-10）**：绝对行号锚点在子进程输出推进/滚屏后即失效——`DECRC` 把 tanya 拉回「借出前那一行」，而该行此时已是子进程的输出，结果块接着写就逐行覆盖它（探针 interactive `seq 1 5` 报 `overwrite 4`、`seq 1 40` 报 `19`；非交互但子进程直写 `/dev/tty` 同理）。修法是**归还终端前再 `SaveCursor` 一次**（`readline` 的 `anchorTerminal` 与 `bridgeTTY.release` 各自在 `ResetModes` 之前），归位点于是等于「子进程留下的位置」，tanya 从子进程输出之后续写（对照：把抓流里那处归位换成「移到底部新行」后 `overwrite` 19 → 0）。代价见下面的已知限制。**锚点必须前置**：复位串一度把会移光标的 `?1049l`/`CSI r` 包在 `DECSC`…`DECRC` 内（也只保住了「已被子进程打乱」的位置——子进程写 `DECSTBM` 时终端把光标 home 到绝对 (1,1)，51×75 SSH 终端 DSR 逐点实测三种起点一致，前导 `\x1b7` 存的正是这个坏位置），现改为调用方锚点：`ResetModes` 串内不含 `DECSC`/`DECRC`，桥接侧对称（`prepare` 存、`release` 归位）；`render_audit` 的 `clean-tty-modes`/`clean-alt-screen-exit`/`clean-interactive-release`/`clean-interactive-short`/`clean-interactive-long` 五条门即该约定的回归门（2026-09-27 S5 试点删除整段租约时四条立刻变红，故保留；原 `clean-tty-scrollregion`/`clean-tty-cup` 2026-10-10 改判为 `leak-tty-scrollregion`/`leak-tty-cup`，见下）。已知限制：子进程写 `/dev/tty` 的**内容**（密码提示、半行残文）既不进采集（模型看不到）也无人清洗（探针 `note-partial-line`），子进程自行 `DECSC` 后不 `DECRC` 会夺走保存槽、归位目标由它决定；子进程只挪光标（`CSI H`）或设滚动区（`DECSTBM`）且不复位时，跟随会把 tanya 的输出带到屏幕上方（审计 `leak-tty-cup`/`leak-tty-scrollregion`，实测 78/43），更精确的 DSR 位置判据留档未实施，见 `docs/cursor-anchor-follow.md`
- 信号防护（2026-09-17 下沉 `ctty`）：入口仍是 main 启动时的 `shell.ProtectTerminalSignals`（`sync.Once` 一次性），实现改为 `ctty.ProtectJobSignals()`——`Notify(SIGTSTP)` 吞没（命令间隙 Ctrl+Z 不挂起自身）+ `Ignore(SIGTTIN/SIGTTOU)`（自身后台 tty 读写不停止），全项目作业控制信号注册仅此一处，`agent` 不再 import `os/signal`。忽略处置随 exec 被子进程继承，子进程后台读写 tty 得 EIO 而非停止（**前提是处置原样继承**：链中程序恢复默认处置即回到 `SIGTTIN` 停止，见上条实测）——**TTIN/TTOU 必须保持 `Ignore` 而不是 `Notify`**，改成捕获即断掉这条 exec 继承链（2026-11-16 会话宿主架构后：vbash 路径的前台外部命令在宿主的虚拟 tty 会话里跑、恒为前台组，不再依赖这条继承链；后台外部命令 2026-12-18 起由 tanya 进程直接起，继承的正是这里的 `Ignore` 处置；系统 shell 路径仍是直接子进程，链上语义不变）
- 运行期信号与统一退出（2026-09-17，抽象见 battlelab 的 `docs/ctty.md`《运行期信号》）：`ctty` 是信号监听的唯一抽象（平台白名单分片声明清单、`WatchSignals()` 由 main 安装、`Exit/Exiting/ExitSignal/ExitStatus/Interrupted` 导出状态），业务侧不出现 `os/signal`、不区分退出方式。关闭信号 = SIGTERM/SIGHUP，中断信号 = SIGINT，SIGQUIT 仍保持 Go 默认（全栈转储）；关闭信号 → `Exit(sig)`（首个来源生效并记录信号号）+ 广播中断，中断信号 → 只广播。重复关闭信号 = 强退（`emergencyRestore` 复原终端后 `os.Exit(128+signum)`）：`Notify` 之后普通信号不再具备默认处置，重复信号既是用户唯一逃生门，也是非 raw 阻塞路径（管道 stdin 的 `pipeDevice`，不改 termios、无残留代价）的唯一出口。唤醒靠 `readline` 轮询 `ctty.Exiting()`——raw 下 `VMIN=0/VTIME=1` 每 ~100ms 一轮醒来，`keySource.readKey` 每次调用与每轮读空闲都检查，命中即返回 `readline.ErrExited`，并优先于已解析待发的按键队列
- 进程终止语义（`platform.KillGroup`，超时/中断两条路径共用）：posix 经 `Setpgid` 建独立进程组、`kill(-pid, SIGKILL)` 杀整组（`ESRCH` 归一为 `os.ErrProcessDone`）；windows 走 `taskkill /T /F /PID` 杀整棵进程树（PowerShell/cmd 派生的子进程一并终止，超时不再残留孤儿），`taskkill` 不可用或失败时回退 `Process.Kill()`（仅直接子进程）
- 看门狗（2026-10-15，`waitBounded`）：Go 的 `Cmd.Wait()` 首行即 `Process.Wait()`——必须先收割直接子进程，`WaitDelay`/管道强关都在其后；子进程处于不可中断状态（D state，SIGKILL 挂起不生效）时 `Wait()` 永久阻塞且**对 ctx 取消免疫**，会把整回合拖死（`^C`/`attach --force`/SIGTERM 全部无效，曾实际发生）。故普通/交互两路径的 `cmd.Wait` 均换 `waitBounded(cmd.Wait, runCtx.Done(), shellKillGrace=5s)`：runCtx 结束（超时/中断）后宽限 5s，仍未返回即放弃收割——`TimedOut=true` + `MsgAbandoned`，回合继续（模型可换路径或报告用户）；代价是泄漏一个等待 goroutine 与截断输出（`streamCapture` 加互斥保证放弃后快照安全），可接受的罕见交换
- 字段集：`Result` 为 Command/Cwd/Stdout/Stderr chunks/Err/ExitCode/TimedOut/Interrupted/NotStarted/Duration
- 事件：`EventToolStart`（dispatch 前触发）/ `EventToolEnd`（携带 `ToolResult{Text, Output}`——`Text` 即发回模型的 content，`Output` 供渲染方按结构化事实排版），渲染在 repl 包 `toolview.go`
- **免确认直接执行**（早期版本有 y/n/a 确认机制，已移除）

### 工具视图渲染（repl/toolview.go + render/present + tools/shell/view）

- **分层（2026-09-28，2026-12-02 合并视图包）**：`render/present` 是契约与共享文本助手（`ToolView{Title,Args}`、`Registry`、`CapLines`/`Prefixed`/`PlainArgsView`/`ExpandTabs`/`TrimBlankEdges`/`Indent`/`Duration`，仅依赖 `render/term`（输出侧原语）、不引 `agent`）；`repl` 负责**标题组合与参数区分派**（`toolArgsView` 查注册表、未注册或视图不认领则走 `genericArgsView`）并**统一渲染结果区**（`output_view.go`：有 `Output` 按事实渲染、只有 `Text` 回落 `textView`）。视图只剩两件事：`Title` 与 `Args`——原先的 `run_shell` 视图包（`views/shell`）已拆开，结果区通用化、标题与参数区留在 `repl/shell_view.go`（`ShellView`）。`main` 装配 `views.Register("run_shell", repl.ShellView(inv.Name))` 后经 `repl.WithToolViews` 注入（装配期冻结，语义同工具注入），`repl` 因此不导入任何 `tools/*`

- `NewToolView` 构造渲染器（`repl/repl.go` 与 `main.go` 各接一处；`Handle(e agent.Event)` 即事件入口，`toolView` 自身即 `agent.EventSink`），块状视图：标题行 + 缩进输出行（stderr 加 `2|` 前缀）+ 亮蓝状态行
- **标题区参数显示（2026-09-16 命令可读性改造，2026-09-20 全工具覆盖）**：`toolArgsView(name, args, width)` 按工具名分派参数视图（`argsView{inline, body}`：`inline` 是可内联的单行候选，`body` 是块形态的正文行、已带前缀），内联判据统一为「`inline` 非空 && 无换行 && 宽度 ≤ width−3−len(title)−1」，超宽或原本多行转块形态。模型可控的 args 仍是唯一数据源，`toolTitleLines` 只管排版。**标题显示名**由 `toolTitle(name, views)` 决定：`present.ToolView.Title` 非空即顶替工具名（`term.Sanitize` 清洗后使用），未注册视图或 Title 为空回落工具名——工具**调用名**（history 事实、请求里的 `tools`、通知文案）不受影响
- **`run_shell`（`shellArgsView`）**：标题是**实际 shell 名 + `$`**（`repl.ShellView(inv.Name)` 给出 `Title`，`inv` 来自 `shell.Resolve(cfg.Shell)`——默认 `vbash$`，`shell: bash` 时 `bash$`，Windows `pwsh$`/`cmd$`；名字为空时回落工具名）。`command` 短到能与标题同行时**内联单行**（`▸ vbash$ ls -la`）；放不下或原本多行时转**块形态**——首行只有标题（`▸ vbash$`），其后是显式参数行与折行的命令区（每行 `  $ ` 前缀，与输出区的 `  ` / `  2| ` 缩进区分）：`cwd` 行（`  cwd: <原样值>`，不缩写）与 `timeout` 行（`  timeout: 90s`，`timeout > 0` 才显示，字面秒数）各占一行，任一参数存在即转块形态；`interactive` 不显示（交互引导行已提示）；JSON 解析失败退回原样展示参数文本（`  $ ` 前缀）；`command` 为空时不产生命令区（仅显式参数行）
- **其余工具（`genericArgsView`）**：通用键值渲染——内联 `▸ calc expression: (1+2)*3/4`，多参数用 ` · ` 连接（`▸ agent_custom action: set · key: model · value: gpt-5`）；放不下或多行时转块形态，每项一行 `  key: value` 并按宽度折行。键序按 JSON 原文顺序（`json.Decoder.Token` 流式读，`Unmarshal` 到 map 会按字母序重排，模型给的 schema 顺序更可读）。值渲染（`argDisplayValue`）：字符串原样（含多行、制表符摊平 4 空格）、空串显式 `""`、标准数组逗号连接（`HOME, PATH`；含对象/嵌套数组时退回紧凑 JSON）、对象与嵌套结构压成紧凑 JSON、`null` 显式写出、数字与布尔按原文；参数为空（`{}` 或无键）只显示工具名，坏 JSON 退回原样展示。省略文案分家：shell 用 `MsgCmdOmittedFmt`（`… 省略 N 行（完整命令见 /history）`）、通用用 `MsgArgsOmittedFmt`（`… 省略 N 行（完整参数见 /history）`）
- **折行与上限（`commandLines` / `capLines` + `render/term.Wrap`）**：两者共用 `capLines`——保留原有的换行结构与行首缩进（不再用 `; ` 压成单行——旧实现会把 `for …; do` / `if …; then` 拼成语法上不存在的 `do; if`，且丢空行与缩进）；制表符先按 4 空格摊平（`runeWidth` 把 `\t` 当单列、与终端制表位不符，不摊平则折行位置与显示不符）；`Wrap` 按显示宽度切分（宽字符整字换行、遇 `\n` 硬断行、`\r` 丢弃），只切分不改写内容、**不做词级折行**（超长 token 一样硬切）。行数上限 `toolCommandMaxLines = 8`：超出保留头 6 行 + 省略行 + 尾 1 行——有序脚本（命令）省略中段比省略尾部更不易误读收尾的 `done`/`EOF`，参数同理；完整内容始终在 `/history n` 的工具消息里（显示侧改造不影响模型通道与会话存储）
- 参数文本里的 ANSI 由调用点的 `Dim.Frame` 清洗（`Wrap` 遇到序列原样保留、不计宽度），折行发生在清洗之前，故宽度计算不会被模型可控的转义序列干扰
- 状态行总是输出（语义色 `Info`，无色环境纯文本）：`↳ exit 0 · 0.3s · 12 行`；异常时首段为 `exit 2`/`执行超时`/`已中断`/`错误: ...`；输出被截断时行数段显示 `共 N 行`；builtin 工具无状态行（截断时仅显示 `共 N 行`）
- 颜色走 `theme.Semantics` 语义色 + `term.Profile` 驱动（`colors` 配置 / `NO_COLOR` / stdout 非终端 → 纯文本）：工具块 `Dim`、状态行心跳 等待 `Warn`/思考 `Think`/执行 `Run`、状态行 `Info`，可用 `palette` 配置覆盖
- **捕获输出的 ANSI 治理**（`render/term` 清洗 + `Renderer.Frame/Passthrough`）：块组装内聚于 `RenderToolStart`/`RenderToolEndAppend`，输出区无 SGR 时整块 `Dim.Frame`（全清洗 + 块级包裹，标题/输出单一包裹点）；检测到 SGR（`HasSGR`）时输出区改走直显——`Passthrough` 保色渲染（SGR 原样保留、布局序列/OSC/C0 仍清洗、脏状态结尾闭合），标题行独立 Frame，状态行 `Info` 显式后置（不依赖 SGR 时序巧合）。预览类彩色输出（如欢迎屏效果）在灰色块内原色可见，用户与模型双通道分离：**模型侧文本不做任何变换**（原始输出、信息保真、缓存与历史零影响），显示侧机制对模型完全不可见
- `/history` 查看 tool 消息时正文走 `Dim.Frame`（纯显示侧，历史存储不动），顺带解决历史串裸序列漏进视图的问题
- 显示行数上限 `tool_output_lines`（默认 20，范围 1-1000），超出保留头 3 行 + 尾 2 行并提示 `/history n` 查看完整输出
- 执行开始即打印标题行（调用点 `Dim.Frame` 包裹，模型可控的 args 一并清洗），**无进行中标记**；结束一律 `RenderToolEndAppend` 追加正文块与状态行——标题只由 ToolStart 打出一次，重复标题会留下两行 `▸ 工具名`。2026-09-15 追加化：删掉 TTY + 光标控制档的 `\x1b[1A\r\x1b[K` 上移重绘（`RenderToolEndInline`）与交互式的标题重打（`RenderToolEnd`），三条收尾路径合一；交互式仅保留前导 `\n`（用户交互回显混在中间需要重新起头）
- 交互模式（`Event.Interactive`）：不发状态行心跳（周期写入会擦掉子进程写往 tty 的提示），标题行下打印引导行 `⏎ 等待终端输入，请在下方直接应答`，结束为前导 `\n` + `RenderToolEndAppend`；桥接期间真实 tty 归 bridge 独占（repl 侧不写入：标题行在切 raw 前打印，结果块在 `stop()` 恢复 termios 后渲染）
- 流式输出行尾无 `\n` 时（`toolView.dirty` 跟踪），状态行打印前自动补换行
- 输出收敛（`output`/`streams` 双流）、`Kind` 门禁与输出模式（rich/plain）、回合封装（`turn`）的改造规划见 `docs/repl-output-refactor.md`
- 状态展示追加化（替代 spinner）的方案、取舍与实测见 `docs/repl-status-append.md`

### 状态行与心跳（repl/status.go，2026-09-15 替代 spinner，2026-09-16 行内点累加 + 思考相位回补）

- 定位：**只追加、不重绘**——没有光标控制、没有清行、没有上移。旧 spinner 与 inline 工具块重绘依赖"光标停在自己写的那一行"：一旦终端被第三方写（子进程虽不再接管终端，但仍继承 stdout、可直写 `/dev/tty` 与写转义序列），就会擦掉对方输出或重绘错位（实测 sudo 密码提示被帧清行抹掉）。追加式对交错免疫：顺序变化可接受，绝不覆盖。
- `EventRequestStart` 起等待心跳并立刻打行首 `» 等待响应 0s`（`KindStatus`，语义色 `Warn`）；首个 content / `EventResponse` / 工具开始即停。思考相位由首个 `EventReasoning`（思维链 delta）经 `heartbeat.setPhase` 切到 `» 思考中`（语义色 `Think`）——与工具相位同一机制：**收尾当前行 + 用新前缀开新行**（一次写完，不重绘），秒数沿用同一 `started`（与旧 spinner 的累计口径一致）、点数归零；同相位重复事件（逐 token 到达）与心跳未在跑时（`statusOn` 为假、或 content 已开始后的零星 reasoning）都是 no-op，故每个请求最多多一行。工具执行期（非 `interactive`）起第二条心跳，`EventToolStart` 后立刻打 `» 执行中 0s`（`Run` 色）。
- 心跳形态（`statusTickInterval = 1s`、`statusLineSpan = 10`）：行首**只写一次**带秒数的前缀（`statusSeconds`：`59s` / `1m10s` / `1h01m`；秒数取 `time.Since(started)` 的**真实经过时间**，开行时写一次后固定不变；前缀末尾以 `statusDotGap` 一个空格位收尾，点不与秒数粘连），行内每 tick **只追加一个点** `.`，满 `span` 个点即换行并以当时秒数开新行（`» 等待响应 0s ..........` → `» 等待响应 10s ..........` → …）。已写出的字节永不回头修改。行首前缀与每个点都由同一语义色 `Style.With(prof).Sprint` 单独包裹（各自带 `term.Reset`，点写完终端立即回到无 SGR 状态）——点与文字同色，且不把终端留在着色态：子进程或第三方写 `/dev/tty` 不会继承 tanya 的颜色。代价是每 tick 一段 `SGR + . + reset`（约 10 字节/秒，可忽略）；行首与点之间保留 `statusDotGap` 一个空格位，点不与秒数粘连。
- `stop()`：`close(stopCh)` → 等 loop 退出（沿用有界 200ms）→ 当前行未收尾时补**一个换行**；未起心跳时不写任何字节（幂等，可重复调用）。重复 `start()` 先收尾上一行再开新行。
- 回合收口：`turn.End` 调 `toolView.Stop()`——等待期被打断（无 content、无工具事件）时没有别的停止点，否则心跳会一直写到下一次请求、糊掉在途的 readline 提示符。
- 门禁：`KindStatus` 仅 rich 档可见——plain / plain+verbose / stdout 非终端均无状态行与心跳，`ask` 单发默认档行为不变。
- 每轮请求完成打印状态行 `  ↳ TTFT 0.8s · 24.5s · 50.6t/s · 12.3k/+1.2k · 缓存 81.67%`，段序固定为**首字延迟 · 总耗时 · 输出速度 · `prompt/+completion` · 缓存命中率**，各段缺数据即省略——无 usage 时退回本地估算上下文（`上下文 ~1.2k`），不写占位。token 对用斜杠分隔、`+` 标出本次新增输出（`12.3k/+1.2k`）；completion 为 0 时只留 prompt，不写 `+0`。**输出速度（TPS）** 口径为 `completion_tokens / (Duration − TTFT)`：分母剔除排队与首字等待，读数是模型的吐字速度；窗口非正（无 TTFT、或响应在首帧即结束）时退化用 `Duration`，`Duration` 缺失或 completion 为 0 时该段整体省略。`completion_tokens` 是 API 计费口径、**含思维链 token**，故 TPS 是总输出速度而非正文速度。`TTFT` 由**看见完整事件流的那一层现算**（2026-09-28）：REPL 路径是 `turn`（它拦截 `EventContent`/`EventReasoning` 走 markdown 管线，`toolView` 看不到），`ask` 单发路径是 `toolView`——二者共用 `respTiming`（按 `EventKind` 推进：`EventRequestStart` 重置、首个模型产出增量（思维链 / 思维链段结束 / 工具调用 / 正文）记 TTFT）。正文首字计时（TTFC）于 2026-12-01 连同字段与签名一并移除：它只在模型先思考后出正文时与 TTFT 不同，且与行尾 completion 语义容易看混。时钟可注入（`timing.now`，同 `heartbeat.now` 的先例），故字节基线仍可确定。
- 方案、取舍与实测见 `docs/repl-status-append.md`（其中 09-15《取舍》对"思考中"的删除已被 09-16 的思考相位回补取代）。
- **思维链显示（`show_reasoning` / `/reasoning`，2026-09-17）**：开关打开且 `KindReasoning` 过门禁（TTY + rich 档）时 `EventReasoning` 不再切思考相位——首个 delta 先 `view.Stop()` 收尾 `» 等待响应` 行，再打印上分隔 `─── 思考 ───`（`Think` 色，前后各三条横线），delta 走与正文同一 markdown 管线（`turn.reasonBuf` → `Renderer.Block` 逐块上屏）；`EventReasoningEnd`（段边界事件，2026-09-27 起由 `agent` 显式上报）/ `EventContent` / 工具起止 / `EventResponse` / `turn.End` 调 `endReasonSeg`（内含幂等的 `flushReason`）结算残留块并补下分隔 `─── 思考结束 · 3.2s ───`（时长同 `turnDuration`），正文之后再现 reasoning 则重开一段；段结束事件同时清本段留存的原文（`reasonBuf` 重建），故上一段不会被下一次开档重放。开关关闭或门禁外走原相位路径，plain / `-p --verbose` / `ask` / 非终端一律不显示（`KindReasoning` 不在其可见集）。思维链与正文共用 markdown 缓冲的 hold 看门狗（`fenceLineLimit` 2000 行 / `fenceByteLimit` 256 KB / `pendingByteLimit` 64 KB）：畸形输入（漏闭合围栏、超长单行）与超阈值的长代码块/长段落都就地降级为 `CodeBlock` / `Paragraph`（文本不丢、只丢代码块归属与格式），影响止于局部、后续 delta 立即恢复流式解析，见 `docs/render-pipeline.md` §10

### builtin（`tools/builtin`）

免确认轻量工具，`Tools()` 表驱动返回 `[]agent.Tool`（经 `agent.NewTool` 构造，描述与参数随实现同处）：

- `get_time`：当前时间（含时区）
- `get_env`：查询环境变量，名称含 KEY/TOKEN/SECRET/PASS 的拒绝返回
- `calc`：四则运算表达式求值（自实现递归下降解析，支持 `+ - * / %`、括号、负数）

### agent 自调（control.go）

`agent_custom` 是唯一带状态的工具，形态为**键值化三参数**：`action`（`get`/`set`）+ `key`（能力名，enum）+ `value`（仅 `set` 且 key 可写时使用）。顶层参数形态恒定，能力面由 `key` 展开；实现走 key 表（`keySpec{writable, read, write}`）驱动，新增能力 = 表加一行 + `key` enum 加一值：

- 可写 key：`model`（非空字符串）、`reasoning_effort`（minimal/low/medium/high/max/off）——`set` 校验失败不改动状态，对下一次请求生效
- 只读 key：`models`（服务端可用模型列表，超 50 项截断并标注总数）、`usage`（最近一次请求的上下文 tokens、缓存命中、命中率）、`stat`（会话 id、消息数、累计 token；`--no-save` 时会话显示 `(不落盘)`）、`sessions`（本工作区会话列表 + 每个会话 `.jsonl` 的绝对路径，id 倒序列前 20）、`config_path`（生效配置文件绝对路径——由 `config.Load` 写入 `Config.ConfigPath`，`-c` 优先、`~` 展开并绝对化；只回路径不回内容，读文件由模型自理，改自身配置走 `run_shell`）
- **宿主扩展键**：`agent.WithControlKeys` 可追加键（装配期固定、库不感知语义），读/写与**写前闸门** `ControlKey.Guard` 全由宿主实现，`set` 的顺序是 `可写校验 → value 非 nil → Guard → Write`。本仓的 `plan` 键即此路（`repl.PlanMode`）：闸门在回合内向用户要一行确认，`Write` 成功后把一条事实行写进 `history`——见 `docs/plan-mode.md`，契约见 battlelab 的 `docs/agent-control-tool.md` §20
- 只读 key 出现在 `set` 里**明确报错**（不静默忽略）；未知 `action`/`key`、缺 `value`、值非法均返回带可修建议的错误文本 (`MsgErrPrefix` 前缀)

`get sessions` 只给列表与文件位置，**不读内容**——读内容交回 `run_shell`（符合「新能力优先用 shell 命令组合实现」）。依赖经窄接口 `configTarget`（`*Agent` 满足，测试可注入替身）注入，与 `shell.Tool` 的构造期注入同一风格。改动只写内存 `Config`：不落盘、不入会话文件（唯一例外是宿主扩展键 `plan` 的事实行——它是状态载体，见 `docs/plan-mode.md`），`/load` 或重启后回落配置文件值；`repl` 的 `{model}`/`{effort}` 占位符每轮现读 `Agent`，自动跟上，无需事件通知。`SetModel` 带空值校验（`/model` 命令共用同一路径）。形态选型与偏差记录见 battlelab 的 `docs/agent-control-tool.md`。

### next_session（`agent/handoff.go`，会话交接）

`next_session` 是第二个内建工具（恒在 `agent_custom` 之前），也是唯一会**改变会话边界**的工具：`summary`（必填，空/纯空白报错、超 128K 字符报错、`\r\n` 归一）承载交接摘要，`continue`（可省，默认 true）说明交接后是否自动继续执行，`workspace`（可省）把**新会话开到另一个工作区**（跨项目协作：绝对路径/`~`/相对当前工作区；解析后等于当前工作区 = 视为未指定，不报错）。工具**只置 pending**（`Agent.RequestHandoff`），不碰 history、不 rotate——就地 rotate 会撕碎 `tool_calls → tool` 相邻性、并行工具安全与 append-only 假设；应用点在**回合出口**（`Agent.settleTurn`，`err == nil` 时调 `applyHandoff`），与 `InterruptError` 同一类出口语义：**先快照旧会话**（id / 文件 / 统计 / 条数 / 工作区——切换会 reset 这些）→ （带 `workspace` 时）`loadWorkspace(目标)` 换装 prompt/store/tools 并 `NewSession` → 算新 id（`sessionStore.nextID`）+ `rotateTo(新 id)` → 旧 history 追加 user 事实行 → `save()` → history 换成单条交接消息（`[会话交接] 上一个会话（<旧 id>）移交的进度摘要：…`）→ `prompt.reset()` + `stats.reset()` → `save()`。中断/报错回合**丢弃 pending**（`settleTurn` 清零），同一回合二次调用报错、首次生效。

- 摘要进 **user 消息**、不进 system：`promptBuilder` 与快照机制零改动，新会话首行 system 仍是当前快照（`/load` 可逐字节还原），旧会话文件仍只追加、不裁剪
- `Handoff` 结构带 `OldID/NewID/OldMsgs/OldStats/OldFile/OldWorkspace/Workspace/Continue/NoSave/Failed/Err` 快照（旧会话统计与落盘路径在 rotate 后已不可取），供表现层渲染收尾块；`Agent.TakeHandoff()` 一次性取走，`repl` 在回合后拉取（**不新增事件**——这是状态转移、不是过程事实）
- 续跑经 `Agent.Continue(ctx, sink)`：不追加 user 消息直接跑一轮；`ask(ctx, sink, rollback, producedFrom)` 的两个界标让 `Ask`（append 前长度 + 1）与 `Continue`（当前长度）共用同一中断/错误结算
- 摘要上限 `handoffSummaryLimit = 128 * 1024` rune（兜底防爆，不做配置）

**跨工作区交接（`workspace`）**：

- `workspace` 在 `RequestHandoff` 期就 `resolveWorkspace` 校验（不存在/不是目录 → 工具错误文本 `交接目标工作区不存在或不是目录: <输入>`，**不置 pending**，模型在同一回合内可改主意或重试）；`applyHandoff` 期再解析一次（防回合执行期间目录被删）
- 事实行与交接消息标注目标：`[会话已移交至 <新 id>（工作区 <目标>）]`、`[会话交接] 上一个会话（<旧 id>）移交的进度摘要（工作区已切换: <旧> → <新>）：…`；同工作区（未切换）时两者保持原样、不带工作区后缀
- 新会话落在**目标工作区**的会话目录（`resolveWorkspaceDirs` 按目标推导），首行 system 快照即目标工作区 AGENTS.md 的组装结果；`run_shell`/`read_image` 的默认目录与 `@` 引用基准都是**活闭包**（`tools.ShellConfig.Workspace`、`repl.cwdBase`），工作区一换自动跟随，工具侧零改动
- 旧会话的移交事实行由**切换前保留的旧 `*sessionStore` 指针**追加（`oldStore.append(旧 history + 事实行)`）——切完 `a.store` 已指向新工作区，用 `a.save()` 会把事实行写进新会话；守卫（`disabled/frozen/held`）与主路径是同一份 `append` 代码
- **目标不可用 ⇒ 整次交接作废**（`Handoff.Failed`/`Err`）：不切工作区、不 rotate、不产生新会话、不写移交事实行；`applyHandoff` 只追加一行 `[会话交接未成立：<原因>；本会话继续，工作区仍为 <路径>]`（进 history 也进文件——后续回合与模型据此得知交接没成、自己仍在原工作区），`repl` 打错误行后**不重置会话计时、不续跑**、回到提示符等输入：宁可停住，也不在错误的工作区里替模型继续做事
- `repl` 在交接后按 `Handoff.Workspace != OldWorkspace` **重绑 attach 注册目录**（run 目录与 sessions 同 base，否则新工作区里 `tanya attach --list` 看不到本实例、旧 run 项成僵尸）并打印 `工作区已切换: <旧> → <新>`

## 上下文管理

- 本地不设上限、不做裁剪：超出模型上下文时由 API 返回错误，直接暴露给用户（可 `/new` 开新会话；上下文攒到一定规模时用 `/next` 或 `next_session` 交接——见《会话交接》，那是模型侧主动转段，不是本地裁剪）
- 用量统计：捕获响应 usage 作为真实值；对端不返回时降级为本地粗估（CJK 1 token/字，ASCII 0.3/字符）
- tool 结果在写入 history 前已被 shell 层截断（单项头尾各 30000 字节），避免极端膨胀

## 会话

- 每次启动/`/new`/`/switch`/`/fork`/`/next` 开启新会话，id 为启动时间戳（`20060102-150405`）：`time.Now` 就地取、不做时钟注入（与 shell 执行层同一口径；文件名可用正则断言）
- workspace 目录是会话数据落点，其下固定为并列的 `sessions/`（活动会话）与 `archive/`（归档卷）：
  - `local`：workspace 目录 = `<工作区>/.tanya/`（.tanya 本身即项目隔离，不叠加 workspace-id）
  - `global`：workspace 目录 = `<data_dir>/workspaces/<workspace-id>/`（`data_dir` 默认 `~/.local/share/tanya`），workspace-id 由工作区路径派生（可读路径转义 + 8 位短哈希）
- 存储模式（CLI `--session-mode` > env `TANYA_SESSION_MODE` > 配置 `session_mode`，默认 auto）：`auto` 为「工作区存在 `.tanya/` → local，否则 global」；两侧落点由 `resolveWorkspaceDirs(cfg, 工作区) (sessions, archive)` 单点推导，`agent.New`/`SwitchWorkspace`（工作区装配）只创建 `sessions`（`archive` 由归档动作按需创建）
- 旧布局不兼容（2026-09-17）：`global_session` 配置项与 `<root>/<workspace-id>/` 目录形态已废弃，代码不含兼容读取/迁移路径，旧目录由用户自行删除
- 只读会话（`-n` / `--no-save`）：由 CLI 经 `agent.New(cfg, agent.NoSave(true))` 传入，`Config` 无对应字段，配置文件与 env 均无法开启；`ask` 单发与 REPL 通用。读路径全部保留（启动预扫描、`ListSessions`、`LoadSession` 照常，既有会话不会被截断或改写），写路径在 `sessionStore.append` 首行（`disabled`）返回 nil 被整体关闭（覆盖成功/中断/错误三条路径）；`MkdirAll(store.dir)` 在只读模式下跳过，目录缺失时 `store.refresh` 按空列表处理不报错。内存 history 照常维护（中断保留语义不变），进程退出即丢。REPL 启动时在欢迎屏下方以语义色 `Warn` 打一行 `MsgNoSaveWarn`（`REPL.noSaveWarn`，agent 为 nil 或可写时不输出），`ask` 静默；归档只读态（`frozen`）是另一维度的只读，见《会话归档与 fork》
- 落盘：`<timestamp>.jsonl`，每轮结束追加写入新消息（一行一条 Message JSON），记录完整历史（回放/审计用）；回合因中断/错误保留产出时同样落盘（含终止提示行）
- 落盘原子性：本批消息先编码进内存缓冲再单次追加写入，写入报错或短写时 `Truncate` 回滚到写入前大小，`saved` 游标与文件内容始终一致（重试不会产生重复行/半行）
- 落盘不做静默重建：**已绑定**到既有会话文件之后（写过 / `/load` / 接管 `adopt` 任一发生，`sessionStore.bound`），追加前先 `Stat` 探测，文件不存在即返回 `MsgSessionFileGone` 错误，**不带 `O_CREATE` 落盘**——文件被外部删除是数据丢失事件，必须暴露给调用方，绝不能伪装成一次成功写入（事故根因之一，见 `CHANGELOG`）。只有全新会话（`/new`、`/fork` 后的首次写入，尚未绑定）才允许创建文件
- 落盘时间戳：每条消息带 `Message.TS`（毫秒，json key `_ts`，`omitempty`），在消息创建处打点；首行 system 快照不打点（会话级事实，时刻由文件名承载）。`_` 前缀是私有键约定——只落盘、绝不外发，由 battlelab 的 `chatWireMessages` 显式清除。老会话读回为零值，见下条
- `/history` 显示时间：列表行在序号与角色间插 `15:04:05`，完整渲染的消息头追加 ` · 15:04:05`；**`TS` 零值时不显示**（不渲染占位、不把零值显示成 1970），老会话输出与改造前逐字一致。判据集中在 `historyStamp`，列表与消息头同口径
- `/history` 显示思维链（仅完整渲染）：消息头之后、正文之前输出一段思维链——列表形态不显示任何思维链标记（维持消息粒度，一条消息一行）；该段 `show_reasoning` 开关**不参与**判定（`/history` 是显式索要，与实时上屏是两件事）；rich 档走 `KindReasoning` + `reasonSep` 的 `─── 思考 ───` / `─── 思考结束 ───` 上下分隔 + 与正文同一条 markdown 管线，plain 档退化为 `KindNotice` 纯文本与自产分隔行（不走 `reasonSep`，避免 SGR 漏进无门禁通道）；历史不带时长（`Message.Duration` 是 `json:"-"`），下分隔一律无时长；正文全空（老会话）时整段不输出，与回传跳过空 reasoning item 的口径一致
- 首行持久化 system prompt 快照（`systemSaved` 标志防重复），`/load` 还原后前缀与当初逐字节一致；旧格式文件（无 system 首行）回退为载入时快照当前 AGENTS.md，且保持不补写；system 行不计入会话条数与摘要
- 会话列表扫描：`agent.New` 启动时预扫描填充缓存（只读模式不建目录，目录缺失按空处理）；`ListSessions` 按 (mtime,size) 增量刷新，仅重扫变化的文件与归档卷；每文件 `bufio` 逐行计数条数、仅解码至首条 user 消息取摘要；归档卷只读中央目录取条目与描述（见《会话归档与 fork》）
- 内存历史导出（`/export <路径>`，`Agent.ExportSession`）：会话文件被外部删除/损坏时，进程内存里的 `history` 是唯一幸存副本，本命令把它写成**与原会话文件同构的 jsonl**（首行 system 快照 + 逐条 `Message`，复用 `encodeMessages`），产物可被 `/load` 直接读回。相对路径落在当前工作区。**只读内存**：不触碰会话文件、不改 `saved`/`systemSaved` 游标、不进 history；写盘走 tmp + rename，失败不留半截文件。边界：只在进程存活期间有效（进程退出即内存消失），且不自动回填原会话文件——导出是独立产物，由用户决定如何恢复
- 会话浏览经 `/load` 无参菜单（`repl/picker.go`，stdin 非终端降级为序号输入），候选带 id、时间、条数、首条 user 摘要；`/load <id>` 直接恢复继续对话（归档条目在摘要列前标注 `[归档] `，载入为只读，见《会话归档与 fork》）；id 校验拒绝路径穿越（`/sessions` 命令已移除，浏览职责由 picker 承接）

## 会话归档与 fork

### 归档卷

- 归档把活动会话打包为标准 zip 卷，落 `<workspace>/archive/archive-<20060102-150405>.zip`；一次 `/archive` 生成一卷、**写入后不可变**（不重写、不删条目、不做「解档回活动区」），继续对话由 `/fork` 承担
- 卷内 entry 名 `<会话 id>.jsonl`，`Method: Deflate`，`Modified` 取原文件 mtime，**entry 数据为原 jsonl 逐字节**（不裁剪、不重排、不丢 reasoning/tool_calls）：内容保真要求同样覆盖归档路径（顺带对缓存无损）
- entry comment（zip per-entry comment，单行 JSON）：`{"v":1,"msgs":<条数>,"summary":"<首条 user 消息，单行化、≤200 rune>"}`，超长时缩短 summary 并置 `"trunc":true`；**硬上限 4 KiB**——Go 在 comment > 65535 字节时静默写坏中央目录（实测 65536 读回 0 字节），故 marshal 后校验、超限降级
- 卷级 comment（`zip.Writer.SetComment`）：`{"v":1,"workspace":"<工作区>","created":"<RFC3339>","sessions":<条数>}`
- 归档筛选（`agent.ArchiveOptions`）：按 id 降序后先按 `Keep`（保留最新 N 个，0 = 不限）截取，再按 `OlderThan`（文件 mtime，0 = 不限）过滤，`Exclude` 恒为当前会话，另加**空闲保护**（mtime 距今 < 5 分钟的文件跳过，防另一实例正在追加）；id 已存在于任一卷则跳过（幂等）；`DryRun` 只出报告（`/archive` 的预览阶段），不建目录、不落卷、不删源文件
- 失败语义：「元数据扫描」失败 → 跳过该文件并计入报告；「卷写入」失败 → 放弃整卷（删临时文件）且不删任何源文件并返回错误；卷先写同目录临时文件再 `rename` 落定，**之后**才删除源文件（崩溃最多留双份，列表侧按同 id 取活动去重）
- 写入前 `MkdirAll(archiveDir)`；0 候选时不建目录、不产生空卷
- 卷是标准 zip，`unzip -l/-p/-z` 可直接浏览与提取（`unzip` 打印注释时按本地码页转码，可能显示乱码，不影响数据与 tanya 自身读取）
- 不做：内容裁剪/摘要压缩、卷重写与还原落盘、自动归档/TTL 淘汰、索引文件或清单 entry、多会话打包以外的容器格式；仅用标准库 `archive/zip`，不引新依赖

### 列表与索引

- `sessionStore.refresh()` 同时扫 `sessions/*.jsonl` 与 `archive/*.zip`（只认 `.zip` 后缀，临时卷 `archive-<ts>.zip.tmp-*` 天然不匹配）；归档侧 `zip.OpenReader` **只读中央目录**，条目元数据取自 header（id、未压缩大小、`Modified`）与 comment（条数、摘要），不解压任何数据（实测 156 条含注释 0.1 ms）
- 缓存粒度由「文件」扩为「文件 + 卷」，仍以 (mtime,size) 判失效；卷不可变故每卷每进程最多解析一次
- `SessionInfo` 增加 `Archived bool`、`Size int64`（归档项为 entry 未压缩字节、活动项为文件字节）、`MetaOK bool`（comment 缺失/非法时仍列出条目，`Msgs=0`、摘要为空，picker 行按 `SessRow` 既有格式显示 `0条`）；归档项 `Path` 指所属卷路径，摘要按活动区同口径截断到 30 rune 展示（卷内 comment 仍存 ≤200 rune 原文）
- `ListSessions` 排序：活动组在前、归档组在后，组内 id 降序；同 id 同时存在于两区时只列活动项

### 只读载入与 fork

- `/load <归档 id>`：定位所属卷 → 解压该 entry 的流直接交给 `json.Decoder`（抽出 `loadFrom(io.Reader)`），**不落盘、不改卷**；zip reader 的 CRC32 校验兜底损坏（错误上抛、卷保持原样）
- 归档只读态以 `sessionStore.frozen` 表示（与 `-n` 的 `disabled` 正交，归档 id 另存 `frozenID`）：`append` 直接返回、`path()`/`id()` 为空、`Agent.SessionFile()` 为空；`Agent.ArchiveReadOnly() (id, ok)` 与 `Stats.Archived` 供 UI 显示（`/stat` 打 `会话文件: 归档只读 X（未写入）`，`agent_custom` 的 `stat` 打 `会话: 归档只读 X（未写入）`）
- 只读态**拒绝对话**：`agent.Ask` 首行返回 `ErrArchiveReadOnly`（`ask` 单发路径同样受保护），REPL 分发层在对话分支前拦截并提示 `/fork`（`:`/`：` 显式前缀同样拦截）；元命令（`/history`、`/stat`、`/model`、`/new`、`/load`、`/fork`、`/exit`）照常可用
- 与 `-n` 的差异：`-n` 允许内存内继续对话（不落盘、进程退出即丢），归档只读态不允许——归档原文件已冻结，继续对话会产生「没有落点的历史」
- `/fork` 是通用命令（不限归档只读态）：以当前上下文另开新会话——`store.rotate()` 取新 id（目标文件名被占则改用 `-2`、`-3`… 后缀）→ 清 `frozen` → `prompt.reset()` 重读 AGENTS.md（**当前**快照）→ history 原样保留、`stats.reset()` → 立即 `save()` 落一次盘，使新会话文件立刻出现在 `/load` 列表，此后按普通会话增量 append；`-n` 下允许 fork 但不落盘（提示未写入）
- fork 是分支语义、不是重命名：**原会话文件不动**（内容逐字节不变，仍是活动会话），可随时 `/load` 回切，两条分支各自独立追加；空 history 时 `append` 因 `saved >= len(msgs)` 直接返回、不建文件，故等价于 `/new`（归档卷里可能存在 0 条消息的会话，此处不能拦截，否则那类会话没有出口）
- 归档只读态是 fork 的特例：fork 同时解除只读（`frozen` 清零、切到新的活动文件）
- 载入与 fork 文案区分：`已载入会话 X（归档只读，继续对话请 /fork）`、`已 fork 为新会话 <新 id>（继承 N 条历史）`（N 由 REPL 在 fork 前取 `len(Agent.History())`）

### 启动自动归档

- 配置三键（仅配置文件，无 env）：`auto_archive`（默认 true）、`auto_archive_threshold`（默认 64）、`auto_archive_keep`（默认 16）；`auto_archive` 是唯一「默认开」的归档开关，`config.Default()` 里显式置 true，yaml 写 `auto_archive: false` 即覆盖关闭；`config.Load` 校验 `threshold >= 2` 与 `0 <= keep < threshold`，越界即启动报错（`MsgBadArchiveThreshold`/`MsgBadArchiveKeep`）
- `Agent.SuggestArchive() (ArchiveSuggestion, bool)`：`auto_archive` 关闭、`-n`（`store.disabled`）、或活跃会话数 < 阈值时返回 false；否则用 `store.list()`（活动组在前、组内 id 降序）算出 `Threshold/Keep/Active/Candidates/Bytes`——候选计算与 `archive()` 同序镜像：活动会话按 id 降序先占满 `Keep` 个保留名额，余下的再剔除当前会话后计数（对应 `Exclude` 在 Keep 截断之后过滤），故提示的 `Candidates/Bytes` 与实际归档严格一致；`Keep=0` 即除当前会话外全部入选
- REPL 在欢迎屏之后、进循环之前调 `autoArchivePrompt()`：门禁与 `/archive` 同一判据 `archiveInteractive()`（rich 输出 + `r.raw` + `r.prof.TTY`），纯文本模式（`-p`/ask 的 plain 档）、stdout 非终端（管道/重定向）、无控制终端（`/dev/tty` 打不开 → readline 降级档）一律静默返回，管道场景既不污染 stdout 也不阻塞；随后取建议——`auto_archive` 关闭、`-n`（`store.disabled`）、活跃会话数 < 阈值任一成立即静默返回，命中才进共用流程
- 两条入口共用一条线路 `REPL.archiveFlow(opt, noneArg)`（`repl/archive_flow.go`）：先 `DryRun` 取 `ArchiveReport` → 0 命中按口径给 none 文案 + 跳过/失败行 → 出预览 → `readConfirm` 读一行 → `y`/`yes` 去 `DryRun` 真跑并出报告，其它（含空行、EOF）打 `MsgArchiveCancel`；预览文案 `当前活跃会话 A 个；将归档 C 个（约 X[，保留最近 K 个]）。`，其中 `A` = `ArchiveReport.Active`（操作前活跃会话总数，`archive()` 在 Keep 截断前记下未归档会话数）、`K` 段仅 `Keep > 0` 时出现（时长窗口口径无保留数概念）
- 自动归档传 `agent.ArchiveOptions{Keep: auto_archive_keep}`、`/archive` 无参传同一个 `Keep`（`Agent.AutoArchiveKeep()`），故两者除触发条件（`auto_archive` + 阈值）外行为完全一致；确认读与 `/archive` 同走 `readConfirm`（readline + `SetHistoryFilter` 全拒），启动期不再另开 `/dev/tty` 直读
- 归档执行复用 `ArchiveSessions(ArchiveOptions{Keep|OlderThan, Exclude: 当前会话})`（一卷落定、删源文件），报告经 `formatArchiveReport` 输出，两条入口同一格式
- `n` 不做「不再询问」记忆，下次启动仍会问；关闭启动询问设 `auto_archive: false`（说明落在 README 与配置注释，不再在跳过文案里回显）

## 会话交接

`next_session`（模型）与 `/next`（用户）是同一条线路的两个入口：把当前会话的进度压成一份**现写的摘要**交给新会话，旧会话就此结束。与 `/fork` 的分工是「摘要继承 vs 全量继承」——fork 是分支（旧会话保留、可回切），交接是转段（旧会话终止、不再追加内容）。

- 三入口与续跑规则：模型自调 `next_session{summary, continue, workspace}`（`continue` 默认 true = 交接后自动继续一轮、false = 停在提示符；`workspace` 把新会话开到另一个工作区）、`/next` 无参（模型现写摘要，交接后等用户）、`/next <指令>`（摘要轮 + 指令作为新会话第一条 user 输入并立即执行）。命令路径忽略 `continue`；**命令路径不带工作区参数**——跨项目时用户在对话里说清目标，由模型自己传 `workspace`
- 收尾形态：旧会话原文件除追加一行 `[会话已移交至 <新 id>]` 外逐字节不动（append-only 不变量在交接路径上同样成立）；新会话首行 system 快照为当前值、第一条消息是交接摘要（`[会话交接] 上一个会话（<旧 id>）移交的进度摘要：…`），故会话列表摘要与 `/load` 回看都自解释
- 表现层：REPL 在回合后拉取 `TakeHandoff`，打印旧会话收尾三行（复用 `farewellText`，会话 id/时长/用量/落盘文件）+ `已移交新会话 X（交接 N 行）`（**不重放摘要正文**，摘要本身在新旧两边的 history 里都能查），随后重置 `REPL.started` 并补一个回合分隔线，再按续跑规则决定是否发起下一轮
- 跨工作区：`next_session{workspace}` 把新会话开到目标工作区（新会话落点与 system 快照取目标、`run_shell`/`read_image` 默认目录与 `@` 基准随过去、`repl` 重绑 attach 注册目录、收尾块打印 `工作区已切换: <旧> → <新>`）；目标不可用时**整次交接作废**、本会话照旧继续并落一行未成立事实行，表现层报错后停住等输入（详见《next_session》）
- 边界：摘要空/超限、同回合二次调用报错且首次生效；目标工作区非法（工具期）与不可用（回合出口期）的处理分见上；回合中断/报错丢弃 pending；归档只读态拒绝对话故模型不可达、`/next` 直接拒绝；`-n` 允许（内存内交接，收尾块显示未写入）；连续交接不做次数限制（模型显式行为，不做无人值守自动移交）
- **上下文交接提醒**（`handoff_hint_tokens`，`config` 顶层字段、仅 yaml、默认 196000、`0` = 关闭）：交互前台只做**提醒**、不做强制——阈值判定与提示注入都在 `repl`，`agent` 不感知阈值（实现是 `repl.HandoffHint` 钩子，见 `docs/handoff-hint.md`）。**口径**：`contextUsed(st) = max(st.ContextTokens, st.Est)`（`repl/handoffhint.go`）——实报是最近一次请求的 prompt tokens（不含上一轮新增输出、偏小），`Est` 是整条 history 的本地估算（含 system，不含 tools schema），取大者更早提醒；判据与提示文案显示同源，避免「提示说 180K、`/stat` 显示 150K」打架（`/stat` 与提示符仍走各自既有口径）。**触发点**：`BeforeRequest` 钩子（每次请求发出前、`EventRequestStart` 之后、构造请求之前）——达到即 `agent.AppendNotice` 追加一条 user 事实行，**本轮请求就带提示**（落在用户输入之后；工具轮内达阈则落在 tool 结果之后），不额外发请求、不自动补轮；`/next` 命令轮由 `REPL.runPrompt` 入口 `hint.suppress()` 把本会话的提醒标成已用而抑制（交接成立时 `SessionEvent` 复位）；交接后的续跑轮**不抑制**——那一轮可能是任意长的工具回合，整轮静默会把达阈提醒一起吞掉（2026-12-03 修正）。**去重**：每会话只提醒一次（钩子的 `done`），会话边界（`SessionEvent`：`/new`、`/load`、`/switch`、`/fork`、接管、交接）自动重新武装——REPL 侧不再有显式复位调用。**表现层**：屏幕提示行由钩子经**本回合的事件通道**投给 REPL 渲染（不在钩子里直接写 stdout：钩子在 agent 的回合 goroutine、心跳状态行在 REPL goroutine），渲染时先收掉 `» 等待响应` 心跳、写完再接上；`plain` 面属命令反馈、照常可见，用户据此知道模型为何开始收尾。**边界**：只提醒、不拦请求、无第二档/强制/停止/`hops` 诊断（主导权在用户）；`ask` 单发不经 `repl` 回合（钩子未绑通道）故不参与；归档只读态不可对话、天然不触发；注入是 append-only（system 快照与 history 前缀不动，prompt cache 不受影响）；`-n` 下注入内存生效、不落盘；中断/报错回滚只回滚内存，已落盘的事实行会留在会话文件里
- 不做：旧会话裁剪/改写、自动归档旧会话（单会话小卷归 `/archive` 管）、前几轮历史揉成摘要的本地压缩、按 token 阈值自动移交、摘要的二次模型加工、新配置键

## 接管运行中的实例

`tanya attach`（被接管方）与 `tanya attach` 的新进程（接管方）之间的一次交接：**接管方成为该会话的唯一后续写者，被接管方平滑退出**。与 `/next` 的区别是「全量接管 vs 摘要转段」——接管不生成摘要、续写**同一个**会话文件与 id。机制与取舍全量记于 `docs/attach.md`，此处只留行为要点。

- **发现域限当前工作区**：run 目录与 sessions/archive 同 base（`local`/`auto` → `<ws>/.tanya/run`、`global` → `$DataDir/workspaces/<id>/run`；`-n` 不建不注册），每实例 `<pid>.json`（展示快照：`state` idle/busy/readonly、`title` = 会话首条 user 消息摘要、`turn_started`、`session`、`tty` 等）+ `<pid>.sock`（AF_UNIX，0600；目录 0700）。刷新点＝启动／进入回合／离开回合／会话变化／`/switch` 重绑／退出删除；**回合执行期间零写入**（等待方按 `turn_started` 本地折算耗时）
- **协议**（一条连接、JSON 流）：`hello{magic,v}` → `takeover{force}` → `result{ok,…}`。无 token（鉴权靠文件系统权限）、无 `wait`、无进度心跳、无 `status` 命令；等待语义＝要么一直等、要么 `force`；取消＝关连接；陈旧项只跳过不删、无 kill
- **交接顺序是不变量**：`AppendNotice("[会话已由另一进程接管]")` → `FreezeSession()` → 应答。应答即承诺已停写，故接管方不等对方退出；对端断开或写出失败则追加 `[接管未成立]`、解冻、丢弃挂起并继续运行（会话零改写）
- **被接管方状态机**：忙+`force` 注入 `EventInterrupt` 取消回合、忙+非 `force` 静默挂起（回合自然结束后交接）、空闲注入 `EventTakeover`（`Readline` 返回 `ErrTakeover`）；交接点关闭控制服务（删 socket/注册项）→ 退出收尾块 + `已交由另一进程接管本次会话` → 退出码 0
- **接管方**：`--list` 列实例、`--pid` 指定（无参要求同工作区唯一，多个报错列候选、绝不自动选）→ 握手 + 接管（等待期每 5s 重读注册项刷新进度、`^C` 取消）→ 校验（`api_protocol` 一致、`file` 非空）→ `agent.AdoptSession` 采纳既存会话（目录随之、首行 system 快照不改写）+ 继承 model/effort → 启动块报告一行；接管后的进程照常注册，支持链式接管
- **平台**：传输用标准库 `net` 的 `unix`（三平台一份实现，Windows 10.0.17063+；不可用则打一行提示并禁用，不做 TCP 回退）；注入靠读路径既有周期回环（posix `VMIN=0/VTIME=1` 的 100ms `errIdle`、Windows 控制台 5ms 轮询 + 1s 上限），**无需自管道**；`readline.Poster` 是可选接口，管道设备不实现 → 非 TTY 实例不注册

## 系统提示与缓存友好

- 组装规则：**基座**（`main` 组装：内置默认提示词原文 `system_prompt.md` + 空行 + 环境段；`//go:embed` 编译期嵌入，构造时经 `agent.WithSystemPrompt` 注入）+ 全局 `~/.config/tanya/AGENTS.md`（存在时）+ 工作区 `./AGENTS.md`（存在时）。各 AGENTS 段以 `# 全局说明`/`# 项目说明` 标题分隔，文件缺失/空白跳过，分隔空行仅在前段非空时补（空基座下首段直接起步、不留前导空行，仅库用法可达）。`agent` 不再内置文本，配置项 `system_prompt` 早已移除，故内容仍不可配、改后需重新编译
- 内置提示词内容（2026-10-21 补护栏）：除角色与工作习惯外，含三条操作纪律——`.tanya/` 的用途说明（`sessions/`/`archive/`/`run/` 各存什么，陈述事实而非禁令）、破坏性操作单独一步执行并检查回显、路径用途不明时先查看再动手。起因是 `.tanya/` 被误认作实验脚手架而遭递归删除的事故；护栏治诱因、不治损失（损失侧由「落盘不做静默重建」与 `/export` 兜住），内容由 `main_test.go` 的 `TestSystemPromptHasDestructiveOpGuard` 守护。**2026-11-27 精简（10 行 → 8 行）**：删掉与 `run_shell` 工具描述重复的两处——「通过 run_shell 读文件/执行命令/改代码」与「文件操作优先通过 run_shell 执行」（工具描述结尾已写「读文件、搜索、文本处理等系统操作都用它」），以及「操作文件时明确显示路径」（工具块本就显示命令与 cwd）；首行的「（兼容 Pi/opencode）」与「通过工具完成用户交给的任务」同轮删除（历史来源注记 + 目标复述，不改行为）；文案取舍不写进测试、也不为文案取舍加「不含某句」的断言（一次性决定不固化成枷锁）
- 职责边界：**环境段归 `main`**（`main.systemBase` 拼「提示词 + 环境段」一次注入），`agent` 侧**无任何 env 概念**——agent 只管在注入基座后追加两层 AGENTS.md 并冻结快照，与其「通用 agent 核心」定位一致（不感知 shell、工作区）。环境段详见《系统提示头部》
- 快照机制：注入文本在 `promptBuilder` 构造期归一化（`\r\n`→`\n`、去尾部换行），保证注入字节确定；**快照为空则不写 system 行**（与 `loadFrom` 的「首行 system 且非空才算快照」对称，空提示词的库用法不会在文件里留下空快照行，载入时按当前配置重建）——`/new` 与 `/load` 时刻读取 AGENTS.md 组装快照；会话进行中零文件 IO，快照冻结；旧格式会话（system 首行含历史环境段）原样保留并标记，`/load` 时提示 `/new`
- 缓存收益：history 全程 append-only，system 在本进程内逐字节恒定，同一会话内请求前缀不变，prompt cache 逐轮全量命中；`/new` 时 AGENTS.md 未变则 system 前缀跨会话命中。env 段自 2026-09-14 起在装配期定格、2026-09-24 起随基座并入 `main` 注入（此前的 `WORKSPACE` 行是 system 内唯一会自行变化的输入，已随 2026-09-14 收口删除）；`/switch` 换工作区时工具描述随新工作区重建，而 system 不再变化（env 段已不含工作区事实，见《系统提示头部》）
- **不变性的性质与范围**（2026-09-21 补）：本条目的「逐字节不变」是为命中 provider 前缀缓存服务的**优化手段**，不是功能红线，其保证范围限定为「同一二进制 + 会话首行快照未被改写」——同一进程内的多轮交互、以及重新打开刚写过、首行快照原样还原的旧会话（`/load`，provider 侧缓存未过期，实测 TTL ≥ 600s），前缀都仍逐字节相同、照常命中；`/new` 时 AGENTS.md 未变亦跨会话命中。**跨版本不在保证范围内**：二进制更新后默认系统提示词、工具清单或 env 段任一变化，`/load` 旧会话首轮 system 就与当初不同，这是被允许的，代价只是该会话首轮 cache miss（会话照常读写、`/fork` 不受影响，落盘快照不被改写）。要守住的是**进程内**稳定性（同一进程内不因请求期输入改变前缀），而非跨版本的字节相同。**开发期改动（改文案 / 加 key / 升级二进制）不在缓存不变性的讨论范围内**：它对运行中的进程无影响，新版本处理旧会话最多首轮 miss 一次、随即重新命中，无实质代价，也不构成设计取舍依据；battlelab 的 `docs/cache-probe.md` 的台阶只用于评估**运行期**易变输入（如曾每轮重探的 env 段）该不该进前缀
- 缓存命中捕获（DeepSeek `prompt_cache_hit_tokens` / OpenAI `prompt_tokens_details.cached_tokens`）经 `Agent.Stats()` 的累计字段供提示符占位符显示
- 缓存机制的实测结论（64-token 块粒度、tools 段在序列化尾部的代价台阶、各后端写入延迟差异）见 battlelab 的 `docs/cache-probe.md`

## REPL

用户可见文案统一为常量：`texts/texts.go`（UI/命令输出/选择器/工具视图/状态行）与 battlelab 的 `agent/messages.go`（错误/ToolResult 文本），调用一律引用常量（经 `streams` 写出，见下），换行由调用处的格式串控制；退出文案曾统一为 `MsgBye`（「再见」），2026-09-16 起由收尾块取代并删除该常量，见《退出与切换收尾》。工具描述与系统提示不在此列（模型侧文案，翻译需评估 prompt 影响）。

欢迎屏由 `texts` 的 logo 常量 + `texts.Welcome(version, buildTime)` 组装：logo ASCII 图 + 一行 `输入 /help 查看命令   tanya <版本>（构建于 <时间>）`；`repl.Version`/`repl.BuildTime` 由 `main` 注入（`make build` 经 ldflags 写 `main.version`（git describe）与 `main.buildTime`（date），直接 `go build` 为 `dev`/空，空时不渲染构建时间）。`-v` 与欢迎屏共用同一 version 源。

### 输出流与 Kind

输出收敛到 `repl/streams.go`：`streams{out, err}` 是两条独立互斥流，`output` = writer + `sync.Mutex` + 可见集（`visSet`，按 `Kind` 门禁，当前恒为全开，rich/plain 三档在阶段 4 引入）+ 测试钩子 `guard`。`output.Write` 是无门禁通道（raw 期自绘：Editor 提示符/回显、picker），`emit`/`atomic` 是带门禁与 `guard` 的常规通道；`atomic` 回调内只允许写参数 `w`（自锁约束）。每次写入都携带 `Kind`（`repl/flow.go`：Content/Reasoning/ToolBlock/ToolStatus/Notice/Decor/Error/Status）。

流分配：**stdout** 承载 assistant 正文、工具块与状态行、命令反馈、回放、欢迎屏、回合分隔线、状态行心跳与输入期回显；**stderr** 承载错误与诊断——`MsgErrLineFmt` 类、`MsgThemeBad`、`MsgInvalidIndex`、`MsgModelsFail`、`MsgInterruptKept`/`MsgInterruptBare`，以及 `main` 的启动/配置/agent 构造错误（`streams.Fail`）。两 fd 均无缓冲，同一 tty 下写序即调用序，故交互观感与收敛前逐字节一致（阶段 1 以 pty 对比前一提交的二进制验证）；stdout 被重定向时错误与诊断分流到终端，stdout 保持可解析。

`Kind` 不导出包外、不进 `agent.Event`；`main` 侧只用语义化出口 `streams.Print`/`Content`/`End`/`Fail`。

输出模式三档由 `outMode` 决定（`repl.ParseMode(plain, verbose)`，仅 CLI `-p`/`--plain` 与 `--verbose` 可设，env 与 config 不参与；`ask` 单发分支再套 `repl.SingleShot` 把 rich 降到 plain+verbose，显式 `-p` 更窄时保持不动）：**rich**（默认，全开）、**plain**（`out.vis` = Content/Notice，其余屏蔽；stderr 不参与屏蔽）、**plain+verbose**（再加 ToolBlock/ToolStatus）。plain 的六条语义：① `Colors=LevelNone`（main 在 profile 计算后强制）；② 不发状态行与心跳（`toolView.statusOn()` 同时查 TTY 与可见集，是查询不是快照，`KindStatus` 仅 rich 放行）；③ 无光标控制（工具块一律 `RenderToolEndAppend`：不重复标题，只补正文块与状态行）；④ 关 markdown（`flow.mdEnabled` 并入 `st.decor()`）；⑤ 屏蔽 Decor（含首行空行与回合分隔线）与工具类；⑥ stdout 只留正文与命令反馈，错误与诊断走 stderr。工具块被屏蔽时**不得**置 `justEnded`，否则下一条正文前会留下孤立空行（`toolView.Handle` 的 ToolEnd 分支按 `allows(KindToolBlock)` 决定是否置位）。`streams.End()` 负责收尾换行：rich 沿用无条件补换行（零行为变更），plain 只在缺少行尾换行时补，保证 stdout 严格等于答案。

**动态文本一律走内容通道**（2026-09-20）：外部内容（模型输出、用户输入、工具参数、服务端模型名、错误信息）落屏前清洗控制序列——`output.emitText`（`term.Sanitize`，保留换行与制表符）、`term.OneLine`（必须单行的展示，如 picker 摘要与补全候选）、`errLine`/`errLineText`（错误行）；`emit` 只承载自生成样式文本，因此**不做** emit 级全局 `Strip`（会一并抹掉自产 SGR）。覆盖点：plain 实时正文（`flow.writeContent` 的非 markdown 分支）、`ask` 单发（清洗下沉在 `toolView.Handle` 的 EventContent 分支——该旁路不经 turn 与 markdown 管线，REPL 模式该事件被 turn 拦截不达此处，故下沉即边界设防；结构类事件原样通过，其文本由 toolView 自产的 Frame/Strip 收敛）、`/history` 全量视图（user/其他正文、`→ 工具 参数` 行、非 markdown 下的 assistant 正文）、`/model` 列表与当前模型回显、`/model` 补全候选（`completer.models()` 缓存装载处统一 `OneLine`，候选 Display/ghost 建议/Enter 后 Insert 三处落屏共用此缓存）、`/stat` 与 `MsgModelsFail`、全部 `MsgErrLineFmt` 错误行（repl 内统一动词 `REPL.failErr`/`failText` 与 `errLine`/`errLineText`，main 入口经 `streams.FailErr` 同源清洗——含 ask 失败行，其错误可内嵌服务端返回体）；工具块正文/标题/状态行与 markdown 正文/代码块此前已分别经 `Frame`/`Strip`/`cleanLine` 收敛。流式增量清洗的边界：一条 ESC 序列被 delta 切成两半时，前半丢弃、后半作为字面文本上屏——不驱动终端、文本不丢，接受该降级（不引入跨 chunk pending）。

### markdown 表格（2026-09-20）

模型输出的 GFM 表格在 TTY + rich 档下渲染为带外框的表格（`ir.Table` + `Renderer.table`，`┌┬┐├┼┤└┴┘─│` + `TableHead`/`TableBorder` 两色）。REPL 不做回退重绘，故列宽只能前瞻定死：**表头候选行 + GFM 分隔行 + 首数据行三行**定列数与列宽（逐列 `max(表头, 首行)` 的可见宽度），随后逐行出块，收尾补下框；候选行在下一行不匹配分隔行时回退为普通段落，普通正文零延迟。对齐取分隔行的 `:--`/`--:`/`:-:`。已决取舍：**列宽不封顶、超宽单元格不截断**（内容优先，该行边线错位）；终端宽度只用于在松边距撑破时切紧边距（`MarkdownBuf.SetWidth`，由 `flow`/`mdBlocks` 注入 `r.view.width()`）。非 TTY、plain 档与无色 TTY 的边界（后者去色不去框线）见 `docs/render-pipeline.md` §10《表格》。

### 退出与切换收尾（repl/farewell.go，2026-09-16）

该块共两处出口：**退出**（下段）与 **`/switch` 成功切换工作区**（`repl.go` 的 `handleSwitch`：切换前先 `r.farewellData()` 抓旧会话快照，切换成功后才 `emit` 同一 `farewellText` 块，随后打印切换报告并把 `REPL.started` 重置为切换时刻；切换失败不打印收尾块，故「失败时原工作区与会话不动」的口径不变）。

退出收敛到唯一入口 `REPL.quit()`（`farewell()` + 返回 nil）：`Run` 的 `io.EOF` 分支（Ctrl-D 与终端挂断）、`readline.ErrExited` 分支（外部关闭信号唤醒，2026-09-17 与此前三条并轨）、`isExitLine` 分支（`exit`/`quit`）与 `handleCommand` 返回真之后的 `/exit`/`/quit`——来源不同、路径与表现一致（同一 farewell、同一条返回）。`handleCommand` 自身不再写字节、只返回退出信号（此前命令面自打文案，与 EOF 面重复一份），`Run` 拿到信号后统一收尾。进程退出码由 `main` 取 `ctty.ExitStatus()`（关闭信号触发为 `128+signum`，其余为 0）；`ask` 单发同源：取消源统一为 `repl.InterruptContext()`，内部订阅 `ctty.Interrupted()`（不再自持 `signal.Notify(os.Interrupt)` + `signal.Stop`），故 `^C` 与 SIGTERM/SIGHUP 取消在跑请求走同一条 `context` 取消路径（`run_shell` 的杀组 + termios 复原由既有 ctx 语义承担，agent 侧零改动）。

输出为单个 `KindDecor` 块、三行，文本由纯函数 `farewellText(farewellInfo)` 生成（`farewellInfo` 是**会话让位瞬间**的快照——退出时是退出瞬间，`/switch` 时是切换前——含会话 id、时长、`Agent.Stats()`、落盘文件、只读标志；`/switch` 后旧 store 已被替换，故快照必须在 `SwitchWorkspace` 之前取，否则 `SessionID()`/`SessionFile()` 已指向新会话）：

- **会话行**：`会话 <id> · 时长 <dur> · 消息 <n> 条`；id 取 `Agent.SessionID()`（会话文件名去 `.jsonl`），只读模式无 id 时该段省略，退化为 `时长 … · 消息 … 条`
- **用量行**：`用量 <总量>（<prompt>/+<completion>）`（如 `用量 45.2k（40.1k/+5.1k）`，与状态行同一 `usagePair` 口径），有累计缓存数据时追加 `· 缓存 <命中率>`——分别复用 `totalsText`/`cacheRateTotalText`（与 `/stat`、提示符占位符同源同公式）；无 usage 显示 `无（未收到 API usage）`
- **文件行**：`会话文件 <homePath>`（只做 home → `~` 前缀替换、**不缩写中间目录**，路径需可直接拿去 `/load` 或查看文件；提示符用的 `shortPath` 会缩写中间目录，不适用于此），仅当 `Agent.SessionFile()` 非空（可写且文件确实存在）时打印；不落盘模式（`-n`，`store.disabled`）打印 `会话文件 未写入（不落盘模式）`；归档只读态（`store.frozen`）`SessionFile()` 亦为空而 `NoSave()` 为 false，**文件行整体省略**、会话行同退化（`load` 归档时 `store.file` 被清空，`SessionID()` 返回空串，实测口径，2026-10-08 review 修正——此前文档误写为打印「未写入」）；本次未产生对话（`sessionStore.append` 在 history 为空时直接返回、不建文件）亦整行省略

口径与门禁：时长在 `Run` 入口由 `REPL.started` 置位、退出时 `time.Since`（含提示符前的 idle 时间；`/new`/`/load` 不重置，`/switch` 成功后重置为切换时刻，故第二次切换与随后的退出时长都只算当前这段会话），格式化复用 `turnDuration`；`KindDecor` 仅 rich 可见，故 `-p` 与 `-p --verbose` 下退出**完全静默**（此前 plain 面会打「再见」；`MsgBye` 随本次改版删除）；`ask` 单发不经过 `Run`，stdout 契约不变。agent 侧新增只读访问器 `SessionID()`/`SessionFile()`，`store.disabled` 或归档只读态时均返回空串（后者另做 `os.Stat` 存在性判定）；`SessionFile` 与 `/stat` 的「会话文件」（`Stats().Session`，是**预定落点**、只读模式下也非空）刻意不同口径——`/stat` 报落点，退出报已落盘实体。

### 多模态输入：`@` 引用与 `read_image`（`repl/ref.go`，2026-10-10 简化）

对话行内的 `@<路径>` 是**文件引用**，不是附件：tanya 只做**存在性检查**与回显，**不读内容、不嗅探格式、不校验大小、不进请求**（历史与请求体都是纯文本）。只认**行首或空白后的 `@`**（`a@b.com` 不触发）、多张按序，路径 token 的边界按**最长存在路径**确定（逐词回退取第一个 `os.Stat` 为常规文件的前缀，取不到则回退到第一个空白）；**文本保留 `@` 原样**（历史 append-only，前缀一旦写入即固定，不影响缓存不变性）。**解析不成功**（路径不存在/非常规文件/目录）→ **静默按普通文本**、不报错；**解析成功** → 打一行 `[引用 <名> <大小>]`（`KindDecor`，plain 档不显示），报的是**原始文件属性**，与模型读图后的实际发送量无关（避免新旧两套数字）。来源只支持本地文件：`~` 与相对路径按**当前工作区**解析（`RefOptions.Workspace`，与 `/switch` 同基准），**不限扩展名**——`@src/main.go` 同样是合法引用（读它交给模型的 `run_shell`）。`@` 触发路径补全（`completer.refQuery`/`refCandidates`）：扫**行尾活跃 token**（与 `refTokens` 同入口规则：行首或空白后的 `@`；非引号 token 可**跨空格**延伸到行尾——这正是含空格名的补全依据；未闭合的引号整段含空格都算 token），故整行只有一个 `@…` 时也照样补全；候选 = 目录（尾 `/`，可下钻）+ **任意常规文件**（`refDirEntry`：常规文件、或指向常规文件的符号链接），基准段解析复用 `/switch` 的 `candidateBase`，但名称白名单比 `/switch` 宽——只拒控制符与**首字符为引号**的名字（`refSafeName`），**保留空格**；候选 path 原样拼接插入（`@my file.png`），与手打同一形态，**不引入引号也不引入转义**；引号 token（用户已手打 `@"`）的 Tab 把整行统一补成非引号形态，且该形态不给 ghost（ghost 只能往行尾追加、去不掉已输入的引号）。**图像进模型只有一条通道：标准工具 `read_image`**（见下段）——用户 `@` 一张图后模型看到路径会自行调用它（实测 8/8 触发：跨 `auto-flash` 与 `glm-5.3-flash`，跨「描述一下 / 帮我看看 / 好看吗 / 多大 / 裸 `@路径`」五种措辞），故**不需要**任何提示词或随行附加，reasoning 与 token 都更省（实测与取证的记录见 `docs/multimodal.md`《简化（2026-10-10）》）。

**模型主动读图（P4，2026-10-09）**：工具 `read_image`（`tools/image`）让模型自己取图——参数 `path`（必填，`~`/相对当前工作区，与 `run_shell` 同口径；范围不限）、`detail`（可选，覆盖配置 `image_detail`，非法值报错）与 `region`（可选 `{x,y,width,height}` **区域读取**：坐标为原图像素、左上原点，与返回文本的宽高同坐标系；仅 PNG/JPEG（GIF 截帧、WebP 无标准库解码器，请求即报错）；带 EXIF 方向的 JPEG 先按 8 种映射归一化再裁剪——输出重编码后无 EXIF，不归一就会错向；越界裁剪到与图像的交集、交集为空报错并附原图尺寸；裁剪结果超过目标长边才降采样，区域 ≤ 512/1300 时不缩放返回（PNG 无损/JPEG q85 重编码），即「分块读超大图保细节」的机制；`image_resize: false` 只关缩放不关裁剪），单次一张；校验与用户附图同口径（`os.Stat` 常规文件、`image_max_bytes`、内容嗅探限 JPEG/PNG/GIF/WebP；`image_max_bytes` 只约束输入文件，region 的裁剪输出为子区域重编码、不复核），随后按 `image_resize`/`detail` 预缩放，结果文本为 `已读取 <名>（<宽>×<高>，<大小>）`（尺寸未知时回落「尺寸未知」），区域读取为 `已读取 <名> 的区域（原图 W×H，区域 (x,y) w×h，输出 w×h，<大小>）`，整图路径实际发生降采样时追加「需要细节可用 region 分块读取」提示；`ImageDimensions` 对 Orientation≥5 的 JPEG 交换宽高（**显示尺寸**口径），整图与区域的坐标系一致（token 估算用像素积，不受交换影响）。**机制**：chat 协议的 `role: tool` 消息**不能带图**（官方只允许 user/developer 消息与 responses 线的 `function_call_output`），故不走"工具消息带图"，而是 `ToolResult.Images` 由 `agent` 的回合循环在本轮**全部 tool 消息之后**追加一条 user 图像消息（并行工具调用时聚合为一条，避免 user 消息打断 `tool_calls → tool` 的相邻性；`MsgToolImageNoteFmt` 仅含工具名与文件名、不内联 base64）——两协议一致，不依赖 responses 专有形态。`repl` 的工具块通用渲染在结果后追加 `[图 <名> <大小>]` 占位（复用 `imagesText`，无需新视图包）；`agent` 侧不引入任何具体工具。嗅探/尺寸/缩放/EXIF 探测实现落 `agent/image_data.go`（`agent` 零内部依赖、只用标准库；`tools` 不能依赖 `repl`），`repl` 侧只消费结果的 `Images`（占位行）。配置**不新增键**（复用 `image_max_bytes`/`image_resize`/`image_detail`）。

### 输入分发

输入按前缀分发（`repl/dispatch.go`），判定顺序固定：`exit`/`quit`（首 token 命中即内建退出，等价 `/exit`）→ 已知斜杠命令（`slashCommands` 白名单匹配首 token，故 `/load x` 命中、`/usr/bin/ls` 不命中）→ `:` 或全角 `：` 开头（剥离前缀与空白作为提问，空内容提示 `MsgDialogueEmpty` 不算回合、不打印回合分隔线）→ 其余整行直接作为提问与 AI 对话，与 `:` 前缀写法等价。白名单未命中的 `/` 开头输入（如 `/usr/bin/ls`）不作命令处理，直接作为对话内容。

### 直通 shell 执行面（归档）

原「其余输入在本目录直通执行 shell 命令」执行面已归档（2026-09）：体感作用有限——agent 侧已有 `run_shell` 工具，直通面与之重复且绕过上下文/契约。末态完整实现见 commit 60bc02e：执行四件套 `runShellLine`/`suppressInterrupt`/`waitShellCmd`/`reportShellExit`、cd 拦截切面 `repl/localcmd.go`（`tryLocalCommand` 单入口 + `dirChangeCommands` 表）、常量 `MsgShellExitCode`/`MsgShellSuspended`/`MsgKillFailFmt`/`MsgCdBlocked`、`agent.NewShellCmd`/`ProcessStopped` 导出包装。恢复步骤：自 60bc02e 取回上述文件与常量 → `Run()` 末分支 `r.ask(line)` 改回 `r.runShellLine(line)`。归档后进程 cwd 恒为启动目录（全程不 `os.Chdir`）；`run_shell` 默认在**当前工作区**执行（启动时即启动目录，`/switch` 后随工作区变），另可用 `cwd` 参数为单次命令指定目录（设 `cmd.Dir`，进程 cwd 不变）。

### 斜杠命令

`/help` `/new` `/switch` `/load` `/archive` `/fork` `/next` `/stat` `/history` `/model` `/think` `/reasoning` `/theme` `/exit`（`/quit` 等价）：

白名单（`slashCommands`，同时驱动 Tab 补全）即分发契约：`Run` 先用 `isSlashCommand` 过滤，未命中的 `/` 开头输入按对话内容处理，因此 `handleCommand` 的 switch 不再有 `default` 分支（原先的 `MsgUnknownCmd` 不可达，已删）。白名单与 case 必须一一对应，`TestSlashCommandsAllHandled` 覆盖该不变量（`/load` 走 stdin 交互路径，单独测试）。

- `/archive [n|<dur>]` 把历史会话打包成归档卷：纯数字 `n` 为保留的最近会话数（`0` = 除当前会话外全部），`<dur>` 形如 `7d`/`12h`，仅接受单段单单位（`d`/`h`/`m`/`s`）按未活动时长筛选，无参取 `auto_archive_keep`；恒排除当前会话；只在完整交互环境（rich 输出 + `r.raw` + `r.prof.TTY`）启用，`-p`/ask/管道/非终端只提示 `MsgArchiveOnlyTTY`；与启动自动归档共用 `archiveFlow`（预览含活跃会话总数、`Y/n` 确认读走 `readConfirm`（空行默认归档，`^D` 无内容视为取消） 且挂 `SetHistoryFilter` 全拒、答案不进输入历史）；只做无损压缩，之后可用 `/load` 只读载入（见《会话归档与 fork》）
- `/fork` 以当前上下文另开新会话：把现有 history 作为新会话起点并立即落盘（新 id、当前 system 快照、继承历史、报继承条数），原会话文件保持原样、可 `/load` 回切；归档只读态用它解除只读
- `/next [指令]` 交接上下文并开启新会话：无参时 REPL 先发一轮引导 ask（`agent.MsgHandoffPrompt`）请模型调 `next_session` 写摘要，交接后停在新会话等输入；带指令时把指令作为新会话的**第一条 user 输入**并立即跑一轮（即摘要轮之后紧接一轮，新会话 history = 交接摘要 + 指令两条相邻 user，不合并）。**命令路径一律忽略工具的 `continue`**：续跑与否只由命令参数决定（`REPL.nextPending`/`nextInput` 记录本轮来自命令），模型没调用工具时提示 `未生成交接摘要` 并丢弃指令；归档只读态拒绝（提示先 `/fork`）；`-n` 下交接照常但收尾块显示未写入
- `/switch <目录>` 切换工作区并**放弃当前会话**（不 fork、不询问，旧会话文件保持原样，append-only 不删不裁）：**先收尾再切换**——`handleSwitch` 在调用 `SwitchWorkspace` 前抓 `r.farewellData()` 快照，切换成功后才打印退出同款的三行收尾块（会话 id · 时长 · 消息条数、用量与缓存、旧会话落盘文件路径；不落盘模式（`-n`）文件行打「未写入（不落盘模式）」，归档只读态则无 id、文件行省略（见《退出与切换收尾》）），再打印 `已切换工作区：<旧> → <新>` 与 `新会话目录: <新落点>`（该行取切换**后**的 `SessionDir()`，措辞点明是**新**会话目录以免误读成旧会话落点），最后把 `REPL.started` 重置为切换时刻；失败路径（含目标等于当前工作区）不打印任何收尾块，只有错误。`Agent.SwitchWorkspace` 先把目标解析为绝对路径（`~`/`~/x` 展开家目录、相对路径按**当前**工作区合成、`os.Stat` 必须是已存在目录；空参数与非目录报错），再按新目录重建派生态——system 提示（重读 `<新工作区>/AGENTS.md`）与会话存储（`resolveWorkspaceDirs(cfg, 新目录)`，`auto` 依新目录的 `.tanya/` 判定 local/global）；注入的工具**不重建**：`run_shell` 的默认目录经 `Workspace` 回调读 `Agent.Workspace()`，换区即跟随（env 段随基座定格，不受换区影响）；全部构建成功后才整体替换并 `NewSession()`（历史清空、stats 归零、会话轮转），任一步失败旧工作区与原会话原样保留。目标等于当前工作区（含 `sub/` 这类等价写法）直接拒绝（`MsgSameWorkspace`），避免误丢会话；无参打印用法与当前工作区。归档卷注释里的 workspace 也改取自 `sessionStore.workspace`（不再读进程 cwd），保证卷内记录的是会话所属工作区。归档只读态下同样可用（切走即离开只读：新工作区的 sessionStore 是全新实例，`frozen` 不继承）。运行期设置（`/model` `/think` `/reasoning` `/theme`）与清屏都不动，进程 cwd 全程不变，提示符 `{cwd}`、`/stat` 工作区行与 `/load` 列表随后即反映新工作区。参数支持目录补全（ghost 与 Tab 菜单同链路，`completer.switchCandidates`）：前缀按 `/switch` 同口径解析基准段（`~`/`~/x` 展开家目录、绝对路径原样、其余按当前工作区合成），`ReadDir` 列其一级子目录——只取目录（符号链接跟随目标 `os.Stat` 判定，与 `resolveWorkspace` 同口径，断链不算）、候选带尾 `/` 便于继续下钻、裸 `..` 补成 `../`（`./` 不补，切当前目录必被拒）；名字含空白或控制符（含 DEL）的目录跳过——补全上下文按空格分词，Insert 出带空格的候选后即无法继续下钻（单空格名可手动 `/switch a b` 敲入切换，连续空格名被 `Fields` 折叠、无法表达）；隐藏目录仅当前缀已敲 `.` 时出现；工作区基准经 `workspaceDir func() string` 活取（换区后补全随之跟随），每次按键一次 `ReadDir`、无缓存，基准不可读即无候选；`~user` 不展开、无候选；Windows 盘符/反斜杠前缀不走绝对分支、无候选（切换本身不受影响）

- `/history` 无参截断列表（`term.OneLine` 先剥离 ANSI 转义与控制字符、压成单行，再**按终端显示列**截断到一行——`term.Truncate(line, cols-1)`，列数由 `REPL.termCols()`（`Console.Size()`，不可知返回 0）提供、不可知时原样输出不做截断；旧实现按 120 rune 截断，中文 120 字 = 240 列，在窄终端等于没管，避免 `\r`/`\x1b[K` 覆盖已打印行与未闭合 SGR 泄漏）、`/history n` 全量查看单条、`/history all` 全量显示；序号三种写法由 `showHistory` 一处归一：正数 `n` = 第 n 条全文（超出总条数报错）、`0` = **最后一条**全文（即 `/history <总数>` 的简写）、负数 `-n` = **最近 n 条逐条完整渲染**（与 `all` 同形：`printHistoryFullRange` 逐条走 `printHistoryFull`、条目之间空一行，序号仍是绝对序号便于接着 `/history <n>` 看全文；`n` 超过总条数按全部处理、不报错，头行 `共 X 条消息（仅显示最近 N 条）` 标注截取）；列表形态由 `printHistoryList(msgs)` 承载（仅无参路径，头行 `共 X 条消息`），头行文案统一由 `historyTotalHead(shown, total)` 生成；`/history ` 的参数补全由 `completer.historyArgs` 给候选——`all`、`0` 与 `-1`…`-N`，`N = min(历史条数, 20)`（`historyTailMax`；候选只为少打字，手输任意负数照常生效，条数未知时按上限给），正数不做候选（大会话里以数字开头的候选没有信息量）；全量显示时消息头 `#N 角色` 按一级标题渲染、并按角色着色（user 用 `Ok` 绿、其余用 `Warn` 黄；`#` 与序号连写不构成 markdown 标题，单独构造 Heading IR），assistant 正文走与对话一致的 Markdown 渲染（受 stdout 是否终端与输出模式约束：stdout 非终端、plain 一并旁路；旁路与非 markdown 档下的正文经 `term.Sanitize` 清洗），user/tool 消息正文与 `→ 工具 参数` 行同样清洗控制序列后原样保留文本（模型可经工具参数把转义序列送进回放；工具消息正文另经 `Frame` 清洗）
- `/stat` 显示会话统计：工作区（当前工作区，`/switch` 后随之变化）、会话文件、消息条数、本次运行累计 token（prompt/completion）、当前上下文占用（最近一次实报 prompt tokens，无 usage 回落本地估算）、缓存命中量与命中率（累计 hit / 累计 prompt）；数据全部来自 `Agent.Stats()` 单一快照，渲染在 `repl/stats.go`，与提示符占位符同源同公式
- `/model` 无参实时调接口列出可用模型（`*` 标注当前，失败仍显示当前模型），带参直接切换不校验；带尾随空格支持补全（接口列表在 REPL 内首次加载后缓存，失败不重试）
- `/think` 无参显示当前思考等级（未设置显示"未设置"）；带参 `minimal/low/medium/high/max` 设置，`off` 关闭，非法值报错不变更；带尾随空格补全等级候选（含 off，静态列表）
- `/reasoning` 无参显示思维链开关（`开`/`关`），带参 `on`/`off` 切换（非法值报错不变更）；带尾随空格补全 on/off 候选；开关是 REPL 局部状态（启动默认取 `show_reasoning` 配置，不落盘、重启回落）；门禁外（plain / 非终端）`/reasoning on` 提示「当前输出档不显示思维链」但记住开关，判定与 `turn.reasonOn` 同源（`reasonVisible`）
- `/load` 无参打开方向键选择菜单（`repl/picker.go`，stdin 非终端降级为序号输入），候选 Display 带时间/条数/简介；**按屏幕高度分窗**：窗口项数 = `rows-2`（标题占一行，末尾再留一行余量——末项以 `\r\n` 收尾，块若占满整屏会触发滚屏、使上移记账失效），每次重绘的上移量按上次实际写入的行数记账（`p.lines`）而非候选总数，光标顶出窗口边界才平移窗口（不重新居中），每行按 `cols-1` 截断（含标题），标题带 `（选中序号/总数）`；stdin 非终端时降级的序号菜单（`pickByNumber`）每行同样按 `cols-1` 截断（列数不可知则原样输出）；`Size()` 不可得（如 pipe 设备）时退回全量渲染，回合中尺寸变化则放弃上移锚点另起一块重画
- `/theme` 无参显示当前主题与可用主题列表（含描述，`*` 标注当前），带参切换内置主题（非法值报错、主题不变）；带尾随空格补全主题名（内置静态列表）

### 提示符模板

- 提示符模板内置固定不可配（`prompt` 配置项与 `TANYA_PROMPT` 已移除，yaml 残留键被忽略），模板走 `render` 管线：启动时 `render.ParseTemplate` 一次，每轮 `Bind` 占位符 + 渲染（解析仅一次，绑定微秒级）
- 模板语法为 BBCode 风格标记：`[white]{cwd}[/] [blue]{model}[/]`，空格叠属性 `[red bold]`，支持语义名（dim/info/warn/ok/error/accent/think/run）；未知名/游离闭合/空标签降级原样，合法标签未闭合着色到行尾；旧裸 ANSI 模板自动 passthrough 兼容（无色环境 `Strip` 兜底）；不支持背景——markup 无 `bg:` 形式，`Style.Bg` 通道为预留（权威登记与启用条件见 `docs/style-split.md` §7.4）
- 占位符口径规则：**加 `_total` 后缀即本次运行累计，无后缀即最近一次请求**。单次：`{usage}` 上下文用量（API 实报；无实报或实报为 0 时回落 `~` 估算）/ `{cache}` 本次命中量 / `{cache_rate}` 本次命中率。累计：`{usage_total}` 累计用量 / `{cache_total}` 累计命中量 / `{cache_rate_total}` 累计命中率。另有 `{cwd}` 短路径 / `{model}` 模型 / `{effort}` 思考等级（未设置渲染为空）/ `{usage_summary}` 组合显示——**混合口径**，前段取 `{usage}`（单次）、后段取 `{cache_rate_total}`（累计），有累计缓存数据时拼为 `12.3k 81.67%`，否则只显示用量。注意它与 `/stat` 命令既不同源也不同口径：`/stat` 是七行全量的纯累计视图，`{usage_summary}` 只是提示符上的一行组合；无数据一律渲染为空，未知占位符原样保留，占位符值永不二次解析
- 缓存口径二分：**单次**取自最近一次响应（`Stats.ContextTokens`/`ContextHit`），**累计**取自本次运行加总（`Stats.PromptTokens`/`CacheHitTokens`/`TotalTokens`）；提示符变量以 `_total` 后缀区分两者，`/stat` 与响应回显行（`repl.RenderResponseInfo`）分别固定走累计与单次。响应回显行的 TPS 也是单次派生量（completion / 首字之后的窗口），只算不存、不进 `Stats`。所有比率经 `cacheRate`/`formatRate` 单一入口计算，「无数据」判定（`hit <= 0 || prompt <= 0`）全库只此一处
- 统计职责分层：`agent` 只累加与出数——`usageStats` 仅 `record`/`reset`/`view`，对外唯一门面是 `Agent.Stats() Stats`（工作区、会话文件、消息数、估算值加 usage 各项计数，全为数值）；数字缩写（`12.3k`）、百分比、`/stat` 七行文案与全部统计文案常量归 `repl`（`repl/stats.go`）与 `texts`（`texts/texts.go`），`agent` 内不含任何格式化代码
- 默认 `[white]{cwd}[/] [blue]{model}[/] [yellow]{effort}[/] [green]{usage_summary}[/] [white]>[/] `（路径白 / 模型蓝 / 思考黄 / 用量绿 / 提示符白），渲染字节与旧 ANSI 版逐字节一致
- `{cwd}` 取当前工作区（启动时即启动目录；`/switch` 后随之变化，`os.Chdir` 全程不参与），短路径规则与原 `shortCwd` 一致（`$HOME` 折叠为 `~`、中间路径段截断为首字符）

### 回合视觉分隔（回合末尾方案）

- 每回合结束后、下一个提示符之前打印一行绿色（语义色 `Ok`）分隔线：**横线按终端列数铺满**。形态 = 固定前导 `──── `（4 横 + 1 空格，做视觉 padding）+ 时间戳 `15:04:05`（有模型调用的回合再追加 ` · 回合 12.4s`，斜杠命令回合只有时间）+ 一个空格 + 横线补到行尾，即 `──── 15:04:05 · 回合 12.4s ──…`。目标宽 `cols-1`（留一列余量——写满最后一列会触发终端 pending-wrap，随后的换行使块多出空行）；**横线补在文字之后而非之前**是刻意的：宽度有偏差时 `term.Truncate` 只截行尾横线，padding 与时间戳、耗时既不会被切、也不会被 pending-wrap 推到下一行。横线数量按**显示列**计算（`term.Width` 量整行，其中「回合」是宽字符，按 rune/字节算会多出 2 列），整行再经 `term.Truncate(…, cols-1)` 兜住宽度估算偏差；列数取自 `view.width()`（`LiveWidth`：现取 `Console.Size()` → 启动探测值 → 80），可用横线不足 4 列（`turnSepMinRail`，终端过窄或宽度异常）时退回固定短线 `──── 15:04:05`。这是**tanya 自身的排版**（长度由环境决定），长文本超出终端宽度的换行一律交给终端，不在此折行
- stdout 非终端旁路：传入的 profile `TTY` 为假（管道/重定向）时**分隔线与"输入后留白"都不打印**——pipe 设备输入不回显，留白会变成提示符下方凭空一行空行；且管道输出需保持可 diff、可再喂给其他工具。无色但仍是 TTY 时照常打印纯文本分隔线
- 打印时机选在**回合末尾**而非回合开头：分隔线只在本回合确实结束时产生，空输入、`^C` 取消输入（`ErrInterrupt` → `continue`）、`/exit`、`^D` EOF 四条路径都不打印，屏幕不会留下"没有对应输出的孤儿行"；首个提示符之前也不打印（欢迎语即开场）。回合开头方案在物理上无法拦截这四条（分隔线必须先于 `Readline` 打印，而读入前无从判断本回合是否有输出），故不采用
- 空行归一化：分隔线自带前导 `\n`，而工具状态行 / info 行 / 命令输出的末尾都恒为单 `\n`，因此"上一段输出 → 分隔线"之间恒 1 空行；用户提交后到本回合首个事件之间由 `turn.Handle` **懒补** 1 空行（首个事件前打一次，`KindDecor`），零事件回合（如 `Ask` 立即报错）不补，故不会与分隔线的前导换行叠成双空行
- 耗时口径：用户提交 → `Ask` 返回，含本回合全部 LLM 请求与工具执行；`interactive: true` 的 run_shell 期间用户在终端应答的时间也计入（读数偏大属预期）。回合耗时是"提交 → 返回"的汇总层，与 info 行的单次请求耗时（`TTFT/x.xs`）、工具状态行的单工具耗时并列
- 耗时格式：`<1s` 毫秒（`900ms`）、`<1m` 一位小数秒（`12.4s`）、`<1h` `12m34s`、更长 `1h02m`；独立于 `respDuration`（后者服务于 info 行与工具状态行，避免其口径被改动）
- 测试：`repl/turnview_test.go`（格式/颜色/前导尾随换行、耗时档位、`turn` 只补一次空行）；交互路径用 `script` + 延时喂入 pty 手工验证（raw 切换会清掉已缓冲输入，输入须在 raw mode 启用后到达）

### 终端通知（2026-09-21）

注意力通知按三层拆分，换行为不动触发点（`repl/notifier.go` + `repl/notify/` 子包）：

- **触发语义在 REPL（2026-09-28 起由事件流驱动）**：`repl/notifier.go` 的 **`notifySink`** 是通知在事件流上的旁路消费者，`repl/turnloop.go` 经 `agent.Sinks(回合渲染 sink, notifySink)` 组合——**渲染在前**：`EventToolStart` 的 ack 握手保证工具块已上屏才响（与改动前的时点一致）。映射两处：`EventTurnEnd` + `!Interrupted`（对话回合结束，成功与报错都通知；中断不通知——用户就在终端前按的）与 `EventToolStart` + `e.Interactive`（`run_shell` 主动声明交互、终端即将移交）。斜杠命令回合（走 `turnSep` 旁路）、空输入、`/load`、CLI `ask` 单发都不产生通知（REPL 内的对话回合照常）。**时长口径**：通知取 `TurnInfo.Duration`（agent 回合口径）；渲染分隔线仍用 `turn` 自己的计时（含渲染收尾），两者差毫秒级，刻意保留两个口径。
- **行为在 `Notifier`**：`repl.Notifier.Notify(Notification)`，载荷 = 原因 + 信息（`NotifyTurnDone` 带 `Duration`/`Failed`，`NotifyNeedInput` 带 `Tool`）。载荷刻意不带命令原文——通知实现要落屏就得自己清洗外部内容，不如不给。实现有三个，各自独立开关、可同时生效，经 `repl.Notifiers(...)` 做 fan-out（全 nil 时返回 nil，门禁零开销）：`BellNotifier()`（忽略全部字段，终端只有这一种可发声行为）、`OSCNotifier()`、`NewCommandNotifier()`。
- **尽力而为是总原则**：通知只是加成——失败静默、不重试、不探测终端/桌面环境、不做 tmux 透传、不做平台特化适配，也不向用户报错。终端不认 OSC、桌面没有通知服务、外部程序不存在，都表现为"没有效果"，不是错误路径。因此新增行为不得引入探测分支，也不得因为"没生效"而返回错误或打提示行。
- **载荷成品化**：`payloadOf` 是唯一组装点，产出 `(title, content, kind)` 三元组——`title` 固定 `tanya`、`kind` 为 `done`/`failed`/`input`（供外部程序分流）、`content` 是文案模板生成后经 `term.OneLine` 压成单行并截断（标题 40 列、内容 200 列）的成品。行为实现拿到的就是"能直接落屏/直接喂程序"的文本，不再自行清洗；两种原因也不做音高/视觉区分（BEL 无音高，连响两声在部分终端被合并）。
- **终端原语在 `ctty`**：`ctty.Bell()` 写 `\a`、`ctty.NotifyOSC(text)` 写 `ESC ] 9 ; text BEL`（`oscFrame` 纯函数拼帧），二者共用 `writeTTY`——posix 写 `/dev/tty`、Windows 写 `CONOUT$`、其余平台 stub 恒错；失败静默。都不进 stdout、不沾 `output` 的 Kind 门禁与行首记账（`emit` 会把尾字节 0x07 记成"非行首"，打歪 `streams.End` 的补换行判定），故 `-p` 与重定向都不会被污染。
- **外部程序行为**（`repl/notify.Command`，2026-12-02 收进 `repl/notify/` 子包，此前为顶层 `notify` 包）：`notify_cmd` 是单条字符串，启动时经 `shell.Resolve(cfg.Shell)`（与 `run_shell` 同一套 profile：配置覆盖 > 平台探测）解析出的 shell 执行（posix `bash -c`、Windows `pwsh -Command`；`shell: vbash` 时为内置解释器 `Invocation{Builtin: true}`，`Argv` 为空、**不回落系统 shell**），命令原样交给 shell，需要管道的人自己写。**`repl/notify` 不认任何 shell 类型**：`NewCommand(tmpl, run, quote)` 由 `main` 注入执行入口与引号规则——`run` 走 `Invocation.Run`（`RunOptions` 由 `main` 供工作区/环境/围栏，stdio 接空设备），`quote` 为 `Invocation.Quote`；`repl` 的生产代码因此不依赖 `battlelab/tools/shell`。执行契约：异步（不阻塞 REPL）、**单飞**（上一次未结束就丢弃本次，防堆积）、固定 3s 超时（超时取消上下文、只杀直接子进程，孙进程可能残留——接受）、stdio 接空设备（绝不沾 stdout 与 readline 帧）、错误静默。
- **占位符与引号契约**：只有 `{title}`、`{content}`、`{kind}` 三个；替换值按目标 shell 的引号规则包成字面量（posix `'…'` 且 `'`→`'\''`、powershell `'…'` 且 `'`→`''`、cmd `"…"` 且 `"`→`""`），**值自带引号，配置里不该再加**（`"{content}"` 会多出一层字面引号）。替换用 `strings.NewReplacer` 单趟完成、不递归（值里出现 `{…}` 不会被二次展开）。启动即校验三项：未知占位符、花括号不配对、占位符紧邻引号——配错在启动时报错退出，不留到静默不响。
- **门禁**（`REPL.notify`）：`notifier != nil && prof.TTY && st.decor()`。注意力通知只在交互富档 TTY 会话有意义，`-p` 是用户显式要求安静，且 plain 档下 `MsgInteractiveHint` 本来就被 `visSet` 屏蔽——plain 档门禁与提示可见性一致（不会“响了但屏上没提示”）；`-p --verbose` 档提示可见而不响（有提示、无声音），这是刻意的：注意力通知只在 rich 档生效。
- **开关**：yaml `bell`、`notify_osc`（bool）、`notify_cmd`（字符串，空 = 关闭），全部默认关闭、opt-in；无 env、无 REPL 命令。`main` 的 `buildNotifier` 按开关组装，未开启时 notifier 为 nil、判定零开销。`notify_osc` 用 OSC 9（iTerm2 / WezTerm / Ghostty / Windows Terminal 系支持）单帧携带 `title: content`。
- **已知不生效场景（都接受）**：终端不实现 OSC 9（含 Terminal.app、多数传统 xterm 系，写了就是没有效果）、tmux/screen 未做 DCS 透传故通常被吞、Windows 侧外部程序无 `HideWindow` 可能闪一下窗口、`notify_cmd` 依赖的程序不存在即静默失败。
- **已决取舍：不监听真实输入开始**。通知时点是 `run_shell` 声明 `interactive` 的那一瞬（`EventToolStart`，`agent/agent.go` 的 `interactiveOf` 在发事件前已判定），不探测子进程真正读取 stdin 的时刻：pty 首输出钩子只在 Linux 桥接下存在、Windows 控制台直通无此旁路，会造成行为分裂；代价是 `make` 编译两分钟后才提问、`cat` 这类静默阻塞等场景会早响/虚响，接受。
- 测试：`repl/notifier_test.go`（原 `repl/notify_test.go`）用 fake `Notifier` 驱动 `notifySink` 断言映射与门禁（中断 0 次、非 TTY/plain 0 次、非 interactive 工具 0 次、interactive 工具 1 次；分发层经 `Run()` 锁住「斜杠命令、空行不通知」），`repl/turnloop_test.go` 另有真实回合经 `r.ask` 锁住「事件 → 组合 sink → 通知」这条接线，并覆盖载荷清洗与截断、三种 shell 的引号替换、模板校验三类错误、单飞丢弃、超时取消、fan-out 与 OSC 门禁；`ctty/notify_test.go` 断言 OSC 帧字节与无控制终端时 `Bell`/`NotifyOSC` 返回错误且不 panic。

### 终端输入（readline 包）

- editor：行编辑/历史，快捷键 Ctrl+A/E/B/F/U/K/W/Y/T/L、Alt+B/F（按空白分词）、Home/End/方向键；render 多行感知（`cursorRow` 精确跟踪光标行、`rowsUsed` 记录上一帧占用的物理行数，重渲染先回块首再清掉整块旧行——首行 `\x1b[J`、其余行 `\r\n`+`\x1b[J` 后上移回块首，故内容变矮（ghost 消失、长输入退格变短、菜单关闭）不留尾行，清行数按 `rowsUsed-1` 并以「屏幕高度-1」封顶（块高于屏幕时不再对屏幕外的行发下移——否则每按键把整屏空白推进回滚缓冲，实测滚出量翻倍且多出的全是空白行）；光标行列由 `layoutCursor` 按终端软换行模型计算——宽字符在行尾放不下时整字换行留空、写满行末的 deferred autowrap，均与终端一致），Size 不可用退化单行；Enter/`^C`/`^D`(EOF) 提交或中断前先清 ghost 重绘该行再换行（ghost 只存在于渲染帧、不在 `buf`，否则整行或跨行的置灰文本留在屏上）；ErrInterrupt 区分 Ctrl+C；Ctrl+L 推屏保历史（一屏减一即 rows-1 个换行——恰把提示符上方内容滚入回滚区、不多滚一行，光标回视口顶部重画提示符，Size 不可用退化 `\x1b[2J` 擦屏），历史保留量受终端 scrollback 容量限制；`SetHistoryFilter` 可挂谓词过滤入史（默认只挡空行，谓词拒绝始终不入），`/archive` 的 Y/n 确认读挂全拒过滤器
- Tab 补全菜单：多候选时在输入行下方渲染菜单，选中项反显（`\x1b[7m`）；`↑/↓` 循环选择（菜单打开时不触发历史导航）、`Tab` 循环下一项、`Enter` 仅插入选中项（再次 Enter 提交）、`Esc` 关闭、任意输入关闭菜单正常编辑；单候选直接补全、公共前缀先行扩展的行为不变；候选超 8 行滚动窗口显示
- 尺寸变化（2026-09-28，2026-11-17 修订）：`SIGWINCH` 由 `ctty` 收敛（`OnResize`），`Console` 订阅后产出 `EventResize`——多次缩放**合并为一次**（置位 + `ReadEvent`/常驻读者各自消费），借出期不推订阅者（终端已归子进程，窗口由桥接转发）；延迟上界为 raw 读的 `VTIME` 周期（~100ms），无新增系统调用；`EventHangup` 一并删除（挂断走 `io.EOF`，从未产出过）。**重绘不是「收到事件就 redraw」这么简单**：终端缩放会把已折行的内容按新宽度重新排版，上一帧按旧宽度记的 `cursorRow`/`rowsUsed` 在新布局下不再成立，直接沿用会擦错行——变窄使块变高时上移量偏小、擦不到新增的行，屏上留一份旧块（实测 100→60 列出现两份提示符，对照 bash 为一份）。故两处自绘块都改为**先按新尺寸重算几何、再重绘**：① 编辑器 `EventResize` → `reflow()`（按当前 `Size()` 重算 `cursorRow`/`rowsUsed`，含菜单行数）→ `render("")`；② 会话选择器 `EventResize` → 更新 `p.size` → `eraseReflowed()` → `render()`，其中擦除掉「上移进块内 + `CSI J` 清到屏末 + 逐行向上擦」三段，不依赖算准「旧块在新宽度下占几行」（这个数对程序不可知：tmux 只把超宽行重新折行、不重排的终端根本不动），落点偏上偏下都能盖住整片块区域。**取舍**：本实现假定终端会重排已排版内容（tmux、iTerm2、kitty、WezTerm、VTE 系、Windows Terminal 均如此）；在不重排的终端上，变窄时会多擦掉块上方 1–2 行——相对「必然留一份旧块」是更小的代价，记档于此。另修一处相关问题：picker 的事件循环原先把 `EventIdle`（raw 读的 ~100ms 回环）也当作重绘信号，稳定状态下每 100ms 重绘一次整块（实测缩放后发出 23 帧、11 KB 字节），现改为只对 `EventKey` 重绘
- 样式注入（2026-09-28）：editor 的 ghost 置灰与菜单高亮经**消费者侧接口** `readline.Styler`（`Sprint(string) string`）注入，`repl` 传 `style.Bound`（`sem.Dim.With(prof)`）；编辑器默认 no-op 样式器，故不注入时行为退化为纯文本。readline 因此**不依赖 `render/style`**（表现层词汇不进输入层），只留 `render/term` 这个终端原语依赖（宽度/ANSI 清洗）
- keys：ESC 序列/控制键/UTF-8 状态机；width：`term` 薄包装（宽度表/ANSI 剥离/感知截断均由 `render/term` 提供，截断自动复位悬空 SGR 防串色）
- 终端挂断（pty master 关闭、控制终端消失）：挂断后 `read` 既可能返回 `EIO`，也可能返回 0 字节且无错误——后者与 `VMIN=0/VTIME=1` 的空闲超时（0.1s 后返回 0 字节）在返回值上无法区分。`ReadKey` 以 `poll` 的 `POLLHUP/POLLERR/POLLNVAL` 判挂断、并把 `EIO` 归一为 `io.EOF`，REPL 据此正常退出（修复前挂断后的空闲轮询退化为忙循环：实测约 400 万次 `read`/秒、单核满载、进程永不退出）
- stdin 非终端降级：`pipeDevice` 按行读取（无行编辑/历史/补全菜单/ghost，`Raw()` 返回 `ErrUnsupported`、`Sane()` no-op）；状态行是否输出另由 stdout 判定，见 `docs/terminal-caps.md`
- 分层（2026-09-26/27 建立，见 `docs/terminal-console.md`）：**L2 `Console` 仲裁**（`console.go`，无 tag 纯逻辑：`BeginRead`/`EndRead`、`Sane`、`ReadEvent`、`Subscribe`/`SubscribeKeys`、`Size`、`LendStdin`/`LendFull`，中断归一与订阅分发可对 fake device 全量单测）＋**L1 device 设备面**（`device_posix.go` / `device_windows.go` / `device_pipe.go` 三份完整实现，位组合单点定义；`pipeDevice` 是 CI/重定向/单测的一等实现而非降级分支）＋**租约**（`lease*.go`：`LendStdin` = 空设备 + posix 终端锚点，`LendFull` = posix pty 泵 / windows `CONIN$` 直通，非 Linux 返回 `ErrUnsupported`）。`main` 经 `readline.NewConsole()` 造一个进程级 Console，直接填进 `tools.ShellConfig.Console`（`Console`/`Lease` 契约定义在 `tools/types`，`readline` 的 `Lease` 是它的别名，两包方法集逐字相同、无需适配器），测试可注入 fake Console
- **常驻读者与借出仲裁（2026-09-27，P3，见 `docs/terminal-console.md` §5 S8）**：`Console` 持状态机 `Idle`/`Exclusive`/`Lent` 与一个常驻读者——`SubscribeKeys` 订阅者在 `Idle` 且设备声明 `backgroundRead` 时武装读者（reader 把按键推给订阅者），`BeginRead`/`BeginLend` 自动挂起并复原终端、`EndRead`/`Lease.Release` 自动恢复（故工具后的第二轮思考仍可用热键）；`Subscribe`（中断等通知）不武装读者，故 plain/`-p` 回合的终端模式不变。读者用 `device.ReaderRaw()`——**输入侧 raw 但保留 `Oflag`**，独占 `Raw()` 连 `OPOST` 一起清（输出链路依赖 `ONLCR`，读者期丢 `OPOST` 会在真实终端错位，见 `TestReaderTermiosKeepsOutputProcessing`）；异常退出的读者自行复原并置 `broken`（不自启，避免 EOF 热循环），`BeginRead` 成功后复位
- 终端状态自愈：`Console.Sane()`（2026-09-27 取代 `readline/secure.go` 的 `InitTerminalGuard`/`SecureTerminal` 体系；该文件已删除）——posix 幂等置回 sane 位、windows 复原 console mode、pipe no-op；**不做前台组夺回**（该机制与 `ctty` 的前台组原语一并下线）。作业控制信号防护保留在 `ctty.ProtectJobSignals`（`SIGTSTP` 吞没 + `SIGTTIN/TTOU` 忽略），由 `main` 经 `shell.ProtectTerminalSignals` 单点安装
- 平台划分：`device_posix.go`（`linux || darwin`）以 `ctty` 的 termios 原语（linux 走 TCGETS/TCSETS/TCSETSF、darwin 走 TIOCGETA/TIOCSETA/TIOCSETAF，分片留在 `ctty/termios_*.go`）+ `ctty.Size` 实现真实输入；`device_windows.go`（`windows`）以控制台模式实现真实输入——`Raw` 开 `ENABLE_VIRTUAL_TERMINAL_INPUT`、清 `ECHO/LINE/PROCESSED`，输出侧 `ctty.EnableVT` 兜底，`readChunk` 用 `GetNumberOfConsoleInputEvents` 轮询 5ms + 1s 超时对齐 posix 的 `VMIN=0/VTIME=1` 语义，`Size` 走 `ctty.Size`；`device_stub.go`（其余平台）`openTerminal` 返回 ErrUnsupported → Console 回落 `pipeDevice`（`newConsole` 在 `openTerminal` 失败时直接换 pipe 设备）。按键状态机（队列/解析/超时 flush/挂断判定）已抽为平台无关的 `keySource`（`readline/device_io.go`），分片只实现 `readChunk` 与可选 `hungUp`——**降级只影响输入侧**，显示侧不受影响，且 ghost/补全菜单/历史随 raw 自动生效（编辑器与平台无关）。逃生开关 `TANYA_NO_RAW_INPUT=1` 强制回落 pipe 设备（两平台通用）；Windows 侧实机验证清单见 `docs/terminal-caps.md` §8
- 终端探测（`ctty.Facts` + `ctty.Probe()`，2026-09-16）：stdin/stdout 是否终端（posix `GetTermios`、windows `GetConsoleMode`）、尺寸（`TIOCGWINSZ` / `GetConsoleScreenBufferInfo`）、VT（windows 幂等开 `ENABLE_VIRTUAL_TERMINAL_PROCESSING`，posix 恒真）由 `ctty` 单点探测，`main.go` 组装出 `term.Profile`（`DetectProfile(stdoutTTY, vt)`）与 `repl.TermFacts`（宽度）——profile **以值下传**（`repl.WithProfile`、`NewToolView`、`render.Template.Render`），2026-09-28 起无进程级全局（`term.SetProfile`/`GetProfile` 删除）：同一进程内出现第二条颜色能力不同的输出通道、或 tanya 被嵌入宿主 UI 时，显式传值才能表达「每消费者一份」；`readline` 侧的设备选择收在 `newConsole`（构造期一次：能开真终端用 device，不能则 pipe 设备），bool 语义不再外泄为渲染判定。支持范围、组合矩阵与分阶段见 `docs/terminal-caps.md`

## 配置分层

配置拆成两层，**目的**：`agent` 是可嵌入核心，只关心自己运行需要什么；终端表现层配置不应出现在核心配置面里。

- **`agent.Config`（14 项，核心）**：`base_url` / `api_key` / `model` / `temperature` / `reasoning_effort` / `image_detail` / `api_protocol` / `user_agent` / `data_dir` / `session_mode` / `auto_archive` / `auto_archive_threshold` / `auto_archive_keep` + `config_path`（非 yaml，见下）。**`agent` 不提供任何加载机制**——无 `LoadConfig`/`DefaultConfig`，不读 yaml、不读 env，**依赖仅标准库**（`go list -deps ./agent` 不含任何 tanya 包）。`agent.Config` 保留 yaml tag，供 `config` 包 inline 解析。
- **`config/Config`（完整 CLI 配置）**：顶层包 `config`，`config.Config = agent.Config(yaml:",inline") + UI(yaml:",inline") + Shell + Path`。`UI` 段是终端表现项：`show_reasoning` / `bell` / `notify_osc` / `notify_cmd` / `colors` / `theme` / `palette` / `tool_output_lines`——agent 包内一次都不读，只由 `main` 分派给 `repl`。`shell`（shell 名字或绝对路径，env `TANYA_SHELL` 覆盖）是**工具侧**配置：随 `run_shell` 外置从 `agent.Config` 移到 `config.Config` 顶层字段，只有 `main` 读它并交给 `tools.Standard`。`config.Load` / `config.Default` 是唯一的加载入口。
- **`config.Version`**：构建期版本号（`main` 经 `-ldflags -X` 注入，与 `repl.Version`/`-v` 同源），唯一用途是构造 `user_agent` 的默认值（`config.Default()` 与 `config.Load` 的空值兜底都经 `agent.UserAgent(config.Version)`）；未注入即 `dev`。`agent` 仍不感知版本，只提供格式构造器。
- **`config_path` 传递**：`agent.Config.ConfigPath` 是结构体字段（不是 Option、不是 loader）。`config.Load` 把生效路径写入；`agent_custom` 的 `config_path` 键读它回报（空则 `(未设置)`）。库使用方自行填入该字段，即得到同一份回报能力。
- **校验**：`Config.Validate()` 对核心项做自洽校验（`base_url`/`model`/`user_agent`/`data_dir`/`config_path` 非空、`api_protocol`/`session_mode` 取值合法、归档阈值与保留数在界内），`agent.New` 入口即调用，缺失/非法直接返回错误；`nil` 配置返回 `MsgNilConfig`（此前会 panic）。**`api_key` 是唯一豁免**：允许空、失败点延迟到首次请求（`MsgAPIKey`），保留 REPL 可启动性。默认值填充与 yaml/env 加载归 `config.Load`——故文件缺失但无 env 时，有默认值的项（`base_url`/`model`/`data_dir`/`user_agent` 等）由 `config.Default()` 兜住，仍能过校验。
- **不变式**：yaml 键名（含 `shell`）、`TANYA_*` env 名（含 `TANYA_SHELL`）、`config.example.yaml` 全文、`tanya config` 输出**全部不改**，旧配置零迁移；`agent` 侧 `LoadConfig`/`DefaultConfig`/`ToolOutputLines()` 属删除的导出 API（仓外无使用者）。
- **依赖方向**：`config → agent`（唯一进入 agent 方向的边），`agent` 不依赖 `config`；`main` 是唯一 import `config` 的包（`config` 为纯装配层，`repl` 不 import `config`——工具输出行数默认常量落 `repl.DefaultToolOutputLines`，不跨界借常量）。
- **测试夹具**：`agent` 测试同包，`defaultConfig()` 从生产代码移入 `agent/fixtures_test.go` 作测试夹具（补全必填字段），生产路径不再引用。

## 配置

优先级：env（`TANYA_*`）> `~/.config/tanya/config.yaml` > 默认值。加载与校验由 `config` 包承担；`agent` 侧只持有已收窄的核心项（见《配置分层》）。

| 配置项 | 默认 | 说明 |
|---|---|---|
| `base_url` | `https://api.openai.com/v1` | API 地址 |
| `api_key` | 空 | 密钥（建议用 env 注入） |
| `model` | `deepseek-v4-flash` | 模型名（运行时可被 `agent_custom` 工具改写，仅本次会话） |
| `temperature` | 0.7 | |
| `reasoning_effort` | 空 | 思考等级 minimal/low/medium/high/max，非法值忽略；空则请求不带 `reasoning_effort` 字段（运行时可被 `agent_custom` 工具改写，仅本次会话） |
| `image_detail` | `low` | 读图细节档位 low/high/original/auto（`read_image` 随请求下发到 chat 的 `image_url` 对象内 / responses 的 `input_image` 同级；high 与 original 等价、auto 当前等价 original），非法值启动报错，留空 = 不下发该字段；多模态面见 `docs/multimodal.md` |
| `image_max_bytes` | `10485760` | `read_image` 的单文件大小上限（字节，仅 yaml，超限报错） |
| `image_resize` | `true` | `read_image` 的本地预缩放开关（PNG/JPEG 超目标长边先缩，目标长边随 `image_detail` 取 512/1300；GIF/WebP 原样，带 EXIF 方向的 JPEG 跳过） |
| `path`（只读，非 yaml 项） | — | 生效配置文件绝对路径，仅经 `agent_custom get config_path` 暴露给模型；默认 `~/.config/tanya/config.yaml`，`-c` 覆盖 |
| `notify_osc` | `false` | 终端原生 OSC 9 通知（回合结束/等待输入时写控制终端；尽力而为，终端不认即无效果，无 env） |
| `notify_cmd` | 空 | 调用外部程序发送通知的 shell 命令字符串，支持 `{title}`/`{content}`/`{kind}` 占位符（`kind` 取 done/failed/input；占位符自带引号，配置里不要加；空 = 关闭，无 env） |
| `show_reasoning` | `false` | 思维链是否随对话显示（markdown 渲染 + `─── 思考 ───` / `─── 思考结束 · 3.2s ───` 分隔；仅 REPL rich 档生效，无 env）；REPL 内 `/reasoning on\|off` 可运行时切换 |
| `api_protocol` | `responses` | API 协议 responses/chat（见《LLM 接入》），非法值启动报错 |
| `max_retries` | `2` | 请求失败自动重试次数（`0` = 关闭；负值或 > 20 回落默认；见《请求重试》） |
| `colors` | `auto` | 终端配色 auto（跟随终端能力与 `NO_COLOR`）/ on（强制开色）/ off（强制纯文本） |
| `theme` | `nord` | 内置配色主题（语义色/提示符/markdown 标题与代码整体切换）：default/minimal/solar/vivid/nord/gruv/dusk，非法值启动报错 |
| `palette` | 空 | 语义色覆盖（info/warn/ok/error/dim/accent/think/run → 色名），叠加在当前主题之上（切换主题后自动重放） |
| `user_agent` | `tanya/<版本> (+https://github.com/LaoQi/tanya)` | 出站请求 UA（dsh 式自报家门；`<版本>` 由 `main` 经 `config.Version` 注入，与 `-v` 同源；依据与参考实现见《LLM 接入》→《出站 UA》） |
| `data_dir` | `~/.local/share/tanya` | 数据根：global 模式的 workspace 目录为其下 `workspaces/<workspace-id>/`（其内 `sessions/` 与 `archive/`），支持 `~` 展开 |
| `log_file` | `~/.local/state/tanya/tanya.log` | 诊断日志：warning 与错误追加写入（纯追加、不轮转、不限大小；0600/0700），crash.log 落在同目录；`off` 一并关闭两者（见《诊断日志》） |
| `session_mode` | `auto` | 会话存储模式 auto/local/global |
| `tool_output_lines` | 20 | 工具输出最多显示行数（1-1000） |
| `shell` | 空 | run_shell 使用的 shell（名字或绝对路径）；空则平台探测（linux/darwin bash→sh→ash，windows pwsh→powershell），全部落空启动报错 |

env 覆盖：`TANYA_BASE_URL` / `TANYA_API_KEY` / `TANYA_MODEL` / `TANYA_TEMPERATURE` / `TANYA_REASONING_EFFORT` / `TANYA_API_PROTOCOL` / `TANYA_MAX_RETRIES` / `TANYA_DATA_DIR` / `TANYA_SESSION_MODE` / `TANYA_THEME` / `TANYA_USER_AGENT` / `TANYA_SHELL` / `TANYA_TOOL_OUTPUT_LINES`。

完整示例文本（带注释、含全部可配项）经 `//go:embed` 嵌在二进制里，`tanya config` 可直接输出（见《config 子命令》）。

配色主题：`render/theme` 内置 `Scheme` 聚合（语义色 + 提示符模板 + markdown 样式集），**无全局可变状态**——`Lookup` 取方案、`Apply(sem, palette)` 纯函数叠加覆盖；REPL 持有当前 `Scheme`/`Semantics`，`/theme [name]` 切换后语义色、渲染器与提示符即时重建（palette 重放），readline 通过 `SetStyles` 注入。默认启动主题取 `theme` 配置，校验由 `repl.ValidateTheme` 承担（agent 不依赖表现层）。

## 诊断日志

`diag` 包（无内部依赖，只用标准库）是本地落盘的兜底通道，**目的**：tanya 在用户终端里崩溃时，用户手里往往只剩一句「tanya 退出了」，事后无从归因（2026-11-30 一次 panic 即此情形——无 core、无会话残缺、journal 无记录，`run/<pid>.json` 停在 busy 只能证明进程没了）。设计取舍：

- **只落 warning + 错误，不落 info/正文**：日志不是遥测，不做行为分析，只回答「屏幕上那条提示/那次崩溃是什么时候、哪个进程给的」
- **纯追加、不轮转、不管理大小**（用户口径）：轮转要在崩溃前抢锁、要处理并发写与磁盘满，收益不抵复杂度；清理由使用者按需做（`log_file` 指向哪、多大，一眼可见）
- **写失败静默并自禁用**：一次 `write` 失败（盘满/权限变化）就不再逐条重试，日志永远不影响主流程、不二次打扰用户
- **行式带定位列**：`RFC3339 级别 来源 pid=<pid> ws=<工作区绝对路径> session=<会话 id> 内容`——同一份日志被所有工作区、所有会话共用，缺了这三列只能靠时间瞎猜（实测：同一进程 `/new` 前后的两条同源 `ERROR`，pid 与 ws 全同，唯一的区分就是 session）。`pid` 与 `crash.log` 启动 header 同值，把「10 分钟前那条 WARN」与「随后的崩栈」对成同一进程；`ws` 取 `chdir` 后的**绝对路径**（不缩写、不取短形态，便于原样 grep 与复制）；`session` 现取 `agent.SessionID()`（`/new`、`/load`、`/fork`、交接、接管都只是换 agent 内部的 session 文件，故无需埋点），未建 agent（`attach --clear`、终端探测）或 `-n` 不落盘时记 `-`。三列都是 token，值里的空白转下划线、空值记 `-`。定位信息由 `main` 的 `logContext`（互斥保护的 ws + agent 指针）经 `diag.Logger.SetContext` 注入，每行写盘前现取
- **内容列**：多行消息（上游错误体、REPL 多行提示）由 `OneLine` 转义成字面 `\n`，保证一行一条；首尾换行属排版，落盘前削掉
- **`nil *Logger` 安全**：关闭态与打开失败都退化成 `nil`，调用点不判空

两条出口：① `tanya.log` 由 `diag.Logger` 写，`repl` 的 `streams` 拿到 `SetLogSink(appLog.Log)` 后**每条 `KindError` 自动落盘**（plain 档不上屏的分支也记），warning 由调用点显式记——`streams.warn`（`repl` 内部，如请求重试）与 `main` 的 `appLog.Warn`（终端尺寸探测失败、清理陈旧实例）；不新增 `KindWarn`，避免动 `Kind` 可见集与三档模式矩阵。② `crash.log` 由 `runtime/debug.SetCrashOutput` 写，**覆盖任意 goroutine 的未捕获 panic 与 fatal error**（`recover` 抓不到别的 goroutine，这是唯一可靠口子），完整 traceback 照常上 stderr、退出行为不变。每次启动先写一行 `=== tanya <版本> pid=<pid> cwd=<路径> started=<RFC3339> ===` 作分隔，崩溃栈紧随其后。

接线时序有三个约束：**要早**（还没读到配置时崩了也得有 traceback）、**只写一条 header**（`main` 会被 `maybeReinject` 以同一 pid re-exec 一次）、**header 的 `cwd` 要是生效工作区**（`-C` 会 chdir，早于 chdir 写会记成启动目录，与 `tanya.log` 的 `ws` 打架）。故默认路径的 `SetupCrash` 放在 re-exec 与 `applyWorkspace` 之后，会话宿主进程（`shell.IsSessionHost()`，宿主循环不返回）则在入口单独开；`logSetup` 拿到配置后再按 `log_file` 定最终路径，同路径不重开（`crashPath` 记账）。`log_file: off` 撤销崩溃落盘（`debug.SetCrashOutput(nil, …)`）并禁用 `tanya.log`——若进程已按默认路径建过 `crash.log`，那文件里只留启动 header、不再增长。

## 测试

**测试断言的是契约、不是排版**（2026-12-11 收敛）：纯拼接函数（`systemBase`、`envSection` 这类无分支、无输入差异的字符串组装）只断言它们对外承诺的结构——顺序（谁在前谁收尾）、存在性（该有的键/段在不在）、不含项（已废弃的 `CWD:` 行）——不断言换行数、空行数或整串 golden。理由：整串 golden 与换行计数是把函数体的拼接表达式抄成断言（同一逻辑写两遍），排版调一次就要陪改测试，而它对行为零约束；真正的排版回归看渲染审计与目视（`scripts/render_audit.py`、pty 模板）。断言的对象应当是「改了会坏事」的东西：`TestSystemBase` 守 plan 判据在环境段之前、`TestEnvSectionKeys` 守三条键与 `CWD:` 不回归、`TestSystemPromptHasDestructiveOpGuard` 守提示词里的纪律条目（代码保证不了，只能查片段）。同一个判据适用于布局代码：`repl/picker_test.go` 不再写「窗口恰好 31 行」或「窗口是第 6..35 项」（那是 `visible()`/`follow()` 的公式），改守「块不溢出屏幕、光标项在窗、已滚离的另一端不在」——把 `pickerTailReserve` 从 1 改成 3 测试应全绿，改成 0（块占满整屏、滚屏使记账失效）测试应红，这才说明测试锁的是行为。这类契约断言还必须扛得住变异——把顺序故意改错时测试要红，否则等于没测。

标准库 `testing` + `httptest` mock LLM（`agent/mock_test.go`，脚本化 `mockStep`，content/arguments 多 chunk 发送以覆盖流式合并）。覆盖 calc（`tools/builtin`）/shell（`tools/shell`）/config/SSE 解析/trim/会话往返/Ask 全链路/回调。readline 用 fakeTerm 注入按键，终端挂断/空闲超时/转义残片等真实 pty 行为由自驱动 pty 自动覆盖（`readline/device_posix_pty_test.go`），Console 仲裁层用 fake device 全量单测（`readline/console_test.go`），其余真实终端行为 pty 人工验证。repl 覆盖渲染纯函数与非 TTY 降级。

repl 输出侧测试方法（输出收敛方案阶段 0-4 建立；流式期热键用例 2026-09-27 改由 `fakeTerm.push` 模拟常驻读者送键，工具期断言由「读循环已 EndRead」改为「工具块先于工具执行」与「工具后热键仍生效」）：① **注入 writer**——`NewStreams(out, err, mode)` 可注入，测试用 `syncBuf`（互斥缓冲，`-race` 安全）与 `writeCounter`（断言"整块一次写完"），不再替换 `os.Stdout`；② **fakeTerm 驱动 Run**——`repl/faketerm_test.go` 实现 `readline.Console`，带 `inKey` 标志与 `onKey` 钩子；③ **写权协议断言**——`output.guard` 仅在 `emit`/`atomic` 触发（裸 `Write` 不触发，避免 Editor 合法回显误报），"输入期不得 emit"由正向用例 + 反向对照用例（故意在 `ReadKey` 内写入必被捕获）双保险；④ **可见集矩阵**——`Kind` × 三档模式的可见性以硬编码表锁定；⑤ **golden 字节**——rich 非 TTY 与 TTY 追加式收尾各一条基线，plain/plain+verbose 各一条；⑥ **跨提交逐字节回归**——用 `git worktree` 检出上一阶段提交构建旧二进制，同 cwd、同 ldflags 跑同一输入序列（pty 经 `script -qec`），归一化时钟与耗时后 `cmp`，作为"默认行为零变更"的硬证据。pty 目视模板见 `scripts/repl_tty_check.sh`（自动跑前两条，其余人工）。

终端租约三层测试：① `readline/lease_linux_test.go` 自驱动集成（测试自身分配 pty 充当真实 tty，经 `newBridgeTTY` 注入）断言子进程 `/dev/tty` 可读、`tty` 输出为 pty slave、`GPG_TTY` 覆盖、初始尺寸复制、raw 设置与恢复、`^C` 透传、Attach 前预置输入不丢、子进程存活时 `stop()` 及时返回；`readline/lease_posix_test.go` 覆盖 `LendStdin`（空设备 + 锚点序 + termios 复原 + 无控制终端兜底），`readline/device_posix_test.go` 覆盖 `Sane` 四态；② `tools/shell/bridge_test.go` 用 fake Console（os.Pipe 造流）断言借出全流程、`LendFull` 失败即报错且不执行、非交互只借 stdin；③ 真实 tty E2E（gated，用 `script -qec` 驱动真实 /dev/tty，不参与默认 `go test`）：`TTY_E2E=1`（agent + tools/shell 全链路，跑 `./tools/shell`）、`TTY_E2E_REUSE=1`（同进程连续两次交互命令，覆盖 `ownTTY` 打开/恢复/重开复用路径）。

非 gated 补强（2026-09-27，控制台层复核产出）：`readline` 侧 `TestLendFullThroughConsole` 以 `lendPump` 注入 pty、经真实 `Console.LendFull` 入口覆盖 `lendFullImpl`/`fullLease` 生产链（三路接同一 pty slave、子进程 `/dev/tty` 读到输入、捕获流完整、`Release` 幂等 + termios 复原 + pty 释放），`TestKeysTermiosClearsSignalAndCanonical` 锁死 Keys 模式位组合（清 `IGNBRK/BRKINT/PARMRK/ISTRIP/INLCR/IGNCR/ICRNL/IXON`、`ECHO/ICANON/ISIG/IEXTEN`、`OPOST`，`VMIN=0/VTIME=1`，掩码外位不动），`TestSizeFromPTY` 覆盖真实尺寸三态；`repl` 侧 `pickSession` 空列表/非逐键回落/读尽与中断/取消键/尺寸变化重绘五分支与 `ask` 冒烟（回合前 `Sane` 自愈 + 回合订阅中断）、`main` 侧 `consoleForShell` 适配器租约透传与错误回传各有用例（2026-12-03 补：`Console`/`Lease` 契约归 `tools/types`、`readline` 的 `Lease` 是别名，适配器与其用例已删除）。E2E 提示里的 `-run` 名与实参必须一致——`TTY_E2E_REUSE` 用例的输入须**间隔喂入**（一次性写入会被第一个命令的 pty 吃掉）。

输出侧渲染审计（`scripts/render_audit.py`，先 `make build`）：内置 mock LLM（responses 协议 SSE，事件形态对齐 `agent/mock_test.go`）+ pty 驱动真实二进制 + VT 回放（DECSTBM / 自动换行 / 光标可见性 / 备用屏 47·1047·1049 / 保存槽按屏索引 / SGR 状态与 DECRC 属性恢复；DECSTBM 按真终端实测建模——光标一律 home 到绝对 (1,1)，比 xterm 的「夹到上边界」更狠）+ 不变量断言，全量约 15s、无网络依赖。不变量：`overwrite`（写入非空白单元格）、`region_scroll`（只在滚动区内滚动）、`cu_clamped`（相对上移超出光标所在行，会被视口夹到顶行）、结束时 `autowrap_off` / `cursor_hidden` / `margins_set` / `alt_screen_on` / `sgr_open`。场景 want 三档：`clean` 要求不变量全为 0（回归门）、`leak` 断言 `expect` 列出的违反项被复现（已知缺口门，修好后改成 `clean`）、`note` 只报告不断言；`--dump NAME` 打印该场景回放后的屏幕。诊断计数 `cursor_restore`（光标被保存槽恢复且位置确实跳变，**且该槽在本回放中从未被写过**——即陈旧槽值被恢复，裸发 `DECRST 1049` 的典型症状；被 `DECSC`/`1049h` 写过的槽被恢复属预期、不计数）不断言、仅报告，真正的门是 `overwrite` 与结束态不变量。2026-09-20 起已无 leak 门：原 `leak-picker-unpaged`（picker 未按屏幕高度分页，`CursorUp(len(items)+1)` 被夹到顶行）改为 `clean-picker-paged`（40 个会话 + `--dump` 目视：单块 31 行、无重复残影）——picker 分窗 + 上移量按实际写入行数记账后 `cu_clamped` 归零；同日新增两条转义注入门：`clean-history-escape`（`sh_raw` 构造内层含真 ESC 的 tool_call 参数 → `/history 2` 回放 `→ 工具 参数` 行：清洗缺失时 `CSI 2J` 会清屏、屏幕断言失败）与 `clean-picker-escape`（`session_evil` 让种子会话摘要含 ESC → `/load`：清洗缺失时菜单被清屏），两者都以「去掉清洗即变红」实测过；光标锚点类的回归门：`clean-alt-screen-exit`（子进程用 `47h` 进备用屏后退出）、`clean-tty-modes`（`?7l`/`?25l` 残留）、`clean-interactive-release`（interactive 密码提示后桥接 release 的 `?1049l` 跳位）、`clean-interactive-short`/`clean-interactive-long`（interactive `seq 1 5`/`seq 1 60`；2026-10-10 跟随改动前分别报 `overwrite` 4/19，即结果块吃掉子进程输出）——交出终端前 `SaveCursor`、释放时跟随重存与复位后 `RestoreCursor` 任一步退化成 no-op，这些门连同其余 clean 门都会变红（实测去掉存档得 `overwrite` 44、去掉归位得 `overwrite` 50），故它们既是 2026-09-16 锚点修复、也是 2026-10-10 跟随改动的回归门；子进程只挪光标/设滚动区且不复位的两条（原 `clean-tty-scrollregion`/`clean-tty-cup`）改判 `leak-tty-scrollregion`/`leak-tty-cup`（`expect: ["overwrite"]`，实测 43/78），是跟随的既定代价（收口需 DSR 判据，留档见 `docs/cursor-anchor-follow.md`）。note 只剩 `note-partial-line`（子进程直写 `/dev/tty` 的半行残文，跟随改动后该残文被保留而非覆盖）

会话交接测试（`agent/handoff_test.go` / `repl/handoff_test.go`）：切换会话（旧文件含 tool_call、工具结果与移交事实行且其后无追加，新文件为 system 快照 + 交接消息）、`TakeHandoff` 一次性、`continue` 缺省 true / 显式 false、`Continue` 的追加与中断/错误回滚、空摘要与超限拒绝、同回合二次调用、错误回合丢弃 pending 且不残留到下一回合、`-n` 不落盘、摘要换行归一、旧会话逐条不被改写、REPL 三入口（`/next` 无参停、`/next <指令>` 参数作为新会话首条 user 输入并立即执行、模型自调缺省续跑）与「未生成交接摘要」提示、命令路径忽略 `continue`（含**带参 + `continue:false`** 仍续跑）、工具清单顺序（注入项 + `next_session` + `agent_custom`）；补强项（2026-10-10，由变异复验找出的洞）：摘要上限**边界**（恰好 `handoffSummaryLimit`）与 **rune 计数口径**（`limit/2` 个中文字符字节数已超仍应通过）、`Continue` 与 `/next` 在**归档只读**态拒绝、交接后 `REPL.started` 重置、收尾块**整行文本**（旧会话 id/用量/文件行 + 精确的「交接 N 行」）与 `-n` 的未写入行、`NewSession`/`Fork`/`LoadSession` 清陈旧 `handoffPend` 与 `lastHandoff`。

会话归档测试：卷往返（entry 字节与源文件一致、entry comment 的条数与摘要与实读扫描一致）、comment 上限（4 KiB 硬上限、多字节截断降级、`trunc` 标记）、筛选（`OlderThan`、`Exclude`、5 分钟空闲保护、`DryRun` 不落盘、已在卷内 id 去重、0 候选不建空卷）、列表分组排序（活动前归档后）、`/archive` 的预览/确认/取消/非交互降级（`MsgArchiveOnlyTTY`）与保留数、窗口两种口径、`/archive` 恒排除当前会话、损坏卷（截断/CRC 错：列表不崩、载入报错且卷不动）、`*.tmp-*` 忽略、同 id 双区取活动、归档只读态不写盘且 `Ask` 报 `ErrArchiveReadOnly`、`Fork` 从活跃会话与归档会话两条路径的落盘内容/后续增量/原文件不被改写、`rotate` 规避同秒占用名、`resolveWorkspaceDirs` 三态推导、`ParseArchiveArg` 表驱动、picker `[归档] ` 标记渲染。

## 系统提示头部（env 段）

- 定位：只注入模型无法廉价自探的最小事实集——平台事实与执行契约（shell 名、可用程序与交互语义已由 `run_shell` 的工具描述承载，不在此重复）；工具清单不注入 prompt（function calling 已完整提供），工具版本/分支/目录列表等易变信息模型可按需自探，一律不预注入
- 组装：**由 `main` 组装**——`main.systemBase()` = `systemPromptFile`（内置提示词原文）+ 空行 + `envSection()`（纯函数，不接收 shell 信息），经 `agent.WithSystemPrompt` 注入为 agent 的**基座**；`agent` 侧无 env 段概念（无 `Agent.env` / `runtimePrompt` / `envSection` / `EnvReporter`），`promptBuilder.build()` 只在基座后追加两层 AGENTS.md
- 段序：`system_prompt.md` → `# 环境`（紧随内置提示词）→ `# 全局说明（~/.config/tanya/AGENTS.md）` → `# 项目说明（AGENTS.md）`
- 生命周期：基座在 `main` 构造期算一次、随 `Options.systemPrompt` 定格进 `promptBuilder`，并**进快照**（写入会话首行 system）；`/load` 时随首行还原（不再重算），`/new`/`/switch` 复用同一份注入基座
- 为何定格：system 位于序列化后的 messages/instructions 之前，其任何字节变化都击穿其后全部 history 与 tools 的缓存前缀（实测量化见 battlelab 的 `docs/cache-probe.md`）。新增字段的准入红线：只收构造期确定的事实，永不引入请求期/TTL 类输入（定格是**进程内**稳定性要求，跨版本无此约束，见《系统提示与缓存友好》）
- 输出格式（3 行紧凑键值，全部源自构造期事实；同一次构造字节级确定）：

  ```
  # 环境
  OS: linux/amd64
  TIMEOUT: 默认 60s（interactive 时 300s），上限 900s
  OUTPUT: stdout/stderr 头尾各 30KB，中间截断
  ```

- **无 CWD 行**（2026-09-24）：`agent` 作为通用 agent 核心不应感知工作区，且 `/switch` 换工作区后 system 前缀本就不该改写（CWD 若在 system 内，切区即击穿缓存前缀）；工作区绝对路径改由模型按需自探（`pwd`）、或从提示符 `{cwd}` / 工具结果获得
- 事实源单一：OS 行取 `runtime.GOOS`/`GOARCH`（main）；TIMEOUT/OUTPUT 两行由 `tools/shell` 导出常量（`TimeoutSec`/`InteractiveTimeoutSec`/`TimeoutLimit`/`MaxOutput`）程序化生成
- **SHELL 行已删（2026-11-27）**：shell 名已由 `run_shell` 工具描述给出（`在 linux 内置 bash 解释器中执行命令…`，随配置动态生成，还附带可用程序清单与 vbash 的构造边界），环境段再报一次纯属同源重复；删除后 `envSection` 不再需要 `shell.Invocation` 参数。
- **TTY 行已删（2026-11-27）**：原 `TTY: 交互提示须写入 /dev/tty 才可见（stdout/stderr 被工具捕获）` 是 2026-09-09 随 `interactive` 参数引入的（当时普通命令 stdin 直通 `/dev/tty` 并移交前台组）。2026-09-27 控制台层 S5 下线该形态后此行的前提已不成立，且字面读作「要给用户看就得写 `/dev/tty`」——那是绕过工具结果、扰乱渲染的旁路（见 `docs/repl-status-append.md`），真正的正路是 `interactive: true`（`run_shell` 工具描述已完整覆盖）。故整行删除，环境段只留平台与执行契约事实
- 取舍：环境事实定格在进程启动时刻（换机需重启进程）；目录内容、分支、工具版本等项目事实一律不注入，由模型按需自探（`ls`/`git rev-parse` 等）
- 可测性：main 侧 golden（`main_test.go` `TestEnvSectionNoCwdAndGolden` / `TestSystemBaseAppendsEnvAfterPrompt`）；agent 侧 `TestSystemPromptIsInjectedBase`（system 等于注入基座）+ `TestEnvStableInSession`（会话期间快照冻结守卫）
