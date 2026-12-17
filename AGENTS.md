# tanya

极简命令行 AI Agent，Go 编写，无 GUI/WebUI。模块路径 `github.com/LaoQi/tanya`。
本文件只记现行约束，细节见 `docs/`；变更记录一律写根目录 `CHANGELOG.md`（新条目置顶）。

**核心库已抽到 `github.com/LaoQi/battlelab`**（`agent` 回合核心、`tools` 标准工具集、`ctty` 终端原语），本仓只留终端前台（`main`/`repl`/`cli`/`types`/`readline`/`render`/`config`）。开发期两仓用 `replace ../battlelab` 联调；改这三包请改 battlelab 并在本仓同步 import 与 CHANGELOG。

## 设计约束

- 极简优先：本仓直接依赖仅 `gopkg.in/yaml.v3` 与 `golang.org/x/sys`（另加本地联调的 `github.com/LaoQi/battlelab`），新增依赖需先讨论
- package 划分见下文《结构》，根目录只放 main.go 与顶级包；`agent`/`tools`/`ctty` 在 battlelab 且零内部依赖
- 平台分片一律白名单：`linux`/`darwin`/`windows` 各一个装配文件，posix 共享实现落 `linux || darwin`，其余平台 stub；Linux 为主、macOS 尽力
- 终端输入层自研（raw mode + ANSI 渲染 + fish 风格 ghost 建议），不引入 TUI 框架；Windows 只支持 Windows Terminal（不支持 cmd/老 conhost）
- `ctty` 是**零依赖叶子**、只有原语与信号面：`/dev/tty`、termios、模式与光标、探测、SIGTERM/SIGHUP/SIGINT/SIGWINCH/SIGQUIT 一律收敛在此，任何层可直接依赖、不需注入；注入只针对**终端所有权**（`Console`/`Lease`）。业务层（`repl`/`main`）不出现 `os/signal`，退出走 `REPL.quit()`、退出码取 `ctty.ExitStatus()`，见 battlelab 的 `docs/ctty.md`
- 终端持有者唯一（`readline` 的 `Console`：仲裁 + device + 租约；`repl` 只消费事件流与租约，`agent`/`tools` 经注入接口跨界）。借出两型：`LendStdin`（普通 run_shell）不直通终端、不移交前台；`LendFull`（`interactive: true`）Linux pty 泵 / Windows `CONIN$` 直通，darwin 与借不出**明确报错**（`ErrNoLend`，不回退）。**锚点跟随**：释放时把归位点改写为子进程留下的位置（`SaveCursor` 必须在 `ResetModes` 之前）；子进程只挪光标/设滚动区且不复位时仍会覆盖（已裁定代价）。`^C`：tanya 持有期归一为中断、借出期归子进程；不做 `^Z` 检测。**读循环归 Console**（`SubscribeKeys` 才武装常驻读者，借出自动挂起/恢复），尺寸消费面无状态。**读者读路径不依赖 termios**：`readChunk` 先 poll（100ms）再 read，子进程经 `/dev/tty` 把共享 tty 改回行缓冲也不会让读者永久阻塞（`joinReader` 另有 1s 兜底；读者每 ~1s 核对并重设自己的模式位，借出期不重设）。见 `docs/terminal-console.md`、`docs/cursor-anchor-follow.md`
- **接管运行中的实例**（`tanya attach` + `cli` 实现，契约在 `types`）：发现域限**当前工作区**（run 目录与 sessions/archive **同 base**，`-n` 不建不注册）；协议为一条 AF_UNIX 连接上的 JSON 流（`hello` → `takeover` → `result`），**无 token、无 wait、无心跳、无 status、无 kill**（A 交接后自行退出，B 不探测不清理），取消＝关连接（**挂起项在对端断开即摘除**，不挡新请求；force 客户端限时 15s，超时关连接报错），陈旧项默认只跳过不删、清理走显式 `tanya attach --clear`（与 `agent_custom` 的 `clear attach` 共用内核与文本，见 `docs/attach.md` §11）；force 中断**直连回合 ctx**（不依赖事件注入）。**忙时非 force 的交接点下移到回合内请求间隙**：`EventRequestStart` 带 ack，主循环在 `t.Handle` 后、放行 agent 前试 `trySeamTakeover`，成功即 `cancelTurn` + `errSeamHandover`（`runPrompt` 只 `turn.abandon()`，跳过回合结算，`Run` 见 `seamDone` 退出），`Result.MidTurn` 标记回合未完成、接管方先 `Continue` 续跑再进提示符；合法边界只有轮间隙（工具结果已回填落盘、下一次请求未构造）与回合出口，流式中/工具执行中不做。**唯一保证是 A 的三步顺序**：`AppendNotice` → `FreezeSession` → 应答（应答即承诺已停写）；对端断开或写出失败则回滚（追加 `[接管未成立]`、解冻、继续运行）。会话**续写同一文件同一 id**、首行 system 快照不改写；传输用 `net` 的 `unix`（不可用即禁用、不回退）；注入与残留清理走 `readline.Poster`/`Drainer` **可选接口**（非 TTY 不注册）。见 `docs/attach.md`
- 仓库根两份纯文本编译期嵌入、改动需重新编译（`system_prompt.md` 与 `config.example.yaml`，后者即 `tanya config` 的原样输出，与 `config.Default()` 一致性由根包测试守护）。注入基座 = 内置提示词 + **环境段**（`main.envSection`，只有 OS/TIMEOUT/OUTPUT 三行；CWD 由自探、shell 名与可用程序由 `run_shell` 工具描述承载，均不重复注入）经 `agent.WithSystemPrompt` 注入——`agent` 无内置文本、**无 env 概念**（快照 = 基座 + 两层 AGENTS.md）
- 多模态输入：对话行内 `@<路径>` 是**文件引用**（`repl/ref.go`）——只做**存在性检查**与回显，**不读内容、不进请求**；**文本保留 `@` 原样**发给模型、解析不成功**静默按普通文本**；含空格路径按**最长存在路径**匹配、补全**原样插入**（不引入引号/转义），不限图像扩展名。**图像进模型的唯一通道是标准工具 `read_image`**（`tools/image`，含 `region` 区域读取）：`ToolResult.Images` 由回合循环在本轮**全部 tool 消息之后**聚合为一条 user 图像消息（不打断 `tool_calls → tool` 相邻性）；图像**内联 base64** 进 history 与会话文件（`Message.Images`）。见 `docs/multimodal.md`
- 工具 = **调用方注入**（`agent.WithTools`，保序在前）+ 自带的 `next_session`（会话交接）与 `agent_custom`（恒末两位，`agent_custom` 最末），装配期一次合成、之后**运行期冻结**，无运行期注册 API、不做插件。注册**仅作契约**（不校验重名、不仲裁）：`lookup` 首个匹配胜出，清单顺序即请求 `tools` 顺序。接口：`Tool` 三方法（`Name`/`Definition`/`Invoke`）+ 可选 `Interactive`；结果 `ToolResult{Text; Output; Images}`（`Text` 回 history、`Output` 是表现层消费的结构化执行事实、`Images` 聚合成一条图像消息）；外部经 `agent.NewTool`/`agent.NewToolDef` 构造，见 `docs/design.md`《工具》
- 标准工具集（`run_shell` + `read_image` + `get_time`/`get_env`/`calc`）落在顶级 `tools`，`main` 先以 `tools.NewShellRuntime(tools.ShellRuntimeConfig{...})` 收拢 shell 接入（Resolve、内置解释器的 subreaper 与进程围栏、退出收割），再经 `tools.Standard(rt.Config(), tools.ImageConfig{...})` 一次取齐按固定顺序注入；**`agent` 不带任何工具实现**（作库用时只有 `agent_custom`），也不认 shell。策略：以 `run_shell` 为核心，新能力优先用 shell 组合实现，纯计算/查询放 `tools/builtin`
- 工具自带**表现层视图**：`present.ToolView`（`Title` 顶替标题显示名、`Args` 渲染参数区，`ok=false` 即回落通用渲染）注册进 `present.Registry`，`main` 装配（`views.Register("run_shell", repl.ShellView(rt.ShellName()))`，标题即实际 shell 名 + `$`）经 `repl.WithToolViews` 注入。**结果区不经视图**：`ToolResult` 只有两种形态，有 `Output` 就按事实渲染（`repl/output_view.go`：输出流/退出码/耗时/行数，stderr 带 `2| `），只有 `Text` 就回落文本——对任何工具一视同仁。`repl` 生产代码**不导入任何 `tools/*`**
- `agent_custom` 供模型运行时自调与自省：key 表驱动，**内置 key** 只写内存、不落盘不入会话，`/load` 或重启后回落配置；key 表含 `attach`（当前工作区运行实例）且 `action=clear` 是内置 key 里**唯一的磁盘副作用**（只删 run 目录里探测无响应的残渣，不碰会话/归档、不 kill）；键表可由宿主经 `agent.WithControlKeys` 追加（本仓的 `plan` 键即如此：它把事实行写进 history，属有意为之的状态载体，见 `docs/plan-mode.md`），见 battlelab 的 `docs/agent-control-tool.md`
- **plan 模式**（`repl.PlanMode`，见 `docs/plan-mode.md`）：**纯提示层**——没有 `/plan` 命令、没有启动参数、没有配置键，唯一开关是模型经 `agent_custom` 的 `plan` 键（`on`/`off`），用户用自然语言指挥；不拦工具、不做沙箱。状态 = 进程态 + 历史事实行（`系统提示：已进入/已退出 plan 模式` 两个前缀，`planMarkedOn` 只看尾部最近一条），故会话文件自带状态、`/load` 与 `attach` 接管后可从历史推导：`SessionNew` 复位为关、`SessionLoad`/`SessionAdopt` 按历史推导，其余边界保持并在缺入口指令时补注入；每回合**首个请求前**（`BeforeRequest`，`Turn==0`）按「历史有无入口指令」注入完整指令或一行提醒。**关闭方向需用户行内确认**：battlelab 的外部键写前闸门 `ControlKey.Guard` 在回合内投一条 `inConfirm`，由 `Editor.Readline` 读一行（只认 `y/yes`，回车/其它取消，`^C` 取消并中断回合，每回合一次机会，确认行不进命令历史）——**回合内按键的特例只有 `Ctrl+O`，其余一律走行编辑器**，不新增第二套按键订阅。**无交互输入（`canInput` 为假）或 `ask` 单发模式时整体不装配**：键不可见、提示符无 `[plan]` 标记、无任何注入，且不做「跳过确认放行」的降级与历史残留对账
- **会话交接**（`/next` + `next_session`，见 battlelab 的 `docs/session-handoff.md`）：摘要现写、进新会话首条 user 消息（system 快照机制零改动），旧会话只追加一行 `[会话已移交至 <新 id>]`（不裁剪、不改写、不归档）；工具**只置 pending**（就地 rotate 会撕碎 `tool_calls → tool` 相邻性与 append-only 假设），应用点在**回合出口**（`Agent.settleTurn`，`err == nil` 时；中断/报错丢弃 pending）；续跑走 `Agent.Continue`（不追加 user 消息跑一轮）；`/next` 命令路径的续跑只由命令参数决定、**忽略**工具 `continue`；**`workspace` 参数可把新会话开到目标工作区**（落点/system 快照/工具默认目录随过去、旧会话事实行标注目标、`repl` 重绑 attach；目标不可用则**整次交接作废**并停住等输入，绝不在错误工作区续跑）——工具期校验非法即报错不置 pending，同工作区视为未指定；**上下文达 `handoff_hint_tokens`（仅 yaml，默认 196000，`0` 关）时由 `repl.HandoffHint` 钩子在 `BeforeRequest` 注入一条交接建议**（每会话一次、`SessionEvent` 自动重新武装；只提醒不拦请求、无强制档/停止/预算闸门，判据 `max(实报 ContextTokens, 估算 Est)`；见 `docs/handoff-hint.md`）
- 缓存不变性（history append-only、system 快照冻结、`/load` 还原首行）是**优化手段**、非红线：只保证「同一二进制 + 首行快照未改写」，跨版本无约束。**开发期改动不在此列**——改文案/加 key/升级二进制对运行中的进程无影响，新版本处理旧会话最多首轮 miss 一次、随即重新命中，无实质代价，**不得作为设计取舍依据**；battlelab 的 `docs/cache-probe.md` 的台阶只用于评估**运行期**易变输入。见 battlelab 的 `docs/cache-probe.md`
- 启动即拒绝 root：`ctty.IsRoot()`（posix 取 euid 0，其余平台恒 false）为真则整个入口拒绝（`-v`/`config`/`ask`/`init` 无豁免），逃生舱只认 `TANYA_ALLOW_ROOT=1`；判定在 `main`
- 启动即要求可用 shell：解析（配置覆盖 > 平台探测）全落空即报错退出、无降级；解析点在 `tools.Standard`，`agent.New` 不感知 shell
- `run_shell` 的执行器就是 **`shell` 配置项的取值**（`vbash` 与 `bash`/`zsh`/`pwsh` 同级，**没有独立开关**；默认 `DefaultShell = "vbash"` 即内置解释器，`Environ` 必填、由 `main` 传 `os.Environ`）：内置解释器下不支持的构造直接报错、**不回落系统 shell**，`interactive: true` 仍经解释器、且**前台**外部命令由**会话宿主进程**承载（`main` 入口须调 `tools.RunSessionHostIfRequested()`，漏接则整次工具调用报无法借出终端；后台外部命令由 tanya 直接启动、可跨轮存活，见 battlelab `docs/shell-tool.md` §17.2）；`notify_cmd` 走 `ShellRuntime.Runner()`（`Builtin` 时同样进解释器）。能力边界见 battlelab 的 `docs/vbash-capability.md`
- 配置分层：`agent.Config` 只留运行时核心项，终端表现项外移顶级 `config` 包（`config.UI` inline 合成）、`shell` 覆盖为顶层字段由 `main` 读给 `tools.Standard`；**yaml 键名与 `TANYA_*` env 名全程不变**，`config.example.yaml` 与 `tanya config` 输出逐字节不变。`agent` 无配置加载机制（不读 yaml/env），路径由调用方写入 `Config.ConfigPath`；`Config.Validate()` 在 `agent.New` 入口调用，**`api_key` 唯一豁免**；默认值与加载归 `config` 包，见 `docs/design.md`《配置分层》
- `-C <目录>` 是**真实生效的参数**（启动时 `os.Chdir` 一次，此后全程不再 chdir，「进程 cwd 恒为启动目录」不变量不变），仅 **REPL 模式**下由 `main` 在 `flag.Parse()` 之前经 `cli.Reinject` re-exec 注入到 argv 最前，故 `ps` 显示的那行**本身合法可执行**；子命令（`ask`/`init`/`config`/`attach`）不注入，已给 `-C` 时幂等跳过；一切失败（取不到 cwd/exe、exec 失败、非 Linux）**静默继续**，绝不挡住启动，无逃生开关。平台代码收敛在 `cli` 的 reinject 分片（`cli/reinject_linux.go` 实现 / `cli/reinject_stub.go` stub），`main.go` 不出现 `syscall`/`GOOS`/build tag。`-c` 相对路径在 chdir 前固化为绝对
- **命令行参数：常用的长短名成对，不常用的只留长名**（2026-11-20 收敛，用户口径「字母表字母多了去了，短名长名都保留；部分不常用的可以不要短名」）：**常用**（手敲频繁）`-c/--config`、`-C/--workspace`、`-n/--no-save`、`-p/--plain`、`-r/--resume`、`-v/--version` 成对注册（`fs.Bool`/`fs.String` + `*Var` 指向**同一变量**）；**不常用**只留长名：`--session-mode`、`--model`、`--verbose`。`flag` 包把 `--x` 归一为 `-x`，故已注册名的两种横线写法都可用（`-config` 也能跑，属 `flag` 固有行为、不作为宣传口径）；`attach` 子命令的 `cli.ParseAttachArgs` 同一规则（`splitAttachArg` 去横线按名匹配）。帮助屏**不再用 `flag.PrintDefaults`**（成对注册会打两行、长短名不成对），改由 `cli.usageRows` 手排合并长短名并按显示宽度对齐描述列，选项段顺序是**只有长名的在上、长短名成对的在下**；每行带两份描述——`short` 给 `-h` 精简屏（只求认得出来）、`long` 给 `tanya help options`（默认值与口径）——新增参数必须同时进 `cli.RegisterFlags` 与 `cli.usageRows`（`cli` 包测试双向守护），并先判断常用度决定要不要短名；子命令的分页说明在 `texts/usage.go`（`tanya help <子命令>`，无参只列子命令名）
- `-r`/`--resume` 是**启动即恢复最近会话**的 REPL 参数（`cli.ResumeSession` + `cli.PickLast`）：候选为当前工作区**活动会话**按 **mtime 降序**（平局按 id 降序；归档卷不参与），无候选静默开新会话，无持有者则 `LoadSession`，被另一实例持有则**走现有 attach 路径接管**。**顺序不变量**：先定会话再查持有者（反过来会选错）；载入报告由 `Run` 打在 `autoArchivePrompt()` **之前**（恢复的会话才稳定落在归档 `Exclude` 面上）。与 `ask`/`init`/`config`/`attach` 互斥；`-r -n` 命中持有者报错；多持有者报错列出；竞态（`cli.Alive` 为假）回落直接载入。`ModTime` 是 `refreshActive` 里 `e.Info()` 的副产品，**无额外探测开销**，故 battlelab 侧零改动。见 `docs/design.md`《`-r`/`--resume`》
- `init` 子命令是新工作区的一次性脚手架（幂等、不覆盖既有文件），**建完即退出、不进 REPL**（口径同 `ask`/`config`）；忽略文件的询问只认「stdin 是终端」，非交互直接建（按 `/dev/tty` 能否打开判定会在无人应答的 `run_shell` 里挂死）；不做项目探测、不调模型，见 `docs/design.md`《init 模式》
- **CLI 分层**：不进 REPL 的一次性子命令（命令行词汇 `Cmd`/`ParseCommand`/`AttachArgs`、`init`、`config`、`-r` 的会话挑选）归 `cli`；REPL 循环、回落渲染与接管归 `repl`；两者**生产代码互不 import**（`repl` 的测试会 import `cli` 造装配，方向单向），共同依赖叶子包 `texts`；接管能力经 `types.Host`/`types.Handler` 注入（`repl` 只依赖接口，实现在 `cli`）。包粒度判据：① 被 ≥2 个互不应依赖的包共用（`types`/`texts`）；② 独立关注点且有独立测试面（`config`/`diag`）；③ 有独占的测试基建（`tests` 的 `TestMain`）。三条都不满足的单消费者小机制并入其唯一消费者（`procarg` 已并入 `cli`，`-C` 的选项名与 argv 注入随之下沉）`cli` 的输出面只认窄接口 `cli.Out`（`Print` 一个方法）。终端状态（`theme.Semantics`/`term.Profile`/`ctty` 探测结果）由 `main` 装配后按值传入，`cli` 不持有进程级状态
- 会话归档：写入触发点只有 `/archive` 与启动自动归档两处，共用 `REPL.archiveFlow`（先报告再确认）；卷无损、写入后不可变、不做解档；归档会话 `/load` 只读、继续对话一律 `/fork`，见 battlelab 的 `docs/session-archive.md`
- 回合渲染单 goroutine 事件合流（`repl/turnloop.go`）：agent 事件与完成信号同 channel FIFO、保尾事件不丢、工具块先于工具输出上屏、请求间隙可交接（`EventRequestStart` 与 `EventToolStart` 同款 ack，见上条 attach）；思考期 `Ctrl+O` 经 `Console.SubscribeKeys` 送键（门禁 posix + keys + 富档）；`ReadEvent` 空闲返回 `EventIdle`（不 dispatch），见 `docs/stream-input-events.md`
- REPL 输入分发（`repl/dispatch.go`）：`/` 白名单斜杠命令、`exit`/`quit` 内建退出、`:`/`：` 显式对话前缀；进程 cwd 恒为启动目录（不 `os.Chdir`），`run_shell` 默认在当前工作区执行、可用 `cwd` 指定单次目录；`/switch <dir>` 按新目录重建会话，失败或目标非法时原工作区与会话不动；注入工具**不重建**，默认目录由 `tools.ShellConfig.Workspace` 活取
- `api_protocol` 双通道（yaml/env，默认 `responses`，非法值启动报错）：`responses` 走 `/responses`（reasoning 明文捕获/回传、固定 `store: false`），`chat` 走 `/chat/completions`（思维链走 `reasoning_content`），见 `docs/design.md`《LLM 接入》
- 请求失败自动重试：`max_retries`（默认 2，`0` = 关闭，`TANYA_MAX_RETRIES`；tanya 侧上限 20 越界回落默认）。重试包在库的 `Client.Request` 外层（两协议共用，每次尝试 = 一次完整请求），只重试传输层错误、`408`/`425`/`429`/`5xx` 与「无产出时的流中断」；**一旦 emit 过 `EventContent`/`EventReasoning`/`EventToolCall` 即停**（已上屏内容无法回滚），语义失败（`semanticError`）与其余 4xx 不重试；退避 0.5s 起翻倍封顶 8s、`Retry-After` 优先封顶 60s、等待可被 ctx 取消。提示走 `EventRetry`（错误原文完整不裁剪，重试计划另起一行，`KindToolStatus`）。**失败结果一律进 history 并落盘**：有产出时带出已上屏的半截正文与思考（残缺 `tool_calls` 丢弃，避免下一请求被拒），无产出时保留本轮 user 消息，随后追加 `[本轮因错误中止：…]`；写入只发生在错误出口一次，不在流式期间。见 `docs/design.md`《请求重试》《流中断》
- 思考等级只用标准字段 `reasoning_effort`（minimal/low/medium/high/max），不用厂商私有参数；设置后两协议均不发 `temperature`
- 出站 UA：默认 `tanya/<版本> (+https://github.com/LaoQi/tanya)`（不做伪装；格式源 `agent.UserAgent`，`<版本>` 由 `main` 经 `config.Version` 注入、与 `-v` 同源，未注入即 `dev`），`user_agent` / `TANYA_USER_AGENT` 可配（显式设置后原样发送、不再走默认格式）
- 输出侧动态文本（模型输出、用户输入、工具参数、服务端数据、错误信息）落屏前一律清洗控制序列；`emit` 只承载自生成样式文本、不做 emit 级全局 Strip，见 `docs/design.md`《输出流与 Kind》
- 宽度只服务于 tanya **自身的排版**：一律按**显示列**（CJK 不按 rune/字节）并留余量（贴边取 `cols-1`）；**长文本超宽的换行交给终端**（唯 markdown 正文与工具命令块自折，它们靠缩进/围栏表达结构）。宽度来源统一 `LiveWidth`；「不可知就保持原样」的位置用 `REPL.termCols()`（取不到返回 0），不按 rune 猜，见 `docs/design.md`
- 颜色一律 16 色基本 SGR 码（30-37/90-97），不用 256 色/truecolor
- 表现层无进程级全局：profile（TTY/色档）以**值**传递——`style.Style.With(prof)` 绑定后 `Bound.Sprint`/`Frame`、`term.Passthrough(prof, s)`、`render.Sprint`/`Template.Render(prof, …)`；**不存在 `SetProfile`/`GetProfile`**；探测点只在 `main`（`ctty.Probe` + `term.DetectProfile`），`repl` 经 `WithProfile` 下传
- 样式注入收窄在消费者侧接口：`readline` 只认 `Styler`（`Sprint(string) string`），由 `repl` 传 `style.Bound`；输入层**不依赖 `render/style`**（`render/term` 可依赖）
- 注意力通知统一走 `repl` 通知接口：触发由事件流驱动（经 `agent.Sinks` 与渲染 sink 并列扇出）、行为在 `Notifier` 三档 fan-out，门禁为交互富档 TTY；**一律尽力而为**——失败静默、不重试、不得报错或打提示行；载荷只在 `payloadOf` 单点成品化，`ask` 不参与；外部程序那条的**执行入口与引号规则由 `main` 注入**（`notify.NewCommand(tmpl, run, quote)`，`quote` 即 `ShellRuntime.Quote`），`repl` 不认任何 shell 类型，见 `docs/design.md`《终端通知》
- 事件扇出只有 `agent.Sinks` 一个机制：装配期固定、同步串行、顺序即因果；消费者不得阻塞、不得 panic 逃逸、不得反向调用 `agent`；**无运行期订阅/退订**。事件只装**事实**（`EventTurnEnd.Duration` 的起点只有 `Ask` 知道），派生量（TTFT）由渲染侧现算；**新增事件必须同批带上消费者**，见 battlelab 的 `docs/agent-event-seams.md`
- markdown 表格渲染尽力而为：列宽由三行前瞻定、不封顶、超宽不截断；`Table` 是「IR 无布局」的唯一例外，见 `docs/render-pipeline.md` §10
- 代码不添加注释，除非用户明确要求

## 结构

```
main.go             入口与装配（启动流程、REPL/ask 启动、退出码）；flag 表、用法与一次性子命令在 cli
system_prompt.md    内置系统提示词原文（顶层，编译期嵌入）
config.example.yaml 默认配置示例原文（顶层，编译期嵌入，`tanya config` 输出）
config/             tanya 作为 CLI 的完整配置：agent.Config + UI(inline) + Shell + Path；yaml 加载、TANYA_* 覆盖、校验（agent 侧零加载机制）
diag/               本地诊断落盘：warning/错误行式追加（纯追加、不轮转、写失败静默自禁用）+ `debug.SetCrashOutput` 收任意 goroutine 的 panic traceback，零内部依赖
repl/               REPL 循环与输入分发、斜杠命令、提示符、ghost 补全、picker、工具块排版（标题组合 + 参数区注入 + 结果区按 `Output` 事实渲染），内置 run_shell 的标题/参数区视图（`shell_view.go` 的 `ShellView`），状态行、回合事件合流（turnloop）、退出收尾、接管运行实例（被接管方，经 `types.Host` 注入，`attach.go`）、注意力通知的触发（`notifier.go`：`Notifier`/`notifySink`/`payloadOf`）与行为（`notify/` 子包：`Notification` 载荷、外部程序 `Command`（执行与引号规则由 `main` 注入），bell 与 OSC 原语仍走 `battlelab/ctty`）；除 `run_shell` 的标题/参数区（`shell_view.go`）外不认识任何具体工具（其余工具的自带视图经注入），也不认识任何子命令（见 `cli/`）；用户可见文案不在本包（见 `texts/`）
readline/           终端输入层：Console 仲裁 + device 设备面 + 租约（借出/pty 泵/锚点）、行编辑/历史/补全、按键解析、宽度
cli/                `tanya` 的一次性子命令（不进 REPL）与命令行层：flag 表（`Flags`/`RegisterFlags`）与用法（`WriteUsage`/`WriteUsageRows`）、`Cmd`/`ParseCommand`、`AttachArgs`/`ParseAttachArgs`、`help` 页分发、`init` 脚手架（交互/报告 + 建 `.tanya/{sessions,README,.gitignore}` 与 AGENTS.md 骨架）、`config` 输出、attach 全链路（`RunAttach`/`AttachOps` 与列表/清理渲染、run 注册表与 AF_UNIX 控制协议、`NewAttachHost` 供 `repl` 注入）、`-r` 的 `ResumeSession`/`PickLast`/`SessionHolders`、`-C` 的 argv 注入（`Reinject`，平台分片 `reinject_linux.go`/`reinject_stub.go`）；输出面只认窄接口 `cli.Out`（`Print`，`*repl.streams` 隐式满足），**生产代码与 `repl` 互不 import**
types/              接管协议的公共契约：线上类型（`Hello`/`Request`/`Result`、`Code*`/`Msg*`、`Magic`/`Version`/超时）与实例注入接口（`Entry`/`Peer`/`Handler`/`Server`/`Host`/`HostFactory`、`State*`/`Kind*`）；零内部依赖，`cli` 提供实现、`repl` 只依赖接口
texts/              面向用户的全部提示文案（`Msg*`/`Flag*`、用法与 help 页、欢迎页、状态/统计/工具视图标签），只放常量与 `Welcome`/`HelpPage` 这类纯数据函数；**运行时零内部依赖**（叶子包），各包一律 `import texts` 引用，文案改动只在这一处
tests/              跨包与端到端用例（readline × run_shell、vbash 交互，按平台标签）；单包行为测试由各包自己的 `_test.go` 承载
render/             表现层树根（IR → ANSI）：style/ 词汇、term/ 终端原语、ir/、theme/ 配色、markdown/ 流式解析与整段重放、markup/ 内联标记、present/ 工具视图契约（`ToolView`/`Registry`，仅依赖 `render/term` 输出侧原语）
```

battlelab 侧（`../battlelab`）：`agent/` 回合核心（config 校验 / llm 双协议 / loop / prompt / session / archive / handoff / stats / tools / control）、`tools/`（Standard + shell/image/builtin）、`ctty/` 终端原语。三者零本仓依赖。

各模块行为细节见 `docs/design.md`。

## 文档

- **文档归属**：`agent`/`tools`/`ctty` 的实现已在 battlelab 仓，对应设计文档随之迁入（`battlelab 的 docs/` 前缀），本仓 `docs/` 只留终端前台（`repl`/`readline`/`render`/`attach`/`config`）的文档；`docs/design.md` 与 `docs/multimodal.md` 是横跨两仓的混合文档，已加归属说明。文中出现的 `agent/…`、`tools/…`、`ctty/…` 路径一律按 battlelab 仓阅读
- `docs/design.md` 核心设计与各模块行为细节（权威）；`README.md` 使用说明与配置项
- 接管：`docs/attach.md` 接管运行中的实例（`tanya attach`，已实施）
- 终端：`docs/terminal-console.md` 控制台层（唯一持有者/租约/`^C` 归一，已实施）、battlelab 的 `docs/ctty.md` 控制终端抽象、`docs/cursor-anchor-follow.md` 终端锚点跟随（含 DSR 判据留档）、`docs/interactive-tty.md` pty 桥接、`docs/terminal-caps.md` 探测与能力降级、`docs/windows-console-mode-restore.md` Windows 模式复原（已实施，实机回归未全覆盖）
- 表现层：`docs/style-split.md` 拆包、`docs/render-pipeline.md` 渲染管线、`docs/render-refs-compare.md` 参考对比
- 工具与缓存：battlelab 的 `docs/shell-tool.md` run_shell 组件化、battlelab 的 `docs/cache-probe.md` prompt cache；`agent_custom` 的契约文档随工具迁至 battlelab 的 `docs/agent-control-tool.md`
- 分层与依赖：`docs/layering-refactor.md`（S1–S6 已落地，S7 按 D3 不做）
- 会话与 REPL：battlelab 的 `docs/session-archive.md` 归档卷、battlelab 的 `docs/session-handoff.md` 会话交接（`/next` + `next_session`）、`docs/plan-mode.md` plan 模式（状态与历史一致性、行内确认链路、无交互输入时不装配）、`docs/handoff-hint.md` 上下文交接提醒（`HandoffHint` 钩子：判定、回合通道渲染、行为变化）、`docs/repl-output-refactor.md` 输出收敛、`docs/stream-input-events.md` 流式期输入与事件合流（P1–P5 已实施，含思考期 `Ctrl+O`）、`docs/repl-status-append.md` 状态追加
- 归档/未实施：`docs/repl-replay-rendering.md`（未实施，评估结论：建议不做）、`docs/multimodal.md`（多模态/图像：用户侧 `@` 已简化为引用 + 存在性检查，图像唯一通道是 `read_image`（P4），见其 §7.5 与《简化》节）、`docs/probe-redesign.md`、`docs/reasoning-live-toggle.md`

## 构建与测试

```bash
go build ./... && go vet ./...          # 构建 + 静态检查
go test ./... && go test -race ./...    # 全量测试 + 竞态
make cross                              # 交叉检查（darwin/windows 的 vet + 测试编译）
go run . ask "你好"                      # 单发冒烟（需配置 api_key）
python3 scripts/render_audit.py         # 渲染审计（pty + VT 回放，需先 make build）
```

**平台标签**：平台相关的实现与测试一律显式打 tag（白名单），别依赖「本机是 linux 所以没报错」——`make cross` 会逐包编译测试二进制，新加的 posix 用例漏 tag 会在这里当场断掉（`go build ./...` 不含测试文件，拦不住这类问题）。

**测试包边界**：需要上层包（如 `readline`）的集成用例一律放**外部测试包**（`package X_test`，写在同目录）——内部测试包导入上层包会让上层永远无法依赖本包（测试二进制成环），实例见 `tools/shell/tty_e2e_test.go`。

测试约定见 `docs/design.md`《测试》：`agent`/`repl` 各自 `TestMain` 做包级基线隔离（HOME 与 cwd 指向临时目录），用例不得依赖真实 HOME/配置；LLM mock 用 `newMockLLM` + `mockStep`，readline 用 fakeTerm 注入按键（测试必须显式传 profile）。交互/中断类手工验证用 `make build` 产出的 `./tanya`：**不要用 `go run .`**（`^Z` 会停住 wrapper、`^C` 失效）。
