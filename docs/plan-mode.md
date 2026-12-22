# plan 模式

状态：**已实施**（2026-12-11）。plan 模式是**纯提示层**：它不拦工具、不做沙箱、不改工具清单，只做三件事——把「现在只调研给方案、不要动手」写进会话历史、在提示符上标出来、在模型想关闭时先问用户一行。

## 1. 定位：无命令、无参数、无配置键

| 入口 | 是否有 |
|---|---|
| `/plan` 斜杠命令 | **无** |
| 启动参数 / 环境变量 | **无** |
| 配置文件键 | **无** |
| `agent_custom` 的 `plan` 键 | **有**（唯一开关，模型侧） |

开关的方向只有一条：**用户用自然语言指挥，模型自己 `agent_custom set plan=on` 进入、`set plan=off` 退出**；退出需用户行内确认（§5）。这样做的取舍：

- 用户不必记命令，也不需要「进/出」两套入口——状态跟着对话走。
- 状态由模型改写，但**关闭方向必须经人**，避免模型自己解除约束后立刻动手。
- 不做「用户按键强制退出」：人想停，直接 `^C` 中断回合，或明说「先别做了」；plan 不是权限机制，不需要独立于人话的开关。

## 2. 状态：进程态 + 历史事实行，两个来源一致

`repl.PlanMode`（`repl/planmode.go`）持有：

```go
type PlanMode struct{ mu sync.Mutex; on bool; asked bool; confirm func(string) (bool, error) }
```

- `on` 是进程态，**只由 `ControlKey.Write` 改**（`set on/off`），`set` 成功后立刻 `a.AppendNotice` 写一条事实行进 history（同时上屏）。这次调用发生在工具执行期内，核心会把事实行排到本轮 `tool` 结果之后补写（顺序 `assistant(tool_calls) → tool → 事实行`，见 battlelab `docs/agent-hooks.md` §4），不切断工具调用与结果。
- 事实行文本以两个前缀区分（`texts.MsgPlanNoticeOnPrefix` / `MsgPlanNoticeOffPrefix`）：`系统提示：已进入 plan 模式——…`、`系统提示：已退出 plan 模式，可以按已确认的方案实施。`
- `planMarkedOn(hist)` **从尾部向前找第一条事实行**并据此判定（找不到＝关闭）。因此历史里可以有任意多条进出记录，状态只看最近一条。
- 会话文件因此自带状态：进程退出、`/load` 恢复、`tanya attach` 接管后都能从历史尾部推导出「现在是开还是关」，不新增任何落盘字段。

`on` 与事实行的一致性由**同一次写入**保证：`Write` 先 `set(want)` 再 `AppendNotice`（写入失败时返回文本追加 `（提示行未写入会话文件：…）`，不静默）。

## 3. 会话边界（`SessionEvent`）

库有六种会话边界（`agent.SessionEventKind`），plan 只在前三种上动作、其余保持：

| 事件 | 触发场景 | plan 的处理 |
|---|---|---|
| `SessionNew` | 启动新会话、`/new`，以及 `loadWorkspace` 内部 | **复位为关闭** |
| `SessionLoad` | `/load` | 按载入历史尾部事实行推导 |
| `SessionAdopt` | `tanya attach` 接管 | 同上 |
| `SessionFork` | `/fork` | **保持**（历史是继承来的，事实行跟着过来，状态与历史一致） |
| `SessionSwitchWorkspace` | `/switch`（此前已先 `SessionNew`） | 保持（实际已是复位后的关闭） |
| `SessionHandoff` | `/next` 或 `next_session` | 保持，并因新历史只剩一条交接摘要而**补注入入口指令** |

除推导之外只有一条补注入规则：**开着、且历史里没有入口指令 → 补注入完整入口指令**。它兜的是 `SessionHandoff`（新历史不含事实行）、换工作区、历史被裁剪这类边界；正常路径下 `set on` 自己就写了事实行，不会重复。**不做历史残留对账**（不扫描更早的进出记录、不在回合出口复查——用户口径：不做边角料）。

## 4. 注入（`BeforeRequest`）

只在**本回合第一个请求前**（`Turn == 0`）且状态为开时注入，注入内容是 `AppendNotice` 的一条消息：

| 条件 | 注入 |
|---|---|
| 历史里没有入口指令（`!planMarkedOn`） | 完整入口指令：只调研与给方案、不改动任何东西（写文件/改配置/提交/删除都先不做）、方案写清改动点与文件、验证方式、风险与待确认项、用户要求实施后用 `agent_custom set plan=off` 关闭 |
| 历史里已有入口指令 | **一行提醒**：`plan 模式仍在——只调研、只给方案，不改动。` |

为什么首个请求前而不是每回合：一轮工具调用会连着发多次请求，每轮开头提醒一次足够；有入口指令时不重复整句，省 token 也不打断模型自己的节奏。

## 5. 关闭确认链路

`Guard` 是 battlelab `agent_custom` 的**写前闸门**（契约见 battlelab 的 `docs/agent-control-tool.md` §20）：`set` 的路径固定为 `可写校验 → value 非 nil → Guard → Write`，`Guard` 返回 error 即 `Write` 不执行、状态不变。plan 的闸门实现：

| 取值方向 | 闸门行为 |
|---|---|
| `on` | 直接放行（进入无需确认） |
| `off` 且当前已是关闭 | 放行（`Write` 会回「已是关闭」） |
| `off` 且当前为开 | **走行内确认**，`y`/`yes` 才放行 |

确认的传输路径（回合内唯一的正向提问通道）：

```
模型 set plan=off
  → agent_custom.Invoke → Guard（拿到真实回合 ctx）
    → PlanMode.confirm（回合开始时由 turnloop 绑定）
      → turnIn{kind: inConfirm} 投进回合事件循环
        → REPL: view.Stop() → planConfirm() → ed.Readline("[plan] 退出 plan 模式并开始实施？(y/N) > ") → view.Waiting()
          → 结果回填 confirmReply → Guard 放行或拒绝
```

要点：

1. **只认 `y`/`yes`**（大小写与首尾空白归一）；其余输入（含空行、`n`）一律取消，回复 `未关闭：用户取消了确认。`
2. **每回合一次询问机会**：`render` 绑定确认通道时复位 `asked`；同一回合里第二次 `set off` 直接回 `未关闭：本回合已询问过用户，不再重复询问。`（防模型在工具调用里连续重试刷屏）。
3. **确认行走 `Editor.Readline`**：确认提示符与普通输入共用一套行编辑（回显、光标、宽字符都一致），且**不进命令历史**（临时 `SetHistoryFilter` 拒绝所有行）。
4. **读不到即取消**：`Readline` 返回错误（`^D`/EOF、终端读失败、接管打断）→ `未关闭：终端读不到确认（…）。`；回合被中断时 ctx 先取消，确认投递/回填都会立刻返回。
5. `^C` 在确认行上既取消确认**也中断整个回合**（`readline.ErrInterrupt` → `cancelTurn`，模型收到的错误文本是 `未关闭：用户中断了确认。`）；状态保持为开。
6. `confirm == nil`（无 REPL 绑定，如库用法）→ `未关闭：当前会话无法向用户确认。`，绝不放行。

## 6. 装配（`main.go`）

```go
canInput := con.BeginRead() == nil   // 启动期单点探测，探测后 EndRead
if canInput { con.EndRead() }

if canInput && cmd != cli.CmdAsk {    // 无交互输入、或单发模式 → 整个计划模式不装配
    plan = repl.NewPlanMode()
    hooks = append(hooks, plan)       // 顺序：plan 先、HandoffHint 后
}
// agentOpts 追加 agent.WithControlKeys(plan.ControlKey())
// REPL opts 追加 repl.WithInputCapable(canInput) + repl.WithPlanMode(plan)
```

- **`canInput` 是唯一判据**：管道输入、重定向、`--plain` 到非终端等拿不到交互输入的场景下，模型**看不到 `plan` 键**、提示符无 `[plan]` 标记、也不做任何注入——不做「跳过确认直接放行」的降级（那等于给模型一个可自行关闭的假闸门），也不做历史残留标记对账。
- `repl.WithInputCapable` 把同一探测结果交给 REPL，`NewREPL` 的按键能力优先进注入值、否则自探回落——两处判据同源，避免「按键可用但 plan 未装配」这类漂移。
- `handoff_hint` 钩子与 plan 同属「回内注入」，两者同时启用时 plan 的注入先发生。
- **系统提示按 `plan != nil` 追加一行开启判据**（`texts.MsgPlanSystemLine`：「用户决定先规划方案时，主动打开 plan 模式。」），位置在内置提示词之后、环境段之前（与正文同段，单换行衔接，空一行接 `# 环境`），判据与 `WithControlKeys` 同源——键未装配的场景不加，免得模型去调不存在的键。系统提示是会话级快照，这一行只写与状态无关的判据、不写「当前是否开启」（状态由 history 事实行与 `agent_custom get plan` 承担）；plan 的语义仍由 `agent_custom` 的 key 描述说明，不在此重复。

## 7. 表现层

- 提示符前缀 `[plan] `（`texts.MsgPlanMark`，warn 语义色）：`Run` 每轮现读 `Active()`，状态一变下一句提示符就跟着变。
- `set` 的返回文本（同时上屏并回给模型）：`plan 模式已开启：只调研与给方案，不做改动。` / `plan 模式已关闭：可以按已确认的方案实施。`；重复设置回「已是开启/已是关闭」，非法值回 `plan 只接受 on/off`。
- `get` 回 `plan：开启（只调研与给方案）` / `plan：关闭`。
- `/help` 末尾说明提示符的 `[plan]` 含义。

## 8. 输入路径口径（不变量）

**回合内按键的特例只有 `Ctrl+O`（思维链显示开关），其余一律走 `Editor.Readline`。** plan 的确认不引入第二个按键分支：它复用行编辑器读一行，因此确认行上的行为（`^C`、`^D`、宽字符、粘贴、接管打断）与普通输入完全同源，不需要额外的按键订阅与终端状态恢复。真机冒烟按这项校验（确认前后 `Ctrl+O` 都可用、提示符后首字符不丢、确认后下一回合 `Ctrl+O` 仍生效）。

## 9. 不做清单

- 不做 `/plan` 命令、启动参数、配置键（§1）。
- 不在 plan 期间**真的**拦工具：这是提示层，不是沙箱；破坏性操作仍靠既有提示词纪律约束。
- 不做「切换模型后自动退出」「回合结束自动退出」等隐式状态迁移——退出只有两条路：模型 `set off` 且用户确认，或 `SessionNew` 复位。
- 不做历史裁剪后的状态对账、不扫描更早的进出记录（只看尾部第一条事实行）。
- 不做 ivan 侧装配（后台无交互输入，`canInput` 为假即整体不装配）。

## 10. 测试

`repl/planmode_test.go`（假 SSE + 假终端 + 真回合循环）：

- `Get/Set` 往返、幂等、非法值。
- 闸门：开启无闸门、`off` 在已关闭时放行、需要确认时**先问再写**、拒绝时 `Write` 未被调用（历史无退出事实行）、`y` 关闭 / `n` 保持开启且工具结果说明被拒 / `^C` 中断确认后保持开启且回合被中断。
- 会话边界：`NewSession` 复位、`LoadSession` 按历史推导开/关、`/next` 交接后保持开启并补注入入口指令。
- 注入：回合首请求前缺入口指令注入完整指令、已有则注入一行提醒。

工程校验：`go build/vet/test ./...`、`go test -race ./repl/`、`make cross`（darwin/windows）、`make build` + `python3 scripts/render_audit.py`（渲染审计不回归）。
