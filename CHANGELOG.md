## 2026-12-25 chore(deps): battlelab v0.9.7 → v0.9.8（vbash interactive 在 Linux 上实时上屏 stdout/stderr）

上游 `e8174c3` 发版为 **v0.9.8**（另含 `fdcd90e` 文档措辞修正；tag 与 `master` 已推 origin）：`run_shell` 的 `interactive: true` 在 Linux 下，命令的 stdout/stderr 也实时上屏（此前只有写 `/dev/tty` 的提示可见）——经 `newVbashDisplay` 直写桥 pty slave，按流补 `\r` 模拟 ONLCR、显示尽力而为（`EAGAIN` 丢显示不丢捕获，`ctx` 取消即停），工具结果仍完整捕获；`frameTTY` 写捕获并上屏；非 Linux 或构造失败保留旧行为。详见 battlelab `docs/shell-tool.md` §17.1。

本仓改动：

- `go.mod`/`go.sum` 升级到 battlelab v0.9.8（`GOWORK=off go get github.com/LaoQi/battlelab@v0.9.8` + `go mod tidy`）。
- `README.md` 终端与信号段补 Linux interactive 的 stdout/stderr 也实时上屏（显示尽力而为、不影响工具结果捕获）。

**验证**（`GOWORK=off` 走发布版）：`go mod verify`、`go build/vet ./...`、`go test ./...` 全绿、`gofmt -l` 干净。

## 2026-12-22 chore(deps): battlelab v0.9.6 → v0.9.7（工具轮内 `AppendNotice` 延后到 tool 结果之后）

上游 `5a230bf` 发版为 **v0.9.7**（tag 与 `master` 已推 origin）：回合内响应带 `tool_calls` 时进入工具轮窗口，窗口内的 `AppendNotice` 排队到该轮全部 `tool` 结果之后补写并随轮落盘；窗口外行为不变。修复 plan 模式 `agent_custom set plan=on` 在工具执行期写事实行、夹在 `assistant(tool_calls)` 与 `tool` 消息之间导致严格上游（DeepSeek 官方 API）下一请求 400 `No tool output found for tool call …` 的问题；退出确认路径同理。既有错误历史不做修复/迁移。

本仓改动：

- `repl/planmode_test.go`：`TestPlanModeToolTurnNoticeAfterToolResult` 锁定回合内开启后历史顺序为 `user,assistant,tool,user,assistant`，事实行落在 tool 结果之后。
- `docs/plan-mode.md` §2 补一句事实行在工具轮内由核心延后到 tool 结果之后的契约。
- `go.mod`/`go.sum` 升级到 battlelab v0.9.7（`GOWORK=off go get github.com/LaoQi/battlelab@v0.9.7` + `go mod tidy`）。

**验证**（`GOWORK=off` 走发布版）：`go mod verify`、`go build/vet ./...`、`go test ./...` 全绿、`gofmt -l` 干净；工作区下 `make cross` 通过。

## 2026-12-18 chore(deps): battlelab v0.9.5 → v0.9.6（vbash 执行作用域、fd 与后台生命周期统一）

上游 `6115eba` 发版为 **v0.9.6**（tag 与 `master` 已推 origin）。要点：

- **执行作用域**：管道、子 shell、命令替换与后台分支各用自己的 Env 与 fd 表，`exit` 只结束当前作用域；
  `pipefail` 改取**最右非零段**（此前取首个非零段）；`errexit` 按条件上下文判定，命令替换默认关闭它。
- **fd 所有权**：重定向打开的文件由引用计数管理（`n<&m` 别名共享），最后一个引用释放时关闭；无命令的 `exec`
  仅在整组重定向成功后更新 fd 表；进程替换随持有它的文件端点收尾。
- **后台生命周期**：`run_shell` 的 vbash 前台外部命令仍走本轮会话宿主；**后台外部命令改由 tanya 进程直接启动**，
  不占本轮虚拟 tty、不随轮次取消、可跨轮存活（由 `vbash.Fence` 登记收割），默认 stdin 为空、显式重定向保留；
  取消 `wait` 只结束等待，不杀作业。这是 tanya 用户可见的变化：此前 `&` 起的复合/管道/内建后台同样进宿主，
  随本轮结束被取消。
- **解析门禁与旁路**：空复合条件/体/分组在解析期报错（状态 2、脚本零执行）；`Invocation.Run` 对「正常执行但
  状态非零」返回实现 `ExitCode() int` 的错误（此前只看 Go 错误，非零状态被吞）。`notify_cmd` 的生产调用
  （`repl/notify`）不检查错误，行为不受影响。

新增 `vbash.Config.BackgroundLocal`（`tools/shell` 的 vbash 接线已开），**无 API 破坏**；本仓无代码适配，
只升 `go.mod`/`go.sum`。

**升级方式**：`GOWORK=off go get github.com/LaoQi/battlelab@v0.9.6`，随后 `go mod tidy`。

**文档同步**：`AGENTS.md`、`docs/design.md`、`README.md` 的「vbash 外部命令一律交会话宿主」口径改为
「前台交宿主、后台本地启动」（详见 battlelab `docs/shell-tool.md` §17.2）；顺带修 `README.md` 里 v0.9.2 时
就已过期的「反引号不支持」。

**验证**（`GOWORK=off` 走发布版）：`go mod verify`、`go build/vet ./...`、`go test ./...` 全绿、`gofmt -l` 干净。

## 2026-12-17 refactor(cli,texts): 陈旧残渣清理关键字统一改为 `--clear`，内部命名同步

**起因**：与 battlelab v0.9.5 的 `agent_custom` action 改名对齐（用户拍板：CLI 标志一并改、内部函数名跟着改，避免对外关键字与内部命名不一致）。

**改动**：

- **CLI 标志**：`tanya attach --prune` → `--clear`（`cli/command.go` 的 `AttachArgs.Clear`、参数解析 `clear`、三处互斥判断与 `texts.MsgAttachClearConflict`/`MsgAttachUsage`/`MsgAttachBadArg` 用法文案）；旧 `--prune` 不再识别，按未知参数报新用法。
- **内部命名**（`cli/`）：`cli/attachprune.go` → `cli/attachclear.go`；`Prune(dir)` → `Clear(dir)`、内部 `prune()` → `clear()`、`PrunedItem` → `ClearedItem`、`PruneReport` → `ClearReport`；`cli/attach.go` 的 `AttachOps.Prune()` → `Clear()`、`logPrune` → `logClear`、`printAttachPrune` → `printAttachClear`、`attachPruneText` → `attachClearText`；`texts` 的 `MsgAttachPrune*` → `MsgAttachClear*`、`usage.go` 帮助页同步。
- **测试**：`attachprune_test.go` → `attachclear_test.go`、`attachprune_internal_test.go` → `attachclear_internal_test.go`，`attach_args_test.go`/`attach_test.go` 全量改 `--clear`/`Clear`。
- **文档**：`docs/attach.md` §11 标题改 `--clear` 并加历史注（2026-10-21 原名 `prune`）、`AGENTS.md`（两处）、`README.md`、`docs/design.md` 同步。
- **依赖**：battlelab v0.9.4 → v0.9.5（`go.mod`/`go.sum`）。

**验证**：`go build/vet ./...`、`go test ./...`、`make build`、`make cross`；`GOWORK=off` 走发布版 `go build/vet ./...`、`go test ./...` 全绿；临时工作区实测：伪造一条陈旧注册后 `./tanya attach --clear` 清理 1 项并删除文件、`./tanya attach --prune` 报未知参数并列出新用法。

## 2026-12-11 fix(main,test): plan 判据移到环境段之前；基座测试只守契约

**起因**：`systemBase` 原先把 plan 行追加在环境段之后，且拼接方式是 `systemPromptFile + "\n\n" + env`——内置提示词本身以单个 `\n` 结尾，于是正文与下一段之间实际落了三个换行符。开启判据放在环境段之后，也让「怎么做事」的指令被平台信息隔开。

**改动**：`systemBase` 改为先取 `systemPromptFile`，plan 可用时直接接上判据并补一个换行收尾，最后 `+ "\n" + envSection(rt)` 让环境段空一行另起（不做 TrimRight，排版只由拼接方式决定）；`planAvailable` 为假时同样只有两个换行。注释与 `docs/plan-mode.md` §系统提示 同步。

**测试口径收敛**（用户指出「测换行符这类强限制没价值，测试要保证流程一致、不是验证文本一致」）：原 `TestEnvSectionNoCwdAndGolden` 把 `envSection` 的整串输出逐字抄成期望值，`TestSystemBaseAppendsEnvAfterPrompt`/`TestSystemBasePlanLine` 断言换行数与「恰好空一行」——这些都是把函数体的拼接表达式复述成断言（同一逻辑两处维护），改一次排版就要陪改测试。改为只断言契约：`TestEnvSectionKeys`（标题、`OS:`/`TIMEOUT:`/`OUTPUT:` 三条键、不含已废弃的 `CWD:`）、`TestSystemBase`（内置提示词在最前、环境段收尾、plan 判据在环境段之前且不可用时不出现、判据文案含「先规划方案/主动/plan 模式」防删改）。仓内口径写进 `docs/design.md`《测试》开头一段。

全仓排查（battlelab/tanya/ivan 共 264 个测试文件）同类形态后，只再动了一处：`repl/picker_test.go` 的 `TestPickerWindowFitsRows`/`TestPickerWindowFollowsCursor` 把窗口项数写成 `31`/`6..35`（即 `visible()` 的 `Rows-1-pickerTailReserve` 与 `follow()` 的边界公式抄进测试），改为「块不溢出屏幕 + 光标项在窗 + 已滚离的另一端不在 + 位置指示对」；`TestPickerAllItemsWhenSizeUnknown` 的 `41` 改成 `len(items)+1`。其余精确计数（Ctrl+L 滚动一屏、toolview 块四段、status 字节基线、diag 多行压一条）逐个判定为行为契约，保持不动；渲染器 golden、工具参数 schema、`control_doc_test` 的文档↔代码比对属该有的锁定形态。

**验证**：`go build/vet ./...`、`go test ./...`、`make cross`。变异检验三处：plan 行临时移回环境段之后 → `TestSystemBase` 报「plan 判据应在环境段之前」；取消 picker 窗口化（`visible()` 返回全部） → 溢出屏幕断言报红；`pickerTailReserve` 改 3 → 全绿（不再锁余量值），改 0 → 报「块占 32 行，超出屏幕可用 31 行」（真实回归：块占满整屏会触发滚屏、记账失效）。

## 2026-12-11 feat(main,texts): plan 开启判据进系统提示

**起因**：plan 模式此前只有「进入后」的 history 注入（`docs/plan-mode.md` §4），用户说「先规划方案」的那一刻模式还没开，模型看不到那条注入，也就没人告诉它该主动进。开启与否的判断此前只写在 `agent_custom` 的 key 描述里，位置在工具段、权重偏低。

**改动**：`texts.MsgPlanSystemLine`（「用户决定先规划方案时，主动打开 plan 模式。」）由 `systemBase(rt, planAvailable)` 在基座末尾（环境段之后）追加；`planAvailable` 取 `plan != nil`，与 `WithControlKeys` 同一判据——`-p`、管道、重定向等拿不到交互输入的场景不加，免得模型去调一个没装配的键。文案只写与状态无关的开启判据：系统提示是会话级快照，写「仍在/已退出」会在未开启时失真，状态仍由 history 事实行与 `get plan` 承担；plan 是什么由 `agent_custom` 的 key 描述说明，不重复。

**验证**：`go build/vet ./...`、`go test ./...`、`make cross`（darwin/windows）、`make build`。新增 `TestSystemBasePlanLine`（可用时含该行、位于环境段之后；不可用时不含；常量含「先规划方案/主动/plan 模式」防删改），`TestSystemBaseAppendsEnvAfterPrompt` 随签名更新。

## 2026-12-11 feat: plan 模式——只调研给方案不动手，退出需用户确认

**起因**：模型常在工作区里「边想边改」，方案没定就先动手。需要一个「只给方案、不改动」的状态：由模型自己判断何时进（实现路径没定、需要用户拍板时），由用户用人话指挥何时退。

**设计口径**（用户确认，落地不加不减）：

- **无 `/plan` 命令、无启动参数、无配置键**：唯一开关是模型经 `agent_custom` 的 `plan` 键（`on`/`off`），用户用自然语言指挥。
- **纯提示层**：不拦工具、不做沙箱，破坏性操作仍靠既有提示词纪律约束；状态落在 history 里，因此会话文件自带状态。
- **关闭方向需用户二次确认**：经 battlelab 新增的外部键写前闸门（`ControlKey.Guard`）在回合内问一行，`y`/`yes` 才关。
- **无交互输入即整体不装配**：`canInput` 为假或 `ask` 单发模式时，模型看不到 `plan` 键、提示符无标记、无任何注入——不做「跳过确认放行」的降级，也不做历史残留对账。

**改动**（表现层与装配在 tanya，扩展点在 battlelab v0.9.4）：

- `repl/planmode.go`（新）：`PlanMode`——进程态 `on` + 一回合一次的确认通道；`ControlKey()` 交出去的是 `agent.ControlKey`（`Read`/`Guard`/`Write`）；`set` 成功后 `AppendNotice` 写事实行（`系统提示：已进入/已退出 plan 模式…`，两个前缀常量在 `texts`）；`planMarkedOn` 从历史尾部找第一条事实行推导状态；`BeforeRequest` 只在 `Turn==0` 且开着时注入（历史缺入口指令 → 完整指令，否则一行提醒）；`SessionEvent` 按边界处理（`SessionNew` 复位、`SessionLoad`/`SessionAdopt` 按历史推导、其余保持并补注入）；闸门「开启不拦、已关闭时幂等放行、关闭需确认」。
- `repl/turnloop.go`：新增回合内事件 `inConfirm`（与 `inHint` 同一通道）——`view.Stop()` → `Editor.Readline` 读一行 → `view.Waiting()` → 回填结果；`^C` 走 `readline.ErrInterrupt` 时 `cancelTurn()` 中断整回合并把 `未关闭：用户中断了确认。` 回给模型；`runTurn` 绑定/解绑 `plan.render`（绑定即复位「本回合已询问」）。
- `repl/repl.go`：`plan` 字段 + `WithPlanMode` / `WithInputCapable`；`Run` 每轮现读 `Active()` 给提示符加 `[plan] ` 前缀（warn 语义色）；`NewREPL` 的按键能力优先进注入值、否则自探回落（与 plan 装配同一判据，避免漂移）。
- `main.go`：启动期 `canInput := con.BeginRead() == nil`（探测后 `EndRead`）单点判定；`canInput && cmd != cli.CmdAsk` 才 `repl.NewPlanMode()`，钩子顺序 plan 先于 `HandoffHint`，并追加 `agent.WithControlKeys(plan.ControlKey())` 与 REPL 的两个 Option。
- `texts/texts.go`：plan 文案块（键描述、get/set 返回、闸门拒绝的四种说法、确认提示行、三个注入文本、事实行前缀）；`/help` 末尾加一行说明 `[plan]` 标记。

**输入路径口径（不变量）**：回合内按键的特例只有 `Ctrl+O`（思维链显示开关），其余一律走 `Editor.Readline`。plan 的确认复用行编辑器而非第二套按键订阅——确认行上的 `^C`/`^D`/宽字符/接管打断与普通输入同源，不需要额外的按键订阅与终端状态恢复。

**文档**：新增 `docs/plan-mode.md`（定位、状态与历史一致性、六种会话边界、注入时机、确认链路、`canInput` 装配、输入路径口径、不做清单、测试）；`AGENTS.md` 加 plan 约束条并修正 `agent_custom`「不入会话文件」的表述（plan 的 set 有意写事实行）；`docs/design.md` 的 `agent_custom` 段补「宿主扩展键」与内存写入的例外；`README.md` 加特性条、工具表与文档索引。

**测试**：`repl/planmode_test.go`（假 SSE + 假终端 + 真回合循环）10 条——get/set 往返与幂等、非法值、开启无闸门、已关闭时放行、需要确认时先问再写、拒绝时 `Write` 未被调用、`y` 关闭 / `n` 保持开启且工具结果说明被拒 / `^C` 中断确认后保持开启、`NewSession` 复位、`LoadSession` 按历史推导、`/next` 交接后保持开启并补注入、`Turn==0` 注入完整指令与一行提醒两分支。

**验证**：`go build/vet ./...`、`go test ./...`、`go test -race ./repl/`、`make cross`（darwin/windows）、`make build` + `python3 scripts/render_audit.py`（渲染审计不回归）。**真机 pty 冒烟**（`make build` + 假 SSE 慢速流，linux/amd64 xterm-256color）：① 思考期按 `Ctrl+O` 出提示行（确认前与确认后同一回合、以及下一个回合都验过，「思维链显示已开启/已关闭」都能触发、回合输出不花）；② 提示符回显与请求体里的用户输入整句一致，首字符不丢；③ 确认行之后提示符不再带 `[plan]`；④ 加 `-p` 仍能正常出确认行并生效（plain 下 `Ctrl+O` 本就不可用，与既有行为一致）。Windows Terminal 未在本机复核（`hotkeysSupported` 在 Windows 为假，确认行走的是平台无关的 `Editor.Readline`）。

## 2026-12-11 chore(deps): battlelab v0.9.3 → v0.9.4（agent_custom 外部键与写前闸门）

上游 `af75bea` 发版为 **v0.9.4**（tag 与 `master` 已推 origin）。**起因**：plan 模式需要两件库侧能力——给
`agent_custom` 加一个宿主自己的键，以及在「写之前」拦一次（关闭方向要问用户一行确认），而键表此前封闭、
`set` 也没有闸门。

- 新增 `agent.ControlKey{Name,Writable,Desc,Read,Guard,Write}` 与 `agent.WithControlKeys`：外部键追加在内置集之后，
  `New` 期校验（空名/重名/缺 `Read`/可写缺 `Write` 报错），库不感知外部键语义。
- `set` 路径固定为 `可写校验 → value 非 nil → Guard(ctx,a,v) → Write`，闸门拒绝即不写、状态不变；`Invoke` 改为
  传真实回合 ctx（此前丢弃），闸门因此可以阻塞等人工确认并随回合中断传播。
- `agentDesc` 去掉「切换模型后 prompt cache 不复用，需重新预热」（与该文档 §4 的撤回自相矛盾）。
- **本仓无代码适配**，只升 `go.mod`/`go.sum`；plan 模式的调用方改动见同日 feat 提交。

验证：`GOWORK=off go build ./...` 通过（走发布版 v0.9.4）。

## 2026-12-10 chore(deps): battlelab v0.9.2 → v0.9.3（回合失败不再丢输入——半截内容与错误提示入 history 并落盘）

上游 `a19a482` 发版为 **v0.9.3**（tag 与 `master` 已推 origin）。**起因**：网络中断时用户刚输入的那句话会
从 history 与会话文件里整条消失——`kept` 判定只认已进 history 的产出，而流式内容直接上屏、不进 history，
首轮请求失败时整条 user 消息被回滚且不落盘。

- 无产出失败（连接期失败 / 重试耗尽 / 语义失败）：本轮 user 消息保留，追加 `[本轮因错误中止：…]` 后落盘
  （此前整条回滚）。
- 流式期失败（已上屏半截正文或思考）：部分 assistant 消息随错误一并入 history 并落盘，残缺 `tool_calls`
  丢弃（否则下一次请求被上游拒绝）；写入只发生在错误出口一次，不在流式期间。
- 错误出口 `save()` 失败并入返回错误（屏幕与诊断日志可见）；中断语义不变（有产出保留、无产出回滚）。
- 测试：`mockStep` 增 `cutAfter`（`Content-Length` 声明大于实际写入，造真实 `unexpected EOF`），新增 7 条、改 2 条。

**无代码适配**，只升 `go.mod`/`go.sum`（`GOWORK=off GOPRIVATE='github.com/LaoQi/*' go get github.com/LaoQi/battlelab@v0.9.3`——新 tag 尚未进 sumdb 缓存，按私有模块跳过校验，随后 `go mod tidy`）。
**文档同步**：`AGENTS.md` 的重试条目补「失败结果一律进 history 并落盘」；`docs/design.md`《流中断》与
《回合非正常结束》改为新口径，并保留 2026-10-23 的原始取舍记录。
**验证**（`GOWORK=off` 走发布版）：`go build/vet ./...`、`go test ./...` 全绿；工作区模式（`go.work`）下
`go test ./...` 同样全绿；端到端假 SSE（两块 content 后断连）与 502 均按预期把 user 与半截内容写入会话文件。

## 2026-12-09 docs: 修正 vbash 不支持构造清单（反引号 / `<<<` / 进程替换已支持）

**起因**：battlelab v0.9.2 已补齐反引号命令替换、here-string `<<<` 与 `time`，工具描述也改成按平台
生成；但 `config.example.yaml` 与 `docs/design.md` 仍把反引号与 `<<<` 列在「不支持」里，其中
`design.md` 还把已在 POSIX 支持的进程替换一并列为不支持。

**改法**：`config.example.yaml` 的 `shell` 注释、`docs/design.md` 的 vbash 接线 ③ 统一改为当前口径：
`case`/`[[ ]]`/`(( ))` 语句/数组/`select`/`coproc` 报错；进程替换只在 Windows（无命名管道）不可用。

**验证**：三处清单与 battlelab `docs/vbash-capability.md` §3.2 及 `tools/shell` 的平台化工具描述逐项核对，
不再出现已支持的构造。

## 2026-12-09 chore(deps): battlelab v0.9.1 → v0.9.2（vbash 补 here-string / `time` / 反引号命令替换；工具描述按平台构建）

上游 `733a02a` 发版为 **v0.9.2**（tag 与 `master` 已推 origin），跨五个提交：

- here-string `<<<`：目标词按赋值口径展开（不分词、不 glob），无条件补一个换行后装到该 fd 作输入；
  `n<<<` 前缀生效、同一命令多个重定向后者胜、覆盖管道 stdin。此前词法层直接报 `UnsupportedError`。
- `time` 关键字：管道级计时，重复前缀照收，至多一个 `-p` 与一个 `--`（都置 POSIX）；格式移植 bash 的
  `mkfmt`/`print_formatted_time`（默认与 POSIX 两套、`TIMEFORMAT` 的 `%[p][l]R|U|S|E` 与 `%P`）；
  `user`/`sys` 取 `getrusage` 快照差值、Windows 记 0；计时块写管道自身重定向之前的 fd 2，退出码透传。
- 反引号命令替换：结束符是第一个未转义反引号，体先做一层去转义后当完整脚本解析；体内 `)`/`}`/引号不
  影响外层，单引号内字面、双引号内展开；顺带修 `${x:-"a}b"}` 的 `}` 提前结束。
- vbash 工具描述：`MsgVbashDesc` 拆成 `MsgVbashDescFmt` + `MsgVbashUnsupported` +
  `MsgVbashUnsupportedWindows`，按 `GOOS` 拼装清单（Windows 多一项进程替换），去掉「实验特性」标注。

导出面变化仅 `MsgVbashDesc` 删除一处，本仓未引用该常量，**无代码适配**，只升 `go.mod`/`go.sum`。

**升级方式**：`GOWORK=off go get github.com/LaoQi/battlelab@v0.9.2`，随后 `go mod tidy`。

**验证**（`GOWORK=off` 走发布版）：`go mod verify`、`go build/vet ./...`、`go test ./...` 全绿、`gofmt -l` 干净。

## 2026-12-08 chore(deps): battlelab v0.9.0 → v0.9.1（管道各段共用作业进程组；`stdinTTY` 不再起 stdin 泵）

上游 `b80df0c` 发版为 **v0.9.1**（tag 与 `master` 已推 origin），跨两个提交：

- 每个作业（一条管道）共用一个进程组，作业运行期该组就是终端前台组、宿主不在其中（对齐真实 bash）。
  此前每条命令各自建组、各自 `tcsetpgrp`，一台 tty 只有一个前台组，管道各段并发启动时谁最后启动谁赢——
  非末段的 `sudo`/`ssh`/`gpg` 于是落在后台组，继承来的 `SIGTTIN` 忽略让读 `/dev/tty` 立刻 `EIO`，
  提示原地重打刷屏、按键永不消费。
- `stdinTTY` 的 job 不再起 stdin 泵：它的 stdin 已直接接虚拟 tty，硬搬会把命令自己的提示回显行当成
  「用户输入」灌回 `frameIn`（实测一次调用 16 万帧）；Windows 宿主一律用管道，仍搬运。

新增 `Runner.JobID()` 与 `ctty.DefaultTTIN()`，**无 API 破坏**；本仓只升 `go.mod`/`go.sum`、无代码适配。

**升级方式**：`GOWORK=off go get github.com/LaoQi/battlelab@v0.9.1`，随后 `go mod tidy`。

**验证**（`GOWORK=off` 走发布版）：`go mod verify`、`go build/vet ./...`、`go test ./...` 全绿、`gofmt -l` 干净。

## 2026-12-07 feat(attach): 交接点下移到回合内请求间隙（不再等整回合结束）

**起因**：接管只能在回合出口发生——忙碌时非 force 一律「等回合自然结束」。多轮工具回合可以跑几分钟到几十分钟，
用户眼睁睁看着 A 把整轮跑完才拿到会话；而回合内部每轮请求之间本来就是合法历史边界（上一轮 `assistant(tool_calls)`
与全部 `tool` 结果已回填落盘、下一次请求尚未构造）。

**改法**：
- `repl/turnloop.go` 的 `sinkWrap.Emit` 把既有 `EventToolStart` 的 ack 握手扩到 `EventRequestStart`；
  `runTurn` 主循环在 `t.Handle` 之后、放行 agent 之前调 `trySeamTakeover(round)`，成功则 `cancelTurn()` 中止回合并返回
  `errSeamHandover`（agent 侧的下一轮请求因 ctx 取消不会发出，会话已冻结，内存里的中断事实行不落盘）。
- `repl/attach.go` 新增 `trySeamTakeover`：无挂起或挂起为 force 时零动作（force 仍是直连取消回合）；
  有非 force 挂起就地走既有 `settleTakeover`（三步顺序、回滚、取消提示全部复用），成功置 `seamDone`。
- `repl/repl.go`：`runPrompt` 遇 `errSeamHandover` 只做 `turn.abandon()`（停心跳、结算缓冲、解绑订阅，不打印回合结论），
  跳过 `afterTurn`/`setBusy`；`Run` 循环顶部见到 `seamDone` 直接返回。
- 协议加可选字段 `types.Result.MidTurn`（json `mid_turn`，缺省即旧的回合出口语义，握手版本不变）；
  A 侧在 farewell 前多打一行「本回合已在请求间隙移交（已跑完 N 轮，回合未完成）」。
- B 侧自动续跑：`repl.Run` 在 `startAttach` 之后若 `takeover.MidTurn` 为真，打印「接管于回合中途…」并 `continueTurn()`
  把该回合跑到自然结束再进提示符（工具结果都已在历史里，不会重复执行副作用）。
- 文案：`texts.MsgAttachSeamFmt`/`MsgAttachResume` 新增；等待行由「等待回合结束」改为「等待请求间隙」。

**验证**：`gofmt -l` 干净、`go build/vet/test ./...` 全绿、`go test -race ./repl/ ./cli/ ./readline/ ./tests/` 通过、`make cross` OK。
新增 `repl/seam_test.go` 三例：`TestTakeoverSeamHandsOverMidTurn`（工具执行中挂起 → 工具返回后在第 1 轮间隙移交，
断言 `MidTurn`、历史 4 条、会话末尾为事实行、工具结果成对、**第 2 轮请求未发出**、A 报「已跑完 1 轮」并正常退出）、
`TestTakeoverSeamCancelRollsBack`（间隙前关连接 → 挂起摘除、回合跑到自然结束、会话零改写、提示已取消）、
`TestTakeoverMidTurnResumes`（B 侧按 `MidTurn` 续跑并把结果落盘）；`cli/attachproto_test.go` 的握手用例加 `MidTurn` 往返断言。
手工 pty 端到端（`make build` + 假 SSE 上游 + 两真进程，工具 `sleep 6` 执行中发起 attach）：A 在工具结束后立刻移交接管、
B 打印接管块并续跑出正文后进提示符。

## 2026-12-03 style(repl): 交接提醒行加语义色（提示行 Warn、注入失败行 Error）

着色放在表现层 `repl/flow.go` 的 `turn.hint`，用 `sem.*.With(prof).Frame` 包裹：提示行 `Warn`、注入失败行 `Error`，
`Frame` 顺带清洗外部内容，换行留在样式外。颜色随主题与 `palette` 走，`--plain`/非 TTY 下只剩纯文本。
测试 `TestHandoffHintLineStyled` 覆盖两行着色与清洗，plain 面用例补「不含 SGR」断言；两处变异复验均拦下。

## 2026-12-03 fix(repl): 交接后的续跑轮不再整轮抑制提醒——修续跑回合跑到 35 万 tokens 也不提醒

**起因**：一个本地工作区的 attach 实例会话 `20261203-141746` 是典型的**交接续跑回合**：
首条 user 是交接摘要，共 524 条消息（assistant 259 / tool 262 / user 2），请求前 `Est` 在第 206 条已达 196k，
一路涨到 **357k**，全程没有注入、没有屏幕提示。旧实现 `runPrompt` 入口 `mute(cont || nextPending)` 是**整轮**抑制：
muted 从入口设一次、整个回合（含内部全部工具轮）都静默，只有下一次非续跑轮才解除。交接续跑轮恰好就是这种
「没人插话、模型自己连跑几百轮工具」的回合，于是导致永久静默。

**改法**：
- 删 `HandoffHint.muted` 字段、`mute()` 方法与 `BeforeRequest` 里的判据；`done` 成为唯一的「本会话提醒已用」载体；
- 新增 `HandoffHint.suppress()`：`/next` 命令轮由 `runPrompt` 入口调用，把本会话提醒标成已用（用户已下交接令，
  再提醒没有意义）；交接成立时 `SessionEvent` 复位同一标记，新会话照常判定；
- **交接后的续跑轮不再抑制**：判据只留两个事实——本会话是否已提醒、`contextUsed(Stats)` 是否达阈；
- `/next` 未交成时标记保持已用，不做复位：模型没调 `next_session` 时 REPL 会提示「未生成交接摘要」，
  那才是要处理的问题，不复位标记去掩盖它（该语义由用例固化）。

**验证**：新增 `TestHandoffHintInjectsInContinueTurn`（交接续跑轮工具轮达阈必须注入）与
`TestHandoffHintNextFailureKeepsReminderUsed`（`/next` 未交成后本会话不再提醒）；`TestHandoffHintSkippedForNextCommand`
的 `fired()` 期望改为 true（抑制即置位）。两处变异复验：把入口还原成 `cont || nextPending` → 续跑轮用例失败；
去掉 `suppress()` → `/next` 两条用例失败。`gofmt -l` 干净、`go build/vet/test ./...` 全绿、`make cross`（darwin/windows）OK、
`make build && python3 scripts/render_audit.py` 19 项 PASS。

## 2026-12-03 chore(deps): battlelab v0.8.2 → v0.9.0（工具契约归 `tools` 门面、`ShellRuntime`）

上游 `9b072c8` 发版为 **v0.9.0**（tag 与 `master` 已推 origin）。本仓已在同批改动里适配完毕，此笔只升
`go.mod`/`go.sum`。破坏性面：`ToolResult.Meta` 换成 `Output`、`agent.Output`/`Stream`/`Chunk` 与两个常量撤出、
`Console`/`Lease` 移入 `tools/types`、`tools.Options`/`tools.Shell` 删除；本仓对应落点是 `repl/output_view.go`、
`readline.Lease` 别名、`main` 的 `ShellRuntime` 装配与 `tools.Standard(rt.Config(), ImageConfig)`。

**升级方式**：`GOFLAGS=-mod=mod GOSUMDB=off GOPROXY=direct go get github.com/LaoQi/battlelab@v0.9.0`
（新 tag 的 sumdb 记录未缓存），随后 `go mod tidy`。

**验证**（`GOWORK=off` 走发布版）：`go mod verify`、`go build/vet ./...`、`go test ./...` 全绿、`gofmt -l` 干净。

## 2026-12-03 refactor(main): 工具装配与进程级函数走 `tools` 门面

**改法**：
- 装配改 `tools.Standard(rt.Config(), tools.ImageConfig{...})`，不再出现 `tools.Options` 的影子字段；
- 入口三处 `shell.*`（`IsSessionHost`/`RunSessionHostIfRequested`/`ProtectTerminalSignals`）改走 `tools.*`；
- `main.go` 至此不再导入 `tools/shell` 与 `vbash`——shell 的接入仪式全在 `ShellRuntime` 内，写法只剩配置与注入。

**验证**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK、
`make build && python3 scripts/render_audit.py` 19 项 PASS。

## 2026-12-03 refactor(main): 接入 shell 的仪式收进 `ShellRuntime`

**起因**：`main` 原先自己按顺序做 `Resolve`、判断内置解释器、接 subreaper、建围栏、`defer Reap`，
再把这些零散喂进 `tools.Options`；通知的旁路执行与视图标题也从同一个 `Invocation` 各自取。
同一个顺序散在入口里，任何前台重来一遍都要复刻。

**改法**：
- `main` 改为一次构造 `tools.NewShellRuntime(tools.ShellRuntimeConfig{...Interactive: true})` 并 `defer rt.Close()`；
- 删 `notifyRunOptions`/`notifyRunner`，`buildNotifier` 只收 `rt`，用 `rt.Runner()`/`rt.Quote`；
- 视图标题改 `rt.ShellName()`；环境段两行走 `rt.EnvLines()`，`OS:` 行仍由 `main` 组装；
- 测试构造 `tools.NewShellRuntime` 后传参，环境段断言不变。

**验证**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK、
`make build && python3 scripts/render_audit.py` 19 项 PASS。

## 2026-12-03 refactor(readline,main,repl): 终端所有权契约走 `tools`，删掉跨包适配器

**起因**：`Console`/`Lease` 契约在 battlelab 同日移入 `tools/types`（工具契约出口在 `tools`）。本仓的 `readline.Lease`
原先与 `shell.Lease` 只是方法集相同的两个不同接口，因此必须靠 `main` 的 `consoleForShell` + 两次类型断言跨包转换；
契约同源之后这层转换没有存在理由。

**改法**：
- `readline/lease.go`：`Lease` 改 `= tools.Lease`，`Console` 的方法签名随之逐字匹配；
- `main.go`：删 `consoleForShell` 与两处断言，`tools.Standard` 直接收 `readline.NewConsole()`；
- `main_test.go`：删适配器专属用例及只服务于它的 `fakeConsole`/`fakeLease`；
- `tests/tty_e2e_test.go`、`tests/vbash_e2e_test.go`：删 `rlConsole` 适配器，契约参数改 `tools.Console`；
- 文件名按下划线分词：`repl/outputview.go` → `repl/output_view.go`、`repl/shellview.go` → `repl/shell_view.go`（含测试）。

**验证**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK、
`make build && python3 scripts/render_audit.py` 19 项 PASS（工具块渲染逐字节不变）。

## 2026-12-03 refactor(repl,config): 工具结果类型改从 `tools` 取

**起因**：battlelab 同日改动把工具契约的出口收到 `tools`，`agent` 不再导出 `Output`/`Stream`/`Chunk` 与两个常量。
本仓渲染层读的正是工具执行结果（`ToolResult.Output`），本就属于工具契约，借这次归位到 `tools`。

**改法**：`repl/outputview.go` 与 6 个测试文件里 `agent.Output`/`Stream`/`Chunk` 全改 `tools.*`；`config` 两处
`agent.DefaultImageMaxBytes` 改 `tools.DefaultImageMaxBytes`。`agent.ToolResult`/`Event` 等 agent API 词汇不动。

**验证**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK、
`make build && python3 scripts/render_audit.py` 19 项 PASS（工具块渲染逐字节不变）。

## 2026-12-02 refactor(repl): 合并 `views/shell`——结果区改成通用渲染，标题与参数区留在 `repl`

**问题**：`views/` 是个空命名空间（只装 `shell/` 一个子目录，且目录名 `views/shell` 与包名 `shellview` 不一致）；
`present.ToolView.Result` 回调只有**一个注册方**（`shellview`）和**一个调用点**（`repl/toolview.go`），而这唯一的实现
做的正是「把 `Output` 渲成正文 + 状态行」——`Output` 类型化之后（battlelab 同日改动），这件事与具体工具无关，
不该再走「按工具名分派回调」的路径。

**改法**：
- 结果区 → `repl/outputview.go`（`outputView`）：合并 stdout/stderr（stderr 行带 `2| `）、头 3 尾 2 行截断、
  状态行 = 状态 · 耗时 · 行数；只读 `Output` 的事实，任何工具一视同仁。没有 `Output` 时仍回落 `textView(res.Text)`
- `present.ToolView` 收缩为 `Title` + `Args`，`Registry.Result` 删除；`RenderToolEndAppend` 不再收 `name`/`views`
- `run_shell` 的标题与参数区 → `repl/shellview.go`（`ShellView(shellName)`，标题即实际 shell 名 + `$`），
  `main` 装配改为 `views.Register("run_shell", repl.ShellView(inv.Name))`；`views/` 目录删除
- 工具结果与参数区的用户可见文案进 `texts`（`MsgTool*`），口径不变：文案只在 `texts`

**影响**：第三方工具不再能自定义结果渲染——结果区对「有 `Output` / 只有 `Text`」两种形态统一处理，标题与参数区
仍可经 `present.ToolView` 自定义。对外 API 变化：`present.ToolView.Result`、`Registry.Result` 删除，
`RenderToolEndAppend` 少了两个参数（工作区内调用点全部同批改完）。

**验证**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK、
`make build` + `render_audit` 19 项 PASS（工具块与参数块逐字节不变）、ivan 源码零改动全绿。

## 2026-12-02 refactor(notify): 外部通知程序改注入执行入口与引号规则，`repl` 不再依赖 `tools/shell`

**问题**：`repl/notify.Command` 直接持有 `shell.Invocation`/`shell.RunOptions`/`shell.Kind`，于是 `repl` 的生产代码
依赖 `tools/shell`——`AGENTS.md` 里「`repl` 不导入任何 `tools/*`」那条早已名不副实。它实际只用两件事：
「跑一条脚本」和「按目标 shell 包引号」。

**改法**：
- `notify.NewCommand(tmpl, run, quote)`：`run(context.Context, string) error` 与 `quote(string) string` 由 `main` 注入；
  `Command` 的 `inv`/`opts`/`kind` 字段与 `stdio()`（把 `RunOptions` 的 stdio 置空）一并删除，`Render` 用注入的 `quote`
- `main`：新增 `notifyRunner`（取 `RunOptions{Dir, Home, Env, Fence}` 后把 stdio 接空设备），引号传 `inv.Quote`
  （battlelab 同日新增）；`shell.Resolve`/`RunOptions`/`Kind` 从此只出现在 `main`
- 两个「经内置解释器真跑」的用例迁 `tests/notify_e2e_test.go`——它们验的是 `main` 的接线，留在 `notify` 里名不正
  （代价：随 `tests` 包的 `//go:build linux`，这两个用例不再覆盖 darwin/windows）；`notify` 自有测试改为构造期注入闭包
- 文档：`AGENTS.md` 的「`repl` 不导入任何 `tools/*`」与两处「`cli` 与 `repl` 互不 import」补上「生产代码」限定，
  `docs/design.md`《终端通知》记注入契约

**结果**：`go list -deps ./repl` 只剩 `agent`/`ctty`/`tools/types`（后者经 `agent` 传递），不再含 `tools/shell`；
`repl/notify` 对 battlelab 的依赖为 0。

**验证**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make build` + `render_audit` 19 项 PASS
（渲染未动、逐字节不变）；battlelab 侧 `make cross` OK；ivan 源码零改动、build/vet/test 全绿。

## 2026-12-02 refactor(views): run_shell 视图改读 `agent.Output`，不再依赖 `tools/shell`

**起因**：battlelab 把 `ToolResult.Meta any` 换成类型化的 `Output`（见 battlelab 同日 CHANGELOG），
表现层的结构化载荷只剩一种形状——视图不必再「断言失败就回落」，只区分「有结构化结果 / 没有」。

**改法**：
- `views/shell`：断言对象 `*shell.Result` → `*agent.Output`，`shellView` 按 `Output.Streams` 顺序遍历（`Stderr` 标记来源），
  `chunkLines`/`shellStatus` 改吃契约侧形状；排版、文案、状态行拼装逐字节不变。
- `present.ToolView.Result` 的第二个参数 `meta any` 改名 `output any`（语义从「任意元数据」收窄为「契约里的结构化结果」），
  `present` 仍不依赖 battlelab。
- `repl/toolview.go` 传 `res.Output`；`repl`、`views/shell` 的测试夹具与 `tests/*_e2e_test.go` 的 helper 同步
  （`stdoutOf` 按流过滤，`Result.Cwd` 的断言由 pwd 输出替回）。
- 第三方工具视图的探针改用 `*agent.Output`：`ToolResult` 只承载一种结构化载荷，视图注册这个缝合机制本身未变。

**依赖**：`views/shell` 的 battlelab 依赖从 `tools/shell` 变成 `agent`（只为取 `Output`/`Stream`/`Chunk` 三个名字），
`go list -deps` 90 → 204。该包计划并进其他包，合并后再评估取哪个 import，本次不动。

**验证**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make build` + `render_audit` 19 项 PASS
（工具块与参数块逐字节不变）；ivan `build/vet/test` 全绿且源码零改动。

## 2026-12-02 refactor(tests): 测试专用包 `integration` 改名 `tests`——名字直接说明「全是测试」

**起因**：`integration/` 没有任何运行时功能（只有 3 行 `doc.go` 占位），装的全是跨包真终端/端到端用例；
但单看目录名只能读成「集成（功能）包」，看不出这是测试目录，容易被误用为放生产代码的地方。

**改法**：

- 目录 `integration/` → `tests/`，包名 `integration` → `tests`（4 个文件，含 `doc.go`）
- `tests/doc.go` 描述内容：跨包与端到端用例（readline × run_shell、vbash 交互）；单包行为测试由各包自己的
  `_test.go` 承载（Go 的测试文件与包同目录，本就搬不进来）；`doc.go` 的作用（让包在所有平台存在）保留
- `AGENTS.md` 结构段与包粒度判据同步（`tests` 的 `TestMain`）
- 无代码引用需改（包内无导出符号、无 import）

**验证**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK；
`go test ./tests/` 通过（无 pty 时真终端用例按既有逻辑 skip）。

## 2026-12-02 refactor(repl): 顶层包 `notify` 收进 `repl/notify/` 子包——通知的触发与行为同归 REPL

**起因**：`notify` 的消费者只有 `repl`（载荷类型）与 `main`（装配外部程序），语义上是 REPL 注意力机制的行为半边；
顶层包形态让它看起来像可跨前台复用的公共件，实际 `ivan` 不 import tanya 任何包。

**改法**：

- `notify/notify.go` → `repl/notify/notify.go`、`notify/notify_test.go` → `repl/notify/notify_test.go`
  （包名不变，import 路径变为 `github.com/LaoQi/tanya/repl/notify`）
- `repl/notify.go` → `repl/notifier.go`（触发语义：`Notifier`/`NotifyReason`/`notifySink`/`payloadOf`），避免与子目录同名；
  其测试 `repl/notify_test.go` → `repl/notifier_test.go`
- 引用更新：`main.go`（`notify.NewCommand` 装配）、`repl/notifier.go`、`repl/notifier_test.go`
- 顶层包 10 → 9；`repl` 父包仍不直接 import `battlelab/tools/shell`（依赖只在子包）
- 文档：`AGENTS.md` 结构段（删 `notify/`、`repl/` 补触发与行为）；`docs/design.md`《终端通知》路径同步并更正过时表述
  （`tools/shell.CommandNotifier` → `repl/notify.Command`）

**验证**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK；
`go list ./...` 顶层包 9 个、`repl/notify` 为子包；子包 8 例（模板校验/三种 shell 引号/Render）与父包 `repl.Notifier`
分发用例全部通过。

## 2026-12-02 refactor(cli,types): 接管契约抽 `types`、`attach` 包并入 `cli`——`repl` 只依赖注入接口

**起因**：`attach`（676 行）被 `repl`（被接管方）与 `cli`（接管方）双向使用，于是只能作为共享叶子存在；
而 `repl` 需要的其实是「注册 + 监听 + 应答」这组行为。把**契约**（线上类型与 Host/Handler 接口）抽到叶子包 `types`、
**实现**整体并入 `cli`，`repl` 改为经 `main` 注入的 `types.Host` 使用接管能力，顶层包 `attach` 随之删除。

**改法**：

- 新增 `types/`（零内部依赖，按关注点分两类文件）：
  - `types/attach.go`：线上契约——`Hello`/`Request`/`Result`、`Code*`/`Msg*`、`Magic`/`Version`/握手与写超时、`ForceWaitTimeout`
  - `types/instance.go`：实例与注入契约——`Entry`、`Peer`、`Handler`、`Server`、`Host`、`HostFactory`、`State*`、`Kind*`
- `attach/` 全部实现迁入 `cli/`（`attachproto.go`/`attachserver.go`/`attachclient.go`/`attachentry.go`/`attachprune.go`/
  `attachendpoint.go`/`attachio.go`，新增 `attachhost.go` 的 `NewAttachHost`），类型以别名指向 `types.*`；
  删除顶层包 `attach`，顶层包 11 → 10
- `repl` 不再 import `attach`：`Takeover` 满足 `types.Handler`，注册/监听走注入的 `types.Host`，
  新增 `repl.WithAttachHost(types.HostFactory)`，`takeover` 改 `*types.Result`
- `main` 装配 `repl.WithAttachHost(cli.NewAttachHost)`；`cli.RunAttach` 返回 `*types.Result`
- 测试：`attach/` 用例迁 `cli/attachproto_test.go`/`attachprune_test.go`/`attachprune_internal_test.go`/`attachtestutil_test.go`；
  repl 接管用例经 `cli.NewAttachHost` 注入（`faketerm_test.go` 统一装配）
- 文档：`AGENTS.md` 结构段（删 `attach/`、新增 `types/`、`cli/` 补接管全链路）与约束段/包粒度判据；
  `docs/attach.md` 全篇包名与符号；`docs/design.md` 归属段与 `cli.Snapshot`

**验证**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK；
`go list -deps ./repl` 无 `cli`/`attach`、`go list -deps ./cli` 无 `repl`；真机 pty 回归：`attach --list`
（pid/tty/状态/标题/会话）、`attach` 接管成功（B 打印「已接管会话 …」、A 打印「已交由另一进程接管」并退出、列表清空）、
`--prune` 正常。

## 2026-12-02 refactor(cli): `init` 子命令的文件与符号改名——`initworkspace`→`scaffold`、`initflow`→`init`

**起因**：`initworkspace` 是 `workspace/` 包一脉留下的名字，早已不表示内容（该文件只建
`.tanya/{sessions,README,.gitignore}` 与 `AGENTS.md` 骨架）；`initflow` 同属一族的含混命名。命名改为按职责取词。

**改法**：

- `cli/initworkspace.go` → `cli/scaffold.go`：`initWorkspace`→`scaffoldWorkspace`、`initOptions`/`initReport`/
  `initEntry`/`initAction` → `scaffoldOptions`/`scaffoldReport`/`scaffoldEntry`/`scaffoldAction`、
  `initCreated`/`initExists`/`initSkipped` → `scaffoldCreated`/`scaffoldExists`/`scaffoldSkipped`、
  `initIgnore`→`scaffoldIgnore`；`ensureInitDir`/`ensureInitFile` 保留（动词式，文件名已够短）
- `cli/initflow.go` → `cli/init.go`：`init` 子命令的交互与报告，与 `scaffold.go` 的「创建」分工不变
- 测试随迁：`initworkspace_test.go`→`scaffold_test.go`、`initflow_test.go`→`init_test.go`，
  夹具 `initEntryOf`→`scaffoldEntryOf`
- 文档：`docs/design.md`《init 模式》标题与符号、`docs/windows-console-mode-restore.md` 的 `initflow` 泛称同步；
  上方 `texts`/`cli` 两条条目里的文件名一并更正为现名

**验证**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿、`make cross` 两平台 OK；
真机 `make build` 后 `tanya init`（临时目录四项全建、退出 0）、`tanya help init`、`tanya config`、`tanya attach --list`
输出与改前一致，临时目录已清理。

## 2026-12-02 refactor(cli): `procarg` 并入 `cli`——`-C` 的选项名与 argv 注入归一处

**起因**：`procarg`（31 行）只服务 `-C` 一个参数，消费者只有 `cli/flags.go`（登记选项）与 `main`（重注入），
无 `repl` 消费者、无跨仓复用（`ivan`/`battlelab` 不 import tanya 任何包）。按《CLI 分层》的判据——单消费者小机制包
并入其唯一消费者——它归 `cli`。

**改法**：

- `cli/reinject_linux.go` / `cli/reinject_stub.go`：`Reinject` 原样迁入，平台分片白名单不变
- `cli/flags.go`：新增 `WorkspaceFlag = "C"` / `WorkspaceLongFlag = "workspace"`，`RegisterFlags` 用它登记
  `-C`/`--workspace`（原来长名是字面量 `"workspace"`，现与短名共用一份定义）
- `main.go`/`main_test.go`/`cli/flags_test.go`：`procarg.Flag`/`procarg.LongFlag`/`procarg.Reinject` →
  `cli.WorkspaceFlag`/`cli.WorkspaceLongFlag`/`cli.Reinject`
- 删除顶层包 `procarg/`，顶层包 11 → 10
- 约束改写：`AGENTS.md`「平台代码收敛在 `procarg` 分片」→「收敛在 `cli` 的 reinject 分片」；结构段删 `procarg/` 行、
  `cli/` 行补 `-C` 注入；`docs/design.md`《`-C <目录>` 与进程可见性》同步标题、路径与符号

**验证**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）OK；
真机 `make build` 后 `ps -eo pid,args` 可见 `tanya -C /tmp/kirov-probe`（注入生效、pid 不变）、`-v`/`help`/`help options`/
`config`/`attach --list` 输出与改前一致，临时目录已清理。

## 2026-12-02 refactor(cli): `main` 的 CLI 执行体收编进 `cli`——main 只剩入口与装配

**起因**：`main.go` 1007 行里约 470 行是 CLI 执行体（attach 发现/接管/渲染、`-r` 恢复流程、flag 表与用法），
与 REPL 装配交织；步骤 1 抽出 `cli` 后，这些函数的归属已无歧义。

**改法**：

- `cli/flags.go`：`Flags`/`RegisterFlags`（原 `cliFlags`/`registerFlags`）、`usageRows`/`WriteUsage`/`WriteUsageRows`
- `cli/help.go`：`PrintHelp`（`help`、`help options`、未知子命令）
- `cli/attach.go`：`RunAttach`（原 `runAttach`）、`takeOver`/`attachRefused`、列表/清理渲染、`AttachOps`（原 `attachOps`，
  构造用 `NewAttachOps`）；诊断日志改为显式 `warn func(source, msg string)` 注入（`main` 传 `appLog.Warn`，nil 安全）
- `cli/resume.go` 追加 `ValidateResumeFlag`/`ResumeSession`
- `main.go` 1007 → 537 行：删除上述实现，只留入口、崩溃/日志基建、`-C` 重注入、配置与主题装配、REPL/ask 启动与退出码；
  `flag.Usage` 指向 `cli.WriteUsage`，`agent.WithAttachOps` 用 `cli.NewAttachOps`
- 测试迁移：usage/flag 用例 → `cli/flags_test.go`；attach 选择/prune/接管进度 → `cli/attach_test.go`；`-r` 用例 →
  `cli/resume_test.go`；`main_test.go` 保留配置示例、applyModel、rootRefusal、env golden、console 适配、applyWorkspace、
  lookupFlag 与重注入

**验证**：`gofmt -l` 干净、`go vet ./...`、`go test ./...` 全绿、`make cross` OK；真机 `init`/`config`/`help`/`help options`/
`attach --list`/`-v`/未知 flag 输出与改前一致。

## 2026-12-02 refactor(cli): 抽 `cli` 包承接一次性子命令——`repl` 回归循环/渲染/接管

**起因**：`repl` 里长期寄居着一批「不进 REPL 的一次性子命令」：`command.go`（Cmd/参数解析）、`usage.go`、
`configflow.go`、`initflow.go`+`initworkspace.go`（后两者现已改名为 `init.go`/`scaffold.go`）、`resume.go`。它们在 repl 内部**零消费者**、只被 `main` 调用，
却因为要 `streams`/`theme` 而住在 repl，`main` 与 repl 因此互相牵扯。

**改法**：

- 新增 `cli/`：`command.go`（`Cmd`/`ParseCommand`/`AttachArgs`/`ParseAttachArgs` 原样迁入）、`config.go`（`RunConfig`）、
  `init.go`+`scaffold.go`（原 `initflow.go`/`initworkspace.go`：`RunInit` 与工作区创建，逻辑零改动）、`resume.go`（`PickLast`/`SessionHolders`）；
  新增 `cli.Out` 窄接口（只有一个 `Print(string)`），`*repl.streams` 隐式满足，`streams`/`Kind` 零搬动
- `repl` 删除上述五个文件，**不再认识任何子命令**；`cli` 与 `repl` 互不 import（`go list -deps` 双向验证）
- `main`：`printer` 接口换成 `cli.Out`，`repl.RunInit`/`RunConfig`/`ParseCommand`/`Cmd*`/`ParseAttachArgs`/`AttachArgs`/
  `PickLast`/`SessionHolders` 改引用 `cli`；`main_test` 同步
- `texts` 补 `HomePath`（原 `repl.homePath`，`init` 报告与 REPL 的 `~` 归约共用），`repl/farewell.go` 删除本地实现改引用
- 测试随迁 `cli/`：`command_test`/`config_test`/`attach_args_test`/`init_test`/`scaffold_test`/`resume_test`
  的纯函数用例；`repl/resume_test.go` 保留 `-r` 的接线用例（引用 `texts.Welcome`）。`init_test` 用 `captureOut`
  替代 `streams`，`sem` 直接由 `theme.Lookup("default")`+`theme.Apply` 构造，测试不再依赖 repl 夹具
- 文档：`AGENTS.md` 结构加 `cli/`、新增《CLI 分层》约束；`docs/design.md` 架构树与《init 模式》《config 子命令》
  《-r/--resume》路径与符号同步

**验证**：`gofmt -l` 干净、`go vet ./...`、`go test ./...`（新增 `cli` 包）全绿、`make cross` 两平台 OK；
`go list -deps ./repl` 无 `cli`、`go list -deps ./cli` 无 `repl`；真机 `tanya init`（临时目录全套生成、退出 0）、
`tanya config`、`tanya help options`、`tanya attach --list` 输出与改前一致。

## 2026-12-02 refactor(texts): 用户可见文案抽成叶子包 `texts`——repl/main 不再为字符串互相依赖

**起因**：`repl/messages.go`（301 行）与 `repl/usage.go`（86 行）里的文案被 `main`、`repl` 与后续要拆出的 `cli` 同时消费：
`main` 为 `Flag*`/`MsgAttach*` 不得不 import repl，`streams` 为 `MsgErrLineFmt` 与 messages 互相引用，文案成了包间依赖的来源。

**改法**：

- 新增 `texts/`（**运行时零内部依赖的叶子包**）：`texts/texts.go`（原 `repl/messages.go` 全部常量，`helpText`→`HelpText`、
  `reasonRuleLeft/Right`→`ReasonRuleLeft/Right`）、`texts/usage.go`（原 `repl/usage.go`：`UsageHead`/`HelpHead`/`HelpOptionsHead`/
  help 五页/`HelpPage`）、`texts/welcome.go`（`Welcome(version, buildTime)` 纯函数，替代依赖包级变量的 `welcomeText`）
- 版本状态仍留 `repl`（新增 `repl/version.go` 的 `Version`/`BuildTime`），欢迎屏由 `repl` 调
  `texts.Welcome(repl.Version, repl.BuildTime)` 拼接
- `repl`/`main`/`main_test` 的全部文案引用改 `texts.*`；`repl/messages.go` 与 `repl/usage.go` 删除
- 测试：用法描述列对齐用例迁 `texts/usage_test.go`（测试可依赖 `render/term`，不影响运行时叶子约束）；
  「用法覆盖所有子命令」留 `repl/messages_test.go`（还依赖 `ParseCommand`）
- 文档：`AGENTS.md` 结构段加 `texts/`、`docs/design.md` 的用法/文案归属同步、`docs/render-pipeline.md` 与
  `docs/multimodal.md` 的路径更新

**验证**：`gofmt -l` 干净、`go vet ./...`、`go test ./...`（含新 `texts` 包）全绿、`make cross` 两平台 OK；
`go list -deps ./texts` 除标准库外无依赖。

## 2026-12-02 refactor(repl): `workspace` 包并回 `repl`——init 脚手架不再是独立顶层包

**起因**：`workspace/` 只有 `init.go`（约 170 行）+ 测试，唯一使用方是 `repl.RunInit`；
为「`tanya init` 建几个文件」开一个顶层包，粒度与代码量不匹配（抽库时顺手新建后一直没长大）。

**改法**：

- `workspace/init.go` → `repl/initworkspace.go`（同包，逻辑零改动）：`InitWorkspace`/`InitOptions`/`InitReport`/`InitEntry`/`InitAction`
  改为包内非导出 `initWorkspace`/`initOptions`/`initReport`/`initEntry`/`initAction`，`ensureDir`/`ensureFile` 改名
  `ensureInitDir`/`ensureInitFile`，与包内既有 `initflow.go` 的分工是「创建」与「交互 + 报告」
- `init` 的五个消息常量（`MsgInitFailFmt`/`MsgInitNotDir`/`MsgInitNotFile`/`MsgInitSkipDeclined`/`MsgInitNoLocalDir`）
  挪进 `repl/messages.go`，与其余 `MsgInit*` 同处
- `workspace/init_test.go` → `repl/initworkspace_test.go`：夹具复用 `repl` 既有的 `initWorkdir`（chdir 到临时目录）并加
  `HOME` 隔离；`entryOf` 改名 `initEntryOf`（避免与 `attach_test.go` 的同名夹具冲突）
- 删 `workspace/` 包，`repl/initflow.go` 去掉对应 import；`main` 零改动（入口仍是 `repl.RunInit`）
- 文档：`AGENTS.md` 结构段删 `workspace/` 行、`repl/` 行补 init 脚手架；`docs/design.md`《init 模式》标题与符号名同步
  （顺带把文中遗留的 `initPath` 更正为 `homePath`，`InitEntry` 更正为 `initEntry`）

**验证**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿（`repl` 含迁入的 11 个 init 用例），
`make cross` 两平台零断点；`make build` 后在临时目录真机跑 `tanya init`，报告与文件落点不变。

## 2026-12-02 feat(cli): `-h` 精简为认得出来即可，新增 `tanya help [子命令]` 承载完整说明

**起因**：`-h` 一屏里塞了默认值、影响面与实现解释——`-r` 那行 115 列、`-p` 110 列，80 列终端必折行，
而描述列是手算对齐的，一折就散；`attach` 的 `--prune` 只在 `MsgAttachUsage` 里有，帮助屏漏报。

**改法**：

- **两档说明共用一份清单**：`main.usageRows` 由 `{spec, desc}` 扩成 `{spec, short, long}`，`main.writeUsageRows(w, full)`
  按档取描述；选项段顺序为**只有长名的排前面、长短名成对的排后面**（组内保持原序）。`-h` 走 `repl.UsageHead` + `short`；
  `tanya help options` 走 `long`；`tanya help` 无参只列子命令，细节按需单查。spec 只写一处，两档不会漂。
- **精简屏只留认得出来的信息**：`-p, --plain`「纯文本输出」四字、`-c`「配置文件」；默认值/影响面/实现解释全移进完整屏。
  唯一例外：`tanya help` 那行把可用子命令列全（`ask init config attach help`），否则无从发现；`attach` 保留
  `用法: tanya attach [N|--pid N] [--list] [--force] [--prune]` 子行（顺带补上原先漏掉的 `--prune`）。
- **新增 `help` 子命令**：`repl.CmdHelp` + `repl/usage.go` 的 `HelpPage(name)`，五页（`ask`/`init`/`config`/`attach`/`help`）
  各自说明用法、行为与关键约束（如 `ask` 照常落盘、`-n` 才不写；`attach` 需落盘不能与 `-n` 同用），另一页 `options` 给选项长描述。
  无参**只列可用子命令**（不铺全量细节，查什么单独查）；未知子命令报 `错误: 未知子命令 "x"（可用: ask init config attach options help）` 并以 1 退出。
- **位置与门禁**：`tanya help` 分支排在 `config.Load` 之前——不读配置、不探测终端，配置损坏时照样能看；输出走 stdout、
  退出 0。`-r help` 按既有纪律报互斥（`FlagResumeMode` 文案补 `help`）。

**改后精简屏**（最长 69 列，整屏 22 行）：

```
用法: tanya [模式] [选项]

模式:
  tanya                交互 REPL
  tanya ask "问题"     单发提问后退出
  tanya init           初始化工作区
  tanya config         输出默认配置
  tanya attach         接管运行中的实例
                       参数: [N|--pid N] [--list] [--force] [--prune]
  tanya help [子命令]  命令行完整说明
                       子命令: ask init config attach help

选项:
  --session-mode <mode>  会话存储模式
  --model <name>         模型
  --verbose              需与 --plain 同用
  -c, --config <path>    配置文件
  -C, --workspace <dir>  工作区目录
  -n, --no-save          不写会话文件
  -p, --plain            纯文本输出
  -r, --resume           恢复最近的会话
  -v, --version          显示版本号
```

**验证**：`go build`/`vet`/`test ./...` 全绿；`make build` 后实测 `-h`、`tanya help`、五页子命令、未知子命令（1 退出）、
`-r help`（互斥）与 `tanya help ask | head` 的管道场景。README 的「运行模式/常用选项」与 `docs/design.md`《用法文本》同批更新。

## 2026-12-02 refactor(cli): `tanya init` 报告瘦身——条目去掉说明列、删末尾「下一步」提示

**起因**：报告一屏五行里三处是同义重复。条目后的说明（`会话与历史`/`目录用途说明（勿删）`/`项目说明骨架`/
`忽略 .tanya/ 全部内容`）把路径名已经说清的事再说一遍；`会话目录 <路径>` 与第一行 `.tanya/sessions` 完全重复；
末行 `下一步: 运行 tanya 开始对话，可让 AI 读完目录后补全 AGENTS.md` 是废话——建完即退，再跑 `tanya` 是显然的下一步，
而 AGENTS.md 每次会话本来就会被自动读取，无需提示「让 AI 读完目录后补全」。

**改法**：

- **条目只留「标记 + 路径」**：`workspace.InitEntry` 删除 `Note` 字段与 `MsgInitNote*` 四个常量，`ensureDir`/`ensureFile`
  不再收说明参数；`repl` 侧新建/已有走 `MsgInitEntryFmt`（两列），跳过的忽略文件行另走 `MsgInitSkipFmt`（第三列是补建命令）。
- **删末行提示**：`MsgInitHint` 删除；被拒绝的忽略文件行同时去掉「已选择不创建；」前缀，只留 `如需：echo '*' > .tanya/.gitignore`。
- **会话目录行改为条件打印**：仅当 `InitReport.SessionDir != <工作区>/<LocalDir>/sessions` 时打印——`--session-mode global`
  或自定义 `data_dir` 下仍需如实报告真实落点，默认路径下该行与第一行同义，不再重复。

**改后输出**：

```
初始化工作区 /tmp/initdemo
  新建  .tanya/sessions
  新建  .tanya/README
  新建  AGENTS.md
  新建  .tanya/.gitignore
```

**验证**：`go build`/`vet`/`test ./...` 全绿；`make build` 后实测三种场景——默认工作区（无会话目录行）、
`--session-mode global`（末行报 `~/.local/share/tanya/workspaces/<hash>/sessions`）、伪终端里答 `n`（跳过行带补建命令）与二次运行（全「已有」）。
`docs/design.md`《init 模式》同批更新（顺带把文档里的 `resolveSessionDir` 更正为实际的 `agent.SessionDirFor`）。

## 2026-12-02 feat(cli): `tanya init` 改为纯脚手架命令——建完即退出、非交互不再询问

**起因**：外部调用（父代理的 `run_shell`、脚本）没法干净地用 `tanya init`。现场：agent 在 `~/workspace/3DPrint`
里调 `tanya init < /dev/null` 连挂两次——确认走 `/dev/tty`，而 `/dev/tty` 在无人应答的 `run_shell` 里照样打得开，
于是卡在 `[Y/n]`；超时被打断时 `.tanya/{sessions,README}` 已建、`AGENTS.md` 还没建（询问排在它前面），留下半成品。
绕过去要 `printf 'y\n' | timeout 30 script -qec "tanya init" /dev/null`（伪终端 + 预喂输入 + 杀进程），退出码还是 124。

**改法**（`init` 与 `ask`/`config` 同口径，零新增旗标）：

- **建完即退**：`main` 在 `repl.RunInit` 成功后直接 `return`，不再落到 `shell.Resolve`/`agent.New`/`REPL.Run`——不建 run 注册、
  不开会话、不装信号、不打 banner，退出码即成败。报告末行改为「下一步: 运行 tanya 开始对话」。
- **询问只认终端**：`repl.RunInit` 先用 `ctty.Probe().StdinTTY` 判定；stdin 不是终端就不问、直接建 `.tanya/.gitignore`
  （内容仍是 `*`），stdin 是终端时保持原询问（空行/回车默认同意、`n` 拒、EOF 拒）。删除 `MsgInitSkipNoTTY` 与「非交互跳过」语义。
- **骨架先于忽略文件**：`workspace.InitWorkspace` 顺序改为 sessions → README → AGENTS.md → `.gitignore`，询问被中断也留完整骨架。
- **`-r` 与 `init` 互斥**：`main.validateResumeFlag` 由「REPL 与 init 允许」收为「仅 REPL」，`FlagResumeMode` 文案补上 `init`。
- 用法行去掉「随后进入 REPL」，改为「幂等，不改既有文件」。

**验证**：`tanya init </dev/null`（有控制终端、无人应答）→ 全套生成、退出 0、无 REPL；伪终端里答 `n` → 只跳过忽略文件、退出 0；
二次运行全「已有」；`tanya -r init` 以 1 退出并报互斥；`go build`/`vet`/`test ./...` 与 `make cross` 全绿。

## 2026-12-01 fix(render_audit): clean-resize-input 的提示符锚点改用不含量估算的固定前缀

`screen_count` 的锚点原为 `~1.8k > /a`，其中 `~1.8k` 是本地估算的上下文 token——它随 system prompt
与工作区内容增长（本仓 `AGENTS.md` 变长后实测已是 `~2.3k`），于是该用例在 `652d539` 上就已失败，
与它实际要测的「缩放时按旧块在新宽度下的重排高度擦除、屏上只留一份提示符」无关。

改为 `> /a`（提示符固定部分 + 输入首字符），并在用例里写清理由：被测行为与估算值无关，锚点不应
随内容漂移。`python3 scripts/render_audit.py` 全量 **19 PASS / 0 FAIL**（2 个 leak 用例按登记的已知缺口
PASS）。

## 2026-12-01 feat(repl): 状态行瘦身——移除 TTFC、用量改 `12.3k/+1.2k`、新增输出速度 TPS

**起因**：每轮请求完成的状态行里 `prompt`/`completion` 两个整词比它们的数字还长（一行约 20 列花在
标签上）；`TTFC`（正文首字）只在「模型先思考、后出正文」时才与 `TTFT` 不同，且与行尾 `completion`
语义容易看混，实际使用中被反复问起。目标：一行内只留数据，值本身可辨。

**改法**（三处同批改，口径权威见 `docs/design.md`《状态行》）：

- **TTFC 移除**：不只是不再显示——`respTiming.ttfc` 字段、`observe` 的 `EventContent` 分支、
  `RenderResponseInfo`/`toolView.Response` 的 `ttfc` 参数与 `turn` 的传参一并删除（该计时只服务这一处
  显示，留着即死代码）。`TTFT` 语义不变：首个模型产出增量（思维链 / 思维链段结束 / 工具调用 / 正文）即记。
- **用量去标签**：`prompt 12.3k · completion 1.2k` → `12.3k/+1.2k`——斜杠分隔、`+` 标出本次新增
  输出；completion 为 0 时只留 prompt，不写 `+0`。`/stat` 与退出收尾同口径：`2.0k（1.8k/+200）`
  （`usagePair` 单一入口，三处同源）。
- **新增 TPS**：`completion_tokens / (Duration − TTFT)`，分母剔除排队与首字等待，读数是吐字速度；
  窗口非正（无 TTFT、首帧即结束）退化用 `Duration`，`Duration` 缺失或 completion 为 0 时整段省略。
  放在 token 对左边，与它描述的数据相邻。

改后整行：`  ↳ TTFT 0.8s · 24.5s · 50.6t/s · 12.3k/+1.2k · 缓存 81.67%`
（段序固定：首字延迟 · 总耗时 · 输出速度 · `prompt/+completion` · 缓存命中率，缺数据即省略）。

**口径注意**：`completion_tokens` 是 API 计费口径、含思维链 token，故 TPS 是总输出速度、不是正文速度；
这条与「分母剔除首字等待」一起写进文档，避免日后被当成 bug。

**测试**：新增 `TestFormatTPS`（含无 TTFT / 窗口非正 / completion=0 / 无 Duration 四种退化）、
`TestUsagePair`、`TestRenderResponseInfoTPS`；`TestRenderResponseInfoFull` 增断言「不再出现
TTFC/prompt/completion」与五段顺序；`TestToolViewComputesTTFTAndTTFC` 收窄为 `…TTFT`。

**验证**：`gofmt -l` 干净、`go build`/`vet`/`test ./...` 全绿；`render_audit` 14 PASS / 2 leak PASS /
1 FAIL——`clean-resize-input` 在本改动之前（stash 后于 `652d539` 重跑）同样失败，属既有环境问题，
与本次改动无关。

## 2026-12-01 docs(readme): 重写 README——只讲项目与用法，细节归位到既有文档

**起因**：README 45.9 KB / 289 行，大半是单段数百字的实现细节（终端 termios 与 `DECSC` 复位、
虚拟 pty 宿主、思维链双写回传、日志行格式、提示符占位符、工具块折行规则），用户读不到重点；
其中还夹着几条过期事实。作者口径：**README 只承担「介绍项目 + 怎么用」**，实现细节本就归
`docs/design.md` 等既有文档。

**改法**：按「简介 → 特性 → 安装 → 快速开始 → 使用 → 配置 → REPL → 会话管理（含接管）→
AGENTS.md 注入 → 工具 → 终端与信号 → 文档与开发」重排，长段压成表格与短条目：
**45,908 字节 → 14,292 字节（−69%）**、289 行 → 237 行。**只删不加**——移出的内容全部已在
`docs/design.md`（配置表、配置分层、诊断日志、会话归档、系统提示与缓存友好、工具视图渲染、
状态行与心跳、终端通知）、`docs/attach.md`、`docs/multimodal.md`、`docs/interactive-tty.md`、
`docs/terminal-caps.md`、`config.example.yaml` 与 battlelab 的 `docs/vbash-capability.md` 里有权威版本，
README 改为逐处链接，不新增重复文档。

**顺手修掉的过期内容**：①「依赖仅 2 个，核心逻辑测试覆盖率 90%+」——`go.mod` 现为 3 个直接依赖，
覆盖率说法不可验证，删除；② 工具表「关闭 `vbash` 后按平台自动选择」——vbash 是 `shell` 的取值、
无独立开关（同一份 README 的特性段自己写了这句，两处矛盾），统一口径；③ env 清单漏
`TANYA_IMAGE_DETAIL`，补上；④ `theme` 默认值按代码写为 `nord`（原文含糊）；⑤ 删掉早已过期的
`global_session` 迁移通知与「直通 shell 执行面已归档」沿革。
**补上的缺口**：`/export <路径>`（`repl` 早已实现，旧 README 完全没写）、`/reasoning` 行补
`Ctrl+O` 实时开关、`tanya init` 建 `.tanya/` 忽略文件的询问、`/archive` 仅交互终端可用。

**口径核对**（逐条对代码/二进制复核，不凭旧文照抄）：`tanya -h` 的选项与模式、`config.Default*`
的默认值（`theme`=nord、`image_max_bytes`=10 MiB、`handoff_hint_tokens`=196000、
`auto_archive_{threshold,keep}`=64/16）、`config` 包的 `TANYA_*` 覆盖名单、
`tools/shell` 的超时与输出上限（60s/300s/900s、30000 字节）、`render/theme` 的七套主题名、
`repl.completer` 的斜杠命令集、`main.go` 里 `-p` 强制 `Colors=LevelNone`（故 `ask` 默认档保留颜色、
`-p` 不保留）。**未做代码改动**，`go build ./...` 与 `go test ./...` 不受影响。

## 2026-12-01 chore(deps): battlelab v0.8.1 → v0.8.2（vbash 修正；x/sys 升 v0.50.0）

上游 `1ac0b28` 发版为 **v0.8.2**（tag 与 master 均已推 origin）。**无 API 变更**，内容全在 vbash
与终端层：解析/求值分层收口（执行期不再解析源码）、重定向 fd 号生效与子 shell IO 隔离、
进程替换 `<()`/`>()`（POSIX 走 FIFO，Windows 显式报错）、`[ -r ]`/`[ -w ]`/`[ -x ]` 与命令查找
改用 `access` 语义（`-r` 对无写端 FIFO 不再阻塞）。另 `golang.org/x/sys` 随上游 v0.48.0 → v0.50.0，
本仓随之被 MVS 抬到 v0.50.0。

本仓只升 `go.mod`/`go.sum`，无代码适配；`go.sum` 经 `go mod tidy` 一并清掉旧版本哈希。升级方式
（新 tag 的 sumdb 记录尚未缓存）：`GOFLAGS=-mod=mod GOSUMDB=off GOPROXY=direct go get github.com/LaoQi/battlelab@v0.8.2`。

**验证**（`GOWORK=off`，走发布版）：`go build ./...`、`go vet ./...`、`go test ./...`（19 包全绿）、
`make cross`（GOOS=darwin/windows 逐包 vet + 测试编译）。vbash 语义变化对 `run_shell` 的可见影响
是「更接近真 bash」，`tanya` 侧无需改动。

## 2026-12-01 feat(diag): 诊断日志兜底——warning 与 panic 默认落盘

**起因**：2026-11-30 晚一次 tanya panic 无法定位——无 core dump、会话文件无残缺、journal 无记录，
`run/<pid>.json` 停在 `busy` 只能证明进程确实崩了（panic 窗口在 02:09:09 工具结果落盘后、02:10:16 之前）。
用户手里只剩「tanya 退出了」，事后无处可查。本次给进程装两层本地兜底，**默认开启**：

**① `tanya.log`（`log_file`，默认 `~/.local/state/tanya/tanya.log`）**：新包 `diag` 行式追加，
格式 `RFC3339 级别 来源 pid=<pid> ws=<工作区绝对路径> session=<会话 id> 内容`（多行消息——上游错误体、
REPL 多行提示——经 `OneLine` 压成一行字面 `\n`，首尾换行削掉），权限 0600、目录 0700。
**定位列**：一份日志被所有工作区、所有会话共用，缺了 `pid`/`ws`/`session` 只能靠时间瞎猜（实测同一进程
`/new` 前后的两条同源 `ERROR`，pid 与 ws 全同，唯一区分就是 session）。`pid` 与 `crash.log` 启动 header
同值，把「10 分钟前那条 WARN」与「随后的崩栈」对成同一进程；`ws` 是 `chdir` 后的绝对路径（不缩写，
可直接 grep/复制）；`session` 每行现取 `agent.SessionID()`（会话切换只是换 agent 内的 session 文件，
无需埋点），未建 agent（`attach --prune`、终端探测）或 `-n` 不落盘时记 `-`；三列均为 token，
值里的空白转下划线。定位信息由 `main.logContext`（互斥保护的 ws + agent 指针）经
`diag.Logger.SetContext` 注入。**纯追加、不轮转、不管理大小**（用户口径：清理由使用者按需做）；
一次写失败即自禁用、全程静默，日志永远不影响主流程；`nil *Logger` 安全，调用点不判空。

记两类：**每条 `KindError` 自动落盘**（`main` 在读到配置后 `st.SetLogSink(appLog.Log)`，`streams.emit`
遇 `KindError` 先记 `ERROR repl …`——screen 上看得见的错误与日志里的一一对应，plain 档不上屏的分支也记）；
**warning 由调用点显式记**——`streams.warn`（请求重试，`MsgRetryLogFmt`，plain 档提示被模式屏蔽时同样落盘，
那是事后排障最需要的一条）与 `main.appLog.Warn`（终端尺寸探测失败按默认宽度渲染、清理陈旧实例 `N 条: <目录>`）。
**不新增 `KindWarn`**：会动 `Kind` 可见集与三档模式矩阵，而 warning 的落盘点本来就与渲染点重合。

**② `crash.log`（与 `log_file` 同目录）**：`diag.SetupCrash` 经 `runtime/debug.SetCrashOutput` 收
**任意 goroutine** 的未捕获 panic 与 fatal error 的完整 traceback（`recover` 抓不到别的 goroutine，这是唯一
可靠口子），照常写 stderr、退出行为不变；每次启动先写一行
`=== tanya <版本> pid=<pid> cwd=<路径> started=<RFC3339> ===` 作分隔，崩溃栈紧随其后。

**接线时序**（三个约束互相拉扯）：要**早**（还没读到配置时崩了也得有 traceback）、**只写一条 header**
（`main` 会被 `maybeReinject` 以**同一 pid** re-exec 一次）、**header 的 `cwd` 要是生效工作区**
（`-C` 会 chdir，早于 chdir 会记成启动目录、与 `tanya.log` 的 `ws` 打架）。故默认路径的 `SetupCrash`
放在 `maybeReinject()` 与 `applyWorkspace()` 之后、按 `crashPath` 记账开一次；会话宿主进程
（`shell.IsSessionHost()`，宿主循环不返回）在入口单独开；`logSetup(cfg)` 拿到配置后按 `log_file` 定最终路径，同路径不重开。
`log_file: off`（大小写不敏感）撤销崩溃落盘并禁用 `tanya.log`——进程启动时若已按默认路径建过
`crash.log`，那文件里只留一行启动 header、不再增长。

**测试**：`diag` 7 例（行格式/定位列与空值/多行压平/nil 与已关闭/写失败自禁用/坏目录/`OneLine`）＋子进程 `TestMain`
panic → 断言 `crash.log` 含 `panic: diag-test-boom`、`goroutine `、header 与 0600 权限；
`repl` 补 `TestToolViewRetryLogsWarn`（rich/plain 两档都落一条 WARN）与 `TestStreamsErrorLogsToSink`
（`KindError` → 一行 ERROR）。**人工验证**（`HOME` 指向临时目录跑 `make build` 的二进制）：
`-v` 一次启动只 1 条 header、无效主题 → `tanya.log` 一行 `ERROR repl 错误: …`、
`log_file: off` → 无 `tanya.log` 且 crash 栈不落盘；真实 pty（`script -qec`）里同一进程 `/new` 前后
两条 `ERROR` 的 `session=` 分别落在两个会话、`attach --prune` 的 `WARN` 为 `session=-` 且 `pid` 与该进程
`crash.log` header 一致。

**文档**：`config.example.yaml` 增 `log_file` 段（并进 `main_test` 的示例-默认值比对）；`README.md`
《配置》补一段；`docs/design.md` 新增《诊断日志》（取舍与接线时序）＋配置表一行；`AGENTS.md` 结构表增 `diag/`。

## 2026-11-27 chore(deps): battlelab v0.8.0 → v0.8.1（工具描述精简）

上游 `38274ce` 发版为 **v0.8.1**（master 与 tag 均已推 origin）。**无 API 变更**，只改三处工具描述：
`run_shell` 的 `interactive` 参数去掉 pty/CONIN$ 实现细节、等待动画与重复的超时说明；`next_session` 的
`continue`/`workspace` 语义只在 `params` 里说一次；`agent_custom` 的 `action`/`key` 语义同理。

本仓只升 `go.mod`/`go.sum`，无代码适配。**升级方式**：新 tag 的 sumdb 记录尚未缓存（与上一轮同因），
用 `GOFLAGS=-mod=mod GOSUMDB=off GOPROXY=direct go get github.com/LaoQi/battlelab@v0.8.1`。

**验证**（`GOWORK=off` 走发布版）：`go mod verify`、`go build ./...`、`go vet ./...`、`go test ./...`（16 包）全绿。

## 2026-11-27 fix(prompt): 提示词精简——环境段 5 行 → 3 行，`system_prompt.md` 10 行 → 8 行

原则：**工具描述已经承载的事实不在系统提示里重复**（模型两处都读，重复只会加误导面与 token）。

**环境段删两行**

- `SHELL:` 删：shell 名已由 `run_shell` 的工具描述给出（`在 linux 内置 bash 解释器中执行命令…`，随 `shell`
  配置动态生成，含探测到的可用程序清单与 vbash 的构造边界/替代写法），环境段再报一次是同源重复。
  删后 `envSection()` 不再收 `shell.Invocation`，`systemBase()` 一并去参（`inv` 仍供 `shellview` 渲染工具块标题）
- `TTY:` 删：原 `TTY: 交互提示须写入 /dev/tty 才可见（stdout/stderr 被工具捕获）` 是 2026-09-09 随
  `interactive` 参数引入的（当时普通命令 `cmd.Stdin` 直通 `/dev/tty` 并移交前台组）。2026-09-27 控制台层 S5
  下线该形态——普通命令 stdin 改空设备、不移交前台，只有 `interactive: true` 才借 pty——前提已不成立；
  且字面读作「要给用户看就得写 `/dev/tty`」，那是绕过工具结果、插进 tanya 渲染帧的旁路
  （`docs/repl-status-append.md` 整章即此类事故），正路是 `interactive: true`（工具描述已写全）

**`system_prompt.md` 删两处重复**

- 「通过 run_shell 工具读取文件、执行命令、修改代码…」与「文件操作（ls、rg、find、cat 等）优先通过 run_shell
  执行」：`run_shell` 描述结尾已有「读文件、搜索、文本处理等系统操作都用它」，而模型也没有第二条执行通道
  （工具清单里仅 `run_shell` 能执行），这类「必须用某工具」的约束没有可绕之路，属空话，整句删除。
  首行的「（兼容 Pi/opencode）」与「通过工具完成用户交给的任务」同轮删掉——前者是历史来源注记，
  后者是目标复述，都不改变模型行为
- 「操作文件时明确显示路径」：工具块本就显示命令与 cwd，这句是噪音

**测试与文档**：`main_test.go` 只同步 env golden —— 全串比对本来就覆盖增删行，不另加「不含某句」的断言
（文案取舍是一次性决定，写成测试只会把决定固化成枷锁，拦不住真问题），并删掉本文件同日前一条
`docs(prompt)` 加的 `TestSystemPromptDisclaimsContextProbe` —— 同属把文案固化的断言；`docs/design.md`《系统提示头部（env 段）》
行数/样例/定位/组装/事实源五处 + 《系统提示与缓存友好》的内置提示词条补 2026-11-27 精简记录，SHELL/TTY 各留
历史注记；`AGENTS.md` 注入基座条、`README.md` 环境段条同步。
验证：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿。

## 2026-11-27 style(repl): 交接提醒的屏幕行删掉括注

`MsgHandoffHintFmt` 尾部「（是否交接由模型与用户决定）」删掉，屏幕行只剩事实：

```
上下文约 196.0k tokens 达提醒阈值 196.0k tokens，已向模型注入交接建议
```

理由：这行只是进程内给人看的事实行（`KindNotice`，无颜色无前缀），写不写都不改变行为——
真要否决，用户直接说一句比读这行括注更省事；注入给模型的 `MsgHandoffHintNoticeFmt` 一字未动。

- `repl/messages.go`：仅改 `MsgHandoffHintFmt` 常量
- `repl/handoffhint_test.go`：`TestHandoffHintInjectsOncePerSession` 增加「屏幕行不含该括注」断言，防文案回退
- 验证：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿

## 2026-11-27 docs(prompt): 内置提示词说明交接阈值由系统提醒（模型不必自己查用量）

`system_prompt.md` 末行在「交接」那句后补一截：**不需要主动探查上下文用量，到达阈值系统会自动提醒**。
措辞对齐 `ivan/prompt/system_prompt.md` 的同义句（「上下文用量不用自己查，接近上限会自动提醒」）。

- 依据：阈值提醒本就由 `repl.HandoffHint`（`BeforeRequest` 钩子）负责——达 `handoff_hint_tokens` 时
  `AppendNotice` 注入事实行（`MsgHandoffHintNoticeFmt`）并投一行屏幕提示，每个会话边界自动重新武装。
  提示词里没写这件事，模型容易反复调 `agent_custom get usage`/`stat` 自检用量，白烧上下文
- 只改文案与测试：`main_test.go` 新增 `TestSystemPromptDisclaimsContextProbe` 锁定这两句
  （既有 `TestSystemPromptHasDestructiveOpGuard` 保持不动）
- 生效方式：文案经 `//go:embed` 编译期嵌入，需 `make build` 重出二进制；运行中的 REPL 不受影响
- 验证：`gofmt -l` 干净、`go vet ./...`、`go test ./...` 全绿（含 `-run TestSystemPrompt` 三例）

## 2026-11-27 chore(deps,docs): battlelab v0.7.0 → v0.8.0（生命周期钩子 + 强制复位 + `Client` 与请求形态解耦）

上游 `b832725` 发版为 **v0.8.0**（`master` 与 tag 均已推到 origin），本次跨三个提交：

- **生命周期钩子 `WithHooks`**（`7c9db1b`）：八个切点、只认接口实现、无返回值不参与控制流
- **钩子 ctx 携带 `Agent`**（`d909467`）：`agent.FromContext(ctx)`，钩子里取实例不必再靠闭包捕获
- **外部强制复位 `Agent.ForceHandoff`**（`e089c70`，含 **BREAKING**）：`Client` 只留链路，请求形态由调用方逐次给出——`NewClient(cfg)`、`Request(ctx, LLMRequest{Messages, Tools}, sink)`，`ChatStream` 撤销

前两项的消费者本仓已在 P3 落地（`repl.HandoffHint` = `BeforeRequest` 钩子 + `SessionHook`，实例取自 `FromContext`），当时靠 `go.work` 联调；本次只把 `go.mod` 追平发布版，**无需代码适配**——本仓只用 `agent.Agent`（`agent.WithTools` 装配工具），不引用 `Client`/`LLMRequest`。

**文档同步**（被本次 BREAKING 与更早的「工具迁进库」打成过期的几处）：`AGENTS.md` 重试条、`docs/design.md`《请求重试》标题与正文的 `Client.ChatStream` 改 `Client.Request`（并注明 `Request` 内部单次发送叫 `exchange`）；`docs/design.md` 工具段两处「`assembleTools` 合成清单 + `toolRegistry.defs()` 在 `NewClient` 构造期注入」改为现状「`tools.Standard` 装配 → `agent.WithTools` 交给 `Agent` → 库在每次请求里以 `LLMRequest.Tools` 带出」（后一处其实随工具迁进库就过期了，本轮一并更正）。

**升级方式**：新 tag 的 sumdb 记录尚未缓存（`goproxy.cn` 的 `/sumdb` 回 404、`sum.golang.org` 直连超时），与上一轮同因，故用 `GOFLAGS=-mod=mod GOSUMDB=off GOPROXY=direct go get github.com/LaoQi/battlelab@v0.8.0`；`go.sum` 哈希按模块内容计算，与 ivan 各自独立算出的 `h1:` 相同。

**验证**（均 `GOWORK=off`，走发布版）：`go mod verify`、`go build ./...`、`go vet ./...`、`go test ./...`（16 包）全绿；`make build`、`make cross`（darwin + windows vet 与测试编译）通过；`python3 scripts/render_audit.py` **19 PASS / 0 FAIL**。推 tag 之前另用临时 `replace` 指向本地库做过同口径预验证（`go.mod` 已复原、无留痕）。

## 2026-11-26 refactor(repl): 上下文交接提醒迁到 `BeforeRequest` 钩子（`repl.HandoffHint`）

提醒原先由 `REPL.runPrompt` 在回合入口调一次 `checkHandoffHint`：判据绑在"回合开始"这一刻，
工具轮内到阈值要等下一轮，去重/复位散在 REPL 的 6 处复位调用里。改为 battlelab 的生命周期钩子。

- `repl/handoffhint.go` 重写：`HandoffHint` 同时实现 `agent.BeforeRequestHook`（判 `contextUsed(Stats())`
  达阈 → `AppendNotice` → 投一行屏幕提示）与 `agent.SessionHook`（任一会话边界重新武装）。实例经
  `agent.FromContext(ctx)` 取 Agent（battlelab 同批新增），**不再需要闭包捕获**
- **装配顺序**：`NewHandoffHint(tokens)` → `agent.New(…, agent.WithHooks(hint))` → `repl.NewREPL(…, repl.WithHandoffHint(hint))`；
  `WithHandoffHint` 由收 `int` 改为收钩子对象（`nil` = 不接表现层），`main.go` 在 `tokens > 0` 时才造钩子
- **屏幕行经回合通道渲染**：钩子跑在 agent 的回合 goroutine，而渲染与 `» 等待响应` 心跳只在 REPL goroutine，
  故 `runTurn` 每回合给钩子绑 `post(text, isErr)`：投进本回合的事件通道并等 ack，REPL 按序渲染
  (`Stop` → 提示行 → `Waiting`)，顺序落在 `EventRequestStart` 之后、请求构造之前。不新增 `agent.Event` 种类
- **删掉 `REPL.hintTokens`/`hintDone`/`resetHandoffHint` 及 6 处调用**（`/new`、`/load`、`/fork`、`/switch`、
  交接后、交互式载入）——复位改由 `SessionEvent` 自动完成；`runPrompt` 只留
  `hint.mute(cont || nextPending)` 表达 `/next` 轮与交接续跑轮不提醒
- **行为变化（均为预期）**：①注入位置从"用户输入之前"移到"用户输入之后"（`BeforeRequest` 在 user 消息入 history 后）；
  ②屏幕行从"回合前"移到"回合内首个 `EventRequestStart` 之后"（观感：空行 → 心跳收掉 → 提示行 → 心跳接上）；
  ③**工具轮内也能注入**（阈值在 tool 轮后达到时，提示落在 tool 结果之后、下一次请求之前）；
  ④单发 `tanya ask` 仍不参与（钩子只在 REPL 回合绑定通道时才注入）；⑤中断/报错回滚只回滚内存，
  已落盘的事实行会留在会话文件里（重载可见）；⑥阈值的 `Est` 口径略大一个用户输入的量
- **测试**：`repl/handoffhint_test.go` 改造为「钩子 → agent → REPL」的真实装配顺序（新增
  `newHintREPL`/`newHintREPLMode` 辅助，`warmHint` 改操作钩子阈值），8 例按新注入位置调整断言；
  新增 `TestHandoffHintInjectsInsideToolRound`（mock 首轮返回 `tool_call` + `usage.prompt_tokens=5000`：
  history 为「输入 → 带 tool_calls 的 assistant → tool → 注入 → 回答」，且第二次请求末尾就是注入行）与
  `TestHandoffHintInactiveOutsideREPLTurn`（只注册钩子、直接 `a.Ask` 不注入也不记 `done`）；
  `/new` 复位改断言钩子的 `fired()`（锁 `SessionEvent` 自动复位，不再依赖 REPL 显式调用）
- **验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`/`go test ./...` 全绿、`go test -race ./repl/` 通过、
  `make cross` OK、`scripts/render_audit.py` 全部 PASS。**真机 pty 冒烟**（`make build` + 假 LLM）：
  ① `handoff_hint_tokens: 1` 首轮即达阈——`» 等待响应 0s` → `上下文约 474 tokens 达提醒阈值 1，已向模型注入交接建议…`
  → `» 等待响应 0s` → 正文，无残留半行；② `/next` 轮不提醒（`未生成交接摘要` 之后的普通轮照常提醒一次）；
  ③ 工具轮内注入（阈值 2000、首轮 fake 返回 `run_shell` + `usage 5000`）：提示行落在工具块之后、第二次请求之前
- **文档**：新增 `docs/handoff-hint.md`（定位/钩子职责/回合通道渲染理由/行为变化 a–g/边界/测试/落地记录）、
  `docs/design.md`《上下文交接提醒》重写、`AGENTS.md`（交接条 + 文档清单）

## 2026-11-26 feat(repl,config): 上下文交接提醒（`handoff_hint_tokens`）

长任务实施时上下文攒到窗口边缘才被迫处理，此前只靠 `system_prompt.md` 那行判据（模型自觉、常常靠不住）。
新增**一处**自动提醒，沿用 ivan 的两档思路但只取建议档、**不做任何强制**（tanya 是交互前台，主导权在用户）：

- `config` 新增顶层字段 `handoff_hint_tokens`（仅 yaml、默认 `196000`、`0` = 关闭；负值启动报错），
  `config.example.yaml` / `tanya config` 输出、根包默认值比对测试同批更新
- 口径 `contextUsed = max(Stats.ContextTokens, Stats.Est)`：实报是最近一次请求的 prompt tokens（偏小），
  `Est` 是整条 history 的本地估算，取大者更早提醒；判据与提示文案同源
- 触发点在 `REPL.runPrompt` 的非 `continue` 分支入口：达到阈值即 `AppendNotice` 注入一条 user 事实行
  （本轮请求就带上，不额外发请求、不自动补轮），并打一行 `KindNotice` 说明已注入；`/next` 路径跳过
- 每会话只提醒一次，`/new`、`/load`、`/switch`、`/fork` 与交接成功后经 `resetHandoffHint()` 重新武装
  （刻意不挂在 `refreshState` 上：`setBusy` 每回合都调它会误清）
- 不做：第二档强制档、停止续跑、`hops` 诊断、确认阻塞、预算/暂停闸门——这些是 ivan 的无人值守语义
- `ask` 单发不经 `repl` 故不参与；归档只读态不可对话天然不触发；注入 append-only，system 快照与 history
  前缀不动，prompt cache 不受影响；`-n` 下注入内存生效、不落盘

**测试**（`repl/handoffhint_test.go` 8 例）：口径取大者四组边界、注入位置（提示排在用户输入之前）、
同会话不重复注入、`/new` 后重新武装、`0` = 关闭、未达阈值不注入、`/next` 路径跳过、`-n` 下注入且无会话文件、
`plain` 面提示行照常可见（属命令反馈）。`go build/vet ./...`、`go test ./...` 全绿。
文档：`README.md`《会话交接》加自动提醒条、`docs/design.md`《会话交接》加同小节、`AGENTS.md` 交接约束补一句。

**规划档迁出**：本功能的剩余分期（库侧生命周期钩子 → tanya/ivan 迁移）横跨三仓，原记在 `docs/todos.md` 已移出本仓，现为工作区根目录的 `todos.md`（工作区级本地计划，可跨仓；根目录不受版本控制故仍不入库）；`.gitignore` 里那行 `todos.md` 随之删除。

## 2026-11-25 chore(deps): battlelab v0.6.0 → v0.7.0（Windows 路径形态闭环）

上游 `56ea278` 发版为 **v0.7.0**（BREAKING，仅 Windows）：`pwd`、`$PWD`/`$OLDPWD`、`cd -`、`~`、
`command -v|-V`、`export`|`set` 列表改为宿主形态正斜杠（`C:/Users/x`，原为 `/c/Users/x`）；
`run_shell` 的 `Result.Cwd` 改用 `filepath.ToSlash`；出站方向 `argv[1:]` 真转换、`/tmp` 映射
`%TEMP%`、子进程 `PATH` 逐段 `;` 拼接、`cwd` 参数接受 `/d/…` 形态。

本仓**无需代码适配**：`Result.Cwd` 只被 `views/shell` 原样回显（`TrimSpace`），不做路径拼接。
本次只有依赖升级（`go.mod`/`go.sum`），无代码改动；`GOWORK=off go build/vet ./...` 通过。
上游逐项决策见 `issue/vbash-windows-path-design.md`（状态已转「已实施」），行为清单见
battlelab `CHANGELOG.md` 同日条目。

## 2026-11-24 chore(deps): battlelab v0.5.2 → v0.6.0（思维链回传双写）

上游 `af78be2` 发版为 **v0.6.0**（BREAKING：删除公开字段 `ReasoningItem.FromSummary`；
`responses` 线 reasoning item 回传改为 `content` / `summary` 双写 + 上游 `id` 原样带回）。
本仓代码已在 `4078125` 同批适配，本次只有依赖升级（`go.mod` / `go.sum`），无代码改动。
实测与决策记录见 `battlelab/docs/reasoning-replay.md`。

## 2026-11-24 docs(test): 思维链回传改为双写 + 原样 id，删除对 `FromSummary` 的引用

上游按 `battlelab/docs/reasoning-replay.md` 的实测与决策，把 `responses` 线的 reasoning item 回传改为
**正文双写**（`content[].reasoning_text` 与 `summary[].summary_text` 各一份同文）、上游 `id` 原样带回、
不带 `status`，并**删除公开字段 `ReasoningItem.FromSummary`**（上游 BREAKING，待发 v0.6.0）。本仓同步：

- `repl/history_test.go`：去掉 `FromSummary` 构造；保留含 `from_summary` 的旧 jsonl 字面量，作为
  「旧会话键被忽略、照常渲染」的回归守护
- `docs/design.md`《LLM 接入》：请求构造 / 流式解析 / 《思维链回传》小节改为双写口径；原「形态必须原样，
  不能归一化」段整段重写（其前提已被实测推翻）；字段表删 `FromSummary` 条目
- `README.md`《LLM 接入》同步口径

`go.mod` 仍指 v0.5.2：本地经 `go.work` 用工作区代码；上游发 v0.6.0 后另条 `chore(deps)` 升级。

## 2026-11-24 chore(deps): battlelab v0.5.1 → v0.5.2（思维链兜底形态修正）

上游 `b3f6b3d` 发版为 **v0.5.2**：delta 兜底改为明文/摘要两桶累积（混发两派时取明文、
只有摘要桶非空才标 `FromSummary`），并按实测复核修正两处口径（见上一条 docs 与 battlelab
CHANGELOG 2026-11-24）。本仓只有依赖升级（`go.mod` / `go.sum`），无代码改动。

## 2026-11-24 docs: 思维链两形态的兼容面口径复核

对上游 `d8c6ee4` 的兼容面做了一轮实测复核（网关 6 条线），上游据此修正了两处口径与一处
兜底形态缺陷（见 battlelab CHANGELOG 2026-11-24）。本仓同步文档，无代码改动：

- `README.md`《LLM 接入》与 `docs/design.md`《思维链回传》改为精确口径：正文分明文/摘要两派，
  硬约束是 reasoning item 的 `summary` 键必须存在且为数组（唯一 400 路径），文本侧错配上游宽容
- `docs/design.md` 流式解析补一句：delta 兜底按明文/摘要两桶累积，明文优先、只有摘要桶非空才标
  `FromSummary`
- `docs/design.md` 收益段改为复核结论：回传与不回传的 `reasoning_tokens` 差别不显著，只有
  空占位明显更低，空正文条目因此跳过不回传
- 说明 `store: false` 且不回传 `encrypted_content` 意味着对 OpenAI 官方 Responses API 的推理
  模型不完整支持（未接入未测）

## 2026-11-23 feat(repl): `/history` 只保留完整渲染里的思维链段，列表不加标记

`45b70d4` 在列表行给带思维链的 assistant 条目标了 `≡<字数>字`。回看场景实际用不到
这个标记（列表维持"一条消息一行"的粒度更整齐），撤掉，只保留 `/history <n>` /
`0` / `-n` / `all` 完整渲染里的思维链段（消息内 `─── 思考 ───` 分隔，`show_reasoning`
不参与判定）。

- 列表行恢复为 `序号 [时间] 角色 正文`，带与不带思维链同形
- 删除 `MsgHistoryThinkMark`、`historyThinkMark`；`historyThinkText` 仅供完整渲染使用
- 测试改为 `TestHistoryLineHasNoThinkMark`（守护列表不回归标记）

## 2026-11-23 feat(repl): `/history` 显示思维链（列表标记 + 全文分段）

上游 v0.5.1 起会话 jsonl 的 `reasoning_items` 已带正文与形态，但 `/history` 只渲染
`Content`/`Images`/`ToolCalls`——落盘有、回看不到。本次补上回看展示。

- 列表行：assistant 条目在正文前标 `≡<字数>字`；正文为空的老条目不标
- 全文视图（`/history <n>`、`0`、`-n`、`all`）：消息头之后、正文之前渲染一段思维链，
  复用 `─── 思考 ───` / `─── 思考结束 ───` 分隔（历史无时长，下分隔不带时长）
- 口径：`show_reasoning` 开关**不参与**——`/history` 是显式索要，与实时上屏是两件事；
  rich 档走 `KindReasoning` + markdown 管线，plain 档退化为纯文本
- 老会话（正文为空）整段不输出，与回传跳过空 reasoning item 的口径一致
- `docs/design.md` 补口径，`repl/history_test.go` 新增 5 个用例

## 2026-11-23 chore(deps): battlelab v0.5.0 → v0.5.1（responses 思维链形态兼容）

上游 `d8c6ee4` 发版为 **v0.5.1**，修 responses 协议只认明文 `reasoning_text`、
把摘要形态（`summary[].summary_text`）整段丢弃的缺陷——此前会话 jsonl 中约九成的
reasoning item 只剩 `id`、正文为空（摘要派供应商：Kimi / 火山方舟 / opencode）。

- `ReasoningItem` 增 `FromSummary`（jsonl 键 `from_summary`）：回传形态随来源，
  不归一化（硬约束是 `summary` 键必须存在，缺失会被 Opencode 线以 `input[].summary: expected an array` 拒收）。旧会话无该键 → 明文形态，向后兼容
- 两形态都收，明文优先、为空才回落摘要；终态缺 reasoning item 时用 delta 累积兜底（按形态分桶）
- 本仓只有文档同步（`docs/design.md` 的请求构造、流式解析、回传三处口径），无代码改动

## 2026-11-22 chore(deps): battlelab v0.4.0 → v0.5.0

上游三条提交（`edb667f`、`40dda4c`、`adc9231`）发版为 **v0.5.0**。

**① `vbash.Handler` 契约变更（BREAKING，`adc9231`）**：签名加一个 `hostPath` 参数
`func(ctx, r, hostPath string, argv []string, io) (int, error)`；同时删掉注入 `Handler` 时
`lookPath`/`resolveExternal` 的短路，宿主侧只 `exec` 不再做 PATH 查找与形态转换。
**tanya 侧零代码改动**——本仓不注入 `vbash.Handler`，库内唯一消费方是 `tools/shell`，
故 BREAKING 不传导到前台。行为上此版顺带修掉 Windows 上「外部命令一律报会话宿主不可用」
（根因是协议传了解释器内部 POSIX 形态路径，宿主 `exec.Cmd.Dir` 解不出目录），
以及命令起不来时白等 2s 握手超时（现直接取退出码 127 并回报 `command not found`，约 3ms）。

**② vbash 新增 `command` 内建（`40dda4c`）**：`-p`/`-v`/`-V` 与执行态。
**③ `tools/shell` 输出窗口切点对齐 UTF-8 边界（`edb667f`）**：不再把多字节字符劈成半个，
终端侧看到的是完整字符，渲染层无需额外兜底。

**验收**（`GOWORK=off`，即完全按发布版而非工作区路径）：`go build ./...`、`go vet ./...`、
`go test ./...` 全绿；`make build` + `scripts/render_audit.py` 19/19 PASS、0 FAIL。

## 2026-11-20 feat(main,repl,docs): `-r`/`--resume` 启动即恢复最近会话 + 命令行参数形态收敛（常用留短名、不常用只留长名）

用户要求：新增一个命令行参数，用于快速打开最后一个会话；评估后发现「已有参数形态并不一致」，一并收敛。

**① 参数形态收敛（B 方案，用户拍板）**。诊断：`flag` 层只认单横线注册（`--version`/`--config`/`--mode`/`--workspace` 全部 `flag provided but not defined`），而文档一律写双横线、`attach` 子命令的手写解析器又只认双横线长名（`-list`/`-pid=1` 报未知参数）——**同一个二进制里两套互斥规则**，且 `-n`/`-p` 因 `Bool`+`BoolVar` 各注册一次而在帮助屏**重复占两行**。改法：`registerFlags` 里**常用选项长短名成对注册并指向同一变量**（`-c/--config`、`-C/--workspace`、`-n/--no-save`、`-p/--plain`、`-v/--version`），**不常用者只留长名**（`--session-mode`、`--model`、`--verbose`；用户口径「字母表字母多了去了，短名长名都保留；部分不常用的可以不要短名」，后续追加「-r 更合适，把 last 一并改掉」——依据是文档与历史会话里的真实使用量：`-c`/`-C`/`-n`/`-p`/`-v` 均有实际使用，`-m` 在文档仅 3 处、历史会话零使用，故 `-m` 短名撤销、只留 `--session-mode`）；`repl.ParseAttachArgs` 抽出 `splitAttachArg`（去横线后按名匹配、支持 `=值`），`-list`/`--list`、`-pid=1`/`--pid=1` 等价。帮助屏**不再走 `flag.PrintDefaults`**（成对注册会打两行、长短名不成对），改由 `main.usageRows` 手排：同选项合并成一行 `-c, --config <path>`、描述列按**显示宽度**（CJK 记 2 列）对齐；`main_test` 双向守护「每个已登记选项都出现在用法里」与「usageRows 里每个长名都已注册」。`-C` 注入判定同步认长名（`procarg.LongFlag`，避免 `--workspace` 时重复注入目录）。

**② `-r`/`--resume`（`main.resumeSession` + `repl.PickLast`）**。一次命令接上上次上下文，省掉「启动 → `/load` → 选中」。**命名**：初版取 `--last` 且刻意不给短名（担心 `-l` 与 `attach --list` 混淆），用户裁定 `-r`/`--resume` 更贴切并把长名一并改掉——`resume` 直指「恢复」，且 `-r` 在 `attach` 子命令里未占用（`-l`/`-f`/`--pid`/`--prune`），与主层 `-r` 分属两个解析器、无冲突。**口径（用户拍板 mtime）**：候选为当前工作区**活动会话**（归档卷不参与），按 `ModTime` 降序、平局按 id 降序取第一个。**为什么不是 id**：id 是「最近创建」、mtime 是「最近动过」——`/load` 回老会话续聊或 `attach` 接管后继续之后两者立刻分叉（真机复现：`20261119-100000` id 更大但 mtime 旧，`20260918-100000` 反之），`-r` 的语义是「回到上次干活的地方」。**零额外探测开销**（评估结论）：`ModTime` 是 `sessionStore.refreshActive` 里 `e.Info()` 的副产品（且是缓存失效键 `{mtime,size}` 的一半），`SessionInfo.ModTime` 早已填好；实测排序增量 200 会话时 39 µs（按 id 6 µs），相对启动期既有全量扫描（66 ms）可忽略，**battlelab 零改动**。**三条出口（用户拍板）**：无候选 → **静默开新会话**；无持有者 → `LoadSession`；被另一实例持有 → **走现有 attach 路径接管**（`runAttach` 带 `--pid`，对方平滑退出、本进程续写同一文件、复用既有协议校验与忙等进度刷新）。**顺序不变量**：先定会话再查持有者（反过来会选错——A 拿着旧会话 S1、S2 更新但无人持有时应载入 S2 而非接管 A）；载入报告由 `Run` 打在**欢迎屏之后、`autoArchivePrompt()` 之前**（`WithResume` 注入 id，恢复的会话才稳定落在归档 `Exclude` 面上）。**互斥与边角**：与 `ask`/`config`/`attach` 互斥（`main.validateResumeFlag`；`init` 允许）、`-r -n` 命中持有者报错（接管必须落盘）、多持有者报错列出（对齐 attach「不自动选择」纪律）、**竞态回落**（快照有持有者、接管时 `attach.Alive` 已为假 → 直接载入并提示一行，此时无并发写者）。

**测试**：`repl/resume_test.go` 新增 8 例（空列表、只有归档、**mtime 最新但 id 更小**、平局取 id 大者、归档更新也排除、持有者过滤陈旧、`WithResume` 报告含「已载入会话 X」、被恢复会话不被自动归档吞掉）；`main_test.go` 新增 8 例（`validateResumeFlag` 模式矩阵、长短名与 `-r`/`--resume` 均进帮助屏、无会话静默、按 mtime 载入而非 id、命中持有者走接管且只发一次、`-n` 命中报错、多持有者报错、`--workspace` 长名抑制重复注入）；`serveAttach` 抽出 `serveAttachSession` 支持注册项带会话归属。**真机 pty 冒烟三条路径**（`make build` + `script`）：① 种两个 mtime 与 id 序故意分叉的会话 → `-r` 载入 `20260918-100000`（mtime 最新）并打印 `已载入会话`；② 空工作区 → 无任何载入行、正常进 REPL；③ 另一实例持有时 → 输出 `已接管会话 20260918-100000（来自另一进程 · /tmp/…）`、持有者侧打完整收尾块并退出、run 目录清空。**验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows vet + 逐包测试编译）通过、battlelab `go build/vet` 通过。**文档**：`docs/design.md`（《运行模式》全局参数条改长短名成对 + 新增《参数形态约定》条、《用法文本》条随 `usageRows` 改写、新增《`-r`/`--resume`》小节）、`README.md`（用法块补 `-r/--resume` 与长短名对照、`-h` 改「五种运行模式」）、`AGENTS.md`（新增参数形态与 `-r/--resume` 两条约束）。

## 2026-11-17 fix(readline,repl,render/term,scripts,docs): 终端尺寸变化的渲染跟随（缩放后不再残留旧块）

用户报告「缩放终端后输入行有问题」。**问题确认**：收到 `EventResize` 后的重绘用的是**缩放前**记下的
`cursorRow`/`rowsUsed`/`p.lines`，而终端缩放会把已折行内容按新宽度重新排版——变窄使块变高时上移量
偏小、擦不到新增的行，屏上留下一份旧块。真机（tmux，会重排窗口内容）实测 100→60/40 列：

| 场景 | 修复前 | 修复后 | bash 对照 |
|---|---|---|---|
| 输入行折行（104/130/250/400/700 字符） | **2 份**提示符块 | **1 份** | 1 份 |
| `/load` picker 打开时缩放（→52/60/70 列） | **2–3 份**菜单 | **1 份** | — |
| 合并补全菜单打开时缩放 | 旧菜单残留上方 | 干净 | — |
| 变宽（40→100、60→100） | 1 份（本就正常） | 1 份 | 1 份 |

- **`readline`（编辑器）**：新增 `reflow()`——按当前 `Size()` 重算 `cursorRow`/`rowsUsed`（含菜单行数），
  在 `EventResize` 分支里**先 reflow 再 `render("")`**；顺带把「当前编辑行」抽成 `line()` 供两处共用。
- **`repl`（会话选择器）**：`EventResize` 改为 `eraseReflowed()` + `render()`。擦除不依赖「旧块在新宽度下
  占几行」（这个数对程序不可知：tmux 只把超宽行重新折行、不重排的终端根本不动），而是三段式
  「上移进块内 → `CSI J` 清到屏末 → 逐行向上擦」再 `CursorDown` 回位——落点偏上偏下都盖住整片块区域；
  上移量取「重算行数」与旧记账的较大者并夹到 `rows-1`。同时修掉事件循环把 `EventIdle` 也当重绘信号
  的缺陷：raw 读的 ~100ms 回环使 picker 稳定状态下每 100ms 重绘整块（缩放后实测发出 23 帧、11 KB，
  修后 1 帧、486 B），现只对 `EventKey` 重绘。
- **`render/term`**：新增 `CursorDown(n)`（与既有 `CursorUp`/`CursorForward` 同一族原语）。
- **`scripts/render_audit.py`（R3 回归门）**：审计框架补上「会话内缩放」能力——`run_inputs` 支持
  `{"resize": (cols, rows)}` 指令（`TIOCSWINSZ` 发真 SIGWINCH）、`replay_stream` 按字节偏移在 VT 上
  插入重排、`VT.resize` 建模终端 reflow（按新宽度重折、光标用「光标前显示列数」换算、scrollback 参与）；
  新增断言能力 `screen_count`（子串出现次数）。新增两条门：`clean-resize-input`（输入行，修前报
  「`~1.8k > /a` 出现 2 次」）、`clean-resize-picker`（选择器，修前报「`选择会话` 出现 2 次」）。
  `cu_clamped` 判据加一处豁免：**紧跟擦除（`J`/`K`）之后的相对上移**属「逐行擦到顶」的收尾动作，
  被夹到顶行是预期行为；该豁免不影响原有阶段（负向复验：两条新门撤回修法均变红）。
- **取舍**：实现假定终端会重排已排版内容（tmux、iTerm2、kitty、WezTerm、VTE 系、Windows Terminal 均如此）；
  不重排的终端上变窄会多擦掉块上方 1–2 行——相对「必然留一份旧块」是更小的代价，记档于
  `docs/design.md`《终端输入》。
- **未涉及**：回合内 markdown 折行宽度仍在回合开始时定格（`turn.width`），流式期间缩放不跟随——
  属独立课题，本次未改。
- **测试**：`readline/editor_test.go` 新增 `TestEditorReflowBeforeRedraw`（20 列下 32 列内容记 2 行、
  带 2 行菜单记 4 行）与 `TestEditorReflowNoSize`（尺寸不可知不改记账）；`repl/picker_test.go` 把旧的
  `TestPickSessionSizeChangeRedrawsWithoutStaleUp`（断言「不得上移」——正是本次要修的错误行为）改为
  `TestPickSessionSizeChangeErasesOldBlock`，并新增 `TestPickerReflowedRows`（100/40 列与宽度不可知三种口径）。
- **验收**：`gofmt -l` 干净、`go build`/`vet ./...`、`go test ./...` 全绿、`go test -race ./readline/ ./repl/`
  通过、`GOOS=darwin|windows go build` 与 `make cross` 通过、`render_audit` **19 PASS / 0 FAIL**
  （17 旧 + 2 新）；真机 tmux 复核（52/60/70 列三档 + A/B 双二进制对照 + 变宽与只改高度两个方向）。
- **文档**：`docs/design.md`《终端输入》尺寸变化条重写、`docs/repl-status-append.md` P5 行更新。

## 2026-11-17 fix(tools/shell): 输出窗口切点对齐 UTF-8 边界（修 `/history` 里的残缺汉字）

`run_shell` 的输出头尾窗口按**字节**切，切点落在多字节字符中间就把一个汉字劈成两半；posix 的
`DecodeOutput` 是恒等函数，半个字符于是原样进 tool 消息、进 history、进会话文件
（`json.Marshal` 落盘成 U+FFFD）。`/history` 列表与全文回放都逐字节复制正文，不修非法字节，
残缺汉字因此直接上屏——这是「切头信息时没按 UTF-8 切」的表象，**成因不在 tanya 的渲染侧**。

- **修法在 battlelab**（同批条目）：`streamCapture` 新增 `runeBoundary`/`rollTail`，head 满额时
  尾部残缺序列整体移交 tail 开头、tail 滚动切点对齐 rune 边界；字节上限语义不变。
- **tanya 侧零代码改动**：`historyLine`/`printHistoryFull` 的清洗链（`term.OneLine`/`term.Sanitize`）
  本就按字节透传，源头修好即恢复完整。**不给渲染侧加非法字节过滤**——那是掩盖源头的第二道防线，
  且已落盘的 U+FFFD 是合法字符，过滤也无从还原。
- **实证**：本机会话库里 37 个文件含 U+FFFD、24 处紧邻 CJK（`本节点只读镜�`、`M11 上的临��`）。
- **验收**：`go build/vet/test ./...` 全绿、`make cross` OK、`make build` + 渲染审计 17/17。
- **未发版**（用户口径）：`go.mod` 仍指 battlelab v0.4.0，按工作区联调生效。

## 2026-11-17 chore(deps): battlelab v0.3.1 → v0.4.0

升到会话宿主新架构（fd2d757：宿主自建虚拟 pty、stdio 帧协议替代 socketpair/ExtraFiles/
/proc，vbash 统一单执行路径；65ad2be：非交互终端锚点、relay 收尾死锁与桥回显泄露修复；
c281c46：文档口径）。行为影响见上一条 docs 条目；tanya 自身零代码改动，
`GOWORK=off` 全量 build/vet/test 按发布版验证通过，渲染审计 17/17 全绿。

## 2026-11-17 docs+fix(scripts): 终端行为文档按会话宿主架构改写；审计断言与 read 语义对齐

battlelab fd2d757/65ad2be（会话宿主自建虚拟 pty + 修复包）落地后，终端行为文档多处与实现
不符，按实测改写；渲染审计的一条断言修正随行（c92ce53）。

- **「漏标 interactive 时写 /dev/tty 的提示不可见」**：旧架构实测**可见且刷屏**（子进程直写
  真实终端，审计抓流 247KB）；新架构 vbash 路径写 `/dev/tty` 进虚拟 tty，不上屏、也不进结果
  （探针实测）——README 与 docs/design.md、docs/terminal-console.md 改为如实描述两条路径。
- **「读 /dev/tty 通常立即 EIO（继承 SIGTTIN/SIGTTOU=Ignore）」**：vbash 路径下命令是虚拟 tty
  的前台组，读是合法的、只是无人喂输入——挂到工具超时被组杀（实测 `head -c1 < /dev/tty`
  挂满超时）；EIO/信号继承链语义保留给系统 shell 路径（design.md 的 TTIN/TTOU 段补注）。
- **宿主模型**：design.md「持有借出的 pts」改为「自建虚拟 pty、stdio 帧协议」；漏接
  `RunSessionHostIfRequested` 的症状从「interactive 一律失败」改为「所有外部命令失败」。
- **interactive 呈现**：README 补 ttyRelay 双向泵与桥的哑管道模式（sudo/ssh 关回显端到端
  生效、密码不上屏）、全屏程序非目标、darwin/借不出终端时 vbash 退化不报错。
- **clean-interactive-release 断言 len=8 改 len=0**：vbash 的 read 只支持 `-r`，其余选项
  （含 `-p` 的操作数）静默丢弃，`pw` 恒空——原断言任何架构下都不可能通过（vbash 历史从未
  支持 `-p`/`-s`），属审计脚本带病出生的假红；场景继续验证「输入到达 read」与「终端释放序」。
  随 battlelab 65ad2be 复跑渲染审计 17/17 全绿。

## 2026-11-13 feat(repl): `/history` 显示逐条时间戳

会话消息现在带落盘时间（battlelab `f961612` 的 `Message.TS` / `_ts` 毫秒），
`/history` 把它显示出来：列表形态在序号与角色之间插入 `15:04:05`
（`  1 14:39:03 user      你好`），完整渲染形态（`/history <n>`、`/history -n`）
的消息头追加 ` · 14:39:03`。

- **老会话不显示占位**：`TS` 零值（改造前的会话文件）时整列/整段省略，
  输出与改造前逐字一致——不渲染 `--:--:--`，更不把零值显示成 `1970`。
  判据集中在 `historyStamp`，列表与消息头共用同一口径。
- **截断不变**：时间列计入行宽，仍按终端显示列截断（cols-1），
  `term.Truncate` 负责兜底，超宽时只切行尾。

- 测试：`TestHistoryLineShowsStamp`（带/不带 `_ts` 两种行形态）、
  `TestHistoryLineStampRespectsWidth`（加列后仍不超宽）、
  `TestHistoryHeadShowsStamp`（完整渲染带 ` · ` 时间、老会话不带）。
  两条断言都做过变异验证（把 `TS <= 0` 改成 `< 0` 即报错），不是假绿。

## 2026-11-10 chore(deps): battlelab v0.3.0 → v0.3.1

`79a98fa` 的 Windows 修复里，battlelab 侧那三处实现改动（`$(<file)` 路径转换、
`shortPath`/`globalLabel` 的分隔符归一）只存在于 master，`v0.3.0` tag 不含它们。
tanya 的 `go.mod` 停在 `v0.3.0`，于是同一份源码在两种构建下行为不同：
`go.work` 模式走本地目录（含修复），`GOWORK=off` 拉 `v0.3.0`（不含修复）——
这正是 `31dfc60` 记下并专门守住的口径，本轮又踩了一次。

- battlelab `v0.3.1` 已发布（签名 annotated tag），**无导出符号变化**，纯修复：
  `vbash/runner.go` 的 `$(<file)` 改走 `hostPath`（并在 `Dir` 为空时保留按进程 cwd
  解析的旧语义）、`agent/path.go`/`agent/prompt.go` 补 `filepath.ToSlash`
- `go.sum` 顺带清掉 `v0.2.0`/`v0.3.0` 的陈旧条目
- 复验自包含性：`GOWORK=off go build/vet/test ./...` 全绿，且确认模块缓存里
  `battlelab@v0.3.1/vbash/runner.go` 确实含修复代码（不是拉到了旧内容）

验收：`GOWORK=off` 与 `go.work` 两种模式 `go build/vet/test ./...` 全绿、
`gofmt -l` 干净、`GOOS=windows`/`GOOS=darwin` 交叉编译通过。

## 2026-11-10 fix: Windows 下 `go test ./...` 全绿（含 2 处真缺陷）

Windows 上有 23 项顶层失败。归因后分两类：真缺陷修实现，测试假设错就按平台分片或加门禁。
**没有为迁就 Windows 放宽实现语义**。

真缺陷（用户可见）：

- **`homePath` 用 `"/"` 判前缀**（`repl/farewell.go`）：Windows 上 home 是 `C:\Users\x`，
  `home+"/"` 永远匹配不上，于是退出收尾的「会话文件」行从不折叠 `~`，而同路径经 `initPath`
  在十余处正确折叠——**同一路径两种显示口径**。改为按 `filepath.Separator` 判定，并把 `p == home`
  单列。顺带删掉 `repl/initflow.go` 里与它等价的重复实现 `initPath`，25 处调用统一到 `homePath`，
  杜绝后续再次分叉。
- **`/switch` 补全不认 Windows 绝对路径**（`repl/completer.go`）：`case strings.HasPrefix(prefix, "/")`
  在 `C:\foo` 上不成立，`splitSwitchPath` 又只按 `/` 切分目录段，于是 Windows 上 `/switch C:\foo`
  的补全与 ghost 建议**全废**。改用 `filepath.IsAbs`，切分用 `LastIndexAny(p, "/\\")`。

测试侧：

- **行尾**：新增 `.gitattributes`（`* text=auto eol=lf`）。`core.autocrlf=true` 时 `config.example.yaml`
  检出为 CRLF，与「嵌入文本不含 CR」的断言冲突；这条同时保护 `tanya config` 输出的字节一致性
- **加平台门禁**：`TestRunTurnCtrlOStream`、`TestRunTurnHotkeyAfterTool`（`hotkeysSupported` 在
  Windows 为 `false`，用例缺 `t.Skip`）、`TestTakeoverAppendNoticeFailureFailsHandover`
  （靠 `chmod 0500` 制造写入失败，Windows 不拦）、`TestListenRemovesStaleSocket` 等的 0600 断言
  （Windows 下 socket `Perm()` 恒 `0666`）、`TestRefCompletionSpaceNames` 的 `"` 文件名
  （Windows 保留字符）
- **路径分隔符断言**：`initflow_test.go` 的报告断言写死 `.tanya/sessions`，改用 `initRel()` 按
  `filepath.Join` 拼；`handoff_test.go` 的 workspace-id 期望改为先 `ToSlash` 再替换并归一 `:`
- **`os.Chdir` → `t.Chdir`**（`main_test.go` 两处）：`os.Chdir(t.TempDir())` 配 `t.Cleanup` 会因
  LIFO 顺序「先删 cwd 再切回」而失败（Windows 上目录被占用即报错）
- **时长段可选**：`reason_test.go` 的 `─── 思考结束 · 1.5s ───` 在极快执行下时长段可能为空
  （`reasonSep` 本就 `d > 0` 才加），断言放宽为「`思考结束[ · 时长] ───`」两种形态都接受

验收：Windows 上 `GOWORK=off go build/vet/test ./...` 全绿、`gofmt -l` 干净；Linux 全量测试
（含 `-race`）与 `GOOS=darwin`/`GOOS=windows` 交叉编译同样全绿。

## 2026-11-10 feat(main): 接入会话宿主自举，`run_shell` interactive 走独立会话进程

配合 battlelab `v0.3.0`：`interactive: true` 的外部命令不再由每条命令各自 `setsid` 抢借出的 pts，
改由**独立会话宿主进程**承载——宿主是会话首进程、持有那台 pts，各命令只建自己的进程组、按需
`tcsetpgrp` 拿前台。修掉两个实测故障：多段并发管道报 `Permission denied`（第二段抢 pts 得 `EPERM`），
以及 `sudo ... < /dev/null`、`cmd | sudo ...` 报「读取密码需要一个终端」（stdin 被重定向的前台命令
被旧判据误判成后台）。

- **`main` 入口**：`main()` 第一步调用 `shell.RunSessionHostIfRequested()`——被自举为宿主时直接进入
  宿主循环、不返回。位置在任何业务逻辑、flag 解析、信号接线之前
- **`integration` 的 `TestMain`** 做同样接线：测试二进制也可能被自举为宿主
- **新增回归用例**（`integration/vbash_e2e_test.go`）：管道首段/中间段/末段与 stdio 重定向下 `sudo`
  均能取终端；多段并发管道不再报 `Permission denied`；stdin 被重定向的前台命令仍持有控制终端
- **依赖**：battlelab `v0.2.0` → `v0.3.0`（含 BREAKING：`ConfigureTTY` 增 `front` 参数、
  `ConfigureCmd`/`ConfigureGroup` 增 `vbash.CmdState`、interactive 进程树改由宿主承载）。tanya 只碰
  到 `RunSessionHostIfRequested` 这一处新 API，其余破坏面在库内自洽
- **自包含性复验**（`44e9fdd` 起的口径）：`GOWORK=off go build/vet/test ./...` 全绿，确认拉的是
  真实 tag 而不是 `go.work` 里的本地目录——这正是本次事故的成因（`main.go` 调了 `v0.2.0` 里不存在
  的 API，工作区模式下能编、离了工作区就断）

文档：`AGENTS.md` 与 `docs/design.md`《run_shell》的 vbash 接线段改掉「`interactive: true` **不经
解释器**、仍走 `runFull`」的过时表述，改为「经解释器 + 会话宿主」；补上入口自举这条硬接线要求。

## 2026-11-09 feat(repl,present,views,main): 工具标题支持视图自带显示名，`run_shell` 显示为 `vbash$`

工具块标题原先一律是工具名，`run_shell` 于是显示成 `▸ run_shell ls -la`——它实际在哪个 shell 里跑
（`vbash` / `bash` / `zsh` / `pwsh` / `cmd`）只能靠用户自己记配置。改为由自带视图给出标题显示名，
`run_shell` 显示为**实际 shell 名 + `$`**（与命令区 `  $ ` 前缀同一提示符记号）。

- **契约扩展**：`present.ToolView` 增 `Title string` 字段与 `Registry.Title(name)` 查询——非空即顶替
  工具名作标题，未注册视图或 Title 为空回落工具名。分派键仍是工具名，注册方式不变
- **`repl` 侧重排**：新增 `toolTitle(name, views)` 取显示名（`term.Sanitize` 清洗控制序列后 `TrimSpace`，
  空则回落工具名），`toolTitleLines` 的内联判据宽度由 `len(name)` 改为 `len(title)`，块形态首行同样是 title；
  超宽标题按 `width-3` 截断，粘行形态由调用方 `term.Truncate(title+" "+inline, width-3)` 兜住
- **`views/shell`**：`View()` 改为 `View(shellName string)`，用 `shellTitle` 拼 `name + "$"`（空名给空 Title），
  两个回调不变
- **`main`**：`views.Register("run_shell", shellview.View(inv.Name))`，`inv` 是既有的 `shell.Resolve(cfg.Shell)`
  ——与 `run_shell` 执行器、通知命令、环境段同源解析，不新增配置项、不二次解析。`interactive: true` 仍显示
  配置的 shell 名（借终端直跑，名字不变）
- **边界**：只改**标题显示**。工具调用名（`Message.Name`、请求里的 `tools`、`/history` 列表的 `run_shell`、
  通知文案 `run_shell 等待输入`）一律不动——那是「哪个工具」，与「在哪个 shell 里跑」是两件事
- **测试**：`repl/toolview_test.go` 新增 `TestToolTitleFromView`（内联与块形态都换名、未注册/空 Title 回落
  工具名、Title 里的 `\x1b[2K` 被清洗）与 `TestToolTitleTruncated`（超宽标题按宽度截断）；`views/shell/view_test.go`
  新增 `TestShellTitle`（`vbash`→`vbash$`、带空白、空串回落、`View` 带 Title 与两回调）；既有 golden 的
  `▸ run_shell` 全部改 `▸ vbash$`（`repl` 的 `testViews()` 复刻 main 装配、传 `vbash`），宽度边界用例的
  `len("run_shell")` 随之改 `len("vbash$")`。变异复验：去掉 `term.Sanitize`、把 `title` 换回 `name` 两处改动
  均被新用例逮住（源文件即改即还原）
- **验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 与 `go test -race ./repl/ ./views/... ./render/...`
  全绿、`make cross` OK；`make build` 后真实 pty 审计 `scripts/render_audit.py` 逐项符合预期，另以临时
  `shell: bash` 配置核对标题确实变为 `▸ bash$`（脚本已还原）。已知**既有**缺口 1 例不受影响：
  `clean-interactive-release` 缺 `len=8`（改动前的 HEAD 二进制同样失败，与本次改动无关）
- **文档**：`README.md`（标题区一节补 shell 名口径）、`docs/design.md`（《标题区参数显示》补 `toolTitle` 与
  显示名规则、《run_shell》一节改 `vbash$`、分层段 `ToolView{Title,Args,Result}`）、`AGENTS.md`（表现层视图条）、
  `scripts/render_audit.py`（`screen_has` 的 `▸ run_shell` → `▸ vbash$`）、`scripts/repl_tty_check.sh`（手工核对清单第 4 条）

## 2026-11-09 test(readline): 测试进程脱离调用方控制终端，常规 `go test` 不再挂死

`go test ./readline` 在 CI / agent 这类「继承了控制终端但没人读它」的环境里会**永久卡死**：
多条用例经 `newStdinLease() → anchorTerminal()` 打开真实 `/dev/tty` 并写光标锚点（`ESC 7`），
终端输出缓冲填满后 `Write` 阻塞在内核态，连 `-test.timeout` 的 SIGQUIT 栈转储都投递不进去
（实测：同一用例继承终端时永久卡死，`setsid` 后 0.02s 通过；整包 6s 跑完）。

- **新增 `readline/main_posix_test.go`**：`TestMain` 里 `unix.Setsid()` 让测试进程脱离控制终端。
  之后 `ctty.Open()` 失败、`anchorTerminal` 返回 nil，普通用例照常跑（`/dev/tty` 相关断言走的都是
  注入的 fake，不依赖真实设备）。已是会话首进程时 `Setsid` 返回 `EPERM`，容错放行。
- **真实 tty 用例保留能力**：`TTY_BRIDGE_E2E` 置位时**不脱离**（`ttyE2EEnv` 常量统一置位口径，
  `lease_linux_test.go` 的 Skip 文案与判定同步改用它），否则 `script` 包出来的真终端反而打不开。
- **`readline/main_unsupported_test.go`**：其余平台无控制终端概念，只提供空 `TestMain`，
  避免各平台测试文件重复声明。

结果：`go test ./...` 在无读者终端的环境下从「无界挂死」变为 `readline` 6s 通过（132 PASS / 0 FAIL /
1 SKIP，跳过的是需要真实 tty 的 `TestBridgeProductionTTYE2E`），`-race` 亦通过。

## 2026-11-06 feat(config,main): 接入 vbash，run_shell 默认走内置 bash 解释器

`run_shell` 改由 battlelab 的进程内 bash 子集解释器（`vbash`）执行，不再起 `bash -c` 子进程。
属实验特性，**默认开启**，失败不回落。

- **配置项**：顶层 `Vbash bool`（yaml `vbash` / env `TANYA_VBASH`，用 `strconv.ParseBool` 解析，非法值静默保持当前值），
  `config.Default()` 置 `true`，`config.example.yaml` 同步（该文件即 `tanya config` 的原样输出，一致性由根包测试守护）
- **装配**：`main` 的 `tools.Standard` 调用补 `Vbash: cfg.Vbash` 与 `Environ: os.Environ`——
  后者是 `shell.New` 的硬要求（`vbash` 是纯库、不读 `os.Environ`），缺失会在装配期报错，故不设「Vbash 即自动用 os.Environ」的隐式推断
- **不支持的构造直接报错**（`case`/`[[ ]]`/反引号/`<<<`/`(( ))`/进程替换/数组/函数内改全局变量/`${V:off:len}`/算术 `n++` 与 `**`/`set -o pipefail`/`$RANDOM`），
  描述里已列清并给出替代写法（同轮在 battlelab 补，见该仓 CHANGELOG 同日条目）——否则模型撞报错只能反复试错
- **`interactive: true` 不经解释器**：仍走 `runFull` 借终端（终端所有权属 `ctty`），此时配置的 `shell` 也不参与
- **`shell` 配置项语义收窄**：只在 `vbash: false` 时决定实际执行器；开启时仅用于诊断前缀与回避探测失败（探测仍照常做，全落空依旧启动报错）
- **同轮闭合的接入前缺陷**（battlelab `aede478`）：复合命令后接带 fd 前缀的重定向（`done 2>/dev/null`、`} 2>f`、`fi 0<f`）
  解析失败、退出码 2，真实语料命中 0.90%——不修则一开 vbash 就会把原本能跑的命令变成硬报错
- **测试**：`config/config_test.go` 新增 `TestLoadConfigVbash`（默认值、yaml 关闭、env 覆盖三态）；
  `main_test.go` 的示例默认值比对表补 `vbash` 一行（示例显式写了该键，不补会触发「显式键未纳入比对」）
- **文档**：`docs/design.md`《run_shell》新增接线段（开关两层透传、`interactive` 绕行、不回落、已知差异指引），
  `README.md` 配置项说明与工具表、`config.example.yaml` 注释同步

## 2026-11-04 feat(main,procarg): 新增 `-C <目录>`，启动时把工作区写进 argv（ps 可直接复跑）

- **动机**（用户反馈）：执行期间从 `ps` 看进程只有 `tanya` 一行，看不出它对应哪个工作区、哪个项目。多实例共存时无法区分
- **做法**：仅 **REPL 模式**、未显式给 `-C` 时，`main` 在 `flag.Parse()` 之前 re-exec 一次，把 `-C <cwd>` 注入到 argv 最前。`-C` 是**真实生效的参数**（启动时 `os.Chdir` 一次），故 `ps` 显示的那行本身合法可执行——复制到任意终端即进入同一工作区
- **新增顶级包 `procarg`**（约 40 行，能力只服务 tanya，**不进 battlelab**）：`Reinject(workspace) bool` + 常量 `Flag = "C"`。平台分片遵循白名单约束——`reinject_linux.go`（`//go:build linux`，`os.Executable` + `syscall.Exec`）与 `reinject_stub.go`（`//go:build !linux`，恒返回 false）。`main.go` 内**不出现** `syscall`/`runtime.GOOS`/build tag
- **失败一律静默**：取不到 cwd/exe、exec 失败、非 Linux 平台 → 直接按原名继续运行，绝不因改名挡住启动。无 `TANYA_NO_REEXEC` 逃生开关（用户要求：失败就失败了）
- **子命令不注入**：`ask`/`init`/`config`/`attach` 保持原行为（避免无谓 re-exec，也与「`tanya config | diff -`」这类管道用法无关）；判定用 `ContinueOnError` 私有 FlagSet + `SetOutput(io.Discard)`，不污染 stderr
- **`flag.CommandLine.Init("tanya", flag.ExitOnError)`**：显式命名，避免 usage 印成「用法: tanya[...] [选项]」（注入后 argv0 变长会污染 `FlagSet.Name()`）
- **`-c` 相对路径先固化**：`os.Chdir` 之前把相对配置路径转绝对，否则 `-C /proj -c my.yaml` 会在目标目录下找错文件
- **不变量保持**：`-C` 只在启动时 chdir 一次，此后全程不再 `os.Chdir`——「进程 cwd 恒为启动目录」不变；`agent.New` 的 `os.Getwd()` 自然读到目标目录，**battlelab 零改动**；`/switch` 不改 cwd（`-C` 表示启动目录）
- **错误文案**：`repl.MsgBadWorkspaceDirFmt`（不复用 `agent.MsgBadWorkspace`——后者自带 `error: ` 前缀，套进 `错误: %v` 会重复）
- **测试**（`main_test.go` +4）：`-C` 已登记且进 usage、`applyWorkspace`（空/nil/有效/无效四态）、`hasSubcommand` 8 条表、`lookupFlag` 命中与未登记
- **真机验收**：`/tmp/zzws2` 启动 → `ps -o args=` 显示 `tanya -C /tmp/zzws2 -n`，cwd 与状态行均为该目录；`ps` 那行改子命令后可直接复跑；无效目录报「错误: 无效工作区 ...」（退出 1）；`-v`/`ask`/`config` 行为不变
- **验收**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）通过、`/tanya config` 输出与 `config.example.yaml` 一致（无新配置键）

## 2026-10-23 docs(design): 记录流中断的重试边界与半截内容取舍

- **背景**（用户反馈）：已更新新版本的节点上真实出现过 `错误: 读取流失败: unexpected EOF` 且未重试。核查确认为**有产出后断流**——设计如此（已上屏内容无法回滚），非重试机制失效
- **文档**（`docs/design.md`《请求重试》新增《流中断（`unexpected EOF` / `MsgReadStream`）的边界》）：写清三条边界——无产出则按 `max_retries` 重试（附 2026-10-23 用 `Content-Length` 未满足造真实 `unexpected EOF` 的验证结论：两次断流 + 一次成功 = 3 次请求）、有产出则不重试、**已产出的半截内容不入 history**（`runTurn` 直接返回，用户看得到半截回答但模型下一轮不知道说过什么，说「继续」会从头重来）
- **取舍与前提**（用户拍板）：保留半截内容或做「续接重试」都要动 history 一致性 / 残缺 `tool_calls` / 缓存 / 回滚判定，而该错误属低频——**暂不实施**，靠重新提问恢复；重新评估的前提是某环境高频出现（如长回答被代理稳定掐断），届时优先做「半截内容入 history + 截断标注」，续接重试仍不做
- **范围**：纯文档，零代码改动（`go build/vet ./...`、`go test ./...` 不受影响）

## 2026-10-23 feat(config,repl,agent): 请求失败自动重试（`max_retries`，默认 2 次 = 最多 3 次请求）

- **动机**（用户要求）：请求失败（网络抖动、上游 5xx/429、流中途断开）不该让整轮直接报错，应自动重试；次数默认「再试 2 次」，退避按既有 5 次序列规则（0.5s 起指数翻倍、封顶 8s）
- **配置**（`config/config.go`）：新增 `DefaultMaxRetries = 2`、`max_retries` 键与 `TANYA_MAX_RETRIES` 覆盖（非法值忽略、0 = 关闭、负值或 > 20 回落默认）；`config.example.yaml` 新增键与注释块，`tanya config` 输出与示例逐字节一致；`main_test.go` 的默认值比对表补 `max_retries`（漏项会被「示例显式键未纳入比对」当场拦下）
- **重试内核**（battlelab 的 `agent`，详见其 CHANGELOG）：`Client.ChatStream` 外层循环、chat/responses 共用；只重试传输层错误 / `408`/`425`/`429`/`5xx` / 无产出时的流中断，其余 4xx、上游语义失败、`ctx` 取消不重试；**已 emit 过 content/reasoning/tool_call 即停**（已上屏内容无法回滚）；`Retry-After` 优先、`sleepCtx` 等待可被 `^C` 打断
- **提示行**（`repl/toolview.go`）：新增 `EventRetry` 消费与 `RenderRetryNotice`——**上一行是完整的上游错误原文（不裁剪、仅清洗控制序列）**，下一行才是 `500ms 后重试（第 1/2 次）`（用户要求重试信息另起一行，避免遮住错误正文）；归 `KindToolStatus`（过程信息），`-p` 纯文本档不输出，`ask` 单发与 REPL 同一实现；提示后心跳以 `» 等待响应` 续上
- **测试**：battlelab `agent/llm_retry_test.go` +11（503→200、用尽、关闭、4xx 不重试、已上屏不重试、`Retry-After` + 等待期取消、responses 两条、`retryDelay` 序列封顶、`retryableErr` 判定表）；本仓 `config/config_test.go` 加 yaml/env/回落三路、`repl/toolview_test.go` 加错误原文完整上屏 + 重试行在下一行 + 心跳恢复 + plain 档不输出 + `RenderRetryNotice` 清洗控制序列
- **真机验收**（`make build` + 假 LLM：前两次 503、第三次成功）：`tanya ask "你好"` 打两行错误原文（`{"error": {...}}` 完整未截断）+ `500ms / 1.0s 后重试（第 1/2 次）`，第三次输出「重试成功。」与状态行（TTFT 1.5s 含重试等待）；REPL 同样两轮提示后心跳续行、回合正常收尾
- **依赖**：battlelab 打 tag `v0.1.1` 并入仓发布，本仓 `require` 升到 `v0.1.1`、撤除开发期的 `replace ../battlelab`
- **验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...`、`make cross`（darwin/windows）零断点（均在发布版依赖上复跑）；battlelab 侧 `go test -race ./agent/` 通过

## 2026-10-22 refactor(agent,tools,ctty): 核心库抽到 `github.com/LaoQi/battlelab`

- **动机**（用户拍板）：tanya 与 ivan 共用同一套 agent 核心，抽取独立 module `battlelab`，两仓都作库依赖，避免双份实现
- **迁出**（工作树文件整体移走，本仓 git 历史保留删除记录）：`agent/`（回合核心）、`tools/`（Standard + `shell`/`image`/`builtin`）、`ctty/`（终端原语）→ `battlelab`，三包在库侧零本仓依赖
- **留在本仓**（表现层与前台）：`repl`/`readline`/`render`/`attach`/`config`/`main`，另新增三个包——`workspace/`（`tanya init` 脚手架，原 `agent/init.go`；目录名取 `agent.Config.LocalDir`）、`notify/`（通知载荷 `Notification` + 外部程序通知，原 `tools/shell/notify.go`；bell/OSC 原语仍在 `ctty`）、`views/shell/`（run_shell 终端视图，原 `tools/shell/view`）、`integration/`（原 `tools/shell/tty_e2e_test.go`，readline × run_shell 真终端用例）
- **库侧去品牌化**（保持本仓行为逐字节不变）：`agent.Config` 新增非 yaml 字段 `LocalDir`（本仓 `config.Default()` 填 `.tanya`，`validate` 要求 `session_mode=local` 时必须非空）；全局说明默认路径由库内硬编码 `~/.config/tanya/AGENTS.md` 改为**无默认**、由 `main` 经 `agent.WithGlobalAgentsPath(config.GlobalAgentsPath())` 注入；`agent.UserAgent*` 常量与 `msgNotify*`/`MsgInit*` 文案随各自归属迁走；`MsgAPIKey`/`MsgShellOverrideFmt` 去掉 `TANYA_*` 环境变量名
- **通知边界**（用户要求：库不提供具体实现）：`Notification` 类型与该通知实现**都不进库**——tanya 的 `notify` 包持有载荷与外部程序通知，`battlelab/tools` 只留工具执行；`tools/shell` 从此不依赖任何 `render/*`
- **构建**：`go.mod` 增 `require github.com/LaoQi/battlelab v0.0.0` + `replace ../battlelab`（开发期本地联调）；`golang.org/x/sys` 随 battlelab 升至 v0.48.0、`go` 指令随依赖要求升至 1.26.0（与 ivan 对齐）
- **测试**：搬走的包连同其测试一起迁入 battlelab（`agent` 保留 `TestMain` 隔离，夹具改中性目录 `.agent`/`tanya/dev` 等）；`agent/init_test.go` 迁 `workspace/init_test.go` 并改用公开 API 断言；`agent/ua_test.go` 的 UA 断言并入 `config/config_test.go`；新增 `integration/doc.go` 让该包在各平台存在（否则 `make cross` 对空包失败）
- **文档**：7 篇随代码迁至 battlelab（`agent-control-tool.md`、`ctty.md`、`shell-tool.md`、`agent-event-seams.md`、`session-archive.md`、`session-handoff.md`、`cache-probe.md`），每篇加归属说明；本仓全部引用改指 `battlelab 的 docs/…`，`docs/design.md`、`docs/multimodal.md`（混合文档）加归属注；`AGENTS.md` 顶部说明/结构块/依赖/文档清单同步，battlelab 侧新增 `docs/extraction.md` 记录边界判据
- **验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross`（darwin/windows）零断点；ivan 侧同步改 import 后 `go build/vet/test ./...` 全绿（ivan 已不再直接依赖 tanya）

## 2026-10-22 attach: 允许裸写 pid（`tanya attach 41234`）

- **动机**（用户要求）：`--pid` 是唯一指定实例的方式，多打一个旗标纯属啰嗦；裸写 pid 更贴近 `kill 41234` 一类习惯
- **改动**（`repl/command.go`）：`ParseAttachArgs` 新增一条分支——**纯数字字段**即 pid，与 `--pid N` 等价；`--pid N` / `--pid=N` 原样保留（既有脚本与文档不受影响）。`0` / `-1` / `12a` 仍走 `无效 pid %q`，非数字非选项（如 `extra`）仍走 `未知参数 %q`
- **重复指定**（用户拍板：报错而非后者覆盖）：新增 `MsgAttachDupPID`（`重复指定 pid %q（只能给一个）`），`1234 5678`、`--pid 1234 5678`、`1234 --pid 5678` 一律报错，避免静默取后者的歧义；`--prune` 与裸 pid 同给沿用既有互斥报错
- **文案**：`MsgAttachUsage` / `MsgAttachBadArg` / `UsageHead` 的 attach 段补位置参数（`[N]`），模式段选项行改「`N` 或 `--pid N` 指定实例」；`repl/attach_args_test.go` 参数表由 17 条增至 30 条（裸 pid、裸 pid + `--force`（前后位）、裸 pid 与 `--list` 同给、三种重复写法、`0` / `-1` / `12a` / `1234x`、`--prune` 与裸 pid）
- **文档**：`README.md`《接管运行中的实例》示例与选项说明、`docs/attach.md` §3 选择、`docs/design.md`《运行模式》同步
- **验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...` 全绿、`make cross` 零断点

## 2026-10-21 agent,docs: `tanya init` 增建 `.tanya/README`——目录可辨识性

- **动机**（事故复盘次要问题）：`.tanya/` 点开头、被 git 忽略、内含只有 `*` 的 `.gitignore`、**无任何说明文件**，与「临时脚手架」外观无法区分——这是 agent 误判用途的直接诱因。报告把它列为低优先级事实记录，本次补上
- **改动**（`agent/init.go`，纯新增一项、零逻辑改动）：`InitWorkspace` 的动作由三项增至四项，在 `.tanya/sessions` 之后、`.tanya/.gitignore` 之前插入 `ensureFile(<cwd>/.tanya/README, MsgInitNoteReadme, readmeFileContent)`。README 内容：由 tanya 创建、用于存放当前项目会话数据、**请勿删除**，并列出 `sessions/`（历史会话）/`archive/`（归档卷）/`run/`（运行实例注册）各存什么，末行提示会话记录删除后无法恢复
- **遵循既有惯例**（无新机制）：走既有的 `ensureFile`——**幂等、既有文件一律不覆盖**（用户可自行改写 README）；顺带修复报告提到的「重建不完整」——事故后缺失的 `.gitignore`，用户重跑 `tanya init` 即可补齐（同一条路径）
- **一处文案修正**（实施中发现）：初版 README 末句断言「本目录由 .tanya/.gitignore 忽略」——实测演练时 `.gitignore` 可能被用户拒绝或非交互跳过，该断言与实际不符，改为「建议以 .tanya/.gitignore（内容 *）忽略，避免进入版本库」
- **性质与边界**：属**预防**（改善可辨识性），**不治抢救能力**——后者已由前两批修正承担（「落盘不做静默重建」暴露问题、`/export` 提供出口）。`global`/`-m global` 下 `.tanya/` 标记照建，README 亦随之存在（会话实际落全局 `data_dir`）
- **测试**：`agent/init_test.go` 新增 2 例（`TestInitReadmeContent` 断言新建动作、内容含 `tanya`/`请勿删除`/三个子目录、且不产生 `README.md`；`TestInitReadmeNotOverwritten` 断言既有 README 保持原样不被改写）；`TestInitWorkspaceFresh` 的条目清单同步加入 `.tanya/README`（`init` 幂等用例已自动覆盖复跑路径）
- **文档**：`docs/design.md`《init 模式》「三项动作」改「四项动作」并补 `.tanya/README` 用途条；`CHANGELOG` 本条
- **验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...`（20 包）全绿、`make cross` 两平台零断点；真机 `tanya init` 首次运行报告 `新建 .tanya/README 目录用途说明（勿删）`、README 内容为预期、二次运行显示 `已有`（幂等）

## 2026-10-21 main,docs: 内置提示词补破坏性操作护栏（`.tanya/` 用途说明 + 操作纪律）

- **动机**（事故复盘诱因）：模型把工作区的 `.tanya/` 误认作「自己先前留下的实验脚手架」，与建实验目录合并成一条命令执行 `Remove-Item -Recurse -Force .tanya`（`-Force` 永久删除 + `-ErrorAction SilentlyContinue` 零反馈）。事故机上全局 `AGENTS.md` 仅 14 字节、项目 `AGENTS.md` 无任何删除防护——**唯一随发行版对全体用户生效的护栏位置就是内置提示词**，故护栏落 `system_prompt.md`
- **改动**（7 行 → 10 行，纯文案、零代码逻辑）：
  - `.tanya/` 用途说明：**陈述事实而非下禁令**——「项目下存在 .tanya/ 时，它是本 agent 在当前项目的历史会话与运行文件：sessions/ 存会话记录、archive/ 存归档卷、run/ 存运行实例注册」。让模型自行推断风险，比直接命令「不许删」更稳；带「当项目下存在」前提，天然自洽于 `global` 模式下 `.tanya/` 不存在的情形（不写 `local`/`global` 模式差异，避免实现细节外泄且对模型无操作价值）
  - 破坏性操作纪律：删除/覆盖/批量改写**单独一步执行**（对应事故里破坏性与建设性写在同一条命令）、动手前说明影响范围、动手后检查回显（对应静默错误标志）
  - 路径用途核查：不确定已存在路径用途时**先查看再动手**，避免不可逆组合（递归删除、强制标志叠加静默错误）
- **为什么不用所有权规则**：首版拟过「只删除自己创建的东西」，**已被否定**——该表述在「agent 确实建过脚手架」的场景下反被绕过，且判定「这文件是不是我建的」本身模糊；改用行为指令（先查看再动手）后不再依赖所有权断言
- **性质与边界**（如实记录）：护栏治**诱因**、不治**损失**，且**不能归零**——提示词对长会话、强用户指令场景的约束力有限，正是本次事故的形态。损失侧已由前两批修正兜住（「落盘不做静默重建」暴露问题、`/export` 提供出口）
- **守护测试**：`main_test.go` 新增 `TestSystemPromptHasDestructiveOpGuard`——断言内置提示词含 `.tanya/`、`sessions/`、`archive/`、`run/`、`破坏性操作`、`单独一步执行`、`先查看再动手` 等关键片段，并反向断言**不含**「只删除自己创建的东西」（防未来编辑误用被否定的表述）；既有 `TestSystemBaseAppendsEnvAfterPrompt`（提示词在最前 + env 段紧随）复核通过
- **文档**：`docs/design.md`《系统提示与缓存友好》补内置提示词内容条（含护栏性质说明与本条内容的守护测试位置）；`README.md`《AGENTS.md 注入》补一行（护栏随发行版下发、不可配、改动需重新编译）
- **验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...`（20 包）全绿、`make cross` 两平台零断点；复核提示词仍以 `\n` 结尾（1208 字节 / 10 行）、env 段紧随其后（`systemBase` 组装顺序未变）

## 2026-10-21 agent,repl: 内存历史导出（`/export`）——会话文件丢失时的抢救出口

- **动机**（事故复盘）：工作区 `.tanya/` 被误删后，进程内存里仍完整持有全部历史，但**没有任何通道能把它取出**——`/history` 只往终端打印（截断即丢、无法读回），`attach` 协议不传历史。数据最终永久丢失的根因之一就是这个缺口
- **导出方法**（`Agent.ExportSession(path) (int, error)`，`agent/agent.go`）：把 `history` + 当前 system 快照写成**与原会话文件同构的 jsonl**，产物可被既有 `/load` 直接读回（闭环）。编码复用新抽出的 `encodeMessages`（与 `sessionStore.append` 同源，避免格式漂移）；**只读内存**——不触碰会话文件、不动 `saved`/`systemSaved`、不进 history；写盘 tmp + rename 原子落定，失败清 `.tmp` 不留半截
- **命令**（`repl`）：新增 `/export <路径>`（`handleExport`），相对路径落在当前工作区、绝对路径原样；无参给用法、多参报错；登记 `slashCommands`（补全可用）与 `helpText`。**未采纳**的通道：`agent_custom` 加 key（与该工具「只写内存、不落盘」的定位冲突）、`tanya dump --pid`（需扩展 attach 协议传历史，破坏「无 wait/无心跳」的极简定位）
- **边界**（已记入 `docs/design.md`《会话》）：只在**进程存活期间**有效（退出即内存消失）；不自动回填原会话文件，导出是独立产物
- **落盘不做静默重建**（`agent/session.go` 的 `append`）：新增 `sessionStore.bound` 标志——**写过 / `/load` / 接管 `adopt` 任一发生**即视为已绑定到既有会话文件，此后每次追加先 `Stat` 探测，文件不存在即返回 `MsgSessionFileGone`（"会话文件已丢失（不再自动重建）: <路径>"），**落盘不再带 `O_CREATE`**；只有全新会话（`/new`/`/fork` 后尚未绑定的首次写入）才允许创建文件。修复的正是复盘里的核心缺口——`O_CREATE` 把"文件被外部删除"伪装成一次成功写入（`err == nil`、无告警、历史不回写）。判据用 `bound` 而非 `saved == 0`：仅含 system 行的会话经 `/load` 后 `saved` 为 0，若据此后判会漏判（实测确认，已单独补用例）。**错误如何暴露**：`append` 的 err 经 `Ask`/`runTurn` 逐层上传，`repl` 侧由 `turn.End` → `failErr` 打错误行，无需新增通道
- **不做**：不做自动恢复（文件丢失即报错停写、不自动重写内存历史——恢复走 `/export` 手动导出，避免与接管态抢写）；不改注册项心跳、不做 attach 一致性校验——均属独立事项
- **测试**：`agent/session_test.go` 9 例（导出 5 例：**往返一致性**（含 `tool_calls`/`tool_call_id`/`Images` 逐字段相等）、空历史仅 system、不触碰会话文件与游标、空路径报错、坏路径不留 `.tmp`；落盘 4 例：文件消失即报错且**不重建**、首次写入仍可创建、`/load` 后文件消失即报错、**仅 system 行的会话载入后文件消失即报错**（`bound` 判据的守卫）；`repl/export_test.go` 6 例（用法/多参/绝对路径/相对路径落工作区/补全与帮助登记/**端到端演练**：删掉整棵 sessions 目录后 `/export` 救回全部历史且产物可读回）
- **验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...`（20 包）全绿、`go test -race ./agent/ ./repl/` 全绿、`make cross` 两平台零断点

## 2026-10-21 attach: 陈旧残渣清理（`tanya attach --prune`）+ `agent_custom` 的 `attach` key / `prune` action

- **动机**：进程被 SIGKILL/崩溃/重启时 `Server.Close()` 没机会跑，run 目录留下 `<pid>.json` + `<pid>.sock`；此前一律「只跳过不删」（`docs/attach.md` §8 明确把 `--prune` 列为不做）。实测两个本地工作区的 run 目录分别积了 3 条与 1 条
- **内核**（`attach/prune.go`，零内部依赖）：`Snapshot(dir)`（列表数据 + 存活探测）、`Prune(dir) (PruneReport, error)`。判定保守优先、宁留不误删——可解析且探测有响应一律保留（含 `busy`、`^Z` 冻结、归档只读）；`entry.Sock` 为空**不据空值判死**，回落探测 `<dir>/<pid>.sock` 与 `$TMPDIR/tanya-run-<pid>/` 候选；`pid` 与文件名不符的 json 按损坏处理；另清孤儿 `.sock`、`*.json.tmp` 残渣、socket 落在临时目录时的空目录（对齐 `Server.Close`）。**竞态缓解**：删除前重读 `.json` 要求 `Sock`/`Started`/`Updated` 与探测时一致，不一致即跳过（pid 复用 + 微秒级窗口），不做 pid 复用比对、不做文件锁
- **CLI**：`tanya attach --prune`，与 `--list`/`--pid`/`--force` **互斥**（`MsgAttachPruneConflict`），`-n` 沿用既有拒绝；`--prune` 走与 `--list` 同一条提前返回路径（不接管）。`main` 侧渲染收口为 `attachListText`/`attachPruneText` 两个纯函数，`--list` 改为经前者输出（逐字节不变），`attachRow` 类型删除（改用 `attach.Row`）
- **工具**：`agent_custom` 新增 `attach` key（`get` 列运行实例，含陈旧标记）与 `prune` action（只接受 `key=attach`；带非空 `value`、用于其他 key 均明确报错）。`agent` 侧**零 attach 依赖**（`go list -deps ./agent` 仍只剩自身）——能力经窄接口 `AttachOps{List,Prune}` + `agent.WithAttachOps` 注入，`main` 适配器用闭包活取 `Agent.RunDir()`（`/switch` 后跟随），未注入/`-n` 报「attach 发现域不可用」。enum **静态**（`agentParams()` 保持纯函数、§7 golden 唯一来源），状态用文本表达
- **文本同源**：CLI 与工具共用 `attach.Snapshot`/`attach.Prune` 与同一份渲染函数，无第二套格式（用例 `TestAttachOpsListAndPruneShareText` 对拍）
- **测试**：`attach/prune_test.go` 8 例（陈旧成对删除、存活保留、空 Sock 回落、孤儿 sock 两向、坏 json 两向、tmp 残渣、目录不存在与幂等、Snapshot 存活判定）；`attach/prune_internal_test.go` 3 例（**探测后被重写即跳过**（经内部 `afterProbe` 钩子注入）、临时 socket 目录一并删除、`unchanged` 检测）；`agent/control_attach_test.go` 8 例（get 透传、未注入报错、prune 正常、非 attach key 拒绝且不改状态、带 value 拒绝且不执行、错误透传、未知 action 含 prune、`WithAttachOps` 采纳）；`main_test.go` 补 `TestRunAttachPrune`/`TestAttachOpsListAndPruneShareText`（含 `-n` 报错路径，`staleEntry` 提升为包级助手）；`repl/attach_args_test.go` 补 `--prune` 解析与三种互斥。golden 全串同步（`agent/control_test.go`、`docs/agent-control-tool.md` §7）
- **文档**：`docs/attach.md` 新增 §11（入口、判定表、竞态缓解、输出、明确不做）并从 §8 移除「陈旧项自动清理」；`docs/agent-control-tool.md` §5/§6/§8/§9/§10/§14/§15 + 新增 §19（含「`prune` 是唯一磁盘副作用」的边界说明）；`AGENTS.md` 接管条与 `agent_custom` 条；`README.md` attach 小节与工具表
- **验收**：`gofmt -l` 干净、`go build/vet ./...`、`go test ./...`（20 包）全绿、`go test -race ./attach/ ./agent/ ./repl/ .` 全绿、`make cross` 两平台零断点、`tanya config | diff - config.example.yaml` 为空；真机 `./tanya attach --list` → `--prune` 清掉 3 条陈旧（含标题/sock 路径逐项报告）、保留本进程自身那条，再跑一次输出「（无陈旧记录）」、退出码 0；`--prune --list` 报互斥、退出码 1；`attachOps` 的 `List`/`Prune` 文本与 CLI 逐字节同源（临时探针用例复核后删除）

## 2026-10-21 docs: 更正「开发期改动 → prompt cache 代价」的错误记录

- **问题**（用户指出）：记录里多处把**开发期**改动（改工具描述/加 key/升级二进制）与 prompt cache 代价挂钩，写成「打掉一次 prompt cache」「属一次性预热成本」「改模型侧文案按台阶估代价」这类表述。这是对运行时与开发过程的混淆——开发期改动对任何运行中的进程都没有影响；用户换用新版本后，即便继续处理旧会话，也最多多一次提交（首轮 miss）随即重新命中，对缓存无实质影响。该认知还被记录反复强化，成为「不为字节不变牺牲功能」之外的另一条隐形约束
- **修正**（7 处，纯文档）：
  - `docs/agent-control-tool.md` §18.5 由「代价：加值/改文案会打掉一次 prompt cache，属一次性预热成本」改为「**无缓存代价**：改 enum/描述属版本更替，不构成对加 key / 改文案的约束」——原文还与同文档 §4「缓存不参与形态选择」的撤回**自相矛盾**，一并纠正
  - `docs/design.md`《系统提示与缓存友好》删「改模型侧文案时按台阶估代价、尽量把易变内容放靠后」，改为「开发期改动不在缓存不变性的讨论范围内；台阶只用于评估运行期易变输入」
  - `docs/cache-probe.md` 开篇补适用范围声明：台阶的全部适用对象是**运行期**，开发期改代码/改文案/升级二进制属版本更替、无实质代价、不作为设计取舍依据
  - `AGENTS.md` 缓存条补「开发期改动不在此列……不得作为设计取舍依据」
  - 另三处措辞纠正（均属把改造验收口径误写成运行期依赖）：`docs/shell-tool.md` 工具清单不变量的「prompt cache 依赖」→ 改造验收口径；`docs/session-archive.md`「prompt cache 红线在归档路径上的延续」→ 内容保真要求；`docs/design.md`《工具》「顺序即 tools 段顺序（prompt cache 依赖）」→ 运行期稳定可保住前缀缓存；`docs/multimodal.md` P0 判据「缓存不变性」→ 行为等价性
- **未改动**（复核确认正确）：`docs/design.md` §551「system 任何字节变化击穿其后前缀」、`docs/cache-probe.md` 台阶数据与《env 段的动态源》——讨论对象都是**运行期**请求内容变化（env 段曾每轮重探），结论成立
- **验收**：`go test ./agent/ -run TestAgentToolParamsDocInSync`（§7 golden 守卫）通过；`git diff --stat` 7 文件、纯文档，无代码影响

## 2026-10-21 readline: 常驻读者测试补平台标签——darwin/windows 测试构建不再断

- **问题**（用户报告）：上一批「常驻读者读路径改 poll 前置」新增的 `readline/reader_tamper_test.go` 未打平台标签，windows 上构建失败（`ctty.Termios has no field or method Iflag`、`unix.ICRNL` 等未定义——windows 的 `ctty.Termios` 是空结构体），darwin 上同样断（`undefined: newTestPTYPair`——该助手在 `readline/lease_posix_test.go`，而那个文件带 `//go:build linux`，用了 darwin 没有的 `/dev/ptmx` + `TIOCSPTLCK`）。全仓逐包 `go test -c` 复核：**只有 `readline` 一个包断**，同批新增的 `readline/reader_join_guard_test.go`（fake device）两平台均可编译、不动
- **根因**：验收口径有洞——上一版记的「darwin/windows 交叉构建通过」只跑了 `go build ./...`，**不含测试文件**，所以漏 tag 的用例拦不住
- **改法**：`readline/reader_tamper_test.go` 加 `//go:build linux`（该用例是「真 pty + 篡改 termios」，依赖 linux-only 的 pty 助手与 linux 的 termios 字段，与既有 `device_posix_pty_test.go`、`lease_posix_test.go` 口径一致）。`newTestPTYPair` 归属不动——darwin 要跑此用例需另写 darwin pty 助手（`posix_openpt`/`grantpt`），本机无法验证，留作后续独立事项
- **补防线**：`Makefile` 新增 `cross` 目标（`darwin`/`windows` 两平台 `go vet ./...` + 逐包 `go test -c -o /dev/null`，仅编译不运行），`AGENTS.md`《构建与测试》补 `make cross` 一行与「平台标签」条：平台相关的实现与测试一律显式打 tag，别依赖本机是 linux
- **验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test -count=1 ./...` 全绿（20 包）、`go test -race -count=1 ./readline/ ./repl/ ./tools/shell/` 全绿、`make cross` 两平台零断点、`TestReader*` 三例本机（linux）原样通过（0.30s / 1.10s / 1.50s，行为未变）

## 2026-10-21 readline: 常驻读者读路径改为 poll 前置——子进程改坏终端 termios 不再拖死整个回合

- **事故**：ivan 工作区的 tanya 实例在 `git commit` 超时被杀后永久卡死（`state=busy` 2h20m、心跳停在「执行中」、`^C` 无效）。栈证据：agent 卡在 `LendStdin → beginLend → parkReader → joinReader` 的 `<-r.done`（142 分钟），常驻读者卡在 `posixTTY.readChunk → unix.Read` 的阻塞读（143 分钟）。根因是**共享控制终端的 termios 被外部程序改回行缓冲**（`git commit` 触发的 gpg/pinentry 经 `/dev/tty` 改 termios，且不在超时被杀的进程组内），读者的下一次 `read` 永久阻塞；`joinReader` 无超时地等它，于是一整个回合死等。实测确认：**已阻塞的 `read` 不会因 termios 被改回 raw 而醒来**（只有数据到达或 fd 关闭），所以单加超时救不了，必须让读路径不进入无限阻塞
- **A 读路径 poll 前置**（`readline/device_posix.go`）：`readChunk` 改为先 `unix.Poll(fd, 100ms)` 等 `POLLIN` 再 `read`——poll 超时返回 `(0,nil)`（上层照旧 `errIdle`，与旧 `VMIN=0/VTIME=1` 的 100ms 语义等价）、`POLLHUP/POLLERR/POLLNVAL` 无 `POLLIN` 返回 `EIO`（保持挂断归一 `io.EOF` 的既有契约）、`EINTR` 重试、`EAGAIN/EWOULDBLOCK` 归一为空读。读者不再依赖 termios 状态，`parkReader` 最多 100ms 返回
- **B 借出等待有界**（`readline/console.go`）：`joinReader` 的 `<-r.done` 加 1s 上限（`readerJoinTimeout`），超时置 `broken` 且**不 `Restore`**（读者可能仍在读，复原会打乱下一次模式基线），把任何未知阻塞降为有界等待
- **C 模式自愈**（`posixTTY.ReassertReader` + 可选接口 `backgroundReasserter`）：读者每 10 个空闲周期（约 1s）核对 `VMIN/VTIME/ICANON/ECHO`，被外部改坏则用 `SetTermios`（**不 flush**，免得吞掉用户正在输入的多字节序列）重设回读者形态；**有意不改 `t.saved`**（退出复原基线不变）；借出期不重设（终端归子进程）。没有 C 时 A 只保证「不卡」，但按键会被行缓冲吞掉
- **测试**：新增 `readline/reader_tamper_test.go`（真 pty：篡改 termios 后 `LendStdin` 仍在 600ms 内返回且不靠 B 兜底、篡改后 ≤1s 自愈为读者形态且 `saved` 基线不被污染、借出期不重设）与 `readline/reader_join_guard_test.go`（fake device 永久阻塞读取时 `LendStdin` 有界返回、置 `broken`、不复原）；两处变异复验（退回阻塞 `read` → 篡改用例红；去掉 join 超时 → 兜底用例红）
- **端到端复现**：脚本在真 pty 里跑新二进制，工具返回后把该 pty 改成行缓冲——对照二进制（旧 `readChunk`）第二个工具调用不再返回（心跳停在 0s，与事故形态一致），修复版三次连跑均自愈并完成第二个工具
- 文档：`AGENTS.md` 终端持有者条、`docs/terminal-console.md` S8 落地记录补三条；验收：`gofmt` 干净、`build/vet`、`go test ./...` 与 `-race ./readline/ ./repl/ ./tools/shell/` 全绿、darwin/windows 交叉构建（**口径更正：当时只跑了 `go build ./...`、不含测试文件，漏掉 `reader_tamper_test.go` 的缺平台标签，见上一条**）、`render_audit.py` 17 PASS / 0 FAIL

## 2026-10-21 agent: 全局说明（AGENTS.md）路径可注入，主机侧可隔离

- 新增 `agent.WithGlobalAgentsPath(path string) Option`：指定 system prompt 末尾"全局说明"段读取的文件；`""`（空串）表示**不读**全局说明。不指定时行为不变，仍读 `~/.config/tanya/AGENTS.md`（供 ivan 之类的宿主读自己的配置目录，避免串用 tanya 的全局说明）
- 标题改为按**实际路径**显示：home 目录下缩写为 `~/…`（如 `# 全局说明（~/.config/ivan/AGENTS.md）`）、其余原样输出；`newPromptBuilder` 增加 `home` 参数（内部用，`promptBuilder` 增 `home` 字段与 `globalLabel()`），`Agent` 增 `globalAgents` 字段，`loadWorkspace` 重建 prompt 时沿用注入值
- 空路径时**跳过读取**（不再依赖 `os.ReadFile("")` 返回错误来兜底）；项目说明（`<工作区>/AGENTS.md`）逻辑未改动
- 测试：`TestPromptBuilderCustomGlobalPath`（自定义路径标题 `~/.config/ivan/AGENTS.md`、home 外路径原样显示、空路径不读全局）、`TestWithGlobalAgentsPathIsolation`（注入生效、`""` 禁用、缺省仍为 tanya 路径）；既有 5 处 `newPromptBuilder` 调用点补 `home` 参数
- 文档：无行为变化项不在 `docs/` 展开；调用方口径见 ivan `docs/plan.md` D10
- 验收：`gofmt -l` 干净、`go vet ./agent/`、`go test ./agent/` 与 `-race` 全绿

## 2026-10-16 repl: /history 负数改为逐条完整渲染（用户要求：0 与负数都走完整渲染，不再只给摘要）

- `/history -n` 由「最近 n 条的一行摘要列表」改为**最近 n 条逐条完整渲染**：复用 `printHistoryFull`（消息头 `#N 角色` 按标题渲染并按角色着色 + assistant 正文走 markdown 管线 + user/tool 正文清洗后原样 + `→ 工具 参数` 行），条目之间空一行，与 `all` 同形；序号仍是绝对序号，`n` 超过总条数按全部处理、不报错
- **头行保留**（用户拍板）：片段短于总条数时先打 `共 X 条消息（仅显示最近 N 条）`；`-n` 覆盖全部时退化为 `共 X 条消息`
- `/history 0` **不变**（`/history <总数>` 的简写，最后一条全文，本就是完整渲染）；无参 `/history` 不变（`共 N 条消息` + 一行摘要列表）
- 代码：新增 `REPL.printHistoryFullRange(msgs, start, head)`（`all` 与负数共用，`all` 传空 head → 输出与改动前逐字节一致）与头行文案 `historyTotalHead(shown, total)`；`printHistoryList` 收窄为 `printHistoryList(msgs)`（只服务无参路径，不再带 `start/total` 与尾标注分支）
- 文案：`/help` 与 `README.md` 命令表的 `-n = 最近 n 条列表` → `-n = 最近 n 条全文`；`completer.historyArgs` 注释同步（候选集不变：`all`、`0`、`-1`…`-N`）
- 测试：`repl/history_test.go` 三例改写 + 一例新增——`TestShowHistoryNegativeFullRender`（`-2`：头行标注 + `#4`/`#5` 完整渲染 + 时间顺序 + 不出现第 1 条 + 不出现一行摘要形态）、`TestShowHistoryNegativeRendersToolMessage`（新增：`-2` 下助手工具调用消息渲染 `[调用 run_shell]` + `→ run_shell {"command":"ls"}`，tool 消息渲染 `#3 run_shell` + 正文）、`TestShowHistoryNegativeBeyondTotal`（`-99`：头行不带尾标注、三条全部完整渲染）、`TestShowHistoryNegativeOne`（`-1`：头行 + `#4 assistant` + 正文，不出第 1 条）
- 文档：`docs/design.md` `/history` 条（负数语义、`printHistoryFullRange`/`historyTotalHead`/`printHistoryList` 分工）
- 验收：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿

## 2026-10-15 repl: /history 负数取最近若干条 + 0 取最后一条 + 参数补全

- `/history -n` 输出**最近 n 条的列表**（沿用既有一行一条的截断形态，序号仍是绝对序号，便于接着 `/history <n>` 看全文）；`n` 超过总条数按全部处理、不报错，头行标注 `共 X 条消息（仅显示最近 N 条）`
- `/history 0` 直接拉取**最后一条**全文（即 `/history <总数>` 的简写）；非法序号文案随之更新为 `序号无效（1-N、-1~-N、0 或 all）`
- `/history ` 参数补全：候选 `all`、`0` 与 `-1`…`-N`（`N = min(历史条数, 20)`），ghost 与 Tab 菜单同链路；正数不做候选（大会话里以数字开头的候选没有信息量）
- 列表形态与头行收敛到 `REPL.printHistoryList(msgs, start, total)`，无参路径同函数（`start 0` + 全片段），行为不变
- 测试：`repl/history_test.go` +4（负数截尾含绝对序号与头行标注、越界退化全部且无错误行、`0` 取最后一条全文、`abc`/`4`/`1.5` 报序号无效）、`repl/completer_test.go` +5（候选全表、`-` 前缀、上限 20 与正数无候选、未接线不 panic、ghost）
- 文档：`README.md` 命令表、`docs/design.md` `/history` 条、`/help` 文案

## 2026-10-15 repl,attach: force 接管直连取消 + 客户端限时 15s——回合卡死不再无限等

- force 不再绕事件注入：REPL 登记当前回合的 cancel（`runPrompt` 派生 ctx），`Takeover` 直连调用；无活跃回合的擦肩窗口回落注入 EventTakeover 唤醒主循环
- 客户端 `Takeover(force)` 读限时 `attach.ForceWaitTimeout`=15s，超时报「目标未响应中断（回合可能已卡死）」并关连接（对端走既有 peer-gone 回滚）；非 force 保持排队无超时
- `drainTakeover` 移除已无注入来源的 force 中断清理

## 2026-10-15 tools/shell: 看门狗防 D 状态子进程拖死回合——cmd.Wait 有界等待

- `Cmd.Wait()` 首行即 `Process.Wait()`，子进程不可中断（D state）时永久阻塞且对 ctx 取消免疫，`^C`/`attach --force`/SIGTERM 全部失效（昨晚事故根因路径）
- 普通/交互两路径换 `waitBounded`：runCtx 结束后宽限 5s，仍未收割即放弃——`TimedOut` + 明确文案，回合继续；代价为泄漏一个等待 goroutine、输出截断
- `streamCapture` 加互斥：放弃后的输出快照与残留拷贝协程无数据竞争

## 2026-10-15 agent: LLM 流式空闲超时 60s——网络侧悬挂不再无限等

- `streamSSE`（chat/responses 共用）以 TeeReader 喂狗：任何字节到达即重置计时，60s 无数据取消并返回空闲超时错误
- 与用户中断严格区分：空闲超时走错误事实行（模型可自然重试），中断仍走 `[中断]` 分支
- `http.Client` 不设整体超时（长回复合法），仅卡空闲

## 2026-10-15 agent: 工具往返增量落盘——长回合不再整轮积压在内存

- `runTurn` 每轮工具结果（含图像聚合行）append 进 history 后立即 `save()`，`-9`/崩溃时最多丢当前这一轮
- 会话文件字节布局不变（同样的行提前写），中断/报错回滚与游标（`store.saved`）无矛盾：`kept=false` 仅在零产出时发生，彼时也未落盘

# Changelog

tanya 变更记录。新条目加在最上方的日期分节内（没有当天分节就新建一个）；本文件记变更，AGENTS.md 只保留现行约束。

## 2026-10-13
- feat(agent,repl,docs): **`next_session` 支持变更工作区**（用户要求：允许交接会话时切换工作区，从而在不同项目之间平衡地往来协作）。工具签名扩为 `next_session{summary, continue?, workspace?}`：`workspace` 取绝对路径 / `~` / 相对当前工作区，把**新会话直接开到另一个项目目录**——新会话落点、首行 system 快照、`run_shell`/`read_image` 默认目录、`@路径` 基准、attach 注册目录全部跟着走（工具侧零改动：`tools.Options.Workspace` 与 `repl.cwdBase` 本就是活闭包）。**校验分两处**（用户拍板）：`RequestHandoff` 期即 `resolveWorkspace` 校验，非法/非目录直接回工具错误文本 `交接目标工作区不存在或不是目录: <输入>` 且**不置 pending**（模型在同一回合内可改主意或重试）；`applyHandoff` 期再解析一次以防回合执行期间目录被删。**解析后等于当前工作区 = 视为未指定**（不报错、不切换，工具结果与事实行均不带工作区后缀——用户口述「是否变更都不重要」）。**`applyHandoff` 重排**（跨工作区路径）：先快照旧会话（`OldID/OldFile/OldStats/OldMsgs` + 新字段 `OldWorkspace`，切换会 reset 这些）→ 带 `workspace` 时 `loadWorkspace(目标)`（换装 prompt/store/tools/client + `NewSession`）→ `nextID()` + `rotateTo(newID)` → 旧 history 追加移交事实行 → `history=[intro]` → `prompt.reset()` + `stats.reset()` → `save()`。**旧会话的事实行改用切换前保留的旧 `*sessionStore` 指针写**（`oldStore.append(append(oldHistory, notice), "")`）——切完 `a.store` 已指向新工作区，走 `a.save()` 会把事实行写进新会话；`disabled/frozen/held` 守卫与主路径同一份 `append` 代码，不新增裸文件写路径。**跨工作区文案**：`[会话已移交至 <新 id>（工作区 <目标>）]`、`[会话交接] 上一个会话（<旧 id>）移交的进度摘要（工作区已切换: <旧> → <新>）：…`（未切换时两者保持原文）、工具结果 `…（摘要 N 行，工作区切至 <目标>）`、`Handoff` 结构新增 `OldWorkspace/Workspace/Failed/Err`。**目标不可用 ⇒ 整次交接作废**（用户拍板，b2）：「直接错误，不应当在错误的工作区执行未知操作而导致更严重风险」——不切工作区、不 rotate、不产生新会话、不写移交事实行，`applyHandoff` 只追加一行 `[会话交接未成立：<原因>；本会话继续，工作区仍为 <路径>]`（既进 history 也进文件，后续回合与模型据此得知交接没成、自己仍在原工作区），REPL 打 `错误: 工作区切换失败（…），本次交接未成立；当前会话继续（工作区仍为 <路径>）` 后**不重置会话计时、不续跑**（命令路径带参也不执行该参数）、回到提示符等输入。**REPL**：`afterTurn` 在 `h.Failed` 时走错误分支（`failText`，且已消费 `nextPending/nextInput`，命令路径不会再补一句 `未生成交接摘要`）；成功路径按 `h.Workspace != h.OldWorkspace` 追加一行 `工作区已切换: <旧> → <新>` 并 `rebindAttach()`（run 目录与 sessions 同 base，否则新工作区里 `tanya attach --list` 看不到本实例、旧 run 项成僵尸）。**范围（用户拍板）**：`/next` 命令**不加**工作区参数（跨项目时用户在对话里说清目标、由模型自己传参）、`/switch` 语义不变、`system_prompt.md` 不改（能力写在工具描述里）、零新配置键（`tanya config | diff - config.example.yaml` 为空）。**测试**：`agent/handoff_test.go` +5（切换后新会话落目标工作区目录、首行 system 取目标 AGENTS.md 且不含旧工作区标记、intro 标注两侧工作区、旧文件条数 `OldMsgs+2` 与末行含工作区的事实行、工具结果提示切至目标；同目录三种写法（绝对/尾斜杠/`.`）均不切换且事实行不带后缀；非法目标以工具错误拒绝且不置 pending、空白 `workspace` 视为未指定；`loadWorkspace` 失败（`<目标>/.tanya/sessions` 是文件）与目标目录消失两条失败路径的整次作废断言——工作区/会话 id 不变、无移交事实行、未成立事实行落盘、作废后可重新交接；`-n` 下切换只动内存、不建目录）；`repl/handoff_test.go` +4（模型带 `workspace` 的真流程：收尾块工作区行、会话落点、续跑轮里用与 `run_shell` 同口径的活闭包探针确认看到新工作区；`rm_dir` 桩制造 TOCTOU → 交接作废、请求数停在第 3 次、`started` 未重置、落盘无移交事实行；`/next <指令>` 在同一情境下不执行指令且状态清理干净；attach 重绑——新工作区有注册项且指向新会话、旧 run 目录清空）。**变异复验**（改完即还原）：忽略 `loadWorkspace` 错误、「切换后改用 `a.save()` 写事实行」、去掉 `rebindAttach`、失败时照常交接——各自都有用例变红（首条最初存活的变异促成了 `TestHandoffWorkspaceLoadFailureAborts` 的补测）。**真机 pty 验收**（`make build` + 假 LLM，两条路径）：① 交接成功——工具块显示 `workspace: /tmp/wsmoke/ws-b`，收尾块 `已移交新会话 <新 id>（交接 1 行）` + `工作区已切换: /tmp/wsmoke/ws-a → /tmp/wsmoke/ws-b`，提示符工作区段随之切换，续跑轮 `run_shell pwd && cat AGENTS.md` 输出 `/tmp/wsmoke/ws-b` + 目标项目标记（证明默认 cwd 跟随），旧会话末行 `[会话已移交至 <新 id>（工作区 /tmp/wsmoke/ws-b）]`，新会话首行 system 含 B 标记、不含 A 标记；② 交接作废——模型在回合中用真 `run_shell` 删掉目标目录后再收尾，`请求数=3`（未续跑）、终端打 `错误: 工作区切换失败（交接目标工作区不存在或不是目录: /tmp/wsmoke/ws-c），本次交接未成立；当前会话继续（工作区仍为 /tmp/wsmoke/ws-a）`，会话未轮转、落盘无移交事实行、只留 `[会话交接未成立：…]` 一行（顺带修掉首版文案里嵌套的 `错误: …（error: …）` 双层前缀）。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test -count=1 ./...` 全绿、`go test -race ./agent/ ./repl/` 通过。**文档**：`docs/design.md`（《next_session》补参数与应用顺序、新增《跨工作区交接》小节，《会话交接》补跨工作区条与边界）、`docs/session-handoff.md`（新增 §13 工作区移交）、`AGENTS.md`（会话交接条补 `workspace` 与作废语义）、`README.md`（特性条、工具表、会话交接小节）。

- chore(docs): AGENTS.md 按传统规则精简（行为细节收敛到 docs、只留硬不变量；21161 → 16723 字节，-21%）。10 条超长条目瘦身，删的全是 docs 已承接的行为细节：终端持有者条删锚点跟随完整时序与读循环机制细节（留 `ErrNoLend` 不回退、锚点跟随口径、`^C` 归属、读循环归 Console，细节在 `docs/terminal-console.md`/`cursor-anchor-follow.md`）；接管条删注册项字段级枚举与挂起摘除细则、注入回环实现（留发现域、协议骨架、无 kill、三步顺序、回滚、续写同一文件、可选接口不回退，细节在 `docs/attach.md`）；多模态条删 `@` 解析算法逐条细则、region/EXIF/重编码细节、文案与估算规则（留只做存在性检查、文本保留 `@` 原样、解析失败静默、图像唯一通道 `read_image`、tool 后聚合一条 user 图像消息、内联 base64，细节在 `docs/multimodal.md`）；会话交接删 `TakeHandoff` 拉取细节；配置分层删项数计数与 Validate 细则（留键名不变红线、`agent` 无加载机制、`api_key` 豁免）；回合渲染删 `inDone`/ack 握手/`Rewind` 机制名；REPL 分发删 `/switch` 成功路径的收尾块细节（留失败不动）；输出清洗删管线点位；宽度删实现点位；通知删触发源消费清单与命令构造细节（留尽力而为、单点成品化、`ask` 不参与）。粗体不变量 52 处全保留、12 个 docs 引用全保留，纯文档改动无代码影响。

- test(attach,repl,agent,main): **attach 测试用例全量评估后的修复与补强**（评估 14 项：13 项核实属实修复/补测、1 项为历史提交信息笔误不动；每项独立验证后全量回归）。**修复的既有测试缺陷 4 处**：① `attach/TestPeerGoneCancels` 裸 `time.Sleep(50ms)` 等服务端进入 handler 再关客户端——慢 CI/-race 下握手+请求送达超窗则服务端在握手期即 return、handler 不被调，`waitFor` 1s 后必挂；fakeHandler 增 `entered` 信号（`sync.Once` 关闭、nil 安全），用例改等信号再 `Close`。② `repl/TestAttachRegistersEntry` 的 `strings.HasPrefix(filepath.Base(e.Path), "")` 恒真死断言 → 改为 `e.Path == attach.EntryPath(dir, os.Getpid())` 精确断言。③ `repl/TestTakeoverForceCancelDrainsStaleInterrupt` 后半段对同一 agent 建第二个 REPL——同 pid 同 run 目录，r2 重绑会 unlink r 的 socket，全靠 Cleanup LIFO + Close 幂等才不互毁（真实世界不存在同 pid 双实例）；后半段改用独立 agent（独立 run 目录）。④ 同用例暴露**原测试既有竞态**：`dropGone` 先置 `takeH=nil` 再 `drainTakeover`，而断言在 `waitFor(!pending)` 后立即读 `drainedKinds`（只在确实移除事件时记录），drain 未跑完即断言会偶发失败（0.01s 快败、复跑即绿）；断言改为 waitFor 直到 `drainedKinds == [EventInterrupt]`，修后 `TestTakeover*` 15 轮 -race 零失败。**改名/防御 2 处**：`attach/TestStaleEntrySkips` → `TestStaleEntryNotAlive`（名实相符——真「跳过不删」在 `main.runAttach`，由新增 main 测试覆盖）；`repl/TestTakeoverAppendNoticeFailureFailsHandover` 补 `ctty.IsRoot()` skip（root 下 chmod 不拦写入会假绿）。**补测缺口 7 处（新增 18 例）**：`attach` +4——`TestNonTakeoverFrameCloses`（握手后非 takeover 帧 → 关连接）、`TestOpenRejectsBadPeerHello`（假服务端回坏魔数/坏版本 → `MsgBadMagic`/`MsgBadVersion`，客户端侧回包校验此前零覆盖）、`TestListenLongPathFallsBackToTmp`（>100B 退 `tanya-run-<pid>`、权限 0600、退路径 socket 可用、`Close` 清理临时目录——endpoint 回退分支与 server 的 tmpDir 清理此前零覆盖）、`TestClientStateRereadsEntry`（重读到 busy；无 Path 报 `os.ErrNotExist`）；`attach.waitFor` 轮询 10ms→5ms 与 repl 统一。`repl` +1——`TestRebindAttachKeepsServiceUsable`（未注册时 rebind 无操作、重绑后注册项在且 busy 接管走通）。`agent` +1——`TestAdoptSessionRejectsBadFile`：原拟断言「坏 JSON 报错」，核实发现 `tolerantDecodeErr` **有意**容忍坏尾行（防崩溃半写），改为锁死「残缺尾行宽容跳过 + 保留坏行前有效消息 + 文件不存在报错 + 失败不改写当前会话」契约。`main` +1（9 子例）——`TestRunAttachSelection` 填 `runAttach` 发现/选择/校验的零覆盖：无实例报错、空目录 list、list 标记陈旧且不触发接管、多实例报错并列候选（绝不自动选）、`--pid` 精确命中且只接管目标、`--pid` 指向陈旧项报错且**不删**其注册文件、`--pid` 不存在报错、协议不一致拒绝、`file` 为空拒绝（复用 `capturePrinter`，假 pid 真 `attach.Serve`）。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test -count=1 ./...` 全绿、`go test -race -count=1 ./...` 全绿（0 失败包）、`GOOS=windows go build/vet ./...` 与 `GOOS=darwin go build ./...` 通过。

- fix(attach,repl,readline,main,docs): **attach 全量 review 修复**（7 项核实、6 项修复、2 项核实后留档不改；每项独立验证 + 回归）。① `attach/server.go` 删死字段 `conns`（声明并初始化后从未读写，`Close` 的「在途连接自行退出」语义不依赖它）。② `main.attachRefused` 补 `bad-request` 映射（「对方输入设备不支持接管注入」——这是服务端唯一会发而无中文映射的码；顺带补本轮新增的 `io-error`）。③ 等待进度 ticker 原只在**发现时**目标已 busy 才武装（`target.State == busy && !force`），目标受理后才变忙 → B 静默等待无进度行；改为非 force 一律武装（`attachWaitRefresh` 由 const 改 var 便于测试缩短），tick 侧重读注册项并判 `state == busy` 才刷「目标仍在执行中（已 N）」（`main_test.go` 的 `TestTakeOverLateBusyRefreshesProgress`：假 Handler 受理时把注册项翻成 busy，20ms 周期下断言进度行出现且接管成功、发现时无首行等待提示）。④ 归档确认行收到 `ErrTakeover` 原被当普通取消、先打「已取消，未归档」再交接；`archiveFlow` 现对 `ErrTakeover` 静默中止（交接横幅由主循环随后打出），`^C`/EOF 仍走取消提示（`TestArchiveConfirmTakeoverSilent` 双分支）。⑤ **force 接管回滚后残留注入中断**：busy+force 经 `Poster.Post(EventInterrupt)` 入队 + dispatch，取消/回滚后队列里那份没人消费，下一个 prompt 被空中断一次（100ms 回环窗口内可能吃掉首字符）；readline 新增可选接口 `Drainer{DrainInjected(kind)}`（`consoleImpl` 按 kind 过滤注入队列，线程安全、可从 serve goroutine 调），`repl` 在挂起摘除（`dropGone`、受理前丢陈旧）与三条回滚路径统一清理（EventTakeover 恒清、EventInterrupt 仅 force），fakeTerm 同步实现并只在确实移除时记录（`TestTakeoverForceCancelDrainsStaleInterrupt` 含非 force 对照、`readline/post_test.go` 2 例钉住「只清指定 kind / 空队列无害」）。⑥ **事实行写不进仍继续交接**：原 `AppendNotice` 失败只 `failErr` 便 Freeze+应答 ok，B 接到无事实行会话且 A 停写；现失败 → 应答新码 `io-error`（`attach.CodeIOError`）→ 回滚（解冻、补 `[接管未成立]`、提示、刷新注册项）→ 继续运行，`takeoverResult()` 仍在**落盘成功后**求值（首版把求值挪到 AppendNotice 之前导致 `Messages` 少事实行、空会话 `File` 为空，被 `TestTakeoverIdleHandsOverAndExits` 当场拦下后修正）；成功判据由 `outcome err` 收紧为 `err != nil || !res.OK`；三条回滚路径收敛到 `rollbackTakeover`（统一补 `refreshState`，原 gone 分支漏刷）。⑦ `shortDur` 钳负（跨进程 wall clock 折算理论上可出负时长）。**留档不改**：`Alive` 即拨即断占 listener backlog 一格（Linux 128 深、探测即断，无害）；临时目录 fallback `tanya-run-<pid>` 跨用户 pid 撞名（MkdirAll 成功但 Listen 失败 → attach 禁用并提示，降级安全）。**测试**：新增 8 例（readline 2、repl 3、main 3），既有 attach 相关 22 例全部原样通过。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 全绿、`go test -race ./repl/ ./attach/ ./readline/ ./agent/` 通过、`GOOS=windows go build/vet ./...` 与 `GOOS=darwin go build ./...` 通过。**文档**：`docs/attach.md`（§4 码表与等待措辞、§5 io-error 分支与注入清理、§7 边界两行、§10 验收补记）、`AGENTS.md`（接管条补 `Drainer` 与 `io-error`）。

- fix(main,docs): **接管等待进度行的间隔不再 5/6s 摇摆**（用户报告：等待接管时「目标仍在执行中（已 …）」两行之间有时 5s、有时 6s）。**根因**（`main.takeOver` 的等待循环）：`time.NewTicker(time.Second)` 的 1s tick 网格 + `time.Since(last) < 5*time.Second` 门限，门限**恰好等于 5 个 tick**；而 `last` 是在 tick **之后**（`c.State()` 读 run 文件 + `st.Print` 之后）才赋值，比 tick 时刻晚 δ（数十 µs），于是第 5 个 tick 到达时 `time.Since(last) = 5s − δ`，差一丝没过门限 → 打印落到第 6 个 tick，间隔 6.000s；tick 抖动一旦超过 δ，该次就恰好过关 → 5s。**机制复刻**（同循环独立跑，δ 模拟 `State`+`Print` 开销）：δ=0 → `5.001/6.000/5.000/6.000/6.000`、δ=30µs → `5.001/6.000/5.999`、δ=200µs → 恒 6.000——5 与 6 由亚毫秒抖动掷硬币，与报告一致。**真机对照复验**（`make build` + 假 LLM 挂住使 A 停在 busy，B 在真 pty 里 `tanya attach`，逐行记到达时刻）：改动前 `5.009/11.009/17.009/23.009`（间隔恒 6.000s），改动后 `5.010/10.012/15.012/20.012`（间隔 5.002/5.000/5.000）。**改动**（`main.go`）：删掉「1s tick + 5s 门限」双层结构，改为**周期即刷新区间的单层 ticker**——新增 `attachWaitRefresh = 5 * time.Second`，只在目标忙碌（`state=busy` 且非 `force`）时创建，非等待路径 `tick` 留 nil channel（永不触发，连空转唤醒都不产生）；**门限必须一并删除**（只把 ticker 换成 5s 会退化成恒 10s，同一 off-by-one 的镜像）。首行提示、进度行文案、`shortDur(turn_started)` 折算、`State()` 失败/零值跳过、`^C` 取消路径全部不变。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 与 `go test -race ./...` 全绿。**文档**：`docs/attach.md`（§4 协议、§5 两条流程、§9 关键取舍三处「B 1Hz 重读」改为「目标忙碌时每 5s 重读」）、`docs/design.md`（《接管运行中的实例》接管方一行同步）。

- fix(repl,docs): **接管取消后挂起请求不再占位**（用户报告：忙时接管请求被取消后，后续每次 `tanya attach` 都失败并提示「对方已有接管请求在处理」）。**复现**（真机 pty，假 LLM 挂住使被接管端 A 停在 busy）：原始 socket 发一条忙时非 force 请求后硬关连接（= B 的 `^C`）→ 紧接着 `tanya attach --force` 得 `{"ok":false,"code":"in-progress"}`、客户端退出码 1。**根因**：挂起项 `REPL.takeH` 只在 `settleTakeover`（主循环交接点 = Run 循环顶部 / `ErrTakeover` 分支）被摘除，而对端断开只能由 `attach.Server` 的 `watchGone` 观测——`repl.Takeover` 的等待 `select` 只等 `deliver`/`abort`，**不等 `gone`**，于是「对端已走的挂起项」要等到当前回合结束才被清理；此前的拒绝分支 `case r.takeH != nil` 又排在 force 之前，故 `--force` 一样被拒——长回合（等模型、长工具）期间对外表现为「永久拒绝」。**改动（`repl/attach.go` + `repl/repl.go`，3 处）**：① 等待 `select` 增 `case <-h.gone` → 摘除挂起（serve goroutine 随即退出，不再占位）；② 拒绝分支收窄为 `r.takeH != nil && !peerGone(r.takeH)`，并在受理前就地丢弃对端已断的陈旧挂起（兜住「EOF 还没读到 / 摘除擦肩」的窗口），`in-progress` 从此只在挂起请求**确实存活**时回；③ 摘除只动挂起状态，**会话仍零改写**（不 append、不 freeze，三步顺序与「渲染单 goroutine」不变）：serve goroutine 不 emit，只把「已取消」记成计数 `takeGone`，由主循环在新入口 `reportGone()`（计数**消费式**：`n := takeGone; takeGone -= n`，断开与报告擦肩既不丢也不重复）打出「接管请求已取消」——Run 循环顶部由 `if r.takeoverPending() && r.settleTakeover()` 改为无条件 `if r.settleTakeover()`，否则忙时摘除后没有调用点来消费该计数。**测试**：`repl/attach_test.go` 由 7 例增至 9 例——`TestTakeoverPeerGoneKeepsSession` 改为断言「断开即 `!takeoverPending()`」且取消提示**恰好一次**（原用例直接读 `r.takeH` 再等 `h.gone`，新行为下会读到 nil 而空指针 panic），新增 `TestTakeoverCanceledRequestFreesPending`（取消后 force 请求应被受理并完成移交、提示只出一次）与 `TestTakeoverStalePendingDoesNotBlock`（手工注入对端已断的挂起项，新请求应替换它而非得 in-progress）。**变异/对照复验**：同脚本对「改动前二进制」（另建源码树、只回退本次 3 处编辑）报 `in-progress` + 退出码 1，新二进制接管成功（客户端退出码 0 并打印「已接管会话 …」；A「已中断」→ 回合分隔线 →「接管请求已取消」→ farewell +「已交由另一进程接管本次会话」、退出码 0、run 目录清空）。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 全绿、`go test -race ./repl/ ./attach/ ./agent/ ./readline/` 通过。**文档**：`docs/attach.md`（§5 补《挂起项的生命周期》两个摘除点与「释放即时、提示可延后」、§7 两行口径、§10 测试与真机回归）、`AGENTS.md`（接管约束条：取消＝关连接处补「挂起项在对端断开即摘除，不等交接点」）。

- feat(attach,agent,repl,readline,main,docs): **接管运行中的实例**（`tanya attach`，用户要求：附加到正在运行的 tanya 进程、接管当前任务，另一边平滑退出）。新增顶级包 `attach`（零内部依赖：注册表 + 本地控制协议 + AF_UNIX 端点）。**语义**：B 成为该会话的唯一后续写者、A 交接后**自行退出**（退出码 0）；**全程无 kill**，B 拿到应答即开工，不探测/不等待/不清理 A 的任何东西；接管的是**会话**（全量历史，不做摘要），A 的当前回合按 `--force` 决定「等待其结束」还是「立即中断」。**唯一保证 = A 的三步顺序**：`AppendNotice("[会话已由另一进程接管]")` → `FreezeSession()`（此后 append 为 no-op）→ 应答；应答即承诺已停写，故 B 无需等 A 退出。**发现域限当前工作区**：run 目录与 sessions/archive **同 base**（`local`/`auto` → `<ws>/.tanya/run`，`global` → `$DataDir/workspaces/<id>/run`；`-n` 不建不注册），每实例两个文件 `<pid>.json`（tmp+rename 原子写）+ `<pid>.sock`（0600，目录 0700；路径超 100B 退到临时目录）。**注册项**只放展示信息（`pid/sock/tty/title/state/turn_started/session/messages/archived/started/updated`）：`state` 三值 `idle|busy|readonly`；`title` = 会话首条 user 消息摘要（30 字，跳过 tanya 自写的方括号事实行），无内容回落 `tanya · <工作区名>`；**刷新点**＝启动／进入回合／离开回合／会话变化（`/new` `/load` `/fork` `/next`）／`/switch` 重绑／退出删除——**回合执行期间零写入**（`turn_started` 由接管方本地折算耗时）。**协议**（一条连接、JSON 流）：`hello{magic,v}` → `hello{magic,v,pid}` → `takeover{force}` → `result{ok,…}`；**不要 token**（同用户进程可读同一文件、跨用户由 0600/0700 挡住，`hello` 只留魔数与版本），**无 `wait` 参数、无进度消息、无周期心跳、无 `status` 命令**；等待语义＝要么一直等、要么 `force`，等待期状态展示由 B 1Hz 重读 run 文件；**取消 = 关闭连接**（B 的 `^C`）；陈旧项只跳过不删除（判活靠 connect 探测，不做 kill 与 pid 复用比对）。**A 侧状态机**（`repl/attach.go`）：忙+force → 注入 `EventInterrupt` 取消回合；忙+非 force → 静默挂起；空闲 → 注入 `EventTakeover`（`Readline` 返回 `ErrTakeover`）；交接点 `settleTakeover` 完成后关闭 server（删 socket + 注册项）→ farewell + 「已交由另一进程接管本次会话」→ 退出；**对端已断开或写出失败 → 追加 `[接管未成立]`、解冻、丢弃挂起、继续运行**（会话在被取消时零改写）。**B 侧**（`main.runAttach`，选项写在子命令之后 `tanya attach [--pid N] [--force] [--list]`，新增 `repl.ParseAttachArgs`）：`--list` 列 pid/tty/状态/标题·会话（`--pid` 精确指定；无参要求同工作区唯一，多个报错列候选，绝不自动选）→ `attach.Open` + `Takeover`（等待期 1Hz 刷新「目标仍在执行中（已 Ns）」）→ 校验（`ok`、`api_protocol` 一致、`file` 非空）→ 常规启动 + `agent.AdoptSession(result.File)` + `SetModel`/`SetReasoningEffort` → 启动块「已接管会话 X（来自另一进程 · 工作区）」；接管后的 B 照常注册（**支持链式接管**）。**agent 新 API**：`RunDir`/`RunDirFor`、`AdoptSession`（以绝对路径接管既存会话：目录随之、`saved/systemSaved` 置位、首行 system 快照 `adopt` 不改写、后续 append 续写同一文件）、`FreezeSession`/`UnfreezeSession`（独立的 `store.held`，不与归档只读的 `frozen` 混淆）、`AppendNotice`、`ArchiveDir`、`ApiProtocol`、`Summarize`；`resolveWorkspaceDirs` 由两目录扩为三目录（sessions/archive/run）。**readline**：新增 `EventTakeover` + `ErrTakeover` + 可选接口 `Poster{Attachable, Post}`（`Post` 入队并同步分发给订阅者——进行中的回合据此收到中断）；**注入不需要自管道**：posix raw 模式本就 `VMIN=0/VTIME=1`（每 100ms 一次 `errIdle` 回环）、Windows 控制台读路径自带 5ms 轮询 + 1s 上限，`ReadEvent` 在入口与 `errIdle` 后各查一次注入队列即可——管道设备不实现 `Poster`，故非 TTY 实例不注册。**平台**：传输 = `net` 的 `unix`，**一份实现、三平台**（Windows 10.0.17063+，Go 内部按 `WSAEnumProtocols` 探测 `AF_UNIX`；不可用时打一行提示并禁用，不做 TCP 回退），无平台分片、无 flock/pidfd/peercred。**测试**：`attach/attach_test.go` 8 例（握手与接管、force 透传、版本不符回版本、魔数不符关闭、对端断开触发取消、陈旧项判活与移除、socket 0600 与残留覆盖、Close 清理注册项）；`repl/attach_test.go` 7 例 + `repl/attach_args_test.go` 14 条参数表（注册项字段与 busy/idle 刷新、空闲端到端移交后 `Run` 退出且事实行落盘、忙+非 force 不注入事件、忙+force 注入 `EventInterrupt`、对端断开则不改写会话并提示已取消、并发 `in-progress` 与 `-n` 不注册、标题跳过事实行）；`agent/attach_test.go` 6 例（run 目录与 sessions 同 base、`-n` 无目录、`AdoptSession` 续写同文件且首行不改写（4 行逐行断言）、冻结停止写入与解冻恢复、事实行、ArchiveDir/ApiProtocol）。`readline/post_test.go` 3 例（注入并通知订阅者、管道设备不可注入、Editor 返回 `ErrTakeover` 且复原模式）。**真机 pty 端到端**（`make build` + 两个真实进程）：空闲接管（`--list` 显示 → B 接管并接提示符 → A 退出码 0 且末行为交接行 → run 目录清空 → 会话文件末行 `[会话已由另一进程接管]`）、**链式接管**（接管后的 B 出现在 `--list`，`SIGTERM` 后注册项清除）、`--pid 999999` 与未知参数报错。**验收**：`gofmt -l` 干净、`go build`/`go vet ./...`、`go test ./...` 全绿、`go test -race ./agent/ ./repl/ ./attach/ ./readline/` 通过、`GOOS=windows go build/vet ./...` 与 `GOOS=darwin go build ./...` 通过、`tanya config | diff - config.example.yaml` 为空（**无新配置键**）。**文档**：新增 `docs/attach.md`（语义/不变量/注册表/协议/两条流程/平台/边界/取舍记录/验收）、`AGENTS.md`（结构加 `attach/`、新增约束条、文档清单）、`README.md`（模式行 + 「接管运行中的实例」小节）。

## 2026-10-10
- fix(readline,scripts,docs): **终端锚点改为「跟随」**——释放时把归位点改写为子进程留下的位置（用户报告：run_shell 工具执行时子进程输出被后续内容覆盖，长输出翻页或出现交互需求时尤甚）。**复现（`render_audit` 的 VT 回放 + pty 实测，100×32）**：interactive `seq 1 5` → `overwrite 4`（屏幕上只剩 `1`，2–5 被结果块抹掉）、interactive `seq 1 40` → `19`、非交互但子进程直写 `/dev/tty` 的 `seq 1 60 > /dev/tty` → `9`；对照：非交互且输出走管道的 `seq 1 60` 干净（0）。**根因**：`readline` 租约在借出前后用 `ctty.SaveCursor`/`RestoreCursor`（`DECSC`/`DECRC`）锚定光标，而 `DECSC` 存的是**绝对行号**——借出期间子进程输出直通终端（interactive 经 pty 泵；非交互是子进程自己写 `/dev/tty`），把光标往下推进甚至滚屏，`DECRC` 却把光标拉回借出前的行号，该行此时已是子进程的输出，tanya 接着从那里写结果块即逐行覆盖。对照实验：把抓流里唯一一处 `\x1b8` 换成「移到底部新行」后重放，`overwrite` 19 → 0。**改动（2 行）**：`readline/lease_posix.go` 的 `anchorTerminal` 释放闭包、`readline/lease_linux.go` 的 `release`，都在 `ctty.ResetModes` **之前**补一次 `ctty.SaveCursor`——借出前那次存档保留（供复位串里的 `?1049l` 恢复一个合理槽值），释放时再存一次把归位点从「借出前」改成「子进程留下的位置」。**语义**：子进程把光标往下推进/滚屏 → tanya 从子进程输出之后续写；子进程把光标留在上方（`CUP`/`DECSTBM` home）→ 跟随同样落到上方。**已知代价（实测）**：子进程只挪光标/设滚动区且不复位时（探针 `printf '\033[3;7H'`、`printf '\033[20;24r'`），tanya 会从屏幕上方续写并覆盖自己的历史（`overwrite 78` / `43`）——原 `clean-tty-cup` / `clean-tty-scrollregion` 两条门因此改判为 `leak-tty-cup` / `leak-tty-scrollregion`（`want: leak` + `expect: ["overwrite"]`，钉住该代价），回归门由新增的 `clean-interactive-short`（`seq 1 5`）与 `clean-interactive-long`（`seq 1 60`）接管。**实测覆盖面（16 条真实命令 pty 探针）**：`seq`/`read -s -p`/`ssh -tt`/`python3`/`node`/`sqlite3` 等纯文本输出由跟随修复；`vim`/`less`/`man`/`htop`/`info`/`watch` 等备用屏程序（含被 KILL）改动前后一致（`?1049l` 自行复原）；`top`/`less -X`/`clear` 属程序自身重画，两种策略都救不了历史。**未做（方案留档）**：DSR（`\x1b[6n`）位置判据——`Rn < 锚点` 则归位，可同时保住上面两条门，但它要新增 `ctty.QueryCursor`、扩 readline 的 device 接口（回复之外的输入需回灌）、给审计脚本加 DSR 应答器，且在不支持 DSR 的终端上回退现状；投入/风险/收益与触发条件记于 `docs/cursor-anchor-follow.md`。**测试**：`readline/lease_posix_test.go` 的 `TestLendStdinAnchorsTerminal` 断言加「跟随重存」位置（存档 < 子进程 < 跟随重存 < `?1049l` < `\x1b[r` < 归位），`readline/lease_linux_test.go` 新增 `TestBridgeReleaseReanchorsCursor`（pty 泵路径同序）。**负向对照**：临时回退两行改动重跑，`clean-interactive-short` / `clean-interactive-long` 双双变红（`overwrite 4` / `19`，正是报告的现象），恢复后全绿。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 全绿、`go test -race ./...` 通过、`python3 scripts/render_audit.py` 17 场景（15 clean + 2 leak + 1 note）0 FAIL。**文档**：新增 `docs/cursor-anchor-follow.md`（问题取证 / 根因 / 跟随语义 / A 方案留档与决策理由）、`AGENTS.md`（终端持有者条补锚点跟随）、`docs/ctty.md`（`SaveCursor` 表项与锚点段落补 2026-10-10 二次锚定）、`docs/terminal-console.md`（`LendStdin`/`LendFull` 锚点序）、`docs/design.md`（《run_shell》终端锚点段与《测试》audit 场景清单）。
- fix(repl,docs): 宽度感知收敛——回合分隔线铺满终端宽度、`/history` 与降级序号菜单改按显示列截断，并厘清「折行归终端」（用户要求：分隔线在长历史里不易定位；口径由用户拍板——**折行交给终端，tanya 只负责按当前环境决定输出效果**）。**实测起点**（pty 驱动真实二进制、逐行量显示宽度）：268 列下 0 条超宽、100 列 2 条、60 列 8 条；超宽的全部是**没有接宽度**的人类可读文本（`/help` 静态帮助 141 列、`/stat` 会话文件长路径 112 列、`errLine` 错误行 78 列、欢迎屏版本行 62 列），而工具块 / markdown 正文 / picker 早有宽度感知——故不是宽度算错，是这些出口没接宽度。**按该口径评估后只改 3 处**：① 回合分隔线由固定 4 字符短线改为**满宽**——目标宽 `cols-1`（留一列余量，写满最后一列会触发终端 pending-wrap、给块多出一个空行），横线数 = 目标宽 − `term.Width(整行含前导 padding)` − 1（时间戳含「回合」宽字符，按 rune/字节算会多出 2 列），**固定前导横线做 padding、其后横线补到行尾**（`──── 15:04:05 · 回合 12.4s ──…`，用户要求——补在文字之后而非之前，宽度有偏差时 `term.Truncate` 只截行尾横线，时间戳与耗时既不会被切也不会被 pending-wrap 挤走），整行末尾再经 `term.Truncate(…, cols-1)` 兜住估算偏差，可用横线不足 4 列（`turnSepMinRail`）退回固定短线 `──── 15:04:05`；列数取 `view.width()`（`LiveWidth`，三处调用点现取，resize 后自动跟随）。② `/history` 列表行由 `truncateRunes(text, 120)`（120 rune 的中文 = 240 列，窄终端等于没管）改为 `term.Truncate(line, cols-1)`。③ stdin 非终端时降级的序号菜单 `pickByNumber` 每行同样按 `cols-1` 截断（与 picker 对齐）。**明确不做**：给 `/help` / `/stat` / 错误行 / 欢迎行加折行——它们是普通文本流，超出终端宽度由终端自行换行，tanya 不代劳（唯 markdown 正文与工具命令块自折：靠列表续行缩进与代码围栏表达结构，交终端会破形）。新增 `REPL.termCols()`：取 `Console.Size()`，不可知（非 TTY/管道/Size 失败）返回 0，调用方据此**保持原样**不截断——不按 rune 猜。**测试**（`repl/`）：`turnview_test.go` 新增满宽形态（恰好 `cols-1` 列、前导 padding）、跨列数不超宽（1/10/20/40/60/100/268）、单行不折行、窄终端下文字完整（只截尾部横线）四例；`history_test.go` 新增中文按列截断与 `TestShowHistoryRespectsTerminalWidth`（接线级：fakeTerm 80×24 → 每行 ≤ 79）；`sessrow_test.go` 新增 `TestPickByNumberColumnWidth`（40 列截断 + cols=0 不截断）；`TestTermColsUnavailable`（无 Console → 0）；既有的 `turnSep`/`historyLine`/`pickByNumber` 调用点与 `TestHistoryLine` 的 120-rune 断言同步改写。**变异复验 4 处全部变红**（去 `-1` 余量、时间戳按 rune 算、`historyLine` 不截断、`pickByNumber` 不截断），逐次还原后复跑全绿；md5 核验源文件回位。**真机 pty 实测**：28/40/60/100/268 列下分隔线宽度恰好 `cols-1`、零折行。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 全绿、`go test -race ./repl/ ./readline/` 通过、`python3 scripts/render_audit.py` 15 PASS / 0 FAIL。**文档**：`AGENTS.md`（新增宽度约束条：按显示列、留余量、贴边取 `cols-1`、折行归终端、`termCols` 不可知即原样）、`docs/design.md`（《回合视觉分隔》首条重写为满宽口径、《斜杠命令》的 `/history` 行与 picker 行同步）。
- refactor(repl,agent,config,docs): **多模态输入简化**——`@` 从"附图"降级为**引用 + 文件检查**，图像进模型只剩 `read_image` 一条通道（用户要求；取证与语义全量记于 `docs/multimodal.md` §0《简化（2026-10-10）》，`docs/design.md`《多模态输入》重写，`AGENTS.md`/`README.md` 同步）。**依据（真实网关实测，2026-10-10）**：旧通道被诊断出"图已附带、模型仍用 `read_image` 读一遍"——思维链原话 "The image is already provided inline… **But being thorough, let's read it**"；A/B 对照（同图同工具同 system prompt，只改文本）显示**文本里有无 `@路径`** 才是触发源：无 `@` 时模型直接用随消息附上的图（零工具调用），有 `@` 时必去读文件。反过来把"不附图"作为前提做 8 次探测（`auto-flash` × 5 种措辞 + `glm-5.3-flash` × 1，措辞含最容易偷懒的 `@shot.png 好看吗` / `这张图多大` / 裸 `@shot.png`）**8/8 触发读取**（`read_image` 或先 `run_shell` 探路），故**不需要**任何系统提示词加成——顺带省掉一次 system 快照重热。**现行语义**：`@<路径>` 只做**存在性检查**（`os.Stat` + 常规文件，**不读内容、不嗅探格式、不校验大小、不转 base64、不进请求**），成功打一行 `[引用 <名> <大小>]`（`KindDecor`，报**原始文件属性**、与读图后的实际发送量无关，避免新旧两套数字），失败（不存在/非常规文件/目录）**静默按普通文本**；文本**保留 `@` 原样**发给模型；**不限扩展名**（`@src/main.go` 同样是引用，读它交给 `run_shell`）；**纯引用消息合法**（撤销 D5）；**外链与 data URL 撤销**（D7，`read_image` 只读本地文件，保留体验需给它加下载面，得不偿失）。**代码**：新 `repl/ref.go`（`RefOptions`/`Ref`/`ParseRefs`/`refsText`/`refTokens`/`refWordEnds`/`refPathEnd`/`resolveRefPath`，`attach*` → `ref*`）取代 `repl/attach.go`（302 行）；删 `repl/resize.go`（26 行薄封装，能力早在 `agent/image_data.go`）；`imagesText` 迁入新 `repl/toolimage.go`（工具图占位不动）；`completer.go` 的候选放开到**任意常规文件**（新 `refDirEntry`，含指向常规文件的符号链接；删 `hasImageExt`），`attachQuery`/`attachQueryCandidates`/`attachCandidates`/`attachSafeName`/`isAttachSpace` 一并改名；`agent` 删 `Content` 类型与 `AskContent`（`Ask(ctx, string)` 直接 append 纯文本，`ask(rollback, producedFrom)` 两界标与 `Continue` 的共用关系不变）、删 `DefaultImageMaxCount`；`repl` 删 `WithImageLimits`/`WithImageBehavior` 与 `REPL` 的四个 `img*` 字段、`ask()` 不再解析/回显附图；`main.go` 的 `ask` 子命令去掉 `PrepareContent`、`NewREPL` 去掉两个选项；`config` 删键 `image_max_count`（`config.example.yaml` 与 `main_test.go` 比对表同步；`image_max_bytes`/`image_resize`/`image_detail` **全部保留**，现在只服务 `read_image`）。**测试**：新增 `repl/ref_test.go`（token 边界 8 例、存在/缺失/目录/任意扩展名/外链与 data URL 静默、工作区与 `~`、回显文本、三组补全用例（含"非图像文件同样进候选"）、最长匹配 12 条断言）；`agent/image_test.go` 新增 `TestAskUserInputCarriesNoImages`（用户输入走纯文本：wire 为字符串且保留 `@` 原文、会话文件不含 `images` 字段）与 `TestLoadSessionKeepsToolImages`（工具图落盘往返，经桩工具驱动）；`repl/toolimage_test.go` 补 `imagesText`/`historyText` 两例（原在 attach_test 中）；撤除 `repl/attach_test.go`、`repl/resize_test.go`，其中 `MaybeResizeImage*`/`ResizeTargetSide` 的覆盖**迁入** `agent/image_data_test.go`（新增 `noisePNG` 助手—— agent 侧此前对本函数无覆盖）。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...` 通过、`go test ./...` 全绿（19 包）。
- feat(agent,repl,docs): **会话交接**（用户要求：会话执行到一定阶段、上下文攒到一定规模后，让 agent 自行收尾并把关键进度交给新会话）——新增内建工具 `next_session{summary, continue}`（`agent/handoff.go`，恒在 `agent_custom` 之前）与斜杠命令 `/next [指令]`。**机制**：工具只置 pending（`Agent.RequestHandoff`，空/超 128K 字符报错、`\r\n` 归一、同回合二次调用报错且首次生效），应用点在**回合出口**（`Agent.settleTurn`，`err == nil` 时；中断/报错回合丢弃 pending）——就地 rotate 会撕碎 `tool_calls → tool` 相邻性、并行工具安全与 append-only 假设：算新 id（`sessionStore.nextID`，从 `rotate` 拆出）→ 旧 history **追加** user 事实行 `[会话已移交至 <新 id>]` → `save()` → `rotate()` → history 换成单条交接消息（`[会话交接] 上一个会话（<旧 id>）移交的进度摘要：…`）→ `prompt.reset()` + `stats.reset()` → `save()`。**摘要进 user 消息、不进 system**：`promptBuilder` 与快照机制零改动、新会话首行 system 仍是当前快照；旧会话文件除那行事实行外**逐字节不动**（append-only 在交接路径同样成立）。**三入口与续跑规则（用户拍板）**：模型自调 `next_session` 用 `continue` 控制（可省，默认 true = 交接后自动继续一轮；false = 停在提示符）——续跑走新增的 `Agent.Continue`（不追加 user 消息直接跑一轮；`ask` 的基准语义由 `mark+1` 改为 `ask(rollback, producedFrom)` 两个界标，`AskContent` 与 `Continue` 共用同一中断/错误结算，既有 `ask_rollback_test.go`/`ask_nosave_test.go` 守住语义等价）；`/next` 无参 = REPL 先发一轮引导 ask（`agent.MsgHandoffPrompt`）请模型写摘要、交接后等用户；`/next <指令>` = 摘要轮之后把指令作为新会话**第一条 user 输入**并立即跑一轮（两条相邻 user，不合并）。**命令路径一律忽略工具 `continue`**（`REPL.nextPending`/`nextInput`），模型没调用工具时提示 `未生成交接摘要` 并丢弃指令。**表现层**：`Agent.TakeHandoff()`（一次性取走）由 REPL 在 `t.End` 之后拉取——**不新增事件**（这是回合后的状态转移、不是过程事实，风格同 `ArchiveReadOnly()`）；`Handoff` 结构快照 `OldID/NewID/OldMsgs/OldStats/OldFile/Continue/NoSave`（旧会话统计与落盘路径在 rotate 后已不可取），收尾块 = `farewellText`（旧会话 id/时长/用量/落盘文件）+ `已移交新会话 X（交接 N 行）`（不重放摘要正文），随后重置 `REPL.started` 并补回合分隔线。**边界**：归档只读态拒绝对话故模型不可达、`/next` 直接拒绝（提示先 `/fork`）；`-n` 允许（内存内交接，收尾块显示未写入）；连续交接不设次数上限（模型显式行为，不做无人值守自动移交）。**另**：`system_prompt.md` 增一行判据（阶段完成或上下文接近上限时用 `next_session` 转段，需重编译生效）。**测试**：`agent/handoff_test.go` 13 例（切换会话后新旧文件内容与条数、`TakeHandoff` 一次性、`continue` 缺省/显式 false、`Continue` 追加与中断/错误回滚、空摘要与超限拒绝、二次调用、错误回合丢弃 pending 且不残留到下一回合、`-n` 不落盘、摘要归一、旧会话逐条不被改写、工具定义与坏 JSON）；`repl/handoff_test.go` 7 例（`/next <指令>` 三次请求与新会话三条消息、`/next` 无参不续跑、模型自调缺省自动续跑、`continue:false` 不续跑、未交接提示与状态清理、落盘路径旧文件末行为移交事实行）；`agent/tools_test.go` 期望清单同步（注入项 + `next_session` + `agent_custom`）。**真机 pty 冒烟（`make build` + 假 LLM，三条路径）**：`/next 接着干` → 工具块 `▸ next_session summary: …`、收尾块、新会话立即执行「接着干完」（4 次请求）；`/next` 无参（`continue:false`）→ 停在新会话，旧文件末行 `[会话已移交至 20261010-032248]`、新文件首行 system + 交接摘要（3 次请求）；模型自调（`continue` 缺省）→ 自动续跑「自动接着干」且新会话无多余 user 消息（4 次请求）。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 全绿、`go test -race ./agent/ ./repl/` 通过。**文档**：新增 `docs/session-handoff.md`（方案/语义/接口/边界/分期/落地记录）、`AGENTS.md`（约束条 + 工具装配 + 结构行 + 文档清单）、`docs/design.md`（新增《会话交接》节、`next_session` 工具小节、工具装配顺序、《斜杠命令》`/next`、《会话》《上下文管理》《测试》同步）、`README.md`（特性条、命令表、会话交接小节、工具表）。**review 补（同日，3 项）**：① `applyHandoff` 自己调一次 `nextID()` 写移交事实行、`rotate()` 内部再调一次算新会话文件名——两者一致只靠「两次 `os.Stat` 之间没有并发写同名文件」的巧合，同秒并发下**永久落盘的事实行会指向并非新会话的 id**；拆出 `sessionStore.rotateTo(id)`（`rotate()` = `rotateTo(nextID())`），`applyHandoff` 传算好的 id，事实行与新会话文件名同源。② 测试洞（变异存活）：删掉 `applyHandoff` 的 `a.stats.reset()` 后 `TestHandoffSwitchesSession` 仍绿——它断言的 `Stats().Messages` 是 `len(history)` 派生量，与 usage 计数无关；该用例的 mock 步骤改为带 `usage`，交接后断言 `PromptTokens`/`CompletionTokens`/`TotalTokens` 归零、`HasContext` 为假。③ `NewSession`/`Fork`/`LoadSession` 原先只清 `handoffPend`、不清 `lastHandoff`——陈旧快照不泄漏仅因 REPL 每回合必调 `TakeHandoff`（库用法会取到上一会话的快照）；三处补 `a.lastHandoff = nil`，新增 `TestHandoffStaleStateCleared`。变异复验（改完即还原）：删 `stats.reset()` 与删 `NewSession` 的 `lastHandoff = nil` 均被新断言逮住。文档：`docs/session-handoff.md` §4 接口与新增 §12、`docs/design.md`《会话交接》措辞同步。**测试补强（同日，6 例，由变异复验找出的洞）**：首轮 11 个语义变异 **6 个存活**（命令路径忽略 `continue` 的最强口径「带参 + `continue:false`」未测——原用例只用 `continue:true` 作样例、文档 §8 已承诺的**归档只读拒绝**（`/next` 与 `Continue` 两侧 guard）零覆盖、交接后 `REPL.started` 重置无断言、收尾块「交接 N 行」只断言 `Contains` 导致差一存活、摘要上限**边界**与 **rune 口径**未锁——原「`limit+1` 个中文字符」在 rune/字节两种实现下都超限）、`repl` 侧 `newNextAgent` 加变参以支持 `-n`。新增 `TestHandoffSummaryLimitBoundary`、`TestContinueRejectsArchiveReadOnly`、`TestHandleNextRejectsArchiveReadOnly`、`TestHandleNextInputOverridesContinueFalse`、`TestHandoffResetsStarted`、`TestHandoffBlockTextExact` + `TestHandoffBlockNoSave`（收尾块升级为含旧会话 id/用量/文件行与精确「交接 N 行」的整行断言）。重放 8 个变异**全部变红**，源文件 md5 逐次核验还原。文档：`docs/design.md`《测试》段、`docs/session-handoff.md` §12.4。**未改（review 记录）**：`afterTurn` 的续跑是**递归**（模型每轮 `next_session{continue:true}` 会无限「交接→续跑」链、每轮 rotate 一个新会话文件），按 §2「连续交接无次数上限」的拍板保留；`tanya ask` 单发下模型调 `next_session` 会静默 rotate 出新会话文件（工具语义如此、无人消费快照），无害不改；`/next` 摘要轮被 `^C` 中断后的 `未生成交接摘要` 提示措辞对中断回合略不贴切（提示本身准确），不改。
- feat(agent,tools,docs): `read_image` 支持**区域读取**（`region{x,y,width,height}`）——超大图整图读取会被统一压到目标长边（`low` 512 / 其余 1300），细节无差别丢失；现在模型可只读一个矩形区域，区域不超目标长边即**不缩放返回**（PNG 无损/JPEG q85 重编码，非字节级原样），分块读取即可保留原分辨率细节。**语义**：坐标为原图像素、左上原点，与 `read_image` 返回文本的宽高同坐标系；`width/height` 非正或字段缺失 → 报错（`MsgRegionInvalid`）；起点为负或越界 → **裁剪到与图像的交集**（宽松口径，省一轮往返），交集为空 → 报错并附原图尺寸（`MsgRegionOutside`）；仅 PNG/JPEG（GIF 截帧、WebP 无标准库解码器 → `MsgRegionUnsupported`，不静默）；裁剪后走与整图同款的降采样（超过目标长边才缩），`image_resize: false` 只关缩放不关裁剪。**EXIF 方向归一**：带 Orientation≠1 的 JPEG 裁剪前先按 8 种映射旋转/翻转（`agent.orientImage`，纯标准库）——输出重编码后不带 EXIF，不归一就会错向；连带把 `agent.ImageDimensions` 对 Orientation≥5 的 JPEG 改为**交换宽高（显示尺寸口径）**，整图读取报告的尺寸从此与 `region` 坐标系（即模型看到的画面）一致，token 估算用像素积不受影响。**实现**：`agent/image_data.go` 增 `ImageRegion`、`CropImage`（解码 → 按方向逆映射取源窗口（`draw.Draw`）→ 仅对窗口做方向归一 → 复用 `downscale` → PNG 无损/JPEG q85 重编码，一次解码一次编码、不做二次有损；交集按显示坐标系裁剪）与哨兵错误 `ErrImageRegionUnsupported`/`ErrImageRegionInvalid`/`ErrImageRegionEmpty`；`tools/image` 增 `readArgs.Region` 与错误映射 `regionError`、区域成功文案 `MsgReadImageRegionFmt`（含原图尺寸/实际区域/输出/字节数）；整图路径实际发生降采样时文案换 `MsgReadImageScaledFmt`（追加「需要细节可用 region 分块读取」，让模型在压缩发生时知道该能力存在）；工具描述与参数 schema 同步；`repl`/`@` 附件不动。**测试**：`agent/image_data_test.go` 新建 9 例（PNG 像素级精确裁剪、交集裁剪三态（右下越界/负起点/超大区域）、不相交报错、GIF 不支持、low/high/关缩放的目标长边行为、方向 6 JPEG 裁剪正确性（旋转后左右半区颜色）与 `ImageDimensions` 交换（含 o=5）、`orientImage` 2×2 四色全格锚点表（8 方向两两可区分）、`sourceWindow`+方向变换与全图变换的逐像素对拍（8 方向×3 区域））；`tools/image/image_test.go` 增 7 例（工具级区域成功含输出像素与文本、区域超长边缩放、关缩放保留原尺寸、缩放提示出现/不出现、错误不附图（含 GIF+非法参数优先报「不支持」、坏图裁剪带底层错误）、schema 的 region 契约、oriented JPEG 工具级区域读取（整图报告显示尺寸、区域左右半区颜色））。**review 补（同日，8 项全修）**：① 变异复验暴露测试洞——`orientImage` 7/8 映射互换、`ImageDimensions` `>=5` 改 `>5` 此前均不被察觉（2×1 锚点无区分度、o=5 未测）：`TestOrientImageMapping` 重写为 2×2 四色**全格**断言、`TestImageDimensionsOrientationSwap` 补 o=5、新增 `TestSourceWindowAllOrientations` 与工具级 `TestReadImageRegionOrientedJPEG`，复验 3 处变异全灭；② 性能——`CropImage` 从「整幅 `orientImage` 后裁剪」改为「按方向**逆映射取源窗口**（新 `sourceWindow` + `draw.Draw`）+ 仅对窗口做方向归一」，oriented JPEG 小区域读取不再付全图像素拷贝（实测 4000×3000 EXIF o=6 取 500×400 不缩放：867ms → 153ms；对照 PNG 220ms、无 EXIF JPEG 135ms）；重构一度按解码尺寸而非显示尺寸 clamp，被既有 `TestCropImageJPEGOrientation` 逮住后修正；③ width/height 校验前移进 `CropImage`（新哨兵 `ErrImageRegionInvalid`），格式不支持先于参数校验（GIF+非法参数报「不支持」）；④ `MsgRegionDecode`（误称解码且吞底层错误）改为 `MsgRegionCropFail`「读取区域失败: %v」，错误用例补「GIF 且宽为零」「坏图裁剪（仅头 PNG）」；⑤ 「原样返回」措辞 5 处（本条、AGENTS、README、design、multimodal）改「不缩放返回（PNG 无损/JPEG q85 重编码）」；⑥ `image_max_bytes` 只约束输入文件、裁剪输出不复核的口径落档（design/multimodal）；⑦ `docs/multimodal.md` §7.5 标题「待实施」→「已实施（2026-10-09）」；⑧ 真机取证补齐——`make build` + 真实网关，2400×1600 四象限纯色图，模型整图读后按 `region {x:1150,y:50,100×100}`（刻意跨 x=1200 中缝）读取，答「左红右绿」并抽样 (1190,100)=红/(1205,100)=绿 自证，「原图像素坐标、左上原点」的坐标系被模型端到端正确使用。既有测试零改动通过（整图缩放文案前缀不变）。**文档**：`AGENTS.md`（多模态条补 region 与尺寸口径）、`docs/design.md`（《模型主动读图》补 region 语义与实现点、结构行 tools/image 补「区域裁剪」）、`README.md`（特性条、附图段、工具表）、`docs/multimodal.md`（§7.5 增《区域读取扩展（2026-10-10）》）。**验收**：`gofmt -l` 干净、`go build`/`go vet ./...`、`go test ./...` 全绿、`go test -race ./agent/ ./tools/image/ ./repl/`、`GOOS=darwin|windows go build ./...` 通过；review 变异复验 3 处全灭；真机 region 取证通过。
- fix(repl,docs): `@` 附件的空格处理**推倒重来**——改为「**最长存在路径**匹配」（用户否决上一条的自动补引号/闭合方案：它把输入法问题漏给用户——补全产出的字符串与手打形态不一致、非引号形态的 ghost 直接失效、引号还必须在解析侧成对闭合才算数）。**新的口径**：非引号 token 的边界由**文件系统存在性**决定——在「行尾或下一个 `@` token 之前」的范围内逐词回退，取第一个 `os.Stat` 为**常规文件**的前缀（`~`/相对工作区解析与 `attachOne` 同口径）；一个都不存在则回退到第一个空白（保持既有「静默按普通文本」）。于是 `@my file.png 这张图里有什么` 与补全插入的 `@my file.png` **完全同形态**：不引入引号、不引入转义，手打与 Tab 都直接可用，ghost 也不再需要特殊照顾。**解析侧（`repl/attach.go`）**：`attachSpans` 增 `AttachOptions`（存在性判定需要工作区基准），非引号分支拆为 `isAttachLiteral`（`http://`/`https://`/`data:` 前缀仍读到第一个空白、不参与存在性）、`attachTokenLimit`（上限 = 行尾或下一个 `@` token 之前的空格位置）、`attachWordEnds`（把 [起点, 上限) 切成词尾位置）、`attachPathEnd`（从右往左试，命中即返回）、`attachPathExists`（`os.Stat` + 常规文件）、`attachWordEnd`（回退口径）；`attachTokens`/`stripAttachTokens` 随之带 `opt`（调用点 `ParseAttachments`/`PrepareContent` 已有）。**补全侧（`repl/completer.go`）**：删除 `attachInsert`（不再有引号逻辑），候选 path 原样拼接成 Insert；`attachTokenStart` 改为「取最后一个合法 `@` 起点，其后到行尾即该 token」——非引号 token **可跨空格**（含空格名可补的前提），闭合引号则把活跃 token 清空；引号 token 的 `head` 重写为 `@`，故 Tab 把整行**统一补成非引号形态**（`@"my fi` → `@my file.png`），但该形态不给 ghost（ghost 只能往行尾追加，去不掉用户已输入的引号）；`attachSafeName` 放宽为「只拒控制符与**首字符为引号**」，保留空格、允许名字里出现引号字符（A 形态下无歧义）。**已知歧义与代价（文档明记）**：语法边界依赖 `os.Stat`（解析从纯文本变为带 IO）；工作区若真存在含空格的长名字且其前缀也是存在的文件，会取更长者（`@note.png 结束` 会命中名为 `note.png 结束` 的文件）；token 永不跨过下一个 `@` token，故 `@plain.png @my file.png` 恒为两个附件——即使工作区真存在 `plain.png @my file.png` 这个文件。**测试**：`repl/attach_test.go` 新增 `TestAttachPathLongestMatch`（跨空格命中、说明文字不被吞、最长优先、多图分界、目录不算命中、不存在回退、URL/data URL 不参与存在性、未闭合引号仍忽略、`@` 后空格无 token、`stripAttachTokens` 与 `ParseAttachments` 端到端）；`TestAttachCompletionSpaceNames` 按新语义重写（`@my file.png` 原样插入、含空格候选的 ghost 直接可用、引号 token 的 Tab 统一成非引号形态且无 ghost、含引号字符的名字可补、邮箱不触发）；`TestAttachCompletion` 的引号断言改为「统一补成 `看图 @a.png`」。**review 补（同日）**：`TestAttachPathLongestMatch` 增两条断言——短前缀与长名**并存**时仍取长者（`note.png` 与 `note.png 结束` 同存，命中后者，真正钉住逐词回退）；存在的非图像长名按「校验不过」**报错**而非静默（`@my note.txt 看图`），确认含空格名与无空格名的报错口径统一、非回归。**变异复验 3 处**：只试最长候选（不逐词回退）→ 多图/含空格/strip 断言失败；`attachTokenLimit` 恒返回行尾 → 新增的「怪文件名跨 token」用例失败；非引号 token 不可跨空格（旧判定）→ 含空格 ghost 用例失败。**真机 pty 端到端（`make build`）**：临时工作区放 151.9k 的真图 `my shot.png` → 输入 `@my` + `Tab` 得 `@my shot.png`（无引号）→ 追加 `用一句话描述这张图` 回车 → 回显 `[图 my shot.png 151.9k]`、模型答「熊猫头表情包：张开双臂作效忠状…誓死效忠凡子哥…」；Tab 阶段无 API 调用（会话结束时报「消息 2 条」= 仅该次真实回合）。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 全绿（19 包）、`go test -race ./repl/`、`GOOS=darwin|windows go build ./...` 通过。**文档**：`AGENTS.md`（多模态条：解析口径补最长存在路径、补全条改「原样插入、不用引号/转义」）、`docs/design.md`（《多模态输入》解析与补全两段按新机制重写）、`docs/multimodal.md`（§4「语法」「token 边界」「补全」三行改写、D2 行标注 2026-10-10 修订）、`README.md`（`@路径` 段：含空格直接写、补全原样插入）。
- fix(repl,docs): `@` 附件补全的两处缺陷（用户报告：「自动补全对存在空格的文件名存在问题，无法加入候补」）。**问题 1（含空格名不可用）**：`attachCandidates` 复用 `/switch` 的 `safeSwitchName`（拒任何 `r <= ' '`），含空格文件名被直接过滤——引号形态（`@"含 空格.png"`）本是专为该情况设计的语法，候选里却永远不出现；即便列出也不能用：旧 `attachQuery` 用 `LastIndexAny(" \t")` 切 head，用户一在引号里敲空格，切分点就落进引号内、`tok` 不再以 `@` 开头 → 整个补全上下文失效。**问题 2（行首 token 失效）**：`attachQuery` 初值 `head = line`，只有当行内有空白时才被覆盖；整行就是一个 `@…` 时 `head` 仍等于整行，`tok := line[len(head):]` 恒空 → 判为非 `@` 上下文、0 候选。而解析侧 `attachSpans` 明确认「行首或空白后的 `@`」（`@a.png 看图` 一直是合法用法），补全与解析口径不一致；只有第二个 token（前面有空格，如 `看图 @…`、`@a.png @…`）能补。**改法（`repl/completer.go`）**：① 新增 `attachTokenStart`——按 `attachSpans` 同规则扫「行尾活跃 token」（行首或空白后的 `@`；`@"`/`@'` 未闭合时整段含空格都归该 token，闭合则跳过继续找），返回起点与引号字节；`attachQuery` 由它得出 `prefix`/`head`/`quote`，行首 token 自然成立，`看图@a` 这类行内非法位置仍不触发。② `attachQueryCandidates` 随之多返回引号字节；`attachCandidates` 的名称白名单换新 `attachSafeName`（只拒控制符与 `"` `'`，**保留空格**），`/switch` 的 `switchCandidates` 继续用 `safeSwitchName`（`/switch` 按空格分词，含空白目录名本就无法表达，不在本次范围）。③ 新增 `attachInsert(head, quote, path)` 统一拼 `Insert`：无空格且未开引号 → 原样（与从前逐字节一致）；候选名含空格而未开引号 → **自动补开引号**（Tab 一次到位）；引号已开 → 沿用同一引号字符；是文件就补**右引号闭合**（解析侧要求引号闭合才认，否则静默按文本、图发不出去），是目录（尾 `/`）则留开引号继续下钻；`..` 与无空格路径不受影响。④ `suggest`（ghost）改为「`attachInsert` 的结果以当前整行作前缀才给后缀」——于是引号形态的 ghost 会把右引号一并带出（接受 ghost 即完整）；**「未开引号 + 含空格名」不给 ghost**（ghost 机制只能往行尾追加，无法插入引号），改由 Tab 完成，其余候选的 ghost 行为不变。**测试**（`repl/attach_test.go` 新增 `TestAttachCompletionSpaceNames`，13 条断言）：行首 `@a` 的 ghost 与候选（问题 2）、`@we` 对含 `"`/`'` 的文件名零候选、`@my` → `@"my file.png"` 与 `@"my dir/`（开引号）、含空格候选不给 ghost 而 `@my` 的 ghost 仍指向无空格的 `myfile.png`、`@"my fi` → ghost `le.png"` 与候选 `@"my file.png"`、引号形态下钻 `@"my ` → `@"my dir/`（不闭合）、`@"my dir/in` → `@"my dir/inner.png"`、引号形态无空格名也补尾引号、`a@b` 仍不触发；既有 `TestAttachCompletion` 与 `attachSpans`/解析用例原样通过（无空格路径的 Insert 逐字节不变）。**变异复验 2 处**：去掉 `attachInsert` 的开引号补全 → 「非引号形态应自动补引号」「含空格目录应自动补开引号」失败；`attachTokenStart` 对行首 token 返回 -1 → 行首 ghost/候选断言失败。**验收**：`gofmt -l` 干净、`go build ./...`/`go vet ./...`、`go test ./...` 全绿（19 包）、`GOOS=darwin|windows go build ./...` 通过。**文档**：`AGENTS.md`（多模态条的补全口径）、`docs/design.md`（《多模态输入》补全段写明活跃 token 扫描、候选白名单与 `/switch` 的差异、`attachInsert` 的引号规则与 ghost 限制）、`docs/multimodal.md`（§4 行为表补全行）、`README.md`（`@路径` 段补 Tab/ghost 补全说明）。

## 2026-10-09
- feat(agent,tools,repl,docs): 多模态 P4——**模型主动读图**（`docs/multimodal.md` §7.5 四项拍定全部按推荐落地），实现面与真机取证记录于该节《实施记录》。**机制（文档已定的约束驱动）**：chat 协议的 `role: tool` 消息带不了图（官方只允许 user/developer 消息与 responses 线的 `function_call_output`），故不走"工具消息带图"，而是 `agent.ToolResult` 增 `Images []ImageRef`，`runTurn` 在本轮**全部 tool 消息之后**追加一条 user 图像消息（`MsgToolImageNoteFmt` = `（%s 附图：%s）`，工具名与文件名由 `ImageNames`/`strings.Join` 拼出、**不内联 base64**）——两协议一致、不依赖 responses 专有形态；并行多工具时聚合为一条，**不插在 tool 消息中间**（会打断 `tool_calls → tool` 相邻性，严格后端 400）；回滚/中断按 history 长度判定，与内容无关故无需改动。**能力下沉**（`tools` 不能依赖 `repl`，`agent` 零内部依赖且只用标准库）：`repl/resize.go` 与 `repl/attach.go` 的嗅探/尺寸/缩放/EXIF 实现整体迁入新文件 `agent/image_data.go`（导出 `ResizeTargetSide`/`MaybeResizeImage`/`NormalizeImageMIME`/`SniffImageMIME`/`ImageDimensions`/`WebPDimensions`/`JPEGOrientation` 与 `ImageResizeLowSide`/`ImageResizeSide`/`JPEGQuality`），`repl` 侧只留薄封装与常量别名——**既有 `repl` 测试零改动**通过（`webpDimensions`/`normImageMIME`/`jpegOrientation` 等内部名保留为转发）。**新工具**：`tools/image` 的 `read_image{path, detail?}`（`Config{Workspace, Home, MaxBytes, Resize, Detail}`，`MaxBytes ≤ 0` 回落 `agent.DefaultImageMaxBytes`、`Detail` 装配期归一化）——路径支持 `~` 与相对当前工作区（与 `run_shell` 同口径、**范围不限**）、`os.Stat` 常规文件、内容嗅探限 JPEG/PNG/GIF/WebP、`image_max_bytes` 上限、按 `image_resize`/`detail` 预缩放（`detail` 可由模型覆盖、**非法值报错**），成功返回 `已读取 <名>（<宽>×<高>，<大小>）` + 单张 `ImageRef`（`Bytes`/`Width`/`Height` 为缩放后实际发送量），失败（空 path/不存在/非常规文件/超限/非图像/坏 detail/坏 JSON）一律报错且不附图。**装配**：`tools.Standard` 顺序定为 `run_shell` → `read_image` → `get_time` → `get_env` → `calc`（`tools/tools_test.go` 期望值同步），`tools.Options` 增 `ImageMaxBytes`/`ImageResize`/`ImageDetail`、`main` 从 `cfg` 传入，**不新增配置键**。**表现层**：`repl/toolview.go` 的 `toolEndBody` 在结果正文后追加 `  [图 <名> <大小>]`（复用 `imagesText` + `term.Truncate`，自带视图与通用回落两条路径都生效，`ask` 单发共用），无图时完全不出现。**测试**：`agent/tool_image_test.go` 三例（mock LLM 逐字段断言 chat 与 responses 的**第二轮请求体**：`tool` → 紧跟带图 `user`，chat 为 `content` 数组含 `image_url`、responses 为 `input_image` 字符串 data URL；文案含工具名与文件名、不含 base64；并行工具调用时图像 user 消息在全部 tool 消息之后且为最后一条）；`tools/image/image_test.go` 7 例（工作区相对 + low 档缩放与 base64 字节自洽、`detail` 覆盖改目标长边、关闭缩放保留原尺寸、`~` 展开、七类错误不附图、definition/required 契约）；`repl/toolimage_test.go` 3 例（占位行在结果之后、通用回落同样带占位、无图不出现）。**真机取证（2026-10-09，`make build` + 真实网关 `内网网关`，400×300 红底+蓝矩形测试图）**：① responses（默认）：工具块三行为 `▸ read_image path: …` / `已读取 p4_read_image.png（400×300，1.1k）` / `[图 p4_read_image.png 1.1k]`，模型答「背景红 ≈ #ED1C24、矩形蓝 ≈ #1560E0，x 100–300 / y 85–220」；② chat（`-c` 临时配置 `api_protocol: chat`）：模型**自行传 `detail: high`**（标题行 `· detail: high`，验证覆盖生效），答「≈ #DC1E1E / ≈ #1C5FD6、水平居中垂直略偏上」。两条线均确实基于图像内容作答。**文档**：`AGENTS.md`（多模态条补 `read_image` 与"工具结果 + 紧跟 user 图像消息"机制、工具集条、`tools/` 结构行、文档状态行）、`README.md`（特性新增读图条、附图段补主动读图、工具表加 `read_image`）、`docs/design.md`（结构行、《多模态输入》新增《模型主动读图》段、工具实现枚举）、`docs/cache-probe.md`（工具顺序表加 `read_image`）、`docs/multimodal.md`（§6 表 P4 转 ✅、§7.5 状态转已实施 + 《实施记录》）。**验收**：`gofmt -l` 干净、`go build`/`go vet ./...`、`go test ./...` 与 `go test -race ./...` 全绿、`GOOS=darwin|windows go build` 通过、`render_audit` 15 PASS / 0 FAIL。
- docs(multimodal): 落档 P4「模型主动读图（`read_image`）」方案（**未实施**，`docs/multimodal.md` §7.5）。**约束**：chat 协议的 `role: tool` 消息**不能带图**（官方只允许 user/developer 消息与 responses 线的 `function_call_output`），故机制定为**工具结果 + 紧跟一条 user 图像消息**（assistant tool_calls → tool 文本 → user(Images) → 下一轮），两协议一致、不依赖 responses 专有形态。**实现面**：`agent/tools.go` 的 `ToolResult` 增 `Images []ImageRef`；`agent/agent.go` 的 `runTurn` 在 append tool 消息后按 `res.Images` 追加 user 消息（说明文案走 agent 常量、不内联 base64）；`repl/resize.go` 的缩放与 EXIF 探测**下沉到 `agent`**（`tools` 不能依赖 `repl`，agent 零内部依赖且只用标准库），`repl` 改薄封装；新包 `tools/image` 提供 `read_image{path, detail?}`（路径解析/格式/上限/缩放复用既有口径，单次一张），`tools.Standard` 默认纳入，`main` 传 `Workspace`/`MaxBytes`/`Resize`/`Detail`；`repl` 工具块通用渲染在结果后追加 `[图 <name> <size>]`；**不新增配置键**（复用 `image_max_bytes`/`image_resize`/`image_detail`）。**四项拍定（按推荐）**：默认进标准集、路径范围不限（与 `run_shell` 等价）、`detail` 可由模型指定（缺省用配置）、能力下沉 agent。**测试与验收**清单亦记于该节（agent 两协议请求体断言 tool→user+images、`tools/image` 单测、repl 渲染断言、真机让模型自读一张图）。**未改代码**：`gofmt -l` 干净、`go build`/`vet`/`test ./...` 全绿（纯文档）。
- feat(repl,config,docs): 多模态——本地预缩放（`docs/multimodal.md` 的 P3 预缩放部分提前落地；按评估结论只动 PNG/JPEG）。**策略**：`repl/resize.go` 的 `MaybeResizeImage(data, mime, detail, enabled)` —— 仅 `image/png` 与 `image/jpeg` 参与；超过目标长边才缩（**只缩不放**），目标长边由 `ResizeTargetSide` 按 `image_detail` 决定（`low` → 512、其余/留空 → 1300，对齐官方"更大则缩到约 1300²"）；box 平均降采样（零依赖）后按**原格式重编码**（PNG→PNG 无损保截图文字清晰、JPEG→JPEG `quality 85`）；缩放结果反而更大时保留原图。**两个安全口**：① **带 EXIF `Orientation ≠ 1` 的 JPEG 跳过缩放**（`jpegOrientation`/`exifOrientation` 手工解析 APP1/IFD，因为标准库不解析方向，缩放会让手机照片错位）；② **GIF/WebP 原样直传**（GIF 标准库只得首帧、缩放会静默截帧；WebP 无标准库解码器）。**集成**：`AttachOptions` 增 `Resize`/`Detail`，本地文件与 data URL 两条来源都在 `SniffImageMIME` 之后、`ImageDimensions` 之前调用，故 `Bytes`/`Width`/`Height` 全部记为**缩放后**（回显 `[图 名 大小]`、`imagesText`、token 估算随之准确）；`REPL` 新增 Option `WithImageBehavior(resize, detail)`（未设置时默认开启）与字段，`main` 传 `cfg.ImageResize`/`cfg.ImageDetail`；配置增 `image_resize`（`config.UI`，默认 true，example 与 `main_test` 比对表同步）。**测试**（`repl/resize_test.go` 6 例）：2000×1000 PNG 缩到 1300 长边与 low 档 512（保比）、小图/关闭开关/GIF/WebP 原样、带方向 6 的 JPEG 跳过而方向 1 的正常缩、`jpegOrientation` 对无 EXIF 与非 JPEG 回落 1、`ParseAttachments` 集成（元信息为缩放后尺寸与字节数、base64 长度自洽、关闭时保留原尺寸）、data URL 同样缩放且仍为合法 base64、`ResizeTargetSide` 表。**真机取证（2026-10-09）**：1,618,644 字节的 3000×2000 PNG 经真 pty REPL 附上，回显为 `[图 mm_big.png 512.1k]`（default `image_detail: low` → 512 长边，体积降约 2/3），模型正常应答。**文档**：`AGENTS.md` 多模态条、`README.md`（回显显示实际发送量 + 预缩放说明）、`docs/design.md`《多模态输入》补缩放段、`docs/multimodal.md` 状态与 P3 行转 ✅。**验收**：`gofmt -l` 干净、`go build`/`go vet ./...`、`go test ./...` 与 `go test -race ./repl/` 全绿。
- feat(repl,agent,main,docs): 多模态 P1（第二批）——`@path` 接线、回显行、`@` 补全与占位，**功能端到端可用**（`docs/multimodal.md` P1 ✅）。**接线**：`REPL.ask` 改走 `PrepareContent`（解析 + 纯图检查，失败报错且不发送）后交 `runTurn(ctx, agent.Content, t)`；`runTurn`/`turnloop` 签名改收 `agent.Content` 并调 `AskContent`；新增 Option `WithImageLimits(maxBytes, maxCount)`（`main` 传 `cfg.ImageMaxBytes`/`ImageMaxCount`，≤0 回落 `agent.Default*`）与 `REPL.attachOptions()`（工作区基准经 `cwdBase()` 活取 `Agent.Workspace()`，agent 缺位回落进程 cwd）。**`ask` 单发（D6）**：`main.go` 的 ask 分支同样 `PrepareContent` 后调 `AskContent`（不加 flag，纯图/校验失败走 `FailErr` + 退出码 1）。**回显行**：附件成功时先打一行 `[图 <名> <大小>]`（`KindDecor` + `Dim.Frame`，plain 档不显示）——因解析失败静默，这行是"图到底附上没有"的唯一可见反馈。**占位**：`historyText` 对带图消息前置同一占位（`/history` 与摘要行共用），纯图消息只显示占位。**补全（D2-c）**：`completer` 新增 `attachQuery`/`attachQueryCandidates`/`attachCandidates`/`hasImageExt`——行内 token 以 `@`（或 `@"`/`@'`）开头且行非 `/` 开头时触发，候选 = 目录（带尾 `/`）+ **图像扩展名文件**（png/jpg/jpeg/gif/webp），路径基准与 `/switch` 共用的 `candidateBase`（从 `switchCandidates` 抽出，行为不变），ghost 返回后缀、Tab 的 `Insert` 保留行首文本。**会话列表摘要**：`scanSessionFile` 对纯图 user 消息回落 `[图 n]`（`MsgSessionImageSummary`）。**测试**：`repl/attach_test.go` 增 6 例（`PrepareContent` 保留文本/纯图报错/无附件透传、`stripAttachTokens` 与 `imagesText`、`historyText` 带图与纯图、`@` 补全含引号与邮箱不触发、斜杠行不走 `@` 补全）；`agent/image_test.go` 增纯图摘要回落例。**真机取证（2026-10-09，`make build` + 真实网关 `内网网关`）**：① `tanya ask "@/tmp/mm_test.png 这张图里有什么？…"` → 模型准确报出红底 `#E61E1E`(74.48%) 与蓝色矩形 `#145ADC`(25.52%)、位置与像素尺寸；② 真 pty REPL 输入 `@/tmp/mm_test.png 用一句话描述这张图` → 先打印 `[图 mm_test.png 541B]`，随后模型答"红色背景、正中央有一个蓝色矩形的图片"；③ 会话文件确认内联 `"images":[{"mime":"image/png",…]`。**文档**：`AGENTS.md` 新增多模态输入约束条、`README.md` 新增 `@路径` 用法段（含上限/内联代价/回显说明）、`docs/design.md` 新增《多模态输入》一节、`docs/multimodal.md` 状态转 P1 ✅。**未做**：本地预缩放（评估结论：全格式缩放需新依赖 + GIF 截帧 + EXIF 方向风险，故推荐仅 PNG/JPEG 超阈值才缩、GIF/WebP 原样，留 P3）。**验收**：`gofmt -l` 干净、`go build`/`go vet ./...`、`go test ./...`、`go test -race ./repl/ ./agent/` 全绿、`GOOS=darwin|windows go build` 通过。
- feat(repl,config,docs): 多模态 P1（第一批）——`@path` 附件解析器与输入校验（`docs/multimodal.md` §4.3/§4.4；**尚未接线**到对话与 `ask`，故用户侧仍不可用）。**解析器（`repl/attach.go`）**：`ParseAttachments(line, AttachOptions) ([]agent.ImageRef, error)` 按拍定口径实现——只认**行首或空白后的 `@`**（`a@b.com` 天然不触发）、支持 `@"含 空格.png"`（单/双引号，未闭合忽略）、可多张按序；**解析不成功 → 静默跳过**（路径不存在、`~` 展开后不存在、非常规文件、读失败），**解析成功但校验不过 → 报错**（存在的文件但不是受支持格式 / 超 `image_max_bytes` / 超 `image_max_count` / 非法 data URL / 外链超长）。**来源三分支**：本地文件（`~` 与相对路径按 `Workspace` 回调活取的工作区解析，`os.Stat` 必须常规文件）、`http(s)` 外链（只存 URL、限 `MaxImageURLLen`=8192 字符、名字取末段）、`data:image/<子类型>;base64,` 直给（校验前缀与 base64 合法性、内容再嗅探一次）。**格式与尺寸**：`SniffImageMIME` 用 `http.DetectContentType` 按**内容**嗅探并归一到 JPEG/PNG/GIF/WebP（`image/jpg` → `image/jpeg`，官方只认这四种）；`ImageDimensions` 对 png/jpeg/gif 走标准库 `image.DecodeConfig`（含空导入注册），对 WebP 用**自写的头解析**（`webpDimensions`：VP8X 画布 24 位宽高 +1、VP8 有损帧头起始码校验后 14 位宽高、VP8L 无损 0x2f 签名后 28 位打包值，均做长度与魔数校验，失败返回 0/0 由估算层兜底 1024）——**零新依赖**，P1-a 头解析在三选一路线（仅 PNG/JPEG 缩放、GIF/WebP 原样）下仍有价值。**常量**：默认值单点定义在 `agent`（`DefaultImageMaxBytes` = 10 MB、`DefaultImageMaxCount` = 4，与 `DefaultArchiveThreshold` 同处理），`config.UI` 增 `image_max_bytes`/`image_max_count`（仅 yaml、`Load` 后 <1 回落默认、`config.example.yaml` 与 `main_test.go` 比对表同步）。**错误文案**：`repl/messages.go` 增 `MsgImageTooMany`/`MsgImageTooLarge`/`MsgImageBadFormat`/`MsgImageURLTooLong`。**测试**（`repl/attach_test.go` 10 例）：token 边界（行首/空白/邮箱/引号/未闭合/裸 `@`）、缺文件静默、非图像报错、本地图（元信息 + 两次出现 + 原始字节数）、工作区与 `~` 解析、大小与张数上限、外链（保留原串 + 超长）、data URL（尺寸/非法 base64/非图像类型/内容非图像）、`SniffImageMIME`/`normImageMIME`、`webpDimensions` 三种头 + 短数据 + png 尺寸。**未做（P1 剩余）**：把解析接进对话路径与 `ask`（D6）、`@` 触发路径补全（D2-c）、附件回显行、`/history` 与列表摘要占位、本地预缩放（待定，评估见 §4.3 与 P3）。**文档**：`docs/design.md` 配置表加两行、`docs/multimodal.md` 状态行与 §4.4 同步、`AGENTS.md` 未实施行口径更新。**验收**：`gofmt -l` 干净、`go build`/`go vet ./...`、`go test ./...` 全绿。
- feat(agent,config,docs): 多模态 P0——图像数据模型与两协议 wire 转换（`docs/multimodal.md` §6 的 P0，输入面 P1 未做，故用户侧尚不可用）。**数据模型**：新增 `agent/image.go` 的 `ImageRef`（`mime`/`data`(base64)/`url`/`name`/`bytes`/`width`/`height`/`detail`）与 `Message.Images []ImageRef`（`json:"images,omitempty"`，只挂 user 消息）；`ImageRef.URLValue()`（Data 优先、缺 MIME 回落 png、无 Data 用 URL）、`DetailValue(fallback)`（归一化 + 回落）、`Present()`、`NormalizeImageDetail`/`ImageDetails`。**wire（纯文本路径逐字节不变，有 golden 断言）**：`chatRequest.Messages` 由 `[]Message` 放宽为 `[]any`——`chatWireMessages(messages, detail)` 对无图消息仍放入原 `Message` 结构（序列化结果与改动前逐字节相同），对**带图 user 消息**改用 `chatPartsMessage`（`content` 为 `[{type:text,…},{type:image_url,image_url:{url,detail}}]`）；`buildResponsesInput(messages, detail)` 的 user 分支抽 `responsesUserContent`，带图时追加 `{type:input_image,image_url:"<字符串>",detail}`（`image_url` 是字符串、`detail` 同级——与 chat 的形状差异按官方文档区分）。**缓存不变性**：两协议纯文本请求体与改动前逐字节一致（`TestChatWirePlainTextShapeUnchanged`/`TestResponsesInputPlainTextUnchanged` golden）。**token 估算**：`estimateImageTokens(w,h)` 按 DeepSeek 官方缩放规则（像素 clamp 到 [544², 1300²]）线性折算（1300²/1024 ≈ 1650 像素/token），尺寸未知兜底 1024；`totalTokens` 计入 `Message.Images`。**落盘陷阱修复**：`agent/session.go` 的 `scanSessionFile` 行缓冲上限由硬编码 1 MB 提到新常量 `MaxSessionLineBytes = 64 MiB`——内联 base64 单图即可超 1 MB，旧上限会让 `/load` 选择列表条数与摘要静默残缺（`TestScanSessionFileHandlesLargeImageLine` 用 2 MB 单行钉住）。**入口**：`Agent.AskContent(ctx, Content{Text, Images}, sink)` 新增（`Ask` 变为其薄包装），`Content` 是新的输入结构。**配置**：`agent.Config` 增 `image_detail`（默认 `low`，`config.Default()` 的 `DefaultImageDetail`、`TANYA_IMAGE_DETAIL` env、`NormalizeImageDetail` 归一化、`Validate` 对非法值报错 `MsgBadImageDetail`），`config.example.yaml` 同步（`main_test.go` 比对表加 `image_detail` 行）。**测试**（`agent/image_test.go` 11 例 + `agent/mock_test.go` 的 `wireRole`/`wireMap` 辅助，替换 4 处 `req.Messages[i].Role` 直接字段访问）：wire 形状三种（纯文本/带图/detail 与来源优先级）、非 user 图像被丢弃、responses 两种、`AskContent` 落盘与请求体、`LoadSession` 保留图像、大行扫描、估算表（含 0/1×1/544²/1300²/5000² 边界）、helper 与 `Validate`。**文档**：`AGENTS.md` 配置条 13 → 14 项、`docs/design.md` 配置清单与配置表加 `image_detail`（README 的功能说明待 P1 输入面落地后统一写）。**验收**：`gofmt -l` 干净、`go build`/`go vet ./...`、`go test ./...` 与 `go test -race ./agent/` 全绿。
- docs(plan): 新增 `docs/multimodal.md`——多模态（图像）支持规划稿（**已拍板、未实施**，代码零改动；D1–D7 于同日拍定，见下）。**依据**：上游网关的 agent 指南（端点 `GET /api/guide.md`，源文件在网关仓库 `internal/admin/guide.md`；其 2026-10-08 实测记录）——`/v1/chat/completions` 用 `image_url` **对象**（`detail` 在对象内）、`/v1/responses` 用 `input_image` + **字符串** `image_url`（`detail` 同级），网关原样透传、不校验不降级，请求体上限 128 MB；图像须放 `user` 消息（DeepSeek 对 system/assistant 图像 400）；`detail` 与 png/jpg/gif 在 deepseek/glm_coding/opencode_go/xiaomi_token_plan 四类后端实测均被接受。**范围裁定**：v1 只做**用户侧图像**（本地文件/http(s) 外链/data URL → 随下一条消息发出），`file`/视频/音频、工具产图、模型输出图像一律不做——`file` 形态随厂商而异且 `file_id` 是厂商账号级产物不可迁移，只有 `image_url`/`input_image` 跨后端通用。**方案要点**：`Message` 增 `Images []ImageRef`（`content` 保持纯文本语义）；两协议 wire 转换点分别是 `chatWireMessages` 与 `buildResponsesInput`，**纯文本请求字节逐字节不变**（缓存不变性）；落盘推荐内联 base64（归档/`load`/`fork`/noSave 全自动，代价是会话文件膨胀）；配置新增 `image_detail`（agent.Config）、`image_max_bytes`/`image_max_count`（config.UI）。**规划期实测发现（重要）**：`agent/session.go` 的 `scanSessionFile` 用 `bufio.Scanner` 且行上限只设到 **1 MB**（`sc.Buffer(64 KB, 1 MB)`）——内联 base64 单图即可越界，会让 `/load` 选择列表的条数与摘要**静默残缺**（调用处 `si, _ :=` 忽略 err），故方案把它列为 P0 硬前置（提到独立常量，建议 64 MB，且不依赖配置包以保 `agent` 零加载机制）。**分阶段**：P0 数据模型+wire+扫描缓冲+`image_detail`+估算函数、P1 `@path` 解析器与补全（无斜杠命令改动）、P2 文档与真机冒烟（真图走 `内网网关` 两协议）、P3 可选（blob 化、压缩、工具产图）。**拍定（2026-10-09，同日）**：D1 **内联 base64 进 jsonl**；D2 **行内 `@path` 语法、不新增斜杠命令**（避免命令面三处同步与中途扩展风险），细则为「文本**保留** `@path`（历史 append-only，一旦发出前缀即固定，故无缓存抖动问题）＋ 解析失败**静默按普通文本**＋ 解析成功但校验不过（非受支持格式/超限）**报错**＋ 成功附加打**回显行**（否则静默失败不可见）＋ `@` 触发**路径补全**（与 `/switch` 同口径）＋ 含空格路径用**引号**（`@"my shot.png"`）＋ 只在对话输入行解析、`:` 前缀行先剥前缀」；D3 本地估算**参考 DeepSeek 官方文档算法**——官方 `guides/vision` 给出缩放规则（总像素 <544×544 放大、更大则缩到约 1300×1300，保比）与**每图上界 1024 tokens**、`quick_start/token_usage` 的精确计算器为前端 JS（**闭式未公开**，本次查证未取到），故落地为「按官方缩放规则算缩放后像素 ÷ 1650（由 1300²/1024 反推）、clamp ≤1024、尺寸未知**兜底 1024**」，并在 P2 用真机 `usage.prompt_tokens` 反推校准；官方限制一并入档（格式 JPEG/PNG/GIF/WebP 按内容嗅探、外链 URL ≤8192 字符、请求体 48 MiB、单图 32 MiB、单请求 ≤600 图、最大边 8192 px）；D4 `detail` 默认 **`low`**；D5 **纯图消息不允许**（报错提示需随文本发出）；D6 **`ask` 单发支持附图、复用同一 `@path` 解析且不加 CLI flag**；D7 **支持 http(s) 外链与 data URL**（外链只存 URL 不下载）。`AGENTS.md`《文档》的未实施行同步登记。**验收**：纯文档改动，`gofmt -l` 干净、`go build`/`vet`/`test ./...` 全绿（代码路径零变化）。

## 2026-09-30
- fix(repl,docs): `/switch` 成功切换工作区时补上旧会话收尾块，并去掉误导性措辞（用户要求）。**问题**：`handleSwitch` 只打印 `已切换工作区：<旧> → <新>（当前会话已放弃）` 与 `会话目录: <路径>`——①旧会话（id、时长、消息数、用量、**已落盘文件路径**）没有任何收尾输出，收尾块此前只存在于退出路径；②该行取的是切换**后**的 `SessionDir()`，却是「会话目录」措辞，读起来像旧会话落点；③「当前会话已放弃」让人以为会话内容被丢弃，而实际只是让位（旧历史在回合边界已 append-only 落盘、文件保持原样，且切走后不再出现在 `/load` 列表里）。**改法**：`handleSwitch` 在调用 `SwitchWorkspace` **之前**抓 `r.farewellData()` 快照（切换后 `store` 已被替换，`SessionID()`/`SessionFile()` 立即指向新会话，旧值必须提前取）、**成功之后**才 `emit` 退出同款 `farewellText` 块（`KindDecor`，复用零新增文案；失败路径不打印任何收尾块，故「失败时原工作区与会话不动」的既有测试口径不变），随后打印切换报告，最后 `r.started = time.Now()` 重置计时起点（否则第二次切换与随后的退出会累计整段 REPL 时间）。**文案**：`MsgSwitchDone` 去掉「（当前会话已放弃）」→ `已切换工作区：%s → %s`；`MsgSwitchDir` 改 `新会话目录: %s` 点明是切换**后**的落点；`/help` 的 `/switch` 行同步为「先收尾旧会话」（review 补，原「放弃当前会话」易误解为丢弃内容）。**测试**（`repl/switch_test.go`）：`TestSwitchCommandSwitchesWorkspace` 改断言「收尾块在前（含旧 id、无文件行——未落盘）、切换报告为结尾、`r.started` 已重置」；新增 `TestSwitchRetireKeepsOldFile`（手工落盘后切换 → 收尾块含 `会话文件 <homePath>`、新会话目录已变、报告含 `MsgSwitchDir`）与 `TestSwitchRetireNoSave`（`agent.NoSave(true)` → 文件行为 `MsgFarewellNoFile`、无目录行）；`TestSwitchCommandKeepsStateOnFailure`（失败零输出）与无参、nil-agent 三例原样保留作回归。**真 pty 取证**（`make build` + 自建 pty 逐键注入）：`/switch /var/tmp` 输出顺序为「会话 20261008-183150 · 时长 2.0s · 消息 0 条 / 用量 无（未收到 API usage） / 已切换工作区：/tmp → /var/tmp / 新会话目录: ~/.local/share/tanya/workspaces/var-tmp-7ad74bca/sessions」，随后 `/exit` 的收尾时长为 1.5s（= 切换后时长，重置生效）；`/switch /nope` 只有错误行、无收尾块。**文档**：`AGENTS.md`（`/switch` 约束条补「先按退出同款收尾块报告旧会话再放弃、重置计时起点」）、`docs/design.md`（《退出收尾》改名《退出与切换收尾》并写明两处出口与快照必须前置的理由、时长口径补 `/switch` 重置、`/switch` 条目补收尾与「新会话目录」措辞）、`README.md`（退出收尾段、命令表 `/switch` 行、会话按工作区段三处）、`docs/session-archive.md`（退出收尾行的适用面）。**review 补记（同 commit）**：复核归档只读态时发现**既有文档错误**——`docs/design.md`《退出与切换收尾》与 `docs/session-archive.md` 的「归档只读态文件行显示 `会话文件 未写入（不落盘模式）`」自 3f5a86a（2026-09-18）写下起即与代码不符：`store.frozen` 不置 `disabled`，`NoSave()` 为 false、`SessionFile()` 为空、`load` 归档时 `store.file` 被清空故 `SessionID()` 亦为空——实际输出是**会话行退化为 `时长 … · 消息 … 条`（无 id）、文件行整体省略**；「未写入」只有 `-n`（`store.disabled`）链路才出现（session-archive §10 的 `-n` 冒烟链路本身正确，错在把它泛化到默认模式）。已按实测口径改正两处文档，并新增 `TestSwitchRetireArchivedReadOnly`（归档只读 → `/switch`：无 id、无文件行、`时长` 开头、切走后新 store 可写故仍有 `新会话目录` 行）钉住该行为。**验收**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿（18 包）。
- fix(repl): 归档确认同样改为「空输入回车默认同意」（用户要求，接上一条的 init 口径）——`/archive` 与启动自动归档共用的 `现在归档？` 提问，提示由 `[y/N]` 改 `[Y/n]`（`repl/messages.go` 的 `MsgArchiveConfirm`），`repl/archive_flow.go` 的 `archiveConfirmed` 把空答案并入同意分支（`case "", "y", "yes"`）。**EOF 仍为取消**（与 init 一致、且此语义早有测试守护）：`readConfirm` 返回空行 + 错误时先补换行、打印 `MsgArchiveCancel` 并 `return`，不再落入同意判定——否则 `^D`（或输入源立即 EOF）会被空答案分支当成默认同意而静默落卷。`n`/`no` 与任何其它输入照旧取消。**测试**：`repl/archive_test.go` 新增 `TestHandleCommandArchiveEnterDefaultsYes`（`typed("")` 只发一个 Enter → 归档卷落盘、卷内 id 正确、无取消提示、无错误输出、确认答案不入输入历史），`TestHandleCommandArchiveConfirmEOF` 与 `TestHandleCommandArchiveCancel` 原样保留作回归；`repl/autoarchive_test.go` 的样本分布随之调整——`TestAutoArchivePromptAccept` 增空答案 `""`、`TestAutoArchivePromptDecline` 去掉 `""`（该样本原属「空行 = 取消」，现在语义反转）。**变异复验**：①`archiveConfirmed` 去掉 `""` → 回车用例与自动归档 accept 用例同时失败；②去掉 EOF 早退 → EOF 用例失败（会真落卷）；两处均被拦。**文档**：`README.md`（`/archive` 二次确认条 + 启动自动归档示例块改 `[Y/n]` 并说明回车即同意）、`docs/design.md`《斜杠命令》与《终端输入》两处 y/N 口径、`docs/session-archive.md` 行为表两行（`/archive` 输出、启动自动归档）。**裁决口径**：归档写卷虽是破坏性动作，但命令本身由用户显式发起（`/archive` 或阈值触发的启动询问），回车默认执行与 init 保持一致；要取消仍可敲 `n`。**验收**：`gofmt -l` 干净、`go build`/`vet ./...`、`go test ./...` 全绿；真 pty 手工冒烟未做（分支收窄，测试覆盖回车/`n`/EOF 三条路径 + 自动归档两条）。

- fix(repl): `tanya init` 的忽略文件确认改为「空输入回车默认同意」（用户要求）——旧策略是 `[y/N]`（仅 `y`/`yes` 为真，回车即拒绝），与 init「一次性搭好工作区、顺手把 `.tanya/` 排除出版本控制」的默认意图相反，多数用户需手动敲 `y`。改动：`repl/initflow.go` 的 `askIgnore` 把空答案并入同意分支（`case "", "y", "yes"`）；**EOF 仍为拒**——新增早退「读到 EOF 且无内容（`^D`/`/dev/tty` 立即结束）即 `return false`」，防止无实际输入时按默认值静默建文件（旧实现仅补一个换行后落入 `default` 拒绝，语义与现在一致，此处只是把它显式化、不被空答案分支吞掉）；`n`/`no` 与任何其它输入仍为拒。`repl/messages.go` 的 `MsgInitAskIgnore` 提示由 `[y/N]` 改 `[Y/n]`。**范围（初版）**：只动 init 提问；`/archive` 与启动自动归档的 `现在归档？[y/N]`（`MsgArchiveConfirm` + `archiveConfirmed`）当时保持回车即取消，随后按用户要求一并改为默认同意（见本分节下一条）。**测试**：`repl/initflow_test.go` 的 `TestRunInitDeclined`（原先以回车为样本）拆为 `TestRunInitEnterDefaultsYes`（回车 → `InitCreated` + 文件确实落盘）、`TestRunInitDeclined`（`n\n`/`no\n` → `MsgInitSkipDeclined` 且不落盘）、`TestRunInitEOFDeclined`（空 `io.Reader` 非 nil、模拟 tty 打开后立即 EOF → 拒绝且不落盘；注意不能用 `runInitStrip(…, "")`，该形参的空串表示「无 tty」而非 EOF）。**变异复验**：①从同意分支去掉 `""` → 回车用例失败；②去掉 EOF 早退的 `return false` → EOF 用例失败；两处均被拦。**文档**：`docs/design.md`《init 模式》忽略文件条写明 `[Y/n]`、回车默认同意与 EOF 为拒，`README.md` 初始化段同步。**验收**：`gofmt -l` 干净、`go build`/`vet ./...`、`go test ./...` 全绿；真 `/dev/tty` 下的手工冒烟未做（改动为分支收窄，测试已覆盖三条路径）。

## 2026-09-28
- refactor(agent,repl,docs): agent 事实流与事件切面 B 方案——删死事件、回合结算事件化、通知降为旁路消费者、首字指标移出 `agent`（`docs/agent-event-seams.md`，方案与四处执行偏差见该文 §14）。**诊断（本轮评估实测）**：`agent` 全部发声点 13 处**只服务一个消费者**（`repl` 渲染），6 处事实各走专用通路（出站请求、回合结算、落盘、会话变更、配置变更、工具执行内部）；`EventUsage`/`EventToolCall` 已**零非测试消费者**（「发了没人要」）。**`agent`**：①**删 `EventUsage`**（零消费者 + 信息已被 `EventResponse.Response.Usage` 覆盖；**连带删 `Event.Usage` 字段**——commit 前复查发现其为死字段：13 个发声点无一设置、全仓零读取），`EventToolCall` 加「当前无消费者，属预留」注释（并行工具，`docs/shell-tool.md` 已登记）；②新增 **`EventTurnEnd`** + `TurnInfo{Duration, Failed, Interrupted}`——`Ask` 拆出 `ask(ctx, sink, mark)` **收敛为单出口**，在唯一出口发事件，覆盖成功/失败/中断三条路径（`Duration` 起点只有 `Ask` 知道，属**事实**）；③新增 **`Sinks(list ...EventSink) EventSink`** 组合器（形态照 `repl/notify.go` 的 `Notifiers`：过滤 nil、0/1/N 分支），是「多消费者/旁路监听」的唯一机制——**同步串行、装配期固定、顺序即因果**，不引入订阅表（订阅表是运行期可变状态，即 god object 入口）；④**首字指标移出**：`ResponseInfo` 删 `FirstEvent`/`FirstReasoning`/`FirstContent`（实测只被 `repl/toolview.go` 消费，`FirstReasoning` 零消费者），`RequestStat` 整体删除、改 `Message.Duration time.Duration`（`json:"-"`），`llm.go`/`llm_responses.go` 的首字计时变量一并删除。**`repl`**：⑤**通知降为旁路消费者**：新增 `notifySink`（消费 `EventTurnEnd`+`!Interrupted` → `NotifyTurnDone`、`EventToolStart{Interactive}` → `NotifyNeedInput`），`turnloop.go` 改 `agent.Sinks(sinkWrap, notifySink)`（**渲染在前**：`EventToolStart` 的 ack 握手保证工具块先上屏才响，与改动前时点一致），删 `turn.End` 与 `turn.notifyNeedInput` 两处硬编码触发；⑥新增 **`respTiming`**（`observe` 按 `EventKind` 推进：`EventRequestStart` 重置、`EventReasoning`/`EventReasoningEnd`/`EventToolCall` 记 TTFT、`EventContent` 记 TTFT+TTFC），`RenderResponseInfo` 改收 `ttft, ttfc`，`toolView` 的响应分支抽为 `Response(info, ttft, ttfc)`；时钟可注入（`timing.now`，同 `heartbeat.now` 先例），故字节基线仍确定。**四处执行偏差（就地记录）**：①**`Sinks` 不做 panic 隔离**（原写"`recover` 收口在 `Sinks` 内"）——它在热路径上（每个 delta 一次调用），`recover` 会给每次调用加 defer，且唯一消费者是 `repl` 自己的代码、吞掉 panic 只会掩盖 bug；约定改为「消费者不得 panic 逃逸（需要隔离的旁路自行 recover）」。②**`TurnInfo` 字段收窄**为 `{Duration, Failed, Interrupted}`——原定还含 `Usage`/`Kept`/`HistoryLen`，三者无消费者（用量在 `EventResponse` 已有），按「无消费者不新增」同一判据删。③**修正一处实施缺陷**：把 TTFT/TTFC 放进 `toolView` 是错的——`turn.Handle` 拦截 `EventContent`/`EventReasoning` 走 markdown 管线、**不转发给 `toolView`**，真实 REPL 路径下正文/思维链事件到不了它（真 pty 实测**第二段请求 TTFT 直接消失**），改为「**谁看见完整流谁计时**」（REPL 是 `turn`、`ask` 单发是 `toolView`，二者共用 `respTiming`，`turn` 显式传给 `view.Response`）。④**`TTFT` 语义微调（可观测变化）**：responses 协议旧实现把 `firstEvent` 置在 SSE 回调**入口**，任意帧都记时（≈「首帧到达」）；新实现只认产出 `agent.Event` 的流式事件，即「**首个模型产出增量**」——chat 协议口径本就如此，两协议由此对齐。**验证**：`gofmt -l` 干净、`go build`/`vet ./...`、`go test`/`-race ./...` 全绿、`GOOS=darwin|windows go build` 通过、`render_audit` **15 PASS / 0 FAIL**、`go list -deps ./agent` 仍零内部依赖、`rg 'EventUsage|FirstEvent|FirstReasoning|FirstContent|RequestStat'`（非 docs/CHANGELOG）零命中；**真 pty 目视**（`--sse-delay 0.15 --dump clean-tool-short`）：第 1 段 `↳ TTFT 155ms · 607ms · prompt 100 · completion 20`、第 2 段 `↳ TTFT 2ms · TTFC 2ms · 303ms · …`（偏差③修正前该行无 TTFT）。**新增用例**：`agent` 的 `TestAskEmitsTurnEndOnce`（含工具调用的一回合有两次请求、恰好一次 `EventTurnEnd` 且为末事件）、`TestAskTurnEndFlagsOnFailureAndInterrupt`、`TestSinksFanOut`/`TestSinksDegenerate`、`TestChatStreamRecordsDuration`、`TestResponsesToolCallOnlyRecordsDuration`；`repl` 的 `TestToolViewComputesTTFTAndTTFC`（含新请求重置计时、正文即首事件时不显 TTFC）、`TestToolViewNoTimingWithoutRequestStart`、`TestRunTurnNotifiesThroughSink`（真实回合经 `r.ask` 锁住接线）。**裁定不做**（重启条件记在方案 §5.1）：会话级 observer、`EventSession`/`EventConfig`/`EventRequest`/`EventPersisted`、`AsyncSink`（均无发射点/无消费者）、工具进度 + 多块渲染（与并行工具同源）、订阅表、进程级总线、**事件溯源**（只暴露切面、不搬落盘/统计所有权，保 `Ask` 的「返回即已落盘」原子性契约与 `InterruptError.Kept` 依赖的 history 所有权）、呈现粒度语义化、驱动/传输抽象。**文档**：`AGENTS.md`（通知条改「触发由事件流驱动」+ 新增「事件扇出只有 `agent.Sinks` 一个机制」约束条）、`docs/design.md`（chat/responses 流式解析去首字计时并改 `Message.Duration`、《Agent Loop》补 `EventTurnEnd`/`Sinks`/事实与派生判据与「新增事件必须同批带消费者」、《状态行》补 `respTiming` 与「谁看见完整流谁计时」、《终端通知》触发语义改 `notifySink` + 时长双口径说明）、`docs/repl-replay-rendering.md`（`Stat` 已删的更正指针）、`docs/agent-event-seams.md`（状态转落地、§13 裁定记录、§14 落地记录）、`docs/todos.md`（条目按本文件约定删除）。
- docs(plan): 新增 `docs/agent-event-seams.md`——agent 事实流与事件切面的诊断与收缩后的方案（**评估稿，待确认最后一项，未实施**）。**诊断**：`agent` 全部发声点 13 处（`llm.go` 5 + `llm_responses.go` 5 + `agent.go` `runTurn` 4），实测**只服务一个消费者**（`repl` 渲染）；`EventUsage`/`EventToolCall` **全仓零非测试消费者**（「发了没人要」）；6 处观测盲区——①出站请求（`ChatStream(ctx, buildMessages(), sink)` 无事件）②回合结算（`repl/turn.End` 自己掐表）③落盘（`a.save()` 内部、错误被 `_ =` 吞）④会话变更（`/new` `/load` `/fork` `/switch` 无事实）⑤配置变更（`SetModel`/`SetReasoningEffort` 静默）⑥工具执行内部（`Tool.Invoke` 无 sink，长命令零反馈）。结论：**不是缺总线，是缺「事实完备性 + 扇出机制」**——单生产者 × N 消费者属 fan-out，机制是**装配期固定的组合器**（与 `WithTools`/`present.Registry` 同语义），订阅表是运行期可变状态即 god object 入口，裁定不做。**两项裁定（2026-09-28）**：①**工具进度切面不做**——`EventToolChunk` 的消费者只能在 `repl` 侧（多块工具渲染），而 `repl/toolview.go` 现为单块状态机、`docs/shell-tool.md` 已把「多块」列为**并行工具**的届时改动，两者同源，合并为一个课题更省；②**会话级 observer 不引入**——它要服务的四项事实现无任何消费者，且四项的调用方在调用点全部已知（`Fork()` 返回新 id、`SessionID()` 可读、`SetModel` 返回 error），缺的只是「没进统一流」；对回合 trace 无影响（会话操作不在回合内），降级为**已接受的缺口**。**连带收缩**：observer 是 `EventSession`/`EventConfig` 的唯一发射点、也是 `EventRequest`/`EventPersisted` 的唯一消费者 → 四项连同 `AsyncSink` 助手**一并撤销**（理由记在方案 §5.1，含**重启条件**：出现真实旁路消费者时四项连同 observer 一起恢复，且恢复时四项都有消费者，不重蹈 `EventUsage` 覆辙）。收缩后只剩三项，分两案待裁定：**选项 A 纯清理**（删 `EventUsage` + `ResponseInfo` 首字指标移出 `agent`）／**选项 B**（A + `EventTurnEnd` + `agent.Sinks` 组合器 + 通知降为 sink，**推荐**——`notifySink` 是真实旁路消费者而非投机，同时是「旁路监听」的最小可验证实例；将来要 observer 只需给组合器在装配期加成员，**不改 `agent` 契约**）。**保留项**：`EventTurnEnd{Duration,Usage,Failed,Interrupted,Kept,HistoryLen}`（回合唯一出口；`Duration` 只有 `Ask` 知道起点，属**事实**）；**删 `EventUsage`**（零消费者 + 信息已被 `EventResponse.Response.Usage` 覆盖，属重复）；留 `EventToolCall` 并注明「当前无消费者、属预留」。**指标归属清理**：`ResponseInfo` 的 `FirstEvent`/`FirstContent`/`FirstReasoning` 实测只被 `repl/toolview.go:102-106` 消费（`FirstReasoning` 零消费者、仅测试断言），且完全可由事件流重建，属**派生量而非事实**（对比 `Duration` 只有 LLM 层知道起点）——改由渲染侧从 `EventRequestStart` 起计时（`EventContent` 首次到达即 TTFC），`RequestStat` 收窄为 `Duration`；`render_audit` 的 TTFT/TTFC 断言随之改为「存在性 + 单调性」。**通知降为 sink**（选项 B）：删 `repl/flow.go:243,253` 两处硬编码触发与 `turn.notifyNeedInput`，改由 `EventToolStart{Interactive}` 与 `EventTurnEnd{Failed,Interrupted}` 驱动（时长口径：通知用 agent 回合时长，渲染分隔线继续用 `turn` 自计时，差异毫秒级，口径已写明以免将来被当成 bug）。**分阶段**：两案共用 A1/B0（删 `EventUsage`）与 A2/B3（指标归属清理）；选项 B 另有 B1（`EventTurnEnd` + `Ask` 收敛单出口 + `Sinks`）与 B2（通知降 sink），依赖 B1→B2。**不做**：进程级总线/订阅表、会话级 observer、事件溯源（只暴露切面、不搬落盘/统计所有权，保 `Ask` 的「返回即已落盘」原子性契约与 `InterruptError.Kept` 依赖的 history 所有权）、`AsyncSink`、工具进度、事件序列化协议/版本化、把颜色宽度门禁放进事件、呈现粒度语义化、驱动/传输抽象。**风险**：R3 记录本方案已被「新增无人消费的事件」坑过一次（`EventUsage`/`EventToolCall`），故各阶段验收强制新事件/新机制同 commit 带上消费者——**若采选项 A 则连 `Sinks` 也不做**（无消费者的机制同属坏账）。`docs/todos.md` 登记两案阶段与待裁定 C1。**未改代码**（纯文档，代码路径零变化）。
- docs(design): `docs/design.md`《LLM 接入》新增《出站 UA（自报家门）》——把现行 UA 的**规范依据、参照实现与不做的项**落档（**纯文档，代码零改动**）：**规范**：依据 **RFC 9110 §10.1.5**（已核对 rfc-editor.org 原文：`User-Agent = product *( RWS ( product / comment ) )`、`product = token ["/" product-version]`、注释按 §5.6.5 括号包裹、该节要求「除非显式配置为不发，UA SHOULD 出现在每个请求上」；同节序号亦记入 §10.1.2 `From`）；`tanya/<版本> (+<仓库 URL>)` 即「一个 product + 一个注释」的最小合规写法。**参照实现**：`deepseek-ai/deepseek-harness` 的 `packages/llm/llm/src/attribution.ts`（`userAgent()` = `${product}/${version} (+${url})`、默认 identity 三字段、版本读自家 `package.json`）与其设计文档 `.agents/notes/implemented/architecture/2026-06-21-mandatory-app-attribution-headers.md` 的四条裁定——①只放公开产品事实（禁 secret/路径/session/prompt/用户标识，任何 per-request 因素不得影响）；②版本不手抄（Go 的等价物是 `-ldflags -X` 注入 `config.Version`）；③不把 provider 私有头当通用约定（显式拒绝 OpenRouter App Attribution 的 `HTTP-Referer`/`X-OpenRouter-Title`/`X-Title`/`X-OpenRouter-Categories`）；④`From` 可留待将来显式配置、不得凭空编造。另记**与 dsh 的差异**（dsh 强制不可关，tanya 保留 `user_agent`/`TANYA_USER_AGENT` 覆盖口）与**三个对照形态**（pi 的 `product/version (平台; 运行时; arch)`、Anthropic JS SDK 的 Stainless 式 `Product/JS <ver>` + `x-stainless-*` 侧头、opencode 无产品 UA 只走 `x-opencode-*` 侧头），以及**四项不做**（不伪造他方身份、默认值不带动态平台段、不发 `From`、不按 provider 特化）。配置表的 `user_agent` 行补指向该节的指针。**验收**：`gofmt -l` 干净、`go build`/`vet ./...`、`go test ./...` 全绿（纯文档改动，代码路径无变化）。
- feat(agent,config,main,docs): 出站 UA 去掉伪装，改按 dsh 式自报家门——默认 `tanya/<版本> (+https://github.com/LaoQi/tanya)`：原默认 `pi/0.85.0 (linux; node/v22.14.0; x64)`（伪装，避风控）取消；格式照 `deepseek-ai/deepseek-harness` 的 `packages/llm/llm/src/attribution.ts`（`userAgent()` = `${product}/${version} (+${url})`，依据 RFC 9110 §10.1.5 的 product + comment 写法；其 Agent Note `2026-06-21-mandatory-app-attribution-headers.md` 的口径：强制、不可关闭、只放公开产品事实、版本从包 manifest 读而不手抄、不跟 OpenRouter 的 `HTTP-Referer`/`X-Title` 那套）。**`agent`**：新增唯一格式源 `agent.UserAgent(version)`（产品名 `UserAgentProduct`=`tanya`、`UserAgentURL`=`https://github.com/LaoQi/tanya`），**删除裸常量 `DefaultUserAgent`**（避免「第二处默认」漂移；`agent` 仍不感知版本、零依赖不变）。**版本注入**：新增 `config.Version`（包级，`main` 在既有 `repl.Version = version` 同处赋值，同一份值即 `-v` 与 `Makefile`/`install.sh` 的 `git describe --tags --always --dirty` 注入的 `main.version`），`config.Default()` 与 `config.Load` 的空值兜底都改走 `agent.UserAgent(config.Version)`；未注入（裸 `go build`/`go run`）即 `dev`。覆盖链不变：`user_agent` yaml > `TANYA_USER_AGENT` env > 默认（显式设置后原样发送，不再套格式），`agent.Config` 仍 13 项、键名/env 名不变。**示例配置**：`config.example.yaml` 的 `user_agent` 由显式伪装值改为**注释掉的默认值** `# user_agent: tanya/dev (+https://github.com/LaoQi/tanya)` + 一行格式说明，`main_test.go` 的 `TestConfigExampleMatchesDefaults` 比对表随之删去 `user_agent` 行（注释键本就不参与，「示例显式键必须纳入比对」的不变量仍成立）。**测试**：6 处夹具（`agent/fixtures_test.go`、`tools/tools_test.go`、`repl/{settle,sessrow,turnloop,autoarchive}_test.go`）的 `agent.DefaultUserAgent` 改 `agent.UserAgent("dev")`；`agent/ua_test.go` 的 header 用例改与 `cfg.UserAgent` 比对并新增 `TestUserAgentFormat`（含空版本）；`config/config_test.go` 的默认 UA 钉子改为「前缀 `tanya/` + 含 `(+url)` + 等于 `agent.UserAgent(Version)`」，并新增 `TestDefaultUserAgentFollowsVersion`（改 `Version` 即改默认 UA，反向可拦）。**文档**：`AGENTS.md` UA 条、`docs/design.md` 配置表 `user_agent` 行 + 《配置分层》新增 `config.Version` 条。**未动**：`scripts/cache_probe.py`/`scripts/chat_reason_probe.py` 各自的 UA 常量（探针脚本自用，与 tanya 出站无关）。**验收**：`gofmt -l` 干净、`go build`/`vet ./...` 通过、`go test ./...` 与 `agent`/`config`/`main` 包 `-race` 全绿、`tanya config | diff - config.example.yaml` 为空；**出站取证**（本地 HTTP 服务抓 `User-Agent` 头）：裸构建 `UA=tanya/dev (+https://github.com/LaoQi/tanya)`、`make build` 产物 `UA=tanya/fe930f1-dirty (+https://github.com/LaoQi/tanya)`（与 `-v` 同源）；真网关 `ask` 正常应答。
- docs(todos,terminal-caps): 撤销 B3 遗留项——「Windows 编辑器输出切控制终端」裁定不做（**纯文档，代码零改动**）：`docs/todos.md` 删除该条（该文件本地不入库，按开头约定「条目完成或裁定不做后即从本文件删除，历史见对应方案文档与 git log」）；`docs/terminal-caps.md` 落裁定——§6 阶段表 B3 行「待做」→「**不做**（2026-09-28 裁定，见 §7 T8）」、§7 决策记录新增 **T8** 记终局裁定并给 **T6** 补「后经 T8 裁定不做」指针、§4 议题 #2 与 §9 实测记录 C 行括注同步改写、文首状态段补一句。**裁定理由**：①**触发场景窄**——仅组合矩阵 #2（stdin 是终端而 stdout 被重定向，如 `tanya > log`），此时显示侧已按 stdout 非终端降级为纯文本，把交互会话输出重定向进文件本属异常用法；②**改造面不小**——需给编辑器一条独立于 stdout 的控制终端写通道：`ctty` 现只有 `writeTTY(string)` 单向原语（消费者为 `Bell`/`NotifyOSC`），无 `io.Writer`/句柄出口，posix 要开 `/dev/tty`、Windows 要开 `CONOUT$`，还需处理无控制终端时的回落与生命周期；`readline/editor.go` 的 `SetOutput` 注入点虽已就位（`repl/repl.go` 传 `st.out`，默认值 `os.Stdout` 仅测试用），但新通道本身是新增平台分片；③**无法验收**——Windows 侧在本机（Linux）无从实机验证，属盲改，且与 §8「Windows 实机验证仅部分完成、未全量覆盖」的既有验证债叠加。**一致性**：撤销后本文 §6 阶段表再无「待做」行（S1/S2/B0/B1/B2/B4 已实施、B3 不做），`#2` 在 §4/§5 组合矩阵/T6/T8 四处口径统一为「已知取舍」。**验收**：`gofmt -l` 干净、`go build`/`vet ./...`、`go test ./...` 全绿（18 包，纯文档改动，代码路径无变化）。
- docs(AGENTS,docs): `AGENTS.md` 深压一轮（17559 → 13465 字节，−23%；约束条 36 → 29）+ `docs/stream-input-events.md` 状态行更正：**AGENTS.md**：按文件开头「只记现行约束、细节见 `docs/`」的口径把机制细节下沉为 doc 指针——`ctty` 的原语/信号/零依赖叶子三条并作一条、尺寸条并入持有者条、工具「注入契约」与「接口」并作一条、配置「分层」与「加载/Validate」并作一条；下沉项（语义仍记录在 `docs/ctty.md`/`docs/terminal-console.md`）：终端锚点时序（`SaveCursor` → `ResetModes` → `RestoreCursor`）、读者模式的理由（独占 `Raw` 会清 `OPOST`/依赖 `ONLCR`）、读循环状态机名（`Idle`/`Exclusive`/`Lent`）、`ProtectJobSignals`/`DecodeCP` 举例、`errIdle`、`TIOCSWINSZ`、`sudo`/setuid 括注、`render_audit` 取证句。完整性核对后**补回**被误删的契约名：`bell`/`notify_osc`/`notify_cmd` 三档、`repl.TermFacts` 兜底、`ctty.OnResize` 源、不得在 `toolView`/`agent` 内发声、`config_path`/`(未设置)`、`Styler` 签名、`Tool` 三方法名、`system_prompt.md`。**docs/stream-input-events.md**：头部「P1、P2、P3 已实施……P5 未实施」与事实不符（P1–P5 已于 2026-09-27 全部完结）→ 改「**P1–P5 已实施**」，P5 段补状态标记与已落地清单（README 更正条、todos 摘要），§7.1 阶段表 P4/P5 行与决策 9 的「余上限待 P1 决策」更正为已落地（留存上限随 P1 的 `SetInputLimit`，`repl/flow.go` 处 1 MB），顺序建议里 P5 划掉。**验收**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿（纯文档改动）。**未达目标记录**：目标的 11–12 KB 需删规则本体或压缩《结构》《文档》段，本轮止于 13.4 KB（约束 8.8 KB + 结构 1.8 + 文档 1.2 + 构建 1.1 + 题头 0.2）。
- docs(AGENTS): 精简 `AGENTS.md`——去历史叙述、合并同主题条目、修正陈旧索引（**纯文档，约束语义零丢失**）：**体积** 17559 → 16012 字节（10238 → 9475 字符），约束条 36 → 32；《结构》《文档》《构建与测试》三段按裁决保留原样（未做删除导航那一档）。**删历史叙述**（违反开头「只记现行约束」口径）：`ctty` 的「`OwnPgrp`/`ForegroundPgrp`/`SetForeground`/`IsForeground`/`SnapshotInput`/`RestoreInput` 已于 2026-09-27 删除」、工具视图与 profile 条里的「（2026-09-28）」日期标记与「（2026-09-28 删除）」、合流条的「（`errIdle` 转换）」（该 sentinel 仅 `readline` 内部，契约「`EventIdle` 不 dispatch」保留）、持有者条的「已由 `render_audit` 抓出并回归守护」取证句。**合并同类**：`ctty` 原语条 + 运行期信号条 + 零依赖叶子条 → 一条（叶子/无前台组/信号面/注入只针对所有权同处）；「标准工具集」与「工具策略」→ 一条；工具与视图两条去重（`views.Register`/`WithToolViews` 装配语义只述一次）。**压缩实现细节**（细节以 `docs/` 为准）：持有者条去状态机内部细节（保留 `Idle`/`Exclusive`/`Lent` 与「pipe 与 Windows 不后台读」）、通知条去与「不探测环境」重复的表述、配置两条去与 `docs/design.md`《配置分层》逐字重复的字段清单；`Lease.Release`/`Raw`（独占 `Raw` 会连 `OPOST` 一起清的理由）在核对后补回。**陈旧修正**：文档段「未实施：`docs/stream-input-events.md`（含思考期 `Ctrl+O`，P1–P5 分阶段）」与事实不符（P1–P5 已于 2026-09-27 全部完结）——改标「已实施」并入会话与 REPL 行；新增「分层与依赖：`docs/layering-refactor.md`（S1–S6 已落地，S7 按 D3 不做）」一行，`docs/windows-console-mode-restore.md`（已实施，实机回归未全覆盖）并入终端行，未实施项统一收进「归档/未实施」行。**完整性核对（硬验收）**：抽取新旧版全部反引号标识符与规范词（一律/必须/不得/不做/恒/唯一/无豁免/逐字节/尽力而为 等 23 项计数）逐项比对，旧有新无的只有「已删除的 `ctty` 导出 API 名」（随历史叙述一并移除，本属变更记录）与 `errIdle`（仅 `readline` 内部 sentinel）；规范词计数仅「零依赖」「不提供」各少一处，均为同义改写（`无运行期注册`、`不提供任何配置加载机制` 仍在）。**代码侧抽查**（正文契约与实现一致性）：`ctty.IsRoot()`、`agent.Config` 13 项、`DefaultUserAgent`、`views.Register("run_shell", shellview.View())`、`REPL.quit()`、`LendStdin`/`LendFull`/`ErrNoLend`、`SubscribeKeys`/`BeginRead`/`EndRead`、`Console.Sane`、`ctty.OnResize`、`readerRaw`、`WithToolViews`、`tools/shell.CommandNotifier`、`payloadOf`、`MarkdownBuf.Rewind` 逐个 grep 命中原位。**验收**：`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿（纯文档改动，无代码路径变化）。**偏差记录**：原计划的「17.5 KB → 11–12 KB（−30%）」过于乐观——该量级只能靠删除契约文本或把细节下沉成 doc 指针达成，本轮只做等价压缩（同类条目合并 + 实现细节收敛），实测 −9% 字节。
- fix(repl,docs): review 收尾——分层收口系列的死代码清理与文档口径修正（`docs/layering-refactor.md`）：**代码**：删 `repl/toolview.go` 的本地 `trimBlankEdges`（S5 迁移残留——调用点已全改 `present.TrimBlankEdges`，函数零引用）。**`present` 依赖口径**：`render/present` 实际 import `render/term`，五处「零内部依赖」表述不实（按 `docs/layering-refactor.md` §0 依赖矩阵口径即内部依赖），改为「仅依赖 `render/term`（输出侧原语）」——`AGENTS.md` 结构块、`docs/design.md`《工具视图渲染》、`docs/style-split.md` 符号表（该行本就画着 `present → term` 边，与「零内部依赖」自相矛盾）、`docs/layering-refactor.md` S5 两处、CHANGELOG S5 条目（未推送系列，就地修正）。**`docs/terminal-console.md` 残留清理**：§5 伪签名仍列 `EventHangup` 为现行事件（S4 的 CHANGELOG 声称该文件已标注删除，实际 §3 表改了、伪签名漏了）——删去；L1 职责行与 §7 平台矩阵的 `Hangup`=POLLHUP／暂缺字样同步更正（挂断走 `io.EOF`，从未产出）；Windows 行「picker 轮询 `Size` 兜底」已不实（S4 后 picker 纯事件驱动）——改为指明行为退化并链到方案 §5；搬迁表 picker 行加 S4 更正括注（历史记录不改写）。**Windows picker 行为退化记档**（`docs/layering-refactor.md` §5）：`p.size` 是打开时快照、只在 `EventResize` 时更新，Windows 无 `SIGWINCH` 故会话内缩放不自愈重排——S4 前每轮 `Size()` 比对兜底已随事件化移除，与 D2「不假装支持」一致，属已接受代价。**验收**：`gofmt -l` 干净、`go build`/`vet ./...`、`go test`/`-race ./...` 全绿（18 包）、`render_audit` **15 PASS / 0 FAIL**。
- test(tools,docs): 分层收口 S6——`tools/shell` 内部测试包不再导入 `readline` + `ctty` 依赖边正名（`docs/layering-refactor.md`）：**问题**：`tools/shell` 的内部测试包（`package shell`）为真终端集成用例导入了 `readline`（`rlConsole` 适配器 + 四个用例）——内部测试包进测试二进制，`readline` 从此永远无法依赖 `tools/shell`（成环），而这是**外部测试包**没有的约束。**落地**：四个用例（`TestRunShellKeepsTerminalForeground`、`TestRunShellFullRealTTYE2E`、`TestRunShellFullRealTTYReuse`、`TestRunShellFullCwdRealTTYE2E`）与 `rlConsole` 适配器迁入新文件 `tools/shell/tty_e2e_test.go` 的 **`package shell_test`**（`//go:build linux`），改用公开 API（`shell.New` + `Tool.Invoke` + JSON 参数 + `*shell.Result`），不再依赖包内测试辅助（`testShellTool`/`request`/`run`/`shellOut`）。**正名（决策 D1）**：`AGENTS.md` 与 `docs/ctty.md` 明示「`ctty` 是零依赖叶子，任何层可直接依赖、不需要注入；注入只针对终端**所有权**（`Console`/`Lease`）」——撤回首轮评估中「`tools/shell` 直连 `ctty` 违反注入原则」的定性（真正风险只在测试边）；`AGENTS.md` 另加**测试包边界**约定：需要上层包的集成用例一律放外部测试包。**验收**：`go list -f '{{.TestImports}}' ./tools/shell` 不再含 `readline`（外部包按 `XTestImports` 独立报告）、`gofmt`/`build`/`vet` 干净、`go test -race ./...` 全绿、三个真 pty 用例经 `script -qec` 实跑通过（`TTY_E2E=1` 的 E2E 与 cwd、`TTY_E2E_REUSE=1` 的复用输出 `got:hello` / `got:world`）。**文档**：`AGENTS.md`（`ctty` 零依赖叶子用法 + 测试包边界）、`docs/ctty.md`（设计原则补零依赖叶子用法）、`docs/layering-refactor.md`（状态转「已全部落地」+ S6 落地记录）、`docs/todos.md`。
- refactor(repl,tools,render,main,docs): 分层收口 S5——工具自带视图注册点，`repl` 不再认识任何具体工具（`docs/layering-refactor.md`）：**问题**：工具经 `agent.WithTools` 完全可插拔，但 `repl` 用 `res.Meta.(*shell.Result)` 类型断言 + `name == "run_shell"` 字符串分派认死具体工具（第三方工具的 `Meta` 拿不到渲染），`notify_cmd` 同样在 `repl` 里认识 `shell.Invocation`/`Kind` 与引号规则。**新叶包 `render/present`（仅依赖 `render/term`）**：`ArgsView`/`View`、`ToolView{Args,Result}`（两回调返回 `ok=false` 即回落）、`Registry`（装配期注册、运行期冻结，语义同工具注入）、共享文本助手（`CapLines`/`Prefixed`/`PlainArgsView`/`ExpandTabs`/`TrimBlankEdges`/`Indent`/`Duration`）与通知载荷 `Notification`；**契约不引 `agent`**（传 `text string, meta any`），避免 `render` 树反向依赖核心包。**新包 `tools/shell/view`**：`run_shell` 的参数区（cwd/timeout/命令区/`  $ ` 前缀/省略文案）与结果区（stdout+stderr 合并、`2|` 前缀、头 3 尾 2 截断、状态行「状态 · 耗时 · 行数」）及其专属文案；直接依赖仅 `present`/`render/term`/`tools/shell`（不引 `agent`/`render/theme`）。**`repl`**：`toolArgsView`/`toolEndBody` 改查注册表（新增 `WithToolViews`），删 `tools/shell` 导入与字符串分派；标题组合与通用回落（`genericArgsView`/`textView`）改用 `present` 助手。**扩展（否则验收判据不成立，一并收掉）**：`notify_cmd` 的命令构造迁 `tools/shell.CommandNotifier`（`NewCommandNotifier`/`Render`/`Quote`/`ValidateNotifyTemplate` + 三条文案），`repl.Notifier` 接口改为 `Notify(present.Notification)`；`repl` 侧只留触发语义与 `payloadOf` 成品化。**`main`**：装配 `views.Register("run_shell", shellview.View())`（`NewToolView` 与 `NewREPL` 同一份），通知改 `shell.NewCommandNotifier`。**测试**：新增 `repl` 的第三方自带视图用例（注册走它 / 未注册回落通用键值 / 视图不认领时回落文本）与 `tools/shell/view` 的结果区四例（状态行与正文、头尾截断报总行数、截断标记与错误状态、外来 `Meta` 不认领）；`ShellArgsViewKeepsMultiline`/`ShellArgsViewCwd`/`RenderToolStartCommandOmitted` 三个直接引用视图内符号的用例迁入 `tools/shell/view`（断言改为 `ArgsView` 成品），其余 shell 用例保留在 `repl` 并注入真实视图（`testViews()` 复刻 `main` 装配，既有整块 golden 继续守端到端字节）；`notify_test.go` 的 command-notifier 六例迁 `tools/shell/notify_test.go`（载荷改 `present.Notification`），`repl` 侧保留触发与门禁用例。**验收**：`go list -deps ./repl | grep tanya/tools` 为空（**依赖边消失**）、`tools/shell/view` 直接依赖清单如上、`gofmt -l` 干净、`go build/vet ./...`、`go test -race ./...` 全绿（18 包，新增 `render/present` 与 `tools/shell/view`）、`GOOS=darwin|windows go build` 全通、`render_audit` **15 PASS / 0 FAIL**（工具块/参数块逐字节不变）。**文档**：`AGENTS.md`（结构块三行 + 工具自带视图注册点一条 + 通知条的命令构造落点）、`docs/design.md`（架构块 + 《工具视图渲染》增分层条 + 《终端通知》外部程序行为落点）、`docs/shell-tool.md`、`docs/style-split.md`、`docs/layering-refactor.md`（S5 落地记录，含测试布局偏差）、`docs/todos.md`。
- feat(ctty,readline,repl,docs): 分层收口 S4——终端尺寸变化收敛进 `ctty` 信号面 + 事件化 + 宽度活取（`docs/layering-refactor.md`）：**问题**：`EventResize`/`EventHangup` 声明后从不产出、`SIGWINCH` 只在 pty 借用期被 `readline` 直接注册（`os/signal` 出现在业务包）、`repl` 工具块宽度在启动时冻结（`facts.Width` 是值接收者方法值＝常量）而 `picker` 每轮重读 `Size()`——三种行为并存、无一处负责。**`ctty`（信号收敛，不做轮询）**：`resizeSignals = []os.Signal{unix.SIGWINCH}`（posix；windows/stub 空集，无来源即不假装支持），`signals.go` 拆出 `signals()`（单 channel + 单 dispatcher）、`watchNotify`/`resizeNotify` 两个武装点，`dispatch` 按信号类分流；新增 **`OnResize(fn) func()`**——**武装按信号类惰性**：`WatchSignals()` 仍只管退出/中断（`main` 单点调用、语义逐字不变），resize 由首次订阅登记进**同一个** dispatcher，理由是 `readline` 作为库被嵌入时不应连带装上 SIGTERM/SIGHUP 处置（否则宿主进程不再被 SIGTERM 默认杀死）。**`readline`**：`newConsole` 订阅 `ctty.OnResize`（放纯构造函数里，测试才能验到生产接线）；`Console` 产出 `EventResize`——多次缩放**合并为一次**（置位供 `ReadEvent`／常驻读者消费），借出期不推订阅者（终端已归子进程）；编辑器收到即 `render("")` 重绘，picker 改吃事件并删掉每轮 `Size()` 比对；`lease_linux.go` 删 `os/signal` 与 `winch` 通道，改经 `ctty.OnResize` 传播 `TIOCSWINSZ`（新增 `fdMu`+`closed` 与 fd 拆除串行，防回调落到已关闭的 fd 号）；**删除死枚举 `EventHangup`**（挂断从走 `io.EOF`，从未产出；`EventKind` 后续值随之左移，`readline` 无外部消费者）。**`repl`**：新增 `LiveWidth(con, facts) func() int`——**无状态**：每次渲染现取 `con.Size()`（缩放后自动跟随），取不到回落 `TermFacts`（管道）再回落 80；`NewREPL` 与 `main` 的 `ask` 单发同路径，`TermFacts` 从「注入即权威」降为兜底。**测试**：`ctty/signals_resize_test.go`（真 SIGWINCH 送达 `OnResize` 订阅者／取消后不再送达）、`readline/console_resize_test.go`（**真信号端到端**：`kill(SIGWINCH)` → ctty → Console 订阅者 + `ReadEvent`，覆盖生产接线）、`console_test.go` 三条（合并为一次／推订阅者／借出期静默且置位保留）、`console_reader_test.go`（常驻读者消费尺寸）、`editor_test.go`（注入 resize 与不注入对比清行次数）、`picker_test.go`（尺寸变化改由事件驱动、帧数前缀断言「不用旧行数上移」）、`termfacts_test.go` 重写为活取优先／兜底链（含 `LiveWidth(nil, …)`）。**验收**：`rg 'os/signal'` 仅 `ctty` 命中、`rg 'EventHangup'` 零命中、`gofmt -l` 干净、`go build/vet ./...`、`go test -race ./...` 全绿（16 包）、`GOOS=darwin|windows go build` 全通、`render_audit` **15 PASS / 0 FAIL**；另用**两个 pty 端到端探针**（临时脚本，未入库）复核行为：①100 列下工具块长行为 97 个 `A`、回合中途缩到 60 列后同一块变 57 个 `A`（宽度活取生效）；②`interactive: true` 的 `stty size` 在借出期缩放前后分别打印 `30 100` / `30 60`（借出期窗口传播生效）。**文档**：`AGENTS.md`（信号收敛清单加 SIGWINCH + 尺寸消费面「无状态」条）、`docs/ctty.md`（运行期信号清单与 `OnResize` 行）、`docs/design.md`《终端输入》补尺寸事件条、`docs/terminal-console.md`（事件集标注 `Hangup` 删除）、`docs/terminal-caps.md`（`TermFacts` 降为兜底）、`docs/repl-status-append.md`（P5 行）、`docs/layering-refactor.md`（S4 落地记录）、`docs/todos.md`。
- refactor(render,readline,repl,main,docs): 分层收口 S2+S3——表现层 profile 显式化（删进程级全局）+ `readline` 不再依赖 `render/style`（`docs/layering-refactor.md`，**渲染字节零变化**）：**S2** 删除 `render/term` 的 `var current`/`SetProfile`/`GetProfile`，profile 改为**值传递**——`style.Style.With(prof) Bound` + `Bound.Sprint/Frame`（`Style.Sprint`/`Frame` 的无 profile 形态一并取消，不留兼容重载）、`term.Passthrough(prof, text)`（**原实现把 profile 编进函数语义：无入参、调用方无从注入**，是最难看的隐式参数）、`render.Sprint(prof, …)`、`render.Template.Render(prof, …)`；`main` 不再 `SetProfile`，改经 `repl.WithProfile(prof)` 注入，`repl` 逐层下传给 `NewToolView`/`heartbeat`/`statusLine`/`statusDot`/`reasonSep`/`pickSession`/`RunInit`/`printInit`/`printThemeSample`。**S3**（与 S2 合并为一次提交，记录见方案文档「执行偏差」：`Sprint` 签名一变 `readline/editor.go` 两处调用点即无法编译，而最省的修法正是 S3 的接口，分开做会先把 profile 塞进 `Editor` 再删掉）——`readline` 定义**消费者侧**接口 `Styler interface{ Sprint(string) string }` + 默认 no-op 样式器，`Editor.dim/accent` 改该接口、`SetStyles(dim, accent Styler)`，`repl` 传 `style.Bound`；`readline` 的 `render/style` 依赖整体消失，保留 `render/term`（终端原语，与 `ctty` 同性质）。**测试**：60 余处 `SetProfile` save/restore 样板与 `ttyProfile`/`withPlainProfile` 辅助全部删除，改为显式 profile——`newTestREPLAgentProf`/`newTestREPLNonTTY`/`newTestREPLMode` 注入、`ttyRich()`/`plainProf`/`nonTTYProf` 三个语义档、`render/markdown` 与 `render` 各加 `testProf`/`colorProf`（原全局默认 TTY+16 色），`readline/editor_test` 的 `SetStyles` 改传 `style.Bound`；`EventHangup` 未动（属 S4）。**验收**：`rg 'SetProfile|GetProfile'` 全仓零命中、`go list -deps ./readline` 不含 `render/style`、`gofmt -l` 干净、`go build/vet ./...`、`go test -race ./...` 全绿（16 包）、`GOOS=darwin|windows go build` 全通、`render_audit` **15 PASS / 0 FAIL**（渲染字节不变）；生产代码净改动 +93/−78（7 个包 15 文件），其余为测试迁移。**文档**：`AGENTS.md` 增两条现行约束（表现层无进程级全局 / 样式注入收窄在消费者侧接口）、`docs/design.md`《终端输入》补样式注入条＋profile 值传递条、《状态行》与《回合视觉分隔》改 `Style.With(prof)`/「传入的 profile」、`docs/render-pipeline.md`（API 清单去 `SetProfile/GetProfile`、`Passthrough(prof, text)`、`Frame`/`Sprint` 用法）、`docs/style-split.md`（符号表与 `style → term` 理由补绑定形态）、`docs/repl-output-refactor.md`（阅读提示补全局已删）、`docs/layering-refactor.md`（状态转实施中、S2+S3 执行偏差、D4 补「第二个消费者」判据表）、`docs/todos.md`。
- docs(plan,docs): 分层与模块依赖收口方案 + 文档引用同步（S0/S1，**代码零改动**）：**S0** 新增 `docs/layering-refactor.md`——先落实测依赖矩阵（`go list -f '{{.Imports}}'` 的 fan-out/fan-in/不稳定度，共 16 包），据此给出四点结论：分层成立（严格 DAG、无环，`agent` 与 `ctty`/`render/term` 均为 fan-out 0 的稳定叶子，依赖倒置到位）＋三处职责渗透（表现层词汇渗入输入层、`render/term` 全局 profile 充当隐式参数、可插拔性只到 `agent` 就停而 `repl` 反向认识 `tools/shell`）＋一处链路断裂（终端尺寸变化无归属：`EventResize` 声明后从不产出、`SIGWINCH` 只在 pty 借用期被 `readline` 直接注册、`repl` 工具块宽度启动即冻结而 `picker` 每轮重读 `Size()`）。方案定 P1–P5 问题与 S1–S6 阶段（每阶段一次 commit、独立验收，含依赖边断言：`go list -deps ./readline | grep render/style`、`go list -deps ./repl | grep tools/shell`、`rg 'SetProfile|GetProfile'`、`rg 'os/signal' | grep -v '^./ctty/'`）；**三条决策**：①**撤回**首轮对「`tools/shell` 直连 `ctty` 违反注入原则」的定性——`ctty` fan-out 0、直连不可能成环，注入约定针对的是终端**所有权**（`Console`/`Lease`，确已注入），真正的环风险来自 `tools/shell` 的**内部**测试包导入 `readline`（内部测试包会让后者永远无法依赖前者，外部测试包无此约束）；②resize **收敛进 `ctty` 现有信号分发器**（`SIGWINCH` 与 SIGTERM/SIGHUP/SIGINT 同源同 dispatcher，`OnResize` 按信号类惰性武装以免库嵌入时连带装上退出信号处置），**不引入轮询**——同一件事不该有第二套机制，Windows 无 `SIGWINCH` 即不产出、不假装支持；③**本次不做**「`repl` 收窄为编排层」（`streams`/`status`/`toolview`/`messages` 移入 `present`）：S5 已消掉入边耦合，~1500 行机械搬迁换不到新的依赖边改善（留待 `repl` 长出第二个消费者时重估）。**S1 落地**：4 个已删/改名文件（`terminal_posix.go`/`terminal_windows.go`/`terminal_io.go`/`bridge_linux.go`/`secure.go`）在 7 份文档中的引用同步——现行段落改用现名（`docs/terminal-caps.md` 的 B0/B1 阶段行），历史段落（问题快照、搬迁记录、阶段表）保留原文件名并各加一次「文件名对照（2026-09-28 补）」注（`docs/terminal-console.md` §1/§6、`docs/ctty.md`、`docs/interactive-tty.md`、`docs/windows-console-mode-restore.md`、`docs/repl-output-refactor.md`、`docs/terminal-caps.md`），`docs/design.md` 的 `secure.go` 历史引用补「该文件已删除」；`docs/todos.md` 登记 S2–S6。验收：`rg 'terminal_posix|bridge_linux|secure\.go|terminal_windows|terminal_io\.go' docs AGENTS.md` 每处命中均可解析（现名或对照注）；`go build/vet ./...`、`go test ./...` 复验全绿（无代码改动）。
- feat(main,repl): 新增命令行选项 `--model <name>`——本次运行指定模型，不改配置文件。`main.cliFlags` 增 `model` 字段、`registerFlags` 登记 `fs.String("model", "", repl.FlagModel)`（描述常量落 `repl/messages.go`，`-h` 自动收录），覆盖动作抽成可测的 `main.applyModel(cfg *config.Config, v string)`，在 `config.Load` 之后、`repl.CmdInit` 与 `agent.New` 之前调用（与 `-m` 覆盖 `cfg.SessionMode` 同一段），故 REPL / `ask` / `init` 三入口一致生效。**优先级**：`--model` > env `TANYA_MODEL` > 配置文件 `model`；`v` 经 `strings.TrimSpace` 后为空即视为未指定、保持下层取值（与 `-c ""` 走默认路径同风格），非空值不预校验（与 `/model`、`agent_custom set model` 一致，有效性由 `Config.Validate()` 与首次请求暴露）；只改进程内配置、运行期仍可被 `/model` 覆盖。**无短形式**：`-m` 已属会话存储模式，`-model` 与 `--model` 等价（flag 包语义）。测试：`main_test.go` 增 `TestApplyModel`（空串/纯空白不覆盖、有值覆盖、去首尾空白、覆盖后 `Validate()` 通过——夹具需显式补 `ConfigPath`，`config.Default()` 只填 `Path`）与 `TestApplyModelBeatsEnv`（`TANYA_MODEL` 先于默认值生效、再被命令行覆盖），两处变异（空串也覆盖 / 不做 TrimSpace）复验均被拦。手工验收：`./tanya -h` 列出 `-model`；`./tanya --model auto-flash ask "…"` 正常应答；`./tanya --model no-such-model-xyz ask "hi"` 返回网关 404 `model "no-such-model-xyz" not available`（证明请求确实带上了该模型名）；`./tanya --model "   " ask "…"` 回落配置模型正常应答。文档：`README.md` 使用清单加一行与优先级说明、`docs/design.md`《运行模式》补全局参数条与《模型来源优先级》条。验收：`gofmt -l` 干净、`go build/vet ./...`、`go test`/`-race ./...` 全绿、`GOOS=darwin|windows go build ./...` 全通。

## 2026-09-27
- fix(render): review 修复——`MarkdownBuf.Rewind` 漏保留 `inputLimit`：P4 落地时 `*b = MarkdownBuf{}` 后只补回 `width`，`inputLimit` 归零，P1 给 repl 正文/思维链两缓冲设的 1MB 输入上限在「关→开」重放一次后即静默失效（后续 `Write` 的 `inputLimit <= 0` 分支恒真、无条件累积原文，同段重复开关的回放原料无界增长）；修复为 Rewind 时随 `width` 一并补回，`TestMarkdownInputLimit` 增「重放后再写仍只含限内前缀」断言——变异复验（去掉补回）该断言准确拦截（`"aaaa\n\ncccc\n\n"`）。验收：`gofmt -l` 干净、`go build/vet ./...`、`go test -count=1 ./...` 全绿、`GOOS=darwin|windows build` 全通。
- docs(README,docs): P5 收尾——流式期输入能力（T2）的文案与文档收口（**代码零改动**）：`README.md` 的 `show_reasoning` 条更正「工具执行期整轮不响应」——P3 后常驻读者在借出期让出终端、`Lease.Release` 即恢复，故**工具后的第二轮思考期仍可按 `Ctrl+O`**（普通命令与 `interactive` 借出期间的按键仍归子进程）；`docs/todos.md` 的 T2 条目按约定删除并落一条已完结摘要（P1–P5 全阶段、九条决策裁定分布）。
- feat(readline,repl,docs): P3 落地——`Console` 常驻读者与借出仲裁（`docs/stream-input-events.md` 方案第三阶段，还 `docs/terminal-console.md` 遗留的「借出自动让出读权」的债）：**Console 成为读循环的唯一所有者**（状态机 `Idle`/`Exclusive`/`Lent`；`SubscribeKeys` 才武装**常驻读者**——`Idle` + 有按键订阅 + 设备声明 `backgroundRead`（`posixTTY` 声明；`pipeDevice` 与 `windowsConsole` 不声明，避免吃光管道 stdin 与未实机验证的平台）），`BeginRead`/`beginLend` **自动挂起读者并复原终端**、`EndRead`/`Lease.Release` **自动恢复**（`parkReader`/`joinReader`/`maybeStartReaderLocked`，`LendStdin`/`LendFull` 的租约包一层 `parkedLease` 记借出状态）；读者异常退出（设备 EOF）自行复原并置 `broken` 不 自启，`BeginRead` 成功后复位。**关键修复**：读者用**独立终端模式** `device.ReaderRaw()`——输入侧 raw 但**保留 `Oflag`**（独占 `Raw()` 连 `OPOST` 一起清）——因为 tanya 的输出链路逐块写 `\n`、依赖内核 `ONLCR` 补 CR，读者期（P1 之后的整回合）丢掉 `OPOST` 会让工具块/状态行在真实终端整屏错位；此缺陷由 `render_audit` 的 `clean-tool-builtin-args`（VT 回放按 raw 语义还原）抓出，修复后 15 PASS，并加 `TestReaderTermiosKeepsOutputProcessing` 回归守护。**`repl`**：P1 自建的读循环（`BeginRead` + `ReadEvent` 循环 + `stop`/join + 按键丢弃）整体删除，`startHotkeys` 改为 8 行订阅；`EventToolStart` 的 ack 握手保留但语义收窄为「工具块渲染先于工具执行」（读权安全已由 Console 承担）；借出归还自动恢复使**工具后第二轮思考的 `Ctrl+O` 仍可用**（P1 是整轮不恢复）。**决策 6/7/8 裁定并实施**：读者只在按键订阅期运行且保留 `OPOST`（`^C` 路径与子进程继承的模式不变）、pipe 与 Windows 不后台读、`ReadEvent` 公开面保留给编辑器/picker 的独占形态。**测试**：新增 `readline/console_reader_test.go`（`scriptDevice` 六条：订阅起读者并送键 / 退订停读者并复原 / 普通订阅不起读者 / 独占抢占与恢复 / 借出挂起（借出期不送键）+ 幂等 Release 恢复 / `broken` 不自启且 `BeginRead` 后恢复）、`readline/device_posix_test.go` 增 termios golden（读者保 `OPOST`、独占清 `OPOST`）、`repl/turnloop_test.go` 的 Ctrl+O 用例改由订阅投键并新增「工具后热键仍生效」与「工具块先于工具执行」（`syncBuf.onWrite` 钩子让渲染可观测，确定性拦「ack 先放行再渲染」）；`repl/faketerm_test.go` 的 `park`/`endReads` 断言退场，改为 `SubscribeKeys` 登记 + `push` 投键。**变异复验 11 处**（`BeginRead` 不抢占 / 借出不挂起 / 归还后不恢复 / 退订不停读者 / 无按键订阅也起读者 / 忽略设备后台读能力 / 异常退出不置 `broken` / `EndRead` 不恢复 / repl 走普通订阅 / ack 顺序倒置 / 读者模式丢 `OPOST`）全部被拦。**手工 pty 复核 8 次 × 三段场景**（流式 `Ctrl+O`→exit、工具借出→工具后热键→exit、流式 `^C` 中断→exit）：读者随借出挂起/归还恢复的轨迹与 `stty -g` 前后逐字节一致。**文档**：`AGENTS.md`（终端持有者条补读循环/状态机/两套模式、合流条去「工具期整轮停」）、`docs/terminal-console.md` 新增 §5「S8 落地记录」并把 §6 的「未落成的设计意图」划给 S8、`docs/stream-input-events.md`（状态改 P1–P3 已实施、§3.2/§3.3 诊断条补消除指针、§5 A/B 行、§7 P3 实施记录、§7.1、§8 决策 6/7/8、§11 索引）、`docs/design.md`（《终端输入》补常驻读者与两套模式条、测试段补热键用例改法）、`docs/todos.md` T2。验收：`gofmt -l` 干净、`go build/vet ./...`、`go test`/`-race ./...` 全绿、`GOOS=darwin|windows build+vet` 全通、`render_audit` 15 PASS / 0 FAIL。
- feat(agent,repl): P2 落地——`agent` 显式上报思维链段边界（`docs/stream-input-events.md` 方案第二阶段）：新增 **`EventReasoningEnd`**（**追加在 `EventKind` 常量块末位**，既有导出常量的数值不变——`agent` 是库、数值可被外部观察；**裸事件不带载荷**，决策 5 裁定「不带段全文/段时长」）。发射点：`chat` 在 reasoning→content 与 reasoning→tool_call 两处切换、以及流结束处补发（`agent/llm.go`）；`responses` 另接 `response.reasoning_text.done` / `response.reasoning_summary_text.done` / `response.output_item.done`（`item.type == "reasoning"`），并在正文 delta、工具调用 delta、流结束三处兜底（`agent/llm_responses.go`）。两条流各持 `reasonOpen` 门禁，`endReason()` 只在段打开时外发并复位——**空段不发**，四条触发路径互为幂等、不产生幽灵段结束。**偏差**：不接 `response.reasoning_summary_part.done`（part 是段内边界，一个 summary 可含多个 part，据此收尾会把一段切成多个「思考」块；段收尾由 `_text.done` / `item.done` 覆盖）。**`repl`**：`turn.Handle` 增 `EventReasoningEnd` → `endReasonSeg()`（幂等收尾 + 清本段留存原文），原有 `EventContent`/`EventToolStart`/`EventResponse` 三处按种类兜底**保留**，故 provider 不发 `_done` 事件时行为与 P1 逐字节一致；一段内出现多个 reasoning item 现在各成一段（第二段重放不再带第一段）。**测试**：`agent/llm_test.go` 的 `TestChatStreamReasoningEndEvents`（正文边界 / 工具调用边界 / 流结束兜底 / 无思维链不发）、`agent/llm_responses_test.go` 的 `TestResponsesStreamReasoningEndEvents`（`_text.done` / `_summary_text.done` / `item.done` / 靠正文边界 / 仅思考靠流结束 / 无思维链不发）与 `TestResponsesStreamReasoningEndMultiItem`（两个 `done` 各分隔一段、空段 `done` 不发、非 reasoning 的 `item.done` 不切段、工具调用 delta 收尾）、`repl/turnloop_test.go` 的 `TestTurnReasoningEndClosesSeg` / `TestTurnReasoningEndResetsSegBuf`（只发段结束事件的序列即清段缓冲、开档回落「下一段生效」——不再依赖种类推断）；mock 侧 `mockStep` 增 `reasoningDone`（`text`/`summary`/`item` 三种收尾事件 + summary delta 变体）与 `rawSSE`（逐条原样写出的流，用于多 item / 无 delta 等精确序列）。**变异复验 12 处**（chat 4：三处边界 + 空段门禁；responses 7：四个分支 + `item.type` 过滤 + 流结束兜底 + 空段门禁；repl 1：不识事件）全部由对应用例拦下——其中「`done` 与正文边界相邻」的用例起初区分不出分支，据此补了多 item 与非 reasoning `item.done` 两条精确序列用例。**文档**：`docs/design.md`（事件词汇表条 + 思维链显示条的段边界与清缓冲）、`docs/stream-input-events.md`（状态改 P1+P2 已实施、§5 D 行、§7 P2 实施记录、§7.1 表、§8 决策 5、§11 事实索引行号）、`docs/reasoning-live-toggle.md`（归档文档加段边界更正指针）、`docs/todos.md` T2。验收：`gofmt -l` 干净、`go build/vet ./...`、`go test`/`-race ./...` 全绿、`GOOS=darwin|windows build+vet` 全通、`render_audit` 15 PASS / 0 FAIL。
- feat(repl,readline,render): P1 落地——回合事件合流 + 思考期 `Ctrl+O`（`docs/stream-input-events.md` 方案首阶段，评审后实施）：思维链在流式输出期可即时开关，与 `/reason` 同一开关（效果跨回合持续）。**核心**（`repl/turnloop.go` 新文件）：回合渲染改单 goroutine 事件循环——agent 事件经 sink 包装进 channel（缓冲 64），完成信号 `inDone` 与事件同 channel FIFO（**尾事件不丢**：`EventResponse` 等必在回合收尾前渲染，评审发现独立 done channel 与事件 channel 的 select 竞态会丢尾部）；**`EventToolStart` 附 ack 同步握手**（评审发现 channel 化丢失 Emit 同步性会让 `dispatch`/`LendFull` 先于渲染与停读、pty 泵与读循环抢字节）——主循环「停读 → 渲染 → close(ack)」、agent goroutine 等 ack 后才执行工具，借出时终端无并发读者且模式已还原；读键循环（`BeginRead` + `for ReadEvent`，只投递 `KeyCtrlO`、其余消费丢弃；`resize` 丢弃与现状等价）门禁 = posix 分片（`hotkeysSupported`，Windows 暂不启用随 P3 放开）+ keys + 富档，工具期整轮停（含工具后第二轮思考）。**`readline`**：`keys.go` 增 `KeyCtrlO`（`0x0f`）；**`EventIdle`**——`keySource.readKey` 对 `n==0`（VTIME 超时）原无限 continue 致 `ReadEvent` 无键时**永不返回**（stop 的 join 死等；fakeTerm 模拟不了此行为，真 pty 由 render_audit 抓出），改为空闲周期返回 `errIdle`、`consoleImpl.ReadEvent` 转 `Event{Kind: EventIdle}`（不 dispatch），editor/picker 的 `Kind != EventKey → continue` 天然容忍；设备层「空闲不返回」旧契约测试同步更新为「空闲返回 idle、绝不变 EOF」（`TestReadKeyIdleIsNotEOF` 重写、`readKeyAsync` 跳过 errIdle）。**`render/markdown`**：`SetInputLimit(n)`（零值无限）+ `InputLen()`（P4 预告的决策 3 落点）——超限跳过原文累积、`feed` 照常，流式渲染不受影响只降级 `Rewind` 为前缀；repl 对正文与思维链两缓冲均设 1MB。**`repl/flow.go`**：`turn` 增 `segActive`/`width`；`EventReasoning` 关档时 `reasonBuf.Write` 丢块累积（`input` 即 segBuf，无需自攒）+ 心跳相位不变；段边界（`EventContent`/`EventToolStart`/`EventResponse`）重置 `reasonBuf`；`Hotkey`（关→开且有内容：`Rewind`+`Close` 重放整段——`Rewind` 只返回已闭合块、`Close` 补尾段；空段：提示「下一段生效」；开→关：收尾或提示）。**测试**：`repl/turnloop_test.go` 新增 8 用例（状态机 5：重放/空段提示/段重置/开档关档收尾/无内容关档；合流 3：CtrlO 流式端到端、**ToolStart ack 顺序**（fakeTerm 增 `park` 模式——空队列轮询而非 EOF，否则读循环自退使 ack 断言失效，另 `endReads` 原子计数以 REPL 构造期为基线）、尾事件渲染）；`readline` 增 `TestParseCtrlO`/`TestConsoleReadEventIdleNoDispatch`；`render/markdown` 增 `TestMarkdownInputLimit`。**变异复验** 5 处（ToolStart 无 ack、主循环不停读、Hotkey 不翻开关、重放不 Rewind、inputLimit 不检查）全部可拦——其中「主循环不停读」变异暴露**读循环丢弃路径不查 stopCh 的死锁缺陷**（已修：循环头非阻塞 select）。**render_audit**：`--sse-delay` 全局参数 + step 级 `delay`/`reasoning_deltas`（补方案 §9 自认的 mock SSE 无间隔缺口），新增 `clean-reasoning-toggle` 场景（真 pty 端到端：流式中按 `Ctrl+O` → 重放上屏 → 回合收尾）。**文档**：方案文档 P1 转已实施（含实施记录段：ack/inDone/EventIdle/stopCh/posix 门禁/Rewind+Close 六项偏差）、§8 决策 1–4 裁定、§9 缺口闭合；`render-pipeline.md` 补 `SetInputLimit`/`InputLen` 与「`Rewind`+`Close` 补尾段」；`AGENTS.md` 增合流约束一条与 `repl/` 结构行；`README.md` 补 `Ctrl+O` 快捷键说明；`docs/todos.md` T2 更新。验收：`gofmt -l` 干净、`go build/vet ./...`、`go test`/`-race ./...` 全绿（含变更后的 readline pty 契约用例）、`GOOS=darwin|windows build+vet` 全通、`render_audit` 15 PASS / 0 FAIL（含 `--sse-delay 0.05` 全过）。
- feat(render): P4 落地——`MarkdownBuf` 持有已喂输入并支持整段重放（`docs/stream-input-events.md` 分阶段方案的第一个落地阶段，**无需额外评审**）：`render/markdown` 的 `MarkdownBuf` 增 `input strings.Builder` 字段（`Write` 累积原文），新增导出 **`Rewind() []ir.Block`**——丢弃解析状态、按已喂原文重新解析整段，保留 `width`、可继续 `Write` 追加、可反复调用（`Write`/`feed` 拆分使重放不重复累积输入；`*b = MarkdownBuf{}` 后补回 `width` 与原文）；**删除 `Reset()`**（`grep -rn 'Reset()' render/markdown repl` 无 `MarkdownBuf` 调用点——连测试都没有，其「清空全部含原文」语义与 `Rewind` 并存易误用，`docs/style-split.md` 的删除清单早已列入）。动机：思维链「关→开」按段首重放整段时，消费者不必再自攒 `segBuf`（方案 §5 E / P4），为 P1 的状态机减负。**测试**新增 7 用例：与流式块序列等价（段落/表格/未闭合围栏混合，逐块渲染文本比对）、`Rewind` 后追加等价、**尾部留有未闭合 fence 时解析态被正确重置**、窄终端宽度保留（`SetWidth(6)` 的紧边距判定依赖 `width`）、空缓冲无输出、重复 `Rewind` 幂等（拦「输入被重复累积」）、`Close` 后重放。**变异复验**（4 处，各自可拦）：①`Write` 不累积输入；②`Rewind` 不重置解析态；③`Rewind` 不保留宽度；④`Rewind` 不用留存原文重喂——其中②③首轮未被拦，据此补了「未闭合 fence」用例、把宽度用例改成窄终端（`width<=0` 时 `compact()` 恒 false，宽表格无法区分），修后均可拦。**未落地**（按方案留待）：输入留存上限（取值与降级行为属方案 §8 决策 3，随 P1 定）、`repl` 侧 `segBuf` 删除（随 P1）。**文档**：`docs/render-pipeline.md`《流式渲染策略》补 `Rewind` API 与语义条、`docs/stream-input-events.md`（§3.7/§5 E/§7 P4/§7.1/§8 #9 状态转「已实施」，§11 事实索引行号更新）、`docs/reasoning-live-toggle.md`（归档文档加 `Reset`→`Rewind` 更正指针）、`docs/todos.md`（T2 的 P4 标注）。验收：`gofmt -l` 干净、`go build/vet ./...`、`go test ./... -count=1`、`go test -race ./...` 全绿，`GOOS=darwin|windows go build+vet` 全通，`python3 scripts/render_audit.py` 14 PASS / 0 FAIL（与基线一致）。
- docs(plan): 新增 `docs/stream-input-events.md`——流式期输入能力（首个消费者：思考期 `Ctrl+O` 切换思维链显示）的架构诊断与分阶段方案（**评估稿，未实施**，供多会话逐阶段评审）。**诊断**：按依赖自底向上逐层评估（`ctty` → device → `Console` → `repl` 输入/渲染 → `agent` 事件源 → `render/markdown`），结论是「额外处理 200 行」源于**五条缺失抽象**：A `Console` 无「常驻读者 + 全事件推送」（`Subscribe` 只推 `EventInterrupt`，`EventKey` 仅在有人调 `ReadEvent` 时 `dispatch`，`readline/console.go:78-137`）、B 无 Reader↔Lease 读权仲裁（`LendStdin`/`LendFull` 不挂起读者，`docs/terminal-console.md` §6 自认未落成）、C 事件源未合流（`agent.EventSink` 同步回调 vs `Console` 拉取，无单点循环 → 被迫跨 goroutine + 按键延迟）、D `agent` 缺 reasoning 段生命周期事件（responses 的 `response.reasoning_text.done` 等 type 落空、chat 的 reasoning/content 交替边界未上报）、E `MarkdownBuf` 不持有已喂输入（重放原料只能由消费者自攒 `segBuf`）；另附「额外处理 → 缺失抽象」7 行归因表、每条缺失的落点与「是否本功能必需」判定，以及 `文件:行` 事实索引。**方案**：需求边界经与需求方确认收窄（只服务流式输出期、工具期可整轮排除、提示符期用 `/reason` 命令、plain/非 TTY 不启用）；采纳「事件合流为单 goroutine 顺序循环」（agent 回调包一层 channel + 读键 goroutine → `select` 三路；零原子、零锁、零延迟、状态机线性），并记录被否方案（repl 内自建读循环 + 在 delta 里轮询原子开关：按键延迟无上界、跨线程记账约束、抽象仍落调用方）；分五阶段——**P1** 回合事件合流 + `Ctrl+O`（readline 只加 `KeyCtrlO`；含段状态机、工具期整轮停读、1 MB `segBuf` 上限）、**P2** `agent` 段生命周期事件（`EventReasoningEnd`）、**P3** `Console` 常驻 reader 与借出仲裁（还控制台层的债；含 pipe 设备 Idle 期不后台读的约束）、**P4** `MarkdownBuf` 重放能力（可选）、**P5** 文案与文档；逐阶段给出范围/形态/行为边界/验收/回归风险，并汇总 9 条待评审决策点与统一验收清单（含 `render_audit` 的 mock SSE 无 delta 间隔这一测试基建缺口）。同步：`docs/reasoning-live-toggle.md` 转**归档**并加指针（§1/§2 交互细节仍有效、§3/§4/§5 判定过时）、`docs/todos.md` T2 改写为「流式期输入能力（P1–P5）」、`AGENTS.md` 文档段引用更新。**未改代码**。
- docs(README,design,terminal-console): 修正「漏标 `interactive` 读 tty」的记载（手工验证复核产出，**代码零改动**）：真实失败形态**取决于命令链是否动过 `SIGTTIN/SIGTTOU` 处置**。子进程默认继承 tanya 的 `Ignore`（`SigIgn: 0x300000`）→ 内核把非前台读折成**立即 `EIO`**（真机实测 `read -r x </dev/tty` → `输入/输出错误`、瞬时返回（秒级计时 0s）、`rc=1`，不挂死，原记载成立）；但 GNU `timeout` 默认模式会把子进程这两个信号恢复默认（实测经 `timeout` 的子进程 `SigIgn` 变 `0x4`），此时读 `/dev/tty` 触发 **`SIGTTIN` 停止**、静默挂到工具超时强杀（`cmd.Cancel` → `KillGroup`）——实测 `timeout 3 head -c1 /dev/tty` 挂满 3s（`rc=124`），即 S5 条目「漏标 interactive 读 tty 立即失败（`EIO`，不挂死）」只覆盖未改信号处置的那条路径。同步修正 `README.md`《终端与信号行为》、`docs/design.md`《run_shell》实测契约与信号防护条、`docs/terminal-console.md` §8 行为变化表 #1，并就地改正 S5 条目内该分句。
- test(readline,repl,main,tools/shell): 控制台层测试补强与两处缺陷修复（S1–S7 复核产出，**仅测试侧、生产代码零改动**）：**缺陷**①`tools/shell/bridge_test.go` 的 `TTY_E2E_REUSE` skip 提示引用了早已不存在的 `TestRunShellBridgedRealTTYReuse`，照提示执行得 `testing: warning: no tests to run` + `PASS`（**假绿**）、真实复用路径零验证——改为 `TestRunShellFullRealTTYReuse` 并补「两次输入必须间隔喂入」（一次性写入会被第一个命令的 pty 吃掉，属正确语义非缺陷），按修好的提示 `script -qec` 实跑 PASS（2.46s）；②`repl/completer_test.go` 的 `TestCompleteSwitchTilde` `-count` 不安全（`os.Mkdir` 在 HOME 下建目录且不清理，同进程二次运行即 `mkdir … file exists`），改 `MkdirAll` + `t.Cleanup(os.RemoveAll)`，`go test -count=2 ./...` 从必失败转为全绿。**补断言（原缺口）**：`readline/device_posix_test.go` 新增 `TestKeysTermiosClearsSignalAndCanonical`——Keys 模式位组合 golden（清 `IGNBRK/BRKINT/PARMRK/ISTRIP/INLCR/IGNCR/ICRNL/IXON`、`ECHO/ICANON/ISIG/IEXTEN`、`OPOST`，`VMIN=0/VTIME=1`，且掩码外位不动；该组合此前只被空闲超时用例间接约束，漏清 `ISIG` 会致编辑器 `^C` 被行规程吃掉转成 SIGINT、落入 pending 并在下一回合补投递出「幽灵中断」）与 `TestSizeFromPTY`（pty winsize / 无 out / 非终端三态）；`readline/lease_linux_test.go` 新增 `TestLendFullThroughConsole`——以 `lendPump` 注入 pty、经真实 `Console.LendFull` 入口打通 `consoleImpl.LendFull` → `lendFullImpl` → `fullLease` 生产链（此前仅被 env 门控 E2E 触达、默认套件 0%）：断言三路接同一 pty slave、子进程 `/dev/tty` 读到输入并回显自身 tty、捕获流完整、`Release` 幂等且 termios 复原 + pty 释放 + 注入 tty 不被误改；`main_test.go` 新增 `TestConsoleForShellAdapter`（跨包薄适配器的租约透传与错误回传，此前零覆盖）；`repl/picker_test.go` 新增 `pickSession` 五用例（空列表、非逐键回落 `keys=false`、读尽与 `EventInterrupt`、取消键、尺寸变化重绘且不按旧行数上移光标）；新增 `repl/ask_test.go`（`ask` 回合前 `Console.Sane` 自愈 + 回合订阅中断 + 失败落错误行，`fakeTerm` 相应补 `sane`/`subs` 计数）。**变异复验（新用例均可拦）**：去清 `ISIG`、`Size` 行列互换、`fullLease.Release` 不释放、`consoleForShell.LendStdin` 断链、尺寸变化不重置行数锚点、`ask` 不 `Sane`/不订阅 —— 六处全部由对应新用例捕获（此前前两处与适配器断链均**无测试失败**）。**覆盖率变化**：`readline` 85.1%→87.0%、`repl` 88.6%→89.3%、根包 16.1%→20.8%；`posixTTY.Size`/`consoleImpl.LendFull`/`fullLease.Stdin`+`Release`/`pickSession`/`repl.ask` 由 0% 转 100%，零覆盖仅剩 `pipeDevice.Restore`/`Sane`、`nullLease.Release` 三个 no-op。验收：`go build/vet`、`go test`/`-race ./...`、`-count=2 ./...` 全绿，`gofmt -l` 干净，`GOOS=darwin|windows|freebsd build+vet` 全通，`render_audit` 14 PASS。
- docs(plan),refactor(ctty,readline,repl,tools,main): 控制台层 S6+S7——零残留核对与全量文档同步（T1 收官）：`docs/terminal-console.md` 状态转**已实施**（§5/§6 补「S5 落地记录」与「未落成的设计意图」一条：§5 曾写「`LendFull` 借出自动挂起订阅者/让出读权」，代码里**无**这层显式仲裁，读权靠约定——空转期无人读、编辑器/选择器在 `BeginRead`/`EndRead` 会话内读、借出期由 pty 泵独占真终端读；现无并发读者故无冲突，但**任何新增流式期读循环（如 `docs/reasoning-live-toggle.md`）必须自行在 `LendFull` 期间停读**，否则与泵抢字节）；残留 `rg` 复核：前台组四原语、`SecureTerminal`/`InitTerminalGuard`、`ProcessStopped`/`Stopped`/`MsgStopped`/`MsgSuspended`、`SnapshotInput`/`RestoreInput`/`InputModes`、`Handover`、`lendStdinImpl`、`terminalGuard` 全仓零命中，`ctty` 的模式原语调用点只剩 `readline` 的 device 与租约文件（+测试）。文档：`AGENTS.md`（终端原语条改为「`ctty` 只有原语、无前台组概念」、新增「终端持有者唯一 + 借出两型语义固定 + `^C` 两条规则 + 不做 `^Z` 检测」一条、结构块 `ctty/`/`readline/` 两行、文档段补 `docs/terminal-console.md`）；`docs/design.md`（架构块、事实归属、`docs/design.md`《run_shell》全节重写关键条——交互模式走 `LendFull` 且借不出即报错、桥接流程改 `cmd.Wait()`+`Release`、失败面列全、自愈改 `Console.Sane()`、平台表删 `ProcessStopped`、描述句与 sudo 实测契约重写、新增「执行期 stdin 与 `^C` 归属」条并删「终端前台移交」「挂起探测」两条、《状态行》定位句、《终端输入》分层与 `Sane`/pipe 设备、《测试》租约三层；另把 `Degraded` 一律改称 pipe 设备/pipe 设备）；`docs/ctty.md`（开头注转「已实施」、原语表删前台组四行与 `InputModes`/`SnapshotInput`/`RestoreInput` 三行、`IgnoreCtrlEvents` 与 `Open` 语义改写、设计原则删「统一用 `Getpgid(0)`」并改写 termios 条、分片表删 `modes_*` 三行、`emergencyRestore` 描述去前台组门控、迁移段标注为历史、验证与取舍段同步）；`README.md`（特性句改「普通命令 stdin 空设备 + 需要应答请用 `interactive: true`」、《终端与信号行为》重写：不再移交前台组、interactive 借不出即报错、信号四条改为「执行期 `^C` 中断回合并杀组 / 借出期归子进程 / `^Z` 全面无响应且不做停住检测」、通知句改「终端即将借出」）；归档文档加「更正（2026-09-27，控制台层 S5）」指针（`docs/interactive-tty.md`、`docs/shell-tool.md`、`docs/terminal-caps.md`、`docs/windows-console-mode-restore.md`、`docs/repl-status-append.md`）；`docs/reasoning-live-toggle.md` 状态更新为「依赖已就绪、但读权让出未落成」（原写「至少 S2」）；`docs/todos.md` 删 T1（T2 转为依赖已就绪）。**未改代码**（除文档外零改动），验收：`go build/vet`（含 `GOOS=windows|darwin`）+ `go test`/`-race ./...` 全绿、`render_audit` 14 PASS。
- refactor(ctty,readline,repl,tools,main): 控制台层 S5——直通与 `^Z` 检测下线（前台组整体退场、stdin 走空设备、interactive 借不出即报错）：`docs/terminal-console.md` §6 下线表 + §8 行为变化表全部落地（本系列唯一的行为变化阶段）。**前台组退场**：`ctty` 删 `OwnPgrp`/`ForegroundPgrp`/`SetForeground`/`IsForeground`（posix 与 stub），`emergencyRestore` 去 `IsForeground` 门控（tanya 恒前台，无条件复原）；`readline/secure.go`+`secure_stub.go` 整体删除（`InitTerminalGuard`/`SecureTerminal` 抢回体系），`main` 两行调用随之删除（`IgnoreJobSignals` 已由 `shell.ProtectTerminalSignals` 覆盖）；pty 借出不再 `SecureTerminal()`、不再校验前台组。**`LendStdin` 收敛为「空设备 + 终端锚点」**：`Lease` 删 `Handover`，`lease_posix.go` 的 stdin 直通租约（`/dev/tty` 直通 + 移交/归还 + isForeground 门控 + 模式快照）与 `lease_windows.go` 的 `stdinLease`（`CONIN$` + ctrl 掩蔽）删除，改平台无关的 `stdinLease`（`stdin=os.DevNull`）**加** posix 侧 `anchorTerminal()`（借出前 `SaveCursor`，`Release` 时 termios 复原 + `ResetModes` + `RestoreCursor`）；锚点是「子进程继承 stdout、可往屏幕写转义」的保护、与 stdin 直通无关，**试点删除时 `render_audit` 的 `clean-tty-scrollregion`/`clean-tty-modes`/`clean-alt-screen-exit`/`clean-tty-cup` 四条门立刻变红**，故保留；`ctty.SnapshotInput`/`RestoreInput`（`modes_*` 五文件）随旧租约下线，租约内改用 `GetTermios`/`SetTermios`。**`^Z` 检测下线**：`tools/shell` 删 `waitShell` 轮询、`Result.Stopped`、`MsgStopped`、`platform.ProcessStopped` 与 `neverStopped`、linux `linuxProcessStopped`/`statState`、darwin `darwinProcessStopped`，两处改直接 `cmd.Wait()`；`ProtectJobSignals` 与 `Setpgid`+`KillGroup` 树杀保留。**interactive 借不出不再回退**：`runFull` 失败（darwin/无终端/泵占用/未注入 console）由「回退前台直通」改为报错 `ErrNoLend`（`error: interactive 不支持（无法借出终端）`）——前台移交下线后回退只会让子进程拿到空 stdin 后失败；Windows 补齐 `lendFullImpl`（`CONIN$` 直通 + `IgnoreCtrlEvents`，不接 capture、输出直上屏），否则 S5 后 Windows interactive 会整体失效；文案同步（posix「交互式程序必须显式 `interactive: true`」、Windows「stdin 接控制台、输入输出直上屏」）。**自愈改 Console 纯模式复原**：`Console`/`device` 各增 `Sane()`（posix 幂等置回 sane 位、windows 复原开终端时的 console mode、pipe no-op），`repl.ask` 的 `readline.SecureTerminal()` → `r.con.Sane()`；`repl` 删 `MsgSuspended` 与 `toolview` 的 `Result.Stopped` 分支。**顺带修两处基线缺陷**：①`Console` 的中断监听改为在 `newConsole` 期捕获 `ctty.Interrupted()` 通道（此前 watcher goroutine 尚未被调度时到达的信号会丢，`repl` 中断用例在 `go test ./...` 并行跑测下假失败、`-p 1`/`-v` 才通过；本阶段暴露后定位并修掉）；②`keyEvent` 从 `device_posix.go` 提到无 tag 的 `keys.go`——S1 拆分 device 后 `GOOS=windows go build` 基线即断（缺该符号），三平台构建现已全通。测试：`readline/secure_linux_test.go` 四测迁为 `device.Sane()` 用例（抢回前台一测删除）、`lease_posix_test.go` 改写为「空设备 + 锚点序 + termios 复原 + 无终端兜底」、`tools/shell/tty_test.go` 旧五测（FG 交接/stdin 读 tty/`Stopped` 渲染/挂起探测/termios 恢复两测）下线并新增「终保持前台（子进程所见 tpgid = tanya）+ stdin 为空设备」、新增 `TestRunShellInteractiveWithoutTerminalErrors`/`TestRunShellNoConsoleInjectedErrors`/`TestRunShellNonInteractiveLendsStdin`，`tools/shell` 的 `fakeLease` 按新契约在 `Release` 关闭父侧写端（原先靠 `Handover`）。验收：三平台 `build`/`vet`、`go test`/`-race ./...` 全绿（含 `-count=30` 与四路并发压力复跑）、`render_audit` 14 PASS；真机 pty（`./tanya`，网关 `内网网关`）——普通 `run_shell` 执行期 `^C` → 回合中断（`↳ 已中断 · 229ms`）且子进程组零残留、`^Z` 无响应不挂死、`^D` 退出后 termios 与进入时逐位一致；`interactive: true` 借出 pty 直答可用（`GOT=hello`、`tty` → `/dev/pts/2`）、漏标 interactive 读 tty 通常立即失败（`EIO`，不挂死；链中程序恢复 `SIGTTIN` 默认处置时改为停止、挂到超时强杀，见上方修正条）、退出无残留。
- refactor(readline,tools,main): 控制台层 S4——终端借出收编进 Console（LendStdin/LendFull，纯结构搬迁）：`readline` 新增 lease 体系（`lease.go` 接口与转发、`lease_posix.go` 自 `runForeground` 保序搬迁的 stdin 租约、`lease_linux.go` 收编 `bridge_linux.go` 的 prepare/attach + `lendFullImpl` + `lendPump` 单例、`lease_darwin.go`/`lease_windows.go`/`lease_stub.go` 平台分片），`Console` 接口直接含 `LendStdin`/`LendFull`，`NewTTYBridge`/`TTYBridge` 退役；`tools/shell` 的 `Bridge` → `Console` + `Lease` 镜像接口 + `nullConsole`，`runForeground`/`runFull` 全经租约、不再直接调 termios/前台组/锚点原语，新增 `ErrNoLend`；`main` 造共享单例 Console（工具 + `repl.WithConsole` + ask 的 `InterruptContext`），以 `consoleForShell` 薄适配器承接跨包返回值差异（同 `Bridge` 注入先例）；测试：锚点两用例迁 `readline/lease_posix_test.go`，`bridge_test.go` 改 `fakeConsole`/`fakeLease`，`cwd_test.go`/`tool_test.go`/`tty_test.go` 相应迁移。验收：build/vet/test/-race 全绿、`render_audit` 14 PASS、pty 实机 `^D` 退出 exit 0 且 termios 逐位一致。
- refactor(readline,repl,main): 控制台层 S3——中断归一收进 Console（行为不变）：`consoleImpl` 增信号面常驻监听与 pending 补投递（`signalInterrupt` 锁内置「无订阅者」标记 + 快照订阅表 + 锁外分发；`watchSignals` 循环消费 `ctty.Interrupted()` 快照通道、命中退出态分发一次后返回防 busy-loop；`NewConsole()` 起 goroutine，`newConsole` 纯构造留给测试）；`Subscribe` 锁内消费 pending（已发生未消费的中断同步补投递、只补一次），三态「dispatch 现有订阅者 / pending 留给下一个 / 已消费不重复」与原「订阅前同步取快照」严格不弱；`repl.InterruptContext(con)` 改订阅 `EventInterrupt` 回调 cancel，`REPL.ask` 传 `r.con`、`main` 的 ask 单发造 `readline.NewConsole()`，`repl` 卸掉 `ctty` import；测试：`interrupt_unix_test` 传真 `NewConsole()`（真 SIGINT → Console → ctx 取消端到端）、`console_test` 补 pending 语义与 8 订阅者 × 16 中断并发（`-race`）。验收：build/vet/test/-race 全绿、`render_audit` 14 PASS。
- refactor(readline,repl): 控制台层 S2——Console 仲裁层与事件归一（行为不变）：新增 `readline/console.go`（`Event`/`EventKind` 四类、`Console` 接口、`consoleImpl` 订阅多播、`NewConsole()` 真 tty 失败退 pipe 设备——`NewTerminal` 的 bool 泄漏消失）；`Terminal` 接口与 `NewTerminal()` 退役、device 接口包内私有，`^C` 字节解释收进 device 单出口（`keyEvent` 把 `KeyCtrlC` 归一为 `EventInterrupt`，pipe 合成整行 `Key` 事件）；编辑器改 `NewEditor(con)` + 主循环吃 `Event`（`EventInterrupt` 承接原 `KeyCtrlC` 分支，新增 `KeyLine` case 接纳整行事件），选择器 `pickSession` 吃事件并带出 `keys` 供 `/load` 无参降级；REPL 的 `term`/`raw` 收敛为 `con` + `keys`，`WithTerminal(dev,raw)` → `WithConsole(con)`；测试：两侧 fakeTerm 实现新接口（`KeyCtrlC` 注入自动转 Interrupt、`noKeys` 复现「非 raw 输入」）、`TestEditorDegraded` 改真 pipe 设备驱动、新增 `console_test.go`（多播/退订/读错不分发/转发/归一/pipe 合成）。验收：build/vet/test/-race 全绿、`render_audit` 14 PASS、pty 实机打字/`^C` 归一清行/`^D` 退出 exit 0/termios 逐位一致。

## 2026-09-26
- refactor(readline): 控制台层 S1——device 正规化（纯结构搬迁，行为与公开 API 不变）：终端实现按设备形态重组为 device 体系，`terminal_posix.go`/`terminal_windows.go`/`terminal_stub.go`/`terminal_io.go` → `device_posix.go`/`device_windows.go`/`device_stub.go`/`device_io.go`（git mv 保历史），类型 `unixTerminal`→`posixTTY`、`windowsTerminal`→`windowsConsole`、`Degraded`→`pipeDevice`（挪出 `terminal.go` 成独立 `device_pipe.go`，`NewDegraded` 无外部使用者收私有为 `newPipeDevice`）；posix 位组合收进 device 单点——新增 `keysTermios`（原 `Raw()` 内联的 raw 组合）与 `saneTermios`（原 `secure.go` `secureTerminalFd` 内联的 sane 组合，`ctty/signals_posix.go` 的 `emergencyRestore` 份待 S5 简化时收敛），`secure.go` 改用后删 `x/sys/unix` 依赖；`Terminal` 接口、`NewTerminal() (Terminal, bool)`、编辑器/选择器/repl 消费面全部不动（`fakeTerm` 与 `editor.raw` 双路径按方案留待 S2 事件流统一）。测试：`exit_test.go` 的 `&Degraded{}`→`&pipeDevice{}`、`TestDegradedStopsOnExitRequest`→`TestPipeDeviceStopsOnExitRequest`，pty 测试随文件更名。验收：`build`/`vet`/`test`/`-race` 全绿；`render_audit.py` 全 PASS（含 clean-tty-modes/clean-interactive-release）；pty 实机冒烟——REPL 起动、编辑器 raw 往返（按键/退格/方向键）、`^D` 退出 exit 0、前后 termios 逐位一致。
- docs(plan): 控制台层方案定稿三层分层并裁决砍前台组——`docs/terminal-console.md` 重写：①分层由「ctty 之上单层 Console」改为**三层**（L3 消费者 / L2 Console 仲裁·无 tag 纯逻辑·fake device 可全量单测 / L1 device 设备面·每平台×设备一份完整实现：posixTTY、windowsConsole、pipe——stub 与 pipe 同型；ctty 零改动、不加模式常量，位组合收 posix device），起因为初版接口按机制设计（`Enter(Mode)`/`TransferForeground`/`MaskCtrl` 两个单平台方法）导致平台与设备差异泄漏（§1.4 修订记录）；②借出按意图分型 `LendStdin`（stdin=/dev/null）/`LendFull`（posix pty 泵+捕获 / windows 直通+掩蔽），`Lease` 只剩 `Stdin()/Release()`，机制名全部退出消费者面；③事件集定为 `Key/Interrupt/Resize/Hangup`（Resize/Hangup 按 device 能力可选；删无消费者的 `Suspend`、删与常量表不一致的 `Exit`），中断归一下沉 device 单出口，接口补拉模式 `ReadEvent`（编辑器/选择器同步循环）与 `Subscribe`（后台订阅）双入口；④**裁决一：前台组整体下线**——普通 run_shell 的 stdin 不再直通 tty（/dev/null），删 ctty 四个前台组原语、secure.go 抢回体系、移交/归还链与 isForeground 门控，Setpgid+KillGroup 树杀保留；^C 规则三条变两条（tanya 持有期一律归一 Interrupt·含普通工具执行期=中断回合并杀组 / 借出期归子进程）；⑤**裁决二：不做 ^Z**——删 waitShell 挂起轮询、ProcessStopped 两分片、Stopped 字段与 MsgStopped（tanya 自身 SIGTSTP 吞没保留）；⑥新增 §8 行为变化表（sudo/ssh 需显式 interactive 且 darwin interactive 不支持、裸 stdin 命令 EOF、执行期 ^C=中断回合、^Z 全面无响应）与 posixCapabilities 文案改写项；⑦阶段重排 S1–S7：device 正规化 → Console+编辑器/选择器 → InterruptContext → tools 接 Lease（纯结构搬迁）→ 直通与 ^Z 下线（行为变化独立验收）→ 清理 → 文档。`docs/todos.md` T1 子项、`docs/reasoning-live-toggle.md` 依赖段（「Owner 切换」→「借出」、阻塞点 S1–S3→S2）、`docs/ctty.md` 后续方向注（补两项裁决与「不再新增模式常量」）同步。**未改代码**。
- docs(plan): 控制台层方案正名——`Session`/「会话层」废止，定名 `Console`/「控制台层」：该层并无会话语义（无起止、无轮转、进程存活期常驻单例），且 `Session` 与 agent 侧会话（会话存储、归档会话、`/load`）概念直接冲突。`docs/terminal-session.md` 更名 `docs/terminal-console.md`：标题与全文泛称、概念表「会话（Session）」→「控制台（Console）」并补命名说明、接口草图 `Session interface`→`Console interface`、S6 验收 rg 清单 `session*.go`→`console*.go`；§1.2 的「会话选择器」指 agent 会话、语义合法保留。同步引用：`AGENTS.md`（终端文档段、reasoning-live-toggle 阻塞说明）、`docs/ctty.md` 后续方向注、`docs/todos.md` T1 与 S1 子项、`docs/reasoning-live-toggle.md`（依赖段四行 + `Session.Subscribe`→`Console.Subscribe`）。**未改代码**（方案仍在规划态，实施时代码符号直接用 `Console`）。
- docs(plan): 终端会话层立项 + 流式期 `Ctrl+O` 切换思考显示后延——新增 `docs/terminal-session.md`（唯一持有者 + 租约 + 事件归一：现状证据为四份终端模式定义 `readline/terminal_posix.go:42`/`bridge_linux.go:99`/`secure.go:39`/`ctty/signals_posix.go:15`、四个输入消费者 `readline/editor.go`/`repl/picker.go`/`readline/bridge_linux.go`/`tools/shell/shell.go:337,356`、`^C` 四条路径（编辑器字节解释 / 回合期 SIGINT / 前台组交子进程 / 桥接透传）；含模式表（`Cooked`/`Keys`/`Pump`/`Sane`，`^C` 归属三条规则）、接口草图（`Session.Subscribe`/`Session.Open`→`Lease`）、搬迁清单、平台映射、S1–S7 阶段与验收、实机回归清单、明确不做；结论：tanya 持有期的 `^C` 一律由会话层从字节归一，**前期讨论中的「半 raw」概念作废**）；新增 `docs/reasoning-live-toggle.md`（该功能方案定稿并标注**后延**，阻塞于会话层 S1–S3：段内累积 + 段首重放、工具执行期不响应、重复开关按同一模式重放）；`docs/todos.md` 登记 T1（终端会话层，P0，含 S1–S7 子项）与 T2（后延）；`docs/ctty.md` 增后续方向指引。**未改代码**。
- docs(AGENTS): 精简 `AGENTS.md`——14.2 KB → 11.7 KB（−17%，约 3.9k → 2.9k token，每轮请求固定注入，本次会话实测上下文 ~10.3k token 中该文件占三成以上）；**只删可查的实现细节与重复，不动任何约束语义**。删除项：`package 划分` 条的包职责括号（与《结构》段重复）、`工具抽象` 与 `工具结果` 两条合成一条（内容与《结构》段 `tools/` 行、`docs/design.md`《工具》重复）、根文本两条 embed 合一条、`配置分层`/`Validate`/`agent 零加载` 三条中与《配置分层》逐字重复的字段清单（`base_url`/`model`/`data_dir` 等 13 项、UI 八项）、变更叙述（「解析点已随 run_shell 外置移到」「随工具外置改为」「保留既有行为」「属删除的导出 API」——违反文件开头「只记现行约束」口径）、取证与实现细节（`os.Geteuid() == 0`、Windows 恒 false、`go list -deps ./agent`、`§5.9`、`*shell.Result`、`ctty.Bell`/`ctty.NotifyOSC` 等）；「文档」段 6 行 → 5 行、《结构》段措辞收紧。完整性核对：抽旧版全部反引号标识符与规范词（必须/一律/不得/不做/恒/仅）逐项比对新版，差值均为措辞变化而非约束丢失；对写代码有直接价值的契约保留并补齐（`Tool` 三方法名、`ctty.IsRoot()` 平台行为、通知外部程序复用 `shell.Resolve` 同一套解析、Windows 输入后端与 interactive 直通已实现）。未做（评估后判定不值）：删除《结构》/《文档》两段导航（合计约 1 KB，删后每次任务需额外 ls/grep 定位包与文档，收益低于成本）。
- style(agent,repl): 清理 gofmt 遗留——`agent/ua_test.go` 文件尾多余空行、`repl/sessrow_test.go` 与 `repl/settle_test.go` 的 `agent.Config` 字面量对齐（字段间空行分组致 gofmt 重排对齐组），三处均为历史遗留、与路线 B 搬迁无关；`gofmt -l .` 全清，build/vet/test 复验通过。

## 2026-09-25
- refactor(agent,config,main,repl,tools,docs): 路线 B 收官——`run_shell` 与内置三件套整体外置到新增顶级包 `tools`，`agent` 成为**零内部依赖**的纯核心（`go list -deps ./agent` 不含任何 tanya 包，连 `ctty` 都断开）。落点由原计划的 `agent/shell` 改为顶级 `tools`：根包 `tools`（`Options{ShellOverride, Home, Workspace func() string, Bridge, LookPath, Programs}` + `Shell`/`Standard`，`Standard` 返回固定顺序 `run_shell, get_time, get_env, calc`）、`tools/shell`（原 `agent/shell.go`/`shelltool.go`/`tty_bridge.go`/`shell_platform*.go` → `shell.go`/`tool.go`/`bridge.go`/`platform*.go`）、`tools/builtin`（原 `agent/builtin.go`）。**内置三件套一并搬出**是为了让「工具清单与顺序」完全由装配点决定：`agent` 只剩 `agent_custom`（需要活体 `*Agent` 做自省，留在核心）并**恒居末位**，故 `assembleTools(registered, ctl)` 合成的 wire 顺序与改造前**逐字节一致**（`run_shell, get_time, get_env, calc, agent_custom`），prompt cache 前缀不作废；注册语义随之改为「注入保序在前 + 内置末位」，`lookup` 首个匹配胜出故外部同名工具可遮蔽 `agent_custom`（不再有「内置优先」）。符号收敛：`ShellResult`→`Result`、`ShellChunk`→`Chunk`、`ShellKind`→`Kind`、`ShellInvocation`→`Invocation`、`ShellMaxOutput`/`ShellTimeoutSec`/`ShellInteractiveTimeoutSec`/`ShellTimeoutLimit`→`MaxOutput`/`TimeoutSec`/`InteractiveTimeoutSec`/`TimeoutLimit`、`ResolveShell`→`Resolve`、`TTYBridge`→`Bridge`、`shellTool`/`shellToolConfig`/`newShellTool`→`Tool`/`Config`/`New`、`shellProfile`→`profile`、`runShellForeground`/`runShellBridged`→`runForeground`/`runBridged`、`effectiveShellTimeout`→`effectiveTimeout`、`parseRunShellArgs`→`parseRunArgs`；shell 专属文案（`MsgBadCwd`/`MsgNoShellFmt`/`MsgShellOverrideFmt`/`MsgInterrupt*`/`MsgTimedOut`/`MsgStopped`/`MsgNoOutput`/`MsgTrunc*`/`MsgErrLine`）落 `tools/shell/messages.go`，`get_env`/`calc` 的文案落 `tools/builtin/messages.go`，共享的 `MsgErrPrefix`/`MsgParseArgs` 留 `agent` 并被引用（文案单一来源）；新增导出 `agent.NewToolDef` 供结构体式工具装配 `Definition`（`NewTool` 仍服务于闭包式）。`agent` 侧删除 `shell*.go`/`builtin.go`/`tty_bridge.go`、`Agent.bridge`/`Options.bridge`/`WithTTYBridge`、`Agent.ProtectTerminalSignals`、`builtinTools()`/`allTools()`（改 `assembleTools`），`Config.Shell` 与 `config.Load` 的 `TANYA_SHELL` 覆盖移到 `config.Config` 顶层字段（yaml 键名与 env 名不变，`config.example.yaml` 与 `tanya config` 输出逐字节不变）——原 B4 的实施部分并入本步，B4 只剩文档与验收。`main` 改为 `tools.Standard(tools.Options{ShellOverride: cfg.Shell, Home: home, Workspace: func() string { return a.Workspace() }, Bridge: readline.NewTTYBridge()})` 一次取集后 `agent.WithTools(list...)` 注入，`shell.ProtectTerminalSignals()`/`shell.Resolve(cfg.Shell)`/`shell.Timeout*`/`shell.MaxOutput` 取代原 `agent.*` 入口，`buildNotifier` 收 `shell.Invocation`。**`/switch` 的工作区跟随换机制**：注入的工具不再随换区重建（`Agent.loadWorkspace` 只重建 prompt/store），改由 `Workspace func() string` 每次执行现取 `Agent.Workspace()`——`tools.Options.Workspace` 为 nil 时退回进程 cwd，`shell.Tool` 内的 workspace 由「装配期字符串」变「活取回调」，`resolveCwd` 的相对路径基准同步跟上。测试：13 个 shell 用例文件与 builtin 用例整体迁 `tools/shell`/`tools/builtin`（`readline.NewTTYBridge` 接口与 `shell.Bridge` 方法集一致，直接赋值即可），`agent` 侧改注入 `run_shell`/`calc` 桩（`agent/stub_test.go`，按 ctx 取消时机复现「运行中中断」/「未执行」两条结果语义）与 `agent.NewToolDef`/`assembleTools` 顺序断言，`repl` 的 `Meta` 断言改 `*shell.Result`、通知改 `shell.Invocation`/`shell.Kind`；新增 `tools/tools_test.go`（标准集顺序与 definition 完整性、`shell` 覆盖解析、**经真实 agent + `/switch` 验证 run_shell 默认目录跟随**）、`tools/shell` 的「工作区活取」「`Invoke` 坏参数/`Meta` 透传」用例，`/switch` 的「shell 解析失败即拒绝切换」原子性断言随之下线（该失败模式已不存在）。验收：`go build/vet/test/-race ./...` 全绿；`go list -deps ./agent` 只剩标准库；`tanya config | diff - config.example.yaml` 为空；真实网关（`内网网关`）跑通 `tanya ask`（工具块 `▸ run_shell pwd` → `/home/u/Project/tanya`）与 pty 下 REPL `/switch /tmp` 后同一条命令回 `/tmp`；`AGENTS.md`（package 划分/工具两条/配置分层/启动要求可用 shell/结构块）、`docs/design.md`（架构块、设计取舍、事实归属、《工具》《run_shell》《builtin》《终端通知》《终端输入》《配置分层》《系统提示头部》《测试》）、`docs/shell-tool.md`、`docs/ctty.md`、`docs/cache-probe.md`、`docs/todos.md` 同步（`docs/interactive-tty.md` 等归档文档保留当时记录，只在新文档补对照说明）。

## 2026-09-24
- refactor(agent,main,docs): B2 环境段移交 `main` 组装——环境段整体移出 `agent`，`main.systemBase(cfg)` 组装「内置提示词 `system_prompt.md` + 空行 + 环境段」作为 agent 的**初始化基座**，经 `agent.WithSystemPrompt` 一次注入（段序：提示词 → `# 环境` → `# 全局说明` → `# 项目说明`）；`agent` 侧**零 env 概念**——删除 `envSection`（`envprobe.go` 改名 `path.go`，只留 `shortPath`）、`Agent.env` 字段、`runtimePrompt()`（`buildMessages`/`totalTokens` 改用 `prompt.system()`）、`promptBuilder.runtime()`、`EnvReporter` 接口（B1 声明、从未接线）；环境段**去掉 CWD 行**（agent 作为通用核心不感知工作区，`/switch` 换区不再改写 system 前缀、缓存前缀不再随之作废），行集变为 OS/SHELL/TTY(条件)/TIMEOUT/OUTPUT 五行、文案逐字节沿用旧实现；`agent` 导出 shell 执行契约常量（`ShellMaxOutput`/`ShellTimeoutSec`/`ShellInteractiveTimeoutSec`/`ShellTimeoutLimit`）与 `ShellInvocation.Name`（`ResolveShell` 填 `profile.Name`）供 main 拼装；环境段随基座**进快照**（写入会话首行 system，`/load` 随首行还原、不再重算）；测试：删 `envprobe_test.go`、`TestShortPath` 迁 `path_test.go`、`agent_test.go` 的 `TestRuntimePromptAppendsEnv` 改 `TestSystemPromptIsInjectedBase`、`TestEnvStableInSession` 改断言快照冻结、`workspace_switch_test.go` 删除 CWD 行断言、`prompt_test.go` 删 `runtime()` 用例、新增 `main_test.go` 的 `TestEnvSectionNoCwdAndGolden`/`TestSystemBaseAppendsEnvAfterPrompt`；`AGENTS.md` 系统提示词条与结构块、`docs/design.md`《环境段（envprobe）》改写为《系统提示头部（env 段）》并同步《系统提示与缓存友好》、《工具》段删 `EnvReporter`、`README.md` 使用与 `docs/todos.md`/`docs/shell-tool.md`/`docs/cache-probe.md` 同步
- feat(agent,repl,docs): B1 工具注入点 + 通用工具/结果抽象——`agent.ToolResult` 由 `{Shell *ShellResult; Text string}` 收敛为 **`{Text string; Meta any}`**（删 `Content()` 方法：`Text` 即模型侧内容、`Meta` 是表现层结构化载荷），`run_shell` 填 `Meta: *ShellResult`、`repl` 改类型断言渲染（断言失败回落 `textView(res.Text)`），核心不再引用任何具体结果类型；新增**构造期外部注册** `agent.WithTools(...)` + `Options.registered`，工具集在 `agent.New` 装配期合成为「内置 `allTools()` + 注册项追加在后」（`loadWorkspace` 一行，`/switch` 时重新拼接），**运行期冻结、无运行期注册 API**，注册**仅作契约**（不校验重名、不仲裁，`lookup` 首个匹配胜出故内置优先）；新增外部构造工厂 **`agent.NewTool(name, desc, params, fn)`**（唯一工厂，替代包内 `builtinTool` 不可见），`builtinTools()` 改用之、行为不变；可选接口 `interactiveTool` 导出为 **`Interactive`**，新增 **`EnvReporter`**（env 段自述，B2 接线，本阶段仅定义）；测试补 `WithTools` 注册生效/顺序/不注册不变、`Meta` 回落三类，`ToolResult{Shell:…}` 全量改 `{Meta:…}`；外部 module 实测注册工具进入请求 `tools` 段末尾（`[run_shell get_time get_env calc agent_custom lookup_order]`）；`AGENTS.md` 工具约束两条、`docs/design.md`《工具》与设计取舍同步
- refactor(agent,config,main,repl,docs): 配置分层——`agent.Config` 收窄为 agent 运行时的 14 项核心配置（LLM 接入 / 工作区会话 / shell / 归档策略 + 非 yaml 的 `ConfigPath`），终端表现项（`show_reasoning` / `bell` / `notify_osc` / `notify_cmd` / `colors` / `theme` / `palette` / `tool_output_lines`）整体外移到新增顶级包 `config`（`config.UI`）；**`agent` 从此不提供任何配置加载机制**——删除 `agent.LoadConfig` / `agent.DefaultConfig` / `defaultConfigPath` / `defaultDataDir` / `normalizeConfigPath` / `expandHome`、`normalize*` 改导出（`NormalizeEffort` / `NormalizeApiProtocol`）、不再读 yaml 与 env（依赖仅剩 `golang.org/x/sys`），改为纯结构体（`agent.Config` 保留 yaml tag 供 `config` 以 `yaml:",inline"` 合成）；配置文件路径由调用方写入新增结构体字段 `Config.ConfigPath` 直接读取（**不引入 Option / loader**），`agent_custom` 的 `config_path` 键据此回报、空则 `(未设置)`；新增 `Config.Validate()`（`base_url`/`model`/`user_agent`/`data_dir`/`config_path` 非空、`api_protocol`/`session_mode` 合法、归档阈值与保留数在界内），`agent.New` 入口即校验、缺失/非法直接报错、`nil` 配置返回 `MsgNilConfig` 而非 panic（`api_key` 为唯一豁免，保留「可启动、首次请求才警告」的既有行为）；新包 `config` 承担 yaml 加载、`TANYA_*` env 覆盖与默认值填充（`config.Load` / `config.Default`），`Path` 与 `Config.ConfigPath` 同源；yaml 键名、env 名、`config.example.yaml` 与 `tanya config` 输出**全程逐字节不变**（旧配置零迁移）；`main` 唯一加载点改为 `config.Load`，`buildNotifier` 收 `config.UI`、新增 `repl.WithToolOutputLines` 取代 `Agent.ToolOutputLines()`（默认常量落 `repl.DefaultToolOutputLines`，`repl` 不依赖 `config`——`repl → config` 边不存在）；测试搬迁与夹具调整（`agent/config_test.go` 整体迁 `config/config_test.go`、`UA` 头用例独立成 `agent/ua_test.go`、`defaultConfig()` 移入 `agent/fixtures_test.go` 作同包夹具、`main_test.go` 改比对 `config.Default()`、repl 各测试补必填字段）；`AGENTS.md` 结构块与设计约束、`docs/design.md` 新增《配置分层》与《config 子命令》相关引用、`docs/agent-control-tool.md` 同步

## 2026-09-22
- feat(main,ctty,repl,docs): 启动即拒绝 root（euid 0）——新增 `ctty.IsRoot()`（`ctty/privilege_posix.go` 覆盖 `linux || darwin`、取 `os.Geteuid() == 0`，`ctty/privilege_stub.go` 覆盖其余平台恒 false，Windows 无 uid 语义故不检查），`main.rootRefusal()` 在构造 `repl.Streams` 之后、任何子命令分支之前拦截，**一律拒绝**（`-v`/`config`/`ask`/`init`/REPL 无豁免；入口单点，将来新增子命令不会漏），命中即经 `st.FailErr` 报 `repl.MsgRootRefused` 单行并以 1 退出（只落 stderr、stdout 干净）；`-h`/`--help` 与非法选项不受影响（`flag.Parse` 在检查之前已分别以 0 / 2 退出）；逃生舱为 `TANYA_ALLOW_ROOT` 且**只认精确值 `1`**（`main.envAllowRoot`，静默放行、不进配置文件、无 REPL 命令，覆盖容器默认 root 的场景）；判定刻意留在 `main` 而非 `agent`，把 `agent` 当库用时不判权限；测试补 `ctty/privilege_posix_test.go`（断言 `IsRoot()` 与 `os.Geteuid() == 0` 一致、不硬编 false，root 身份的 CI 同样通过）、`ctty/privilege_stub_test.go`（恒 false）与 `main_test.go` 的 `TestRootRefusalMatrix`（`""`/`1`/`true`/`0` 四值 × 当前特权，非 root 环境下除 `1` 外一律放行且文案等于 `MsgRootRefused`）；验收用 `unshare -r` 造 userns root 实测：`-v`/`config`/`ask`/`init`/无参 REPL 全部 exit 1 且 stdout 无输出，`TANYA_ALLOW_ROOT=1` 恢复放行、`-h` 仍 exit 0、非法选项仍 exit 2；`AGENTS.md` 设计约束、`README.md` 特性与使用、`docs/design.md` 新增《启动安全检查》、`docs/ctty.md`《分片》登记新文件同步
- feat(main,repl,docs): `-h`/`--help` 补齐四种运行模式说明——此前 usage 只列全局选项，`tanya`/`tanya ask`/`tanya init`/`tanya config` 四个入口无任何交代；新增 `repl.UsageHead`（用法行 + 模式段四条 + `选项:` 标题，模式段描述列按**显示宽度**对齐——CJK 记 2 列、源码列宽与终端列宽不等，改文案需重新量宽）与 `main.writeUsage(w, fs)`（固定文案 + flag 包按定义清单生成的选项段，不手抄默认值；`fs.SetOutput` 以 defer 还原，不留状态副作用），`flag.Usage` 在 `flag.Parse` 前指向它——输出仍走 stderr、`-h`/`--help`/`ask -h` 仍由 flag 包以 0 退出，未定义选项打印同款 usage 后以 2 退出；选项定义抽到 `main.registerFlags(fs) *cliFlags`（`main` 的 `flag.CommandLine` 与测试的独立 FlagSet 共用同一份清单，避免测试二进制自带的 `-test.*` 选项混入），`main` 内 flag 访问改为 `f.xxx`；`ask`/`init`/`config` 参数出错时仍只报各自 `Msg*Usage` 单行、不打印整份用法；测试：`main_test.go` 断言输出以 `UsageHead` 开头、每个已登记选项名都出现在输出里（新增选项不会漏进帮助），新增 `repl/messages_test.go` 断言四个模式行描述起始列一致（按 `term.Width` 量）且 `ParseCommand` 认识的每个子命令在用法里都有行——删行与错位两条反向对照已验证会失败；`docs/design.md`《运行模式》补用法文本条，`README.md` 使用清单补 `tanya -h` 一行
- feat(main,repl,agent,docs): 新增 `tanya config` 输出内置默认配置——仓库根 `config.example.yaml` 经 `//go:embed` 编译期嵌入 `main`（与 `system_prompt.md` 同法，仍是单二进制），新增 `repl.RunConfig` 原样写到 stdout（`st.Print`/KindNotice，rich 与 plain 两档同样可见，末缺换行则补一个，**不加任何提示行**，故 `tanya config > ~/.config/tanya/config.yaml` 的产物与仓库示例逐字节一致、`diff` 为空）；`CmdConfig` 分支在 `-v` 之后、`agent.LoadConfig` 之前返回——不读配置、不探测终端、不装信号，配置文件损坏或缺失、无控制终端、被重定向时同样可用，带多余参数报 `MsgConfigUsage` 并以 1 退出（对齐 `init`）；明确不做写文件开关、不与 `init` 联动生成 `config.yaml`、不探测既有配置；`session_mode` 的默认值由隐式空串改为显式 `auto`（`resolveWorkspaceDirs` 的「空即 auto」分支保留，行为不变）使示例与代码同源，新增导出 `agent.DefaultConfig()` 供根包 `main_test.go` 逐项比对示例的全部显式键（含 `api_key`；`data_dir` 允许 `~` 写法、比对前展开；注释掉的项不参与），另以 `yaml.Node` 取示例顶层显式键集合、断言全部纳入比对表——往示例加显式键而忘了同步 `DefaultConfig()` 或比对表会被测试拦下，守护「文档也是默认值」不漂移；测试补 `ParseCommand` 用例、`RunConfig` 原样/补换行/空文本/plain 可见四类，验收 `./tanya config | diff - config.example.yaml` 为空、注入临时 HOME 后生成的配置可被正常加载（`ask` 报 api_key 未配置即证明解析通过）；`AGENTS.md` 结构块与设计约束、`README.md` 使用与配置章节、`docs/design.md`《config 子命令》同步

## 2026-09-21
- feat(repl,ctty,agent,main,docs): 注意力通知扩为三种行为、尽力而为——`notify_osc` 写终端原生 OSC 9 通知（`ctty` 抽出 `writeTTY` 原语、`Bell()` 与之共用并把三份分片改名 `write_*.go`，新增纯函数 `oscFrame` 与 `NotifyOSC()`），`notify_cmd` 调外部程序（单条字符串，经新增的 `agent.ResolveShell`/`ShellInvocation` 复用 `run_shell` 同一套 shell profile，启动解析一次），与既有 `bell` 经 `repl.Notifiers` fan-out、各自独立开关；载荷在新增的 `payloadOf` 单点成品化——`title` 固定 `tanya`、`kind` 取 `done`/`failed`/`input`、`content` 由文案模板生成后经 `term.OneLine` 压单行并截断（200 列），三种行为拿到的是同一份"可直接落屏/直接喂程序"的文本；外部程序异步执行、单飞丢弃、固定 3s 超时、stdio 接空设备、失败静默，占位符只 `{title}`/`{content}`/`{kind}` 三个且替换值按目标 shell（posix/powershell/cmd）包成安全字面量、单趟不递归，启动即校验未知占位符/花括号不配对/占位符紧邻引号三类错误（命令里的花括号一律按保留语法处理，`${VAR}`、awk 花括号脚本等会被拒绝，复杂逻辑需外置脚本，README 与示例配置已标注）；**通知定为尽力而为**：不探测终端、不做 tmux 透传、不做平台特化适配、失败不报错不打提示（不生效场景如 Terminal.app 不认 OSC、tmux 吞帧、无通知服务，均记为已知取舍）；端到端实测（pty 下失败回合）OSC 帧与外部程序分别收到 `tanya: 回合失败 · 0ms` 与 `failed|tanya|回合失败 · 0ms`，`notify-send` 真程序路径无崩溃无残留；测试补 OSC 帧字节、无控制终端恒错、载荷清洗与截断、三种 shell 引号表、模板校验、单飞与超时、fan-out、OSC 门禁，以及 `ResolveShell` 与 `notify_osc`/`notify_cmd` 配置解析
- refactor(agent,main,docs): 内置系统提示词外置为顶层 `system_prompt.md`——`main` 以 `//go:embed` 编译期嵌入、经新增的 `agent.WithSystemPrompt` 在构造时注入（`agent` 删去 `const DefaultSystemPrompt`，未注入即无内置段），文件缺失即编译报错、仍是单二进制；`promptBuilder` 增 base 参数，注入文本在构造期归一化（CRLF→LF、去尾部换行，抵消编辑器尾换行与 Windows 检出 CRLF），`Agent.basePrompt` 保证 `/switch` 重建工作区后内置段仍在；顺带对齐三处空提示词语义——`sessionStore.append` 不再空写 system 快照行（与 `loadFrom` 的「首行 system 且非空才算快照」对称，原先 `DefaultSystemPrompt` 恒非空使该不对称不可达），`promptBuilder.runtime` 空快照时不留前导空行，`build` 空 base 下 AGENTS 段拼接同样不留前导空行（分隔空行仅在已有内容时补，仅库用法可达）；测试与默认文本解耦（`newTestAgent`/builder 注入 `BASE` 占位，4 处整串比较改以注入值为基准，新增归一化与空快照用例，`TestNoticeTurnPersisted` 改断言「空提示词不落快照行」并覆盖 4 条消息）；重构前后对注入文本做 sha256 核对，`4c4905e7…d19de`/600 字节逐字节一致
- docs(design,AGENTS,README,cache-probe): 缓存不变性扩充解释——明确 history append-only / system 快照冻结 / `/load` 还原首行是**为命中 provider 前缀缓存服务的优化手段**而非功能红线，保证范围限定「同一二进制 + 会话首行快照未被改写」（进程内多轮、重开快照未变的旧会话均命中，provider 侧缓存 TTL ≥ 600s）；跨版本不在范围内——升级后默认提示词/工具清单/env 段变化导致 `/load` 旧会话首轮 miss 属预期，代价仅首轮，落盘快照不被改写、`/fork` 不受影响；要守的是**进程内**稳定性而非跨版本字节相同，改模型侧文案按 `docs/cache-probe.md` 台阶估代价、不必为字节不变放弃功能；`AGENTS.md` 工具清单条措辞由「改动会破坏 prompt cache」改为「缓存前缀作废（代价可接受）」并新增缓存范围条，`docs/design.md`《环境段》的「准入红线」补进程内限定
- fix(readline,docs): 补全 ghost 提交后残留——`Enter`/`^C`/`^D`(EOF) 先清 ghost 重绘该行再换行（ghost 只活在渲染帧、不在 `buf`，原先回车只移走光标，置灰文本原样留在屏上、跨行时还留到下一物理行）；`Editor.render` 增 `rowsUsed` 记录上一帧占用的物理行数，重渲染先回块首、`\x1b[J` 清首行后逐行 `\r\n`+`\x1b[J` 清完整块再上移回块首——内容变矮（ghost 消失、长输入退格变短、菜单 Esc 关闭）不再留尾行；`Readline` 起始与 `Ctrl+L` 把 `rowsUsed` 复位为 1，避免误清提示符下方已有内容（Ctrl+L 保历史语义不变）；清行数再以「屏幕高度-1」封顶——块高于屏幕（长输入）时不对屏幕外的行发下移，实测该场景滚出屏幕的行数由 1891（其中 940 行空白）压回 951、与修复前基线持平；新增 `readline/vtscreen_test.go`（精简 VT 屏幕模型：`\r \n`、`ESC[J`、`ESC[K`、`ESC[<n>A`、`ESC[<n>C`、SGR 忽略）与屏幕级回归用例（行内 ghost、ghost 跨行、退格收缩、菜单 Esc、`^C` 清空）
- docs(ctty,design),test(repl): 终端通知收尾——`docs/ctty.md` 补登 `Bell()` 原语与 bell 三份分片（posix/windows/stub）；`docs/design.md` 修正 `ask` 指代（指 CLI 子命令，REPL 内对话回合照常参与通知）与门禁措辞（plain 档与提示可见性一致，`-p --verbose` 有提示但不响）；`repl/notify_test.go` 补分发层用例（斜杠命令、空行经 `Run()` 不通知）并把恒假的 `d < 0` 耗时断言改为「正值且不超过 1 分钟」（负向对照：篡改 start 即报错）
- feat(repl,ctty,agent,main,docs): 终端提示音与通知抽象——`repl.Notifier`/`Notification`（原因 + 信息：`NotifyTurnDone` 带 `Duration`/`Failed`、`NotifyNeedInput` 带 `Tool`）承接行为，触发语义只两处（`turn.End` 成功与报错、`turn.Handle` 的 `EventToolStart` + `Interactive`），门禁为交互富档 TTY；`BellNotifier()` 是当前唯一实现，经 `ctty.Bell()` 写控制终端 BEL（Windows `CONOUT$`、其余平台 stub），不进 stdout、不沾 `output` 门禁与行首记账；yaml `bell` 默认关闭，opt-in，`ask` 单发不装配也不可达触发点
- docs(design): 明确 `ask` 的外部调用定位（外部调用向、默认 plain+verbose、刻意不参与交互向注意力反馈），并记录已决取舍：不监听子进程真实读取 stdin 的时刻，只在 `run_shell` 主动声明 `interactive` 时通知

## 2026-09-20
- feat(repl,docs): 工具调用参数显示全覆盖——`toolArgsView` 按工具名分派参数视图，非 `run_shell` 工具（`get_env`/`calc`/`agent_custom`）走通用键值渲染（内联 `key: value`、多参数 ` · ` 连接、超宽/多行转块形态逐项一行、键序按 JSON 原文）；数组值逗号连接、对象压紧凑 JSON、空参数只显示工具名、坏 JSON 退回原样；`run_shell` 补显式 `timeout` 行；折行与 8 行上限抽成 `capLines` 共用，通用省略文案 `… 省略 N 行（完整参数见 /history）`
- feat(repl,docs): `/switch` 参数目录补全——ghost 与 Tab 菜单列前缀基准段（`~`/绝对路径/相对按当前工作区）的一级子目录，只取目录（符号链接跟随目标判定，与切换口径一致）、候选带尾 `/` 下钻、裸 `..` 补成 `../`；隐藏目录需敲 `.` 才出现，名字含空白或控制符（含 DEL）跳过；工作区基准 `workspaceDir` 活取、换区即跟随，逐键一次 `ReadDir`、无缓存
- feat(agent,repl,docs): `/switch <dir>` 切换工作区——`Agent.loadWorkspace` 抽出 `New` 的装配路径，按新目录原子重建 shell 工具/system 提示/会话存储/env 段并放弃当前会话（历史清空、会话轮转，旧文件不动）；`run_shell` 默认目录由进程 cwd 改为当前工作区（显式 `cwd` 才回显），提示符 `{cwd}`/`/stat`/归档卷注释同步跟随，目标非法或等同当前时拒绝且状态不变
- fix(agent): responses 协议 reasoning 回传补 `summary` 空数组——阿里（dashscope responses 兼容层）等端点要求 input 中 reasoning item 必须携带 summary 列表，缺失时第二轮起 400 Invalid 'summary'；OpenAI 侧该字段本就合法，空数组双向兼容

- feat(render,repl,docs): markdown 表格渲染——IR `Table` 块 + 三行前瞻定列宽（表头/分隔/首数据行）+ 外框与列对齐；列宽不封顶、超宽单元格不截断，终端宽度只用于切紧边距；/theme 样例与 README 补表格展示
- chore(docs): Windows 验证条目退出 todos 跟踪——todos 删去 B1/B2 验证项，文档口径由「实机验证待做」改为「仅部分实机验证、未全量覆盖、暂不跟踪」（AGENTS/README/terminal-caps/windows-console-mode-restore）
- feat(agent,repl,docs): /fork 通用化——任何会话可 fork 成新分支（原会话文件不动、可 /load 回切），sessionStore.rotate 同秒重名退 -2/-3 后缀；MsgForkDone 报继承条数
- chore: AGENTS.md 精简（行为细节收敛到 docs、只留硬不变量），新增 CHANGELOG.md 承接变更记录
- feat(repl,main,docs): 动态文本转义清洗收口与 /load picker 屏高分窗

## 2026-09-18
- refactor(repl,agent,docs): 归档提示统一——启动自动归档与 /archive 合流 archiveFlow，auto_archive 默认开启
- feat(repl,readline,agent,docs): /archive 重做为预览确认制——参数口径改保留数/单单位时长，确认读不入历史
- feat(agent,repl,docs): 启动自动归档与 /archive --dry-run——询问门禁与候选计数对齐
- feat(agent,repl,docs): 会话归档（zip 卷）与 /archive、/fork、归档只读载入

## 2026-09-17
- docs: 补 windows-console-mode-restore.md 末尾换行
- fix(ctty,agent,docs): 输入模式快照/复原跨平台化——Windows 交互回合后 CONIN$ 不复原
- feat(ctty,agent): Windows 交互链路 B2——控制台继承直通可应答
- feat(ctty,agent,main): Windows 编码链路——代码页探测切换与 run_shell 兜底转码
- feat(ctty,readline,repl): 运行期信号统一抽象——SIGTERM/SIGHUP 优雅退出收敛到 REPL.quit()
- docs: 清理文档漂移——Windows 输入后端状态、Truncate 复位与宽度口径裁决
- fix(repl,docs): 思维链显示 review 修复——帮助对齐、门禁判定去重与门禁外提示
- test(agent,docs): schema golden 与文档同步并加守卫——config_path 描述补齐
- feat(agent): agent_custom 追加只读 key config_path——模型可感知生效配置文件
- feat(repl,render,agent): 思维链显示——show_reasoning 配置与 /reasoning 开关，markdown 渲染夹分隔符
- docs(agents): 精简设计约束——机制细节收敛为文档指针
- feat(repl,agent): 退出收尾三行——会话 id/时长/用量/落盘路径取代「再见」

## 2026-09-16
- fix(repl,docs): 执行相位心跳去前导空格——与等待/思考相位同列起行
- test(scripts,docs): 探针按实测建模与光标锚点回归门——三条新门 + 文档同步
- fix(ctty,agent,readline): 光标锚点前置于子进程——修 run_shell 后块体从屏幕顶部覆盖旧数据
- test(ctty,readline,scripts): 守卫测试与探针按屏分槽——备用屏场景入册，文档同步
- fix(ctty,agent,readline): 复位串补字符集、前台门控收紧、残片与 Windows 读不丢字节
- fix(ctty,agent): 屏幕模式复位回归并包裹光标副作用——修 interactive 后块体从顶部覆盖旧数据
- test(scripts): 输出侧渲染审计探针——mock LLM + pty 驱动 + VT 回放与不变量断言
- fix(readline): 修复残片超时导致的越界 panic（Windows 输入中文触发）
- feat(readline): Windows 输入后端——VT 输入模式，ghost 与补全随之生效
- refactor(readline): 抽出平台无关的按键状态机 keySource
- feat(ctty,repl): 终端探测与能力降级拆分——渲染看 stdout、输入看 stdin，Windows 显示恢复
- docs: 删除 agent-split.md 并重定向引用
- refactor(agent): shell 平台层收敛——零值兜底、GOOS 单源、linux/darwin 分片与 Windows 树杀
- docs(config): 校正 config.example.yaml 过时注释
- refactor(agent): shell 平台抽象——一张表承载平台差异，描述与探测清单按平台生成
- docs: 文档与标题统一为 tanya
- refactor: 用户可见文案与测试夹具统一为 tanya
- refactor: XDG 路径统一为 tanya——配置/全局会话/全局 AGENTS.md
- build: 构建产物改名 tanyan → tanya
- refactor: module path 统一为 tanya
- docs: 同步 design/AGENTS 与实现——斜杠命令清单、/sessions 移除、style→render/term 改名、配置项补全
- feat(repl,render): 工具标题区命令可读性——折行显示完整命令替代单行截断
- refactor(repl,readline): 状态展示追加化替代 spinner；readline 挂断归一 io.EOF
- fix(ctty,agent): 模式复位不再 home 光标——去掉 DECSTBM 并限缩到桥接路径

## 2026-09-15
- docs: 登记输出侧转义清洗缺口——附录 C 补状态行清洗条目与未做路径清单
- fix(agent): run_shell 复原控制终端——termios 快照/复原 + ResetModes，自愈扩宽到 canonical/输出后处理
- feat: init 子命令——新工作区脚手架（.tanya/sessions + AGENTS.md 骨架），幂等且不覆盖既有文件
- docs: agent_custom v2 落地同步——design/AGENTS/README 登记，方案文档重写 + §17 落地偏差
- feat(agent): agent_custom v2 键值化——{action,key,value} + key 表驱动，新增 sessions 自省
- docs: 修正 agent-control-tool §13 用例数 14 → 13
- docs: agent_custom 落地同步——design/README/AGENTS 登记，方案补落地偏差
- feat(agent): agent_custom 运行时自调工具——model/reasoning_effort 动态调整与只读自省
- docs: agent_custom 工具方案定稿——LLM 动态调整模型与思考等级，含只读自省
- docs(agents): 精简项目说明——结构与文档索引收敛，测试约定压成单段
- refactor(agent): LLM 双协议 HTTP/SSE 骨架抽取——llm_http.go 收拢共用路径，类型化 httpError
- refactor(agent): 工具定义下沉——Tool 接口自述描述与参数，toolRegistry 取代 ToolDefs + dispatch switch
- refactor(ctty,agent,readline): 控制终端原语统一抽包——ctty 零依赖叶子 + 平台分片白名单收敛

## 2026-09-14
- test(render/theme): 覆盖率 58.5%→100%——补 ByName/Heading/Apply 未覆盖分支与边界
- refactor(agent,repl): 统计职责分层与口径分离——agent 只出数值快照、repl 独揽格式化，/context 更名 /stat
- feat(agent): chat 协议捕获并回传 reasoning_content——思维链落盘、对齐 DeepSeek tool 轮硬要求
- refactor(agent): 环境段构造期定格——删 probe 注入、WORKSPACE 行与 SHELL 调用形态
- docs: 删除 open-questions——设计结论归位 shell-tool/design/style-split
- docs: Style.Bg 编码路径定为预留能力——不删不补语法（open-questions A5）
- feat(repl): 输出模式收敛——移除 /md、ask 单发默认 plain+verbose、追加式工具块不再重复标题
- feat(repl): /history 回放消息头按角色着色——user 绿、其余黄
- fix(readline): Ctrl+L 再收紧一屏减一——去掉多余的一次滚动
- fix(readline): Ctrl+L 只推一屏高——消除回滚区空行与历史被挤
- refactor(render): style 拆包为 render 树——四域重组、全局状态清零、agent 去表现层依赖
- feat(repl): 工具块 cwd 单独成行 + docs 收敛（移除 env 立层、修 C5）
- refactor(agent): Agent 三簇剥离（stats/prompt/session）+ 测试补齐批次

## 2026-09-13
- refactor(agent,repl): run_shell 组件化（shellTool）——包级状态清零、工具清单构造期注入、bridge 走 Option
- feat(agent): run_shell 支持 cwd 参数——命令级执行目录，相对路径按工作区基准解析

## 2026-09-12
- feat(agent): run_shell 工具描述补工作目录——声明命令在会话启动目录（进程 cwd）下执行
- refactor(repl): 删除不可达的未知命令分支——白名单即分发契约，补白名单守卫用例
- docs: 阶段 5（回放复用实时渲染）拆出独立评估归档，结论建议不做或降级
- feat(repl): 输出模式 rich/plain/plain+verbose——`-p`/`--plain` 与 `--verbose`，plain 供子代理调用
- refactor(repl): toolView 闭包结构体化——状态提为字段，Content 显式携带 Kind
- refactor(repl): flow 上下文与 turn 生命周期——REPL 字段下沉，Profile 读点收敛到构造期
- refactor(repl): 输出收敛到 streams 双流 + Kind 标记——70 处写点与 stderr 7 处全部归口，测试改用注入 writer
- test(repl): 测试地基——输出注入（streams/output）、repl 侧 fakeTerm 与 guard 钩子
- docs: repl 输出收敛方案增补输出模式与双流收敛，决策记录固化
- docs: repl 输出收敛与数据流封装方案（repl-output-refactor）
- fix(repl,style): /history 摘要行经 OneLine 清洗——剥离 ANSI 转义与控制字符再截断，修复回看时整段变黄与行覆盖

## 2026-09-11
- feat(agent,repl): 只读会话模式——`-n` / `--no-save` 关闭会话落盘，ask 与 REPL 通用
- refactor(repl): 归档直通 shell 执行面，裸输入归口 AI 对话；欢迎屏显示版本号与构建时间
- refactor(repl): 目录命令改为全量拦截——移除内建 cd 与 REPL 目录状态，cd/pushd/popd 首段出现即告警不执行（dirChangeCommands 表驱动便于扩展）；直通命令不设 cmd.Dir 落在启动目录，{cwd} 回退 os.Getwd；README/design.md/AGENTS.md 同步改写，剥离步骤简化为删文件/删调用/删文案三步
- refactor(repl): 目录命令抽为可剥离切面——cd 内建与 cd 类拦截集中到 repl/localcmd.go（runShellLine 仅留 tryLocalCommand 单调用点），测试随切面独立成 localcmd_test.go，design.md 记录剥离步骤
- feat(repl): 输入三路分发——「:内容」与 AI 对话、「/命令」控制面、其余在本目录直通 shell；直通保留颜色与交互命令、不进 LLM 上下文，cd 内建（局部 cwd）且子 shell 目录命令拦截告警，^C 与挂起按同组进程语义处理
- fix(repl): 工具块标题显示收敛——标题与参数空格由双改单、截断预算同步减 1，命令内换行折叠为「; 」连接避免标题撑成多行
- feat(repl): 回合分隔线改用 Ok 语义色——dim 灰线翻看时与工具块输出混淆，绿线更易识别回合边界，turnview 断言与 design.md 描述同步
- feat(repl): 每回合末尾打印 dim 短分隔线——`──── HH:MM:SS` 带回合耗时，翻看时回合边界可辨
- refactor: 收敛 noshell 降级——启动即校验 shell，缺失直接报错退出
- docs: 补充 prompt cache 实测结论（cache-probe）
- docs: 精简 AGENTS.md、同步 README
- fix(readline): 输入软换行光标按终端模型定位

## 2026-09-10
- fix: 上下文估算计入 reasoning_items——totalTokens 除正文与工具参数外累加明文思维链，修正长会话下 /context 与提示符 {usage} 的低估（纯本地估算，不改请求构造）
- docs: Git 约定更新——签名改为提交时自动完成（commit.gpgsign=true），约束从「提交后提醒签名」改为「不得 --no-gpg-sign 绕过」
- feat: 交互式 run_shell 全 pty 桥接 + 终端状态自愈
- feat: 工具块 ANSI 过滤双出口——Frame 清洗包裹默认块，Passthrough 保色直显区按 SGR 自动触发，/history tool 消息 Frame 化；模型通道零变换，缓存与历史不受影响

## 2026-09-09
- feat: 版本号构建注入——git describe（tag+短hash+dirty）经 ldflags 写入，-v 显示版本
- feat: Ctrl+C 中断保留已完成产出——有产出时保留历史并追加中断/错误提示落盘、无产出回滚，run_shell 中断语义分级（已中断/未执行），会话落盘改原子写入防重复
- feat: spinner 三态语义色——等待/思考/执行分走 Warn/Think/Run，新增 think/run 语义色接入主题与 palette 可覆盖，模板语义名、/theme 示例与文档同步
- docs: run_shell 交互实测契约——sudo 默认模式 tty 提示实时可见，-S 强制 stdin 致提示被 stderr 捕获不可见，应避免
- feat: run_shell interactive 参数——显式声明交互命令停用等待动画、默认超时放宽 300s，结束改追加式渲染防擦输入回显；env 段补 TTY 契约行并按平台能力条件输出
- feat: run_shell 终端前台移交——子进程可直接应答 ssh/git 密码提示，挂起探测秒级终止
- refactor: 流事件模型——Event 词汇表统一协议增量与生命周期，spinner 补思考中阶段
- fix: Ctrl+L 改为推屏保历史——可见内容滚入回滚区后光标回视口顶部重画提示符，不再擦屏丢近期输出；Size 不可用退化原擦屏行为
- fix: 内置主题提示符结尾箭头统一白色（default 外 6 主题原为 bright_black/cyan）
- refactor: 移除 /sessions——/load 无参会话选择菜单承接浏览，帮助与补全同步收敛
- fix: /new 与 /load 会话重置时清理 lastUsage——消除上一会话 token 用量残留显示
- chore: 系统提示补充先制定方案的执行习惯
- feat: 配色主题系统——Scheme 聚合（语义色+提示符+md 主题）内置 7 主题，/theme 切换并打印样张，theme 配置/env 生效，默认 nord

## 2026-09-08
- fix: 工具块截断预算补齐前缀宽度——消除折行导致的 CursorUp 擦错行残字
- fix: 工具回调改 Close() 结算滞留尾行；行内代码亮色独立；/history 回放走渲染管线
- feat: 富文本管线阶段 3——Markdown 流式渲染与 /md 开关
- feat: 富文本管线阶段 2——BBCode 模板与 palette 配置，提示符切换至 style 管线
- feat: style 包落地——ANSI 感知宽度/截断修复串色，语义色/Profile/IR 骨架，存量渲染点收编
- docs: 富文本渲染管线设计定稿与参考项目对比——IR/渲染分层架构，glow/glamour/reflow/rich/streamdown/mdcat 议题式对比归档
- feat: 新增 responses 协议双通道——api_protocol 配置选择，思维链明文回传（DeepSeek 标准 OpenAI 兼容）

## 2026-09-07
- feat: 提示符新增 {effort} 占位符显示思考等级——默认模板思考黄/用量绿分层，未设置渲染为空
- feat: 支持 reasoning_effort 思考等级——yaml/env 配置与 /think 运行时切换，minimal/low/medium/high/max 五级，缺省不发送
- refactor: 用户可见文案统一抽取为常量——repl/messages.go 与 agent/messages.go 单一来源，新增 sessrow 格式锁定测试
- feat: run_shell 多 shell 支持——按平台解析 shellProfile，常用程序探测拼入工具描述，超时上限提至 900s
- feat: 提示符模板内置固定并新增 {stat} 组合用量占位符
- feat: 环境探针重构——规则/事实分离，envSection 恒定注入系统提示末尾

## 2026-09-06
- fix: Ctrl+C 中断改走 KeyWatcher 按键监听，不再依赖 tty ISIG/SIGINT 环境状态
- fix: Ctrl+C 中断健壮性，信号处理先取消后输出、spinner 有界停止、Ask 出错回滚 history
- feat: braille 等待动画与请求/工具状态行（TTFT·耗时·用量·缓存）、Tab 补全菜单方向键选择
- feat: 工具调用块状终端渲染、ShellResult 结构化返回、tool_output_lines 配置

## 2026-09-05
- fix: readline 渲染多行感知，修复超宽换行导致的重复显示
- feat: shell 进程组杀与流式截断、ctx 中断传递、{cache_rate} 提示符占位符
- feat: AGENTS.md 双层注入与会话级快照、system 持久化、缓存命中显示
- feat: 自研 readline 终端输入层、包结构重组与 REPL 交互增强

## 2026-09-04
- feat: 会话工作区划分与存储模式、usage 捕获、模型显示等
- feat: tanyan 初始版本
