# 终端控制台层：唯一持有者、租约与事件归一

状态：**已实施**（2026-09-26 立项并定稿，2026-09-27 S1–S7 全部落地；正名 `Console`、三层分层、裁决**砍掉前台组直通与 `^Z` 子进程挂起检测**见 §6/§8）。实施结果与偏差记在 §5/§6 的「落地记录」；battlelab 的 `docs/ctty.md` 继续描述平台原语清单（已同步前台组与输入模式快照的删除）。

## 1 问题

> 下述为 2026-09-26 立项时的现状快照（含当时的文件名）。**文件名对照（2026-09-28 补）**：本文提及的 `readline/terminal_posix.go`→`device_posix.go`、`terminal_windows.go`→`device_windows.go`、`terminal_io.go`→`device_io.go`、`terminal_stub.go`→`device_stub.go`、`bridge_linux.go`→`lease_linux.go`、`secure.go`/`secure_stub.go` 整体删除（自愈收敛为 `Console.Sane()` + `device_posix.go` 的 `saneTermios`）、`NewTerminal() (Terminal, bool)`→`NewConsole()`；`agent/tty_bridge.go`→`tools/shell/bridge.go`、`agent/shell*.go`→`tools/shell/{shell,tool,platform*}.go`。本文未改动的历史段落按当时文件名阅读。

### 1.1 四份「终端模式」定义（同一概念的副本）

| 位置 | 内容 |
|---|---|
| `readline/terminal_posix.go:42-47` | raw：清 `IGNBRK/BRKINT/PARMRK/ISTRIP/INLCR/IGNCR/ICRNL/IXON`、清 `ECHO/ICANON/ISIG/IEXTEN`、清 `OPOST`、`VMIN=0/VTIME=1` |
| `readline/bridge_linux.go:99-106` | raw：与上几乎逐行相同，仅 `VMIN=1/VTIME=0` |
| `readline/secure.go:39-45` | sane：置回 `ICRNL/IXON/ISIG/ICANON/ECHO/IEXTEN/OPOST/ONLCR` |
| `ctty/signals_posix.go:15-33` | sane：`emergencyRestore` 里同一组位再次手写 |

另有 Windows 一份：`readline/terminal_windows.go:48-62` 的 console mode 组合（`ENABLE_*`）。

即 `ctty` 只提供「读写 termios 位」的原语，**模式的构造（策略）被复制到了每个消费点**；再要一个新组合（如逐键读）就得写第五份，并逐处论证差异。

### 1.2 四个输入消费者，各自读同一块键盘

| 消费者 | 位置 | 何时读 |
|---|---|---|
| 编辑器 | `readline/editor.go:88-110` | 提示符期（自带 `Raw`/`Restore`） |
| 会话选择器 | `repl/picker.go:132-152` | `/load` 无参 |
| pty 桥接泵 | `readline/bridge_linux.go:218-237` | `interactive` 工具执行期（真实 tty 独占） |
| 前台子进程 | `tools/shell/shell.go:337,356` | 任意 `run_shell` 执行期（`cmd.Stdin = tty` + 前台组移交） |

没有任何仲裁：谁先 `read` 谁先拿到字节；谁在读、别人能不能读，全靠调用点各自安排。

### 1.3 `^C` 两套语义、四条路径

| 路径 | 位置 | 机制 |
|---|---|---|
| 编辑器 | `readline/terminal_posix.go`（清 `ISIG`）+ `readline/editor.go:213` | 读到字节 `0x03` → `ErrInterrupt` |
| 回合期 | `ctty/signals_posix.go`（`interruptSignals`）+ `repl.InterruptContext` | 内核投 SIGINT → `ctty.Interrupted()` → 取消请求 |
| 子进程（前台） | `tools/shell/shell.go:356` | 前台组交给子进程，内核直接把 `^C` 投给它 |
| 子进程（桥接） | `readline/bridge_linux.go:218-237` | `0x03` 经 pty 泵透传，由子进程所在的 pty 行规程投 SIGINT |

同一个用户动作，语义取决于「此刻谁持终端 + termios 哪几位」。任何新需求（如流式期读键）都要先回答这两个问题才能动手——这是此前方案复杂度失控的根因，也是本文件立项的原因。

### 1.4 初版接口草案的分层缺陷（修订记录）

初版草案（本文件 2026-09-26 第一版）把仲裁层直接坐在 `ctty` 上、`Lease` 按**机制**设计，评估认定无法屏蔽平台与设备差异：

- 接口签名暴露判据说要屏蔽的概念：`Enter(Mode)`（termios 组合名）、`TransferForeground`（posix 专属）、`MaskCtrl`（Windows 专属）——两个单平台方法互为 no-op 补丁；
- `^C` 归一规则按 posix 机制（字节 vs 信号）书写，Windows 的 ctrl 事件路径无对应规则，归一逻辑必然平台分叉；
- `Resize`/`Hangup` 承诺了 Windows 产不出的来源（无 `SIGWINCH`，`ReadConsoleInput` 与 VT 字节读互斥）；
- Degraded（管道/CI/全部单测环境）无位置：`NewTerminal() (Terminal, bool)` 的 bool、`editor.raw` 分支这类设备差异泄漏会被原样带进新层。

修正即本文件现状：三层分层（§5）+ 借出按意图分型 + 前台组退出设计（§4/§6）。

## 2 目标

一句话：**进程内只有一个终端持有者（Console）；它决定当前模式、`^C` 归属与事件产出；消费者只读事件流或借出终端。**

判据（接入方不再需要回答的问题）：

1. 不需要知道 `ISIG` / `0x03` / termios 位 / `IgnoreCtrlEvents` 的存在（前台组概念整体退出设计）。
2. 不需要知道「现在有没有子进程在跑、我能不能读键盘」——让出与收回由 Console 按持有者切换自动完成。
3. 平台差异（posix/windows）与设备差异（tty/管道）只存在于 device 分片内部；消费者代码各形态一致。

## 3 概念

| 概念 | 说明 |
|---|---|
| 控制台（Console） | 进程内唯一终端持有者，启动时创建、进程存活期内常驻 |
| 租约（Lease） | 终端借出句柄，两型意图：**LendStdin**（子进程吃 stdin，普通 `run_shell`）与 **LendFull**（子进程独占整个终端，`interactive`） |
| 模式（Mode） | device 内部命名模式（位组合单点定义），不对消费者暴露 |
| 事件（Event） | `Key` / `Interrupt` / `Resize` / ~~`Hangup`~~（`Hangup` 已于 2026-09-28 删除——挂断从走 `io.EOF`、从未产出；`Resize` 由 posix 经 `ctty.OnResize` 实际产出，windows 缺来源） |

命名说明：定名 `Console`（控制台）。该层并无「会话」语义——无起止、无轮转、进程存活期常驻单例；曾拟名 `Session`，与 agent 侧会话（会话存储、归档会话、`/load` 会话）概念冲突，废止。

模式表（device 内部位组合的定义点唯一，不跨层暴露）：

| Mode | 位组合 | 谁用 | `^C` 归属 |
|---|---|---|---|
| `Cooked` | 全默认（内核行规程生效） | 无租约空转、普通 `run_shell` 执行期 | Console（信号路径） |
| `Keys` | 关 `ICANON/ECHO/IEXTEN/IXON`，关 `ISIG`，`VMIN=0/VTIME=1` | 编辑器、选择器、流式期监听 | **Console**：读到 `0x03` 归一为 `Interrupt` 事件 |
| `Pump` | 关 `ICANON/ECHO/IEXTEN/IXON/ISIG`，`VMIN=1/VTIME=0`，字节全透传 | LendFull 的 pty 泵（posix） | 子进程（`0x03` 原样透传） |
| `Sane` | 置回 `ICRNL/IXON/ISIG/ICANON/ECHO/IEXTEN/OPOST/ONLCR` | 自愈、紧急复原 | Console |

**`Keys` 与 `Pump` 都关 `ISIG`**：tanya 持有期间的 `^C` 一律由 device 从字节归一，**不存在「保留信号能力的中间模式」**（前期讨论里自造的「半 raw」概念作废）。

## 4 `^C` 归属规则（两条）

1. **tanya 持有（Reader 活跃或无租约——含普通 `run_shell` 执行期）**：`^C` 归一为 `Interrupt` 事件，device 内汇成单出口（`Keys` 下从字节 `0x03`，`Cooked`/外部 `kill -INT`/Windows ctrl 事件从信号面）。普通 `run_shell` 期间 tanya 恒前台，`^C` = 中断回合并杀子进程组（行为变化，§8）。
2. **借出（LendFull）**：`^C` 归子进程——posix：pty 行规程投递；Windows：掩蔽后子进程独占（Ctrl+Break 保留为逃生口）。tanya 不产 `Interrupt`。

退出信号（SIGTERM/SIGHUP）不随租约变化，仍由 `ctty` 现有信号面处理。`^Z`（SIGTSTP）：tanya 自身维持吞没、全面无响应（§8）。

## 5 分层与接口（伪签名，实施时定稿）

```
L3 消费者    editor / picker / repl.InterruptContext / tools/shell（经注入接口）
L2 Console   仲裁：单读者调度、租约状态机、事件分发；无 tag 纯逻辑，fake device 可全量单测
L1 device    设备面（readline 包内私有）：每平台×设备一份完整实现
             posixTTY / windowsConsole / pipe（stub 平台与 pipe 同型）
L0 ctty      syscall 原语（不改动；不加模式常量，位组合收在 posix device 内）
```

L2 对消费者的面（`tools/shell` 经注入接口消费，与现有 `Bridge` 同法避免 `tools` → `readline` 依赖）：

```go
type Event struct {
    Kind EventKind // EventKey / EventInterrupt / EventResize
    Key  KeyEvent
}

type Console interface {
    BeginRead() error              // 进入 Reader 会话（切 Keys；S2 已落地，device 不支持则报错）
    EndRead()                      // 退出会话（复原模式）
    Sane()                         // 自愈：终端复原为 Sane（纯模式复原，无前台组抢回；S5 落地）
    ReadEvent() (Event, error)     // Reader：同步拉取（编辑器/选择器循环）
    Subscribe(fn func(Event)) (cancel func())      // 事件通知（InterruptContext 等），不改终端模式
    SubscribeKeys(fn func(Event)) (cancel func())  // 请求按键：武装常驻读者（S8：P3 落地）
    Size() (Size, bool)
    LendStdin() (Lease, error)     // 普通工具：子进程 stdin=/dev/null + 终端锚点（跟随，2026-10-10），不直通、不移交（S5）
    LendFull(cmd *exec.Cmd, capture io.Writer) (Lease, error) // interactive：posix pty 泵+输出捕获 / windows 直通+掩蔽（S4）
}

type Lease interface {
    Stdin() *os.File // 交给子进程的 stdin（LendStdin: /dev/null；LendFull posix: pty slave / windows: CONIN$）
    Release()        // 停泵、复原模式、光标锚点、termios——机制全在租约自身
}
```

落地记录：S5 落地 `Sane`（device 三实现：posix 幂等置回 sane 位、windows 复原开终端时的 console mode、pipe no-op）与 `LendStdin` 的最终语义（stdin=`os.DevNull`，posix 另持终端锚点：借出前 `SaveCursor`、`Release` 时 termios 复原 + `SaveCursor`（2026-10-10 跟随：归位点改写为子进程留下的位置）+ `ResetModes` + `RestoreCursor`，无前台移交、无 isForeground 门控）；S2 实现 `BeginRead`/`EndRead`/`ReadEvent`/`Subscribe`/`Size`；S4 实现 `LendStdin`/`LendFull`（`readline/lease*.go` 平台分片，pty 泵自 `bridge_linux.go` 收编；`Lender` 未单列接口，`Console` 直接含之）。`Console`/`Lease` 契约定义在 `tools/types`（工具契约的一部分），`readline` 的 `Lease` 是该契约的别名，`Console` 的方法签名因此逐字匹配，`main` 直接把 `readline.NewConsole()` 注入 `tools.ShellRuntimeConfig.Console`，无需适配器。

L1 device 职责（接口包内私有，各分片一份完整实现）：模式切换、单读者读 + 唤醒、**中断归一**（`0x03` 字节与信号面汇成同一通知）、`Resize` 产出（能力可选，产不出就是没有该事件；`Hangup` 已删——挂断走 `io.EOF`，从未产出）、`LendStdin`/`LendFull` 的机制实现、紧急复原。读循环只在 Reader 活跃期存在（空转期读会抢走子进程输入），唤醒用现有机制收敛（编辑器 `VMIN=0/VTIME=1` 轮询、桥接 wake pipe，二者归一为 device 内部实现细节）。

**S8 落地记录（2026-09-27，P3：常驻读者与借出仲裁——§6 遗留的「未落成的设计意图」到位）**：

- **状态机**：`Idle`（无人持有）/ `Exclusive`（`BeginRead`…`EndRead`，编辑器与 picker）/ `Lent`（`LendStdin`/`LendFull` 的租约期内）。转移只有四条：`Idle → Exclusive`、`Exclusive → Idle`、`Idle → Lent`、`Lent → Idle`；`EndRead` 与 `Lease.Release` 后回 `Idle` 时按需重启常驻读者。
- **常驻读者**：仅当「`Idle` + 至少一个 `SubscribeKeys` 订阅 + 设备声明后台读能力」时运行（`posixTTY.backgroundRead()` 为真；`pipeDevice` 不声明——空转期后台读会吃光管道 stdin；`windowsConsole` 刻意不声明，与 `repl` 侧热键门禁一致）。读者由 L2 持有，循环把 `dev.readEvent()` 的事件推给订阅者，空闲周期（`EventIdle`）不推、只续读。
- **读路径不再依赖 termios（2026-10-21 事故修复）**：`posixTTY.readChunk` 改为「先 `unix.Poll(fd, 100ms)` 等 `POLLIN`，再 `read`」——poll 超时返回 `(0,nil)`（上层仍走 `errIdle`，与旧 `VMIN=0/VTIME=1` 的 100ms 语义等价），`POLLHUP/POLLERR/POLLNVAL` 且无 `POLLIN` 时返回 `EIO`（保持挂断归一为 `io.EOF` 的契约），`EINTR` 重试、`EAGAIN` 归一为空读。**背景**：共享控制终端的 termios 是 per-tty 的，子进程（如 `git commit` 触发的 gpg/pinentry）经 `/dev/tty` 把它改回行缓冲后，tanya 读者的下一次 `read` 会永久阻塞（实测：阻塞中的 `read` 不会因 termios 改回 raw 而醒来），随后 `beginLend → parkReader` 的 `<-r.done` 无超时地等它 → 整个回合永久卡死（表现为心跳停在「执行中」、`^C` 无效）。poll 前置后读者永不再无限阻塞，`parkReader` 最多 100ms 返回。
- **借出等待有界**：`joinReader` 对 `<-r.done` 加 1s 上限（`readerJoinTimeout`），超时置 `broken` 并**不做 `Restore`**（读者可能仍在读，复原会打乱下一次 `Raw`/`ReaderRaw` 的基线），作为任何未知阻塞的兜底——把「结构性死等」降为「有界等待」。
- **模式自愈**：常驻读者每 10 个空闲周期（约 1s）经可选的 `backgroundReasserter` 面核对一次自己的模式位（`posixTTY.ReassertReader`：比对 `VMIN/VTIME/ICANON/ECHO`），被外部改坏则用 `SetTermios`（**不 flush**，避免吞掉用户正在输入的多字节序列）重设回读者形态；**有意不改 `t.saved`**，退出时的复原基线仍是进入读者前的原始值。借出期（`Lent`）不重设——那时终端归子进程。
- **挂起/恢复**：`BeginRead`、`beginLend` 先 `parkReader`（close stop → join → `Restore`）再继续；`EndRead`、`endLend` 之后 `maybeStartReaderLocked` 重启。借出归还即恢复，是 `tools/shell` 不再需要「自行停读」的原因，也让工具后第二轮思考的热键继续可用。读者异常退出（设备 EOF/挂断）时自行 `Restore` 并置 `broken`（**不自启**，避免热循环），下一次成功 `BeginRead` 清 `broken`。
- **两套终端模式**：读者的模式是**输入侧 raw + 保留 `Oflag`**（新原语 `device.ReaderRaw()`），与独占 `Raw()`（连 `OPOST` 一起清）不同。原因：tanya 的输出链路逐块写 `\n` 而依赖内核 `ONLCR` 补 CR（cooked 语义），读者期丢 `OPOST` 会让工具块与状态行整屏错位——`render_audit` 的 `clean-tool-builtin-args` 正是这么抓出来的，`readline/device_posix_test.go` 的 `TestReaderTermiosKeepsOutputProcessing` 作回归守护。
- **`^C` 路径不变**：读者期 `ISIG` 关闭，`0x03` 经 device 归一为 `EventInterrupt` 推给订阅者（`InterruptContext` 取消回合），与信号面同效；借出期归子进程。
- **订阅回调的并发**：可能来自信号 watcher 或读者协程，回调须自身并发安全且不阻塞（现有两个订阅者分别是 `cancel()` 与带缓冲 channel 的非阻塞投递）。
- **测试的平台标签**：上述三条的回归用例 `readline/reader_tamper_test.go` 带 `//go:build linux`——它用真 pty 助手 `newTestPTYPair`（`lease_posix_test.go`，`/dev/ptmx` + `TIOCSPTLCK`，darwin 无此 ioctl）并直接改 `ctty.Termios` 的 posix 字段（windows 上 `Termios` 是空结构体）；darwin/windows 的测试构建由 `make cross` 守护（`go build ./...` 不含测试文件，拦不住漏 tag）。

- 未落成：Windows 后台读（未实机验证，门禁保持关闭）、多读者通用仲裁（仍只有 Reader↔Lease 两态）。

## 6 搬迁与下线清单

> 两表的左侧列是**搬迁前**的文件名（即当时现状），右侧是落地后的落点，故左列旧名属表义，不再改为现名。
> 本文档其余处的 `readline/terminal_posix.go`→`device_posix.go`、`bridge_linux.go`→`lease_linux.go`、`secure.go` 已删除（自愈收敛为 `Console.Sane()` + `device_posix.go` 的 `saneTermios`）、`terminal_windows.go`→`device_windows.go`。

搬迁：

| 现状 | 目标 |
|---|---|
| `readline/terminal_posix.go` 的位组合 | posix device（`ctty` 不加模式常量） |
| `readline/bridge_linux.go` 的泵/`Pipe2`/`SetNonblock`/`TIOCGWINSZ`/`SIGWINCH` | posix device 的 LendFull + `Resize` |
| `readline/secure.go` 的 sane 位 | posix device（`Sane` 单点） |
| `readline/terminal_windows.go` console mode 位 | windows device |
| `Terminal` 接口 + `Degraded` 双实现 | device 三实现（posixTTY/windowsConsole/pipe）；`NewTerminal() (Terminal, bool)` 与 `editor.raw` 分支消失 |
| `repl/picker.go` 的 `Raw`/`Restore`/`ReadKey`/`Size` | `ReadEvent` 循环 + 按键时轮询 `Size`（不依赖 EventResize；**2026-09-28 S4 更正**：picker 已改吃 `EventResize`，轮询移除） |
| `repl.InterruptContext`（订阅 `ctty.Interrupted`） | `Subscribe(EventInterrupt)`；「同步取快照」竞态语义保持 |
| `repl/repl.go` 的 `readline.SecureTerminal()` | Console 自愈（`Sane`，纯模式复原） |
| `readline/editor.go` 的 `Raw`/`Restore`/`ReadKey` | `ReadEvent` 循环 |
| `tools/shell` 的借出链（快照/锚点/复位/掩蔽） | `LendStdin`/`LendFull` → `Lease`；posix 的快照/锚点/复位留在 `readline` 的租约里（与 stdin 直通无关），Windows 掩蔽随 `LendFull` |

下线（2026-09-26 裁决）：

| 现状 | 处置 |
|---|---|
| `ctty` 的 `OwnPgrp`/`ForegroundPgrp`/`SetForeground`/`IsForeground` | 删除——前台组机制整体退出设计 |
| `readline/secure.go` 的 `InitTerminalGuard`/`SecureTerminal` 抢回 | 删除（tanya 恒前台，无需抢回；自愈收敛为 Console 的 `Sane`，纯模式复原） |
| `runForeground` 的 stdin=tty 直通 + 前台移交/归还 + `isForeground` 门控 | `LendStdin` = stdin `/dev/null`；移交/归还链删除 |
| `waitShell` 挂起轮询 + `ProcessStopped`（linux/darwin 分片）+ `Stopped` 字段 + `MsgStopped` | 删除——不做 `^Z` 子进程支持；interactive 内子进程被停即等超时强杀 |
| `posixCapabilities` 文案「sudo/ssh 提示写入控制终端可直接应答」 | 改为「交互式程序需 `interactive: true`」（Windows 文案同步改为「stdin 接控制台、输入输出直上屏」） |
| `EventSuspend`/`EventExit`（初版概念） | 不设（前者无消费者，后者走 `ctty` 信号面） |
| `emergencyRestore` 的 `IsForeground` 门控 | 简化为无条件复原（tanya 恒前台） |

保留不动：`Setpgid` + `KillGroup` 树杀（与前台组无关）、`ProtectJobSignals`（SIGTSTP 吞没 + SIGTTIN/TTOU 忽略，自保）、`IgnoreCtrlEvents`（Windows LendFull 用）。

**S5 落地记录**（2026-09-27，本节清单全部执行；其中「未落成的设计意图」一条已由 S8/P3 补齐，见 §5）：

- 与方案的差异一处：`LendStdin` 的**终端锚点保留**（借出前 `SaveCursor`、`Release` 时 termios 复原 + `ResetModes` + `RestoreCursor`）。锚点是「子进程继承 stdout、可往屏幕写转义」的保护，与 stdin 直通无关——`render_audit` 的 `clean-tty-modes`/`clean-alt-screen-exit`/`clean-interactive-release`/`clean-interactive-short`/`clean-interactive-long` 五条门正由它把关（`leak-tty-cup`/`leak-tty-scrollregion` 则钉住 2026-10-10 跟随带来的既定代价），一并删掉会全红。删掉的只有直通/移交/isForeground 门控/`ctty.SnapshotInput`-`RestoreInput`（随租约无消费者）。
- Windows `LendFull` 落地：`CONIN$` 直通 + `IgnoreCtrlEvents` 掩蔽，按 §7 **不接 `capture`**（输出直上屏，`runFull` 的捕获参数在该平台被忽略）；`LendStdin` 按 §7 不掩蔽。未实机验证。
- 顺带修复两处基线缺陷（S5 暴露、与行为变化无关）：①`Console` 的中断监听改为在 `newConsole` 期捕获 `ctty.Interrupted()` 通道——此前 watcher goroutine 尚未被调度时到达的信号会丢（repl 中断用例在并行跑测下假失败）；②`keyEvent` 从 `device_posix.go` 提到无 tag 的 `keys.go`——S1 拆分 device 后 `GOOS=windows go build` 基线即断（缺该符号）。
- `interactive` 借不出不再回退前台直通，改为明确报错（`ErrNoLend` → `✗ interactive 不支持（无法借出终端）`）：回退在前台移交下线后已无意义（子进程只会拿到空 stdin 并挂起/失败）。
- **未落成的设计意图（S5 后核实）**：§5 曾写「借出 LendFull 时自动挂起订阅者/让出读权」，实际代码里**没有**这层显式仲裁——`LendStdin`/`LendFull` 不触碰 `Console.Subscribe` 的订阅者，读权靠约定：空转期（Cooked）无人读、编辑器/选择器在 `BeginRead`/`EndRead` 会话内读、借出期由 `lease_linux.go` 的 pty 泵独占真实终端读。当前无并发读者，故无实际冲突（`LendStdin` 的子进程不读终端）；但**任何新增的流式期读循环（如 `docs/reasoning-live-toggle.md` 的流式期 `Ctrl+O`）必须自行在 `LendFull` 期间停读**，否则会与泵抢字节。若将来读者增多，再补显式仲裁（挂起订阅者/读权令牌）。
- 文档同步已在 S7 完成（`AGENTS.md`/`docs/design.md`/battlelab 的 `docs/ctty.md`/`README.md`/归档文档更正指针/`CHANGELOG.md`），详见 §9 S7 行。

## 7 平台

- **posix/linux**：device 完整——`Keys`/`Sane`/`Pump`、中断归一、`Resize`=SIGWINCH（经 `ctty.OnResize` 收敛）、LendFull=pty 泵。`Hangup` 已删（挂断走 `io.EOF`，从未产出）。
- **posix/darwin**：同 linux，但 LendFull 不支持（不做 pty 泵）。系统 shell 的 interactive 借不到终端即报错；vbash 的 interactive 退化为不接终端执行（虚拟 tty 输出只进工具结果，不报错）。
- **windows**：`Keys`=console mode 映射（**关 `ENABLE_PROCESSED_INPUT`**、开 VT 输入模式，`^C` 与 posix 同走字节路径在 device 归一——与现状实现一致）、`Resize` 暂缺（无 `SIGWINCH` 来源；S4 后 picker 改事件驱动，Windows 会话内缩放不自愈重排——见 `docs/layering-refactor.md` §5）、LendFull=`CONIN$` 直通+掩蔽（capture 不支持，输出直上屏）、LendStdin=null 且**不掩蔽**（`^C` 双方收到，等价中断回合）。未实机验证，验收底线=与现状行为一致。
- **pipe**（全部非 tty 环境：CI/重定向/全部单测/stub 平台）：读=合成整行 `Key` 事件、无模式、无 `Resize`、中断走信号面——device 一等实现，非降级分支。

## 8 行为变化（S5 已落地，独立验收、独立提交）

| # | 变化 | 说明 |
|---|---|---|
| 1 | sudo/ssh/gpg 等隐式交互消失 | 必须 `interactive: true`；漏标时（系统 shell 路径）读 stdin 立即 EOF、读 tty 通常立即 `EIO`（继承 Ignore 处置），链中程序恢复 `SIGTTIN` 默认处置则改为停止挂到超时强杀；vbash 路径（2026-11-16 会话宿主架构）读 stdin/读 tty 都在虚拟 tty 上合法等待、无人喂则挂到超时被组杀，写 tty 提示不上屏不进结果；工具描述文案同步改（§6） |
| 2 | 裸读 stdin 的命令（`cat`、`read`） | 系统 shell 路径 stdin=`/dev/null` 立即 EOF；vbash 路径接虚拟 tty、挂到超时（终端语义，`test -t 0` 为真——2026-11-16 起） |
| 3 | 普通 `run_shell` 执行期 `^C` | 从「只中断该命令、工具返回、回合继续」变为「中断整个回合并杀子进程组」（§4 规则 1） |
| 4 | `^Z` 全面无响应 | tanya 自身维持吞没；interactive 子进程被停不再检测，等超时强杀 |
| 5 | darwin interactive 不支持 | 工具侧明确报错（原为前台直通兜底） |
| 6 | 前台被外部抢占不再自愈抢回 | 罕见（tanya 吞 SIGTSTP 停不了）；SIGTTIN/TTOU 仍忽略 |

## 9 分阶段（每阶段独立提交、独立验收）

| 阶段 | 内容 | 验收 |
|---|---|---|
| S1 | device 正规化：`Terminal`+`Degraded` → device 三实现，位组合收进 posix device；消费者面不动 | 行为不变；`stty -a` 前后一致；`-race` 全绿 |
| S2 | Console 仲裁层 + 事件归一；编辑器/选择器改 `ReadEvent` 循环 | 编辑器/选择器行为不变（`^C` 中断、`^D` EOF）；fake device 单测落地 |
| S3 | `InterruptContext` 改 `Subscribe` | 回合中断不变；「同步取快照」竞态语义保持；`-race` 并发触发用例 |
| S4 | `tools/shell` 接 `Lease`（LendStdin 暂按现状直通、LendFull 收编 pty 泵）——纯结构搬迁 | 行为不变；`render_audit` 探针全绿 |
| S5 | 直通与 `^Z` 检测下线：§6 下线表 + §8 行为变化全部落地（含文案） | sudo/ssh 走 interactive 实机；执行期 `^C` 中断回合；超时强杀无残留；`stty` 无残留 |
| S6 ✅ | 清理（2026-09-27 完成） | 前台组四原语/`SecureTerminal`/`InitTerminalGuard`/`ProcessStopped`/`Stopped`/`MsgStopped`/`MsgSuspended`/`SnapshotInput`/`RestoreInput`/`Handover` 全仓零残留（`rg` 复核）；`ctty.GetTermios`/`SetTermios`/`ResetModes`/`SaveCursor`/`RestoreCursor` 的调用点只剩 `readline` 的 device 与租约文件（+ 测试），非 Console 代码不再直接调模式原语 |
| S7 ✅ | 文档同步（2026-09-27 完成）：`AGENTS.md`（原语/持有者/借出两条约束 + 结构块 + 文档段）、`docs/design.md`（架构、事实归属、《run_shell》、《终端输入》、《状态行》、《测试》）、battlelab 的 `docs/ctty.md`（原语表/设计原则/分片/信号/验证/取舍 + 迁移段标注为历史）、`README.md`（终端与信号行为、特性句、通知句）、归档文档加「更正（2026-09-27）」指针（`interactive-tty.md`/`shell-tool.md`/`terminal-caps.md`/`windows-console-mode-restore.md`/`repl-status-append.md`）、本文件与 `CHANGELOG.md` | — |

## 10 回归与实机清单（每次改动后执行）

- `go build ./... && go vet ./... && go test ./... && go test -race ./...`
- `python3 scripts/render_audit.py`（pty + VT 回放）
- `make build` 后实机（**不用 `go run`**）：`^C` 中断回合、`^D` 退出、interactive 桥接打字/`^C` 透传/resize、`sudo`/`ssh` 走 interactive 应答、普通命令执行期 `^C` 中断回合并杀组、退出后 `stty -a` 无残留、`^Z` 无响应不挂死。

## 11 明确不做

- 前台组（`TIOCSPGRP` 移交/抢回/检测）——已裁决退出设计。
- `^Z` 子进程挂起检测与恢复。
- Windows ConPTY、darwin pty 泵。
- 通用事件总线 / TUI 框架 / 插件机制。
- 把 `agent` 卷进来（保持零内部依赖）。
- 同一时刻两个持有者（冲突由租约排队解决）。
