# tanya

极简命令行 AI Agent，Go 编写，无 GUI/WebUI/TUI。单二进制，交互式 REPL + 单发模式。

## 特性

- OpenAI 兼容接口（OpenAI / DeepSeek / GLM / Ollama / vLLM 等），SSE 流式输出
- 以 shell 为核心的工具体系：模型可直接执行 shell 命令（自动适配平台：Linux/macOS bash/sh/ash，Windows pwsh/powershell；`shell` 配置可指定任意 shell）；命令前后保存/复原控制终端状态（交出终端前 `DECSC` 存锚点，结束后复原 termios + 复位屏幕模式：SGR、字符集、滚动区/换行/光标/鼠标等 + `DECRC` 归位到**子进程留下的位置**——子进程显示在屏幕上的输出不会被随后的内容覆盖；反向的代价是子进程只挪光标、设滚动区且不复位时，输出的续写位置会跟随到上方），被超时强杀的交互程序不会留下坏终端；普通命令的 stdin 是空设备（`/dev/null`），需要应答的程序请用 `interactive: true`
- 模型可主动读图：`read_image` 工具读取本地图像文件（JPEG/PNG/GIF/WebP，单次一张，路径支持 `~` 与相对工作区，`detail` 可指定；超大图可传 `region` 分块读取局部、避免整体压缩丢细节），图像经「工具结果 + 紧随一条 user 图像消息」交给模型（两协议一致）；工具块显示 `[图 名 大小]`
- 内置轻量工具：`get_time` / `get_env` / `calc`
- 模型可运行时自调与自省：`agent_custom` 按 `key` 读写（可写 `model`、`reasoning_effort`；只读 `models`、`usage`、`stat`、`sessions`、`config_path`），`get sessions` 给出会话列表与 jsonl 文件路径（仅本次会话有效，不写配置文件），`get config_path` 给出生效配置文件路径（模型据此可读取或修改自身配置，改动需重启生效）
- 会话持久化与恢复（JSONL，记录完整历史，system 快照随会话冻结）
- 会话交接：模型可调 `next_session`（或 `/next`）把当前进度、关键上下文与下一阶段目标写成摘要移交新会话——旧会话就此结束（追加一行移交事实行、原文件不裁剪），新会话以摘要起步，`continue`/参数决定交接后是自动继续还是等用户输入；`next_session` 的 `workspace` 参数可把新会话直接开到**另一个项目目录**，跨项目协作时工作区、会话落点、`run_shell` 默认目录一并跟着走
- token 用量实时显示在提示符（API 实报优先，本地估算兜底），支持显示缓存命中
- AI 输出 Markdown 渲染（默认开启，stdout 非终端与 plain 输出自动旁路；表格带外框与列对齐）与内置配色主题（`/theme` 切换）
- 思维链显示（`show_reasoning` 配置或 REPL 内 `/reasoning on`）：思维链以 markdown 渲染并夹在 `─── 思考 ───` / `─── 思考结束 · 3.2s ───` 分隔符之间，同时不再打 `» 思考中` 状态行
- 注意力通知（默认全关，三项独立开关）：`bell` 响一声、`notify_osc` 写终端原生 OSC 9 通知、`notify_cmd` 调外部程序（`notify-send`/`osascript`/自写脚本）——触发点为对话回合结束（成功或报错，`^C` 中断不响）与 `run_shell` 声明 `interactive`、等待终端输入时；一律尽力而为（失败静默、不保证终端或桌面真的响应），且不走 stdout，仅 REPL 交互富档生效，`ask` 单发不参与
- AGENTS.md 项目说明自动注入系统提示（全局 + 工作区双层，会话级快照保证 prompt cache 友好）
- 平台：Linux 与 Windows 为主（Windows 显示与行编辑均已支持：16 色、状态行、markdown、真实宽度、行编辑/历史/Tab 补全/ghost；interactive 命令走控制台继承直通，Windows 侧仅部分实机验证、未全量覆盖，暂不跟踪），macOS 尽力；控制终端原语与终端探测统一在零依赖叶子包 `ctty`，其余平台仅保证可编译
- 降级粒度独立：显示能力取决于 stdout 是否终端、输入能力取决于 stdin 是否终端，互不连带（支持范围与组合矩阵见 `docs/terminal-caps.md`）
- 启动拒绝 root：以 root（euid 0，`sudo` 与 setuid 同样算）运行一律报错退出，`ask`/`init`/`config`/`-v` 一并不放行；容器等确需 root 的场景设 `TANYA_ALLOW_ROOT=1` 放行（只认精确值 `1`）
- 依赖仅 2 个，核心逻辑测试覆盖率 90%+

## 安装

```bash
go install github.com/LaoQi/tanya@latest
```

或从源码构建：

```bash
git clone https://github.com/LaoQi/tanya.git && cd tanya
make build
```

`make build` 经 ldflags 注入版本号（`git describe`）与构建时间：欢迎屏显示 `tanya <版本>（构建于 <时间>）`，`-v` 显示版本号。直接 `go build` 时版本为 `dev`、不显示构建时间。

## 配置

`~/.config/tanya/config.yaml`（完整示例见 `config.example.yaml`，也可直接 `tanya config > ~/.config/tanya/config.yaml` 落一份带注释的默认配置）：

```yaml
base_url: https://api.deepseek.com/v1
api_key: "sk-..."
model: deepseek-v4-flash
```

环境变量 `TANYA_*` 可覆盖配置文件：`TANYA_BASE_URL` / `TANYA_API_KEY` / `TANYA_MODEL` / `TANYA_TEMPERATURE` / `TANYA_REASONING_EFFORT` / `TANYA_API_PROTOCOL` / `TANYA_DATA_DIR` / `TANYA_SESSION_MODE` / `TANYA_USER_AGENT` / `TANYA_TOOL_OUTPUT_LINES` / `TANYA_SHELL` / `TANYA_THEME` / `TANYA_MAX_RETRIES`。

`api_protocol` 配置项（env `TANYA_API_PROTOCOL`）选择 API 协议：`responses`（默认，OpenAI Responses API 兼容格式，思维链明文回传）或 `chat`（Chat Completions 兼容协议）。端点路径为 `/responses` 时用 `responses`；仅提供 `/chat/completions` 的端点遇 404 时请切换为 `chat`。

`max_retries` 配置项（env `TANYA_MAX_RETRIES`，默认 `2`，`0` 关闭，上限 `20`）决定请求失败后的自动重试次数：网络错误、`408`/`425`/`429`/`5xx`、以及**尚未输出任何内容时的流中断**会重试；`400`/`401`/`403`/`404` 与上游语义失败（如 `response.failed`）不重试；**一旦已有内容上屏就不再重试**（已输出内容无法回滚）。每次重试前打两行提示——上一行是完整的上游错误原文（不裁剪），下一行是重试计划（`500ms 后重试（第 1/2 次）`）。等待按 0.5s 起指数翻倍、封顶 8s，上游给了 `Retry-After` 时优先用它（封顶 60s）；等待期间 `^C` 立即中断。

`shell` 配置项（env `TANYA_SHELL`）指定 `run_shell` 使用的 shell，**`vbash` 是它的一个取值**（与 `bash`/`zsh`/`pwsh` 同级，没有独立开关）：填 `vbash`（默认值）即交内置的 bash 子集解释器执行，不再起 `bash -c` 子进程，`notify_cmd` 同样进程内执行、**不回落系统 shell**；填 `bash`/`zsh` 或绝对路径（如 `/usr/bin/fish`）就走系统 shell。留空按平台探测：Windows 依次尝试 pwsh → powershell（Windows PowerShell 5.1 兜底），Linux/macOS 依次尝试 bash → sh → ash；全部落空（含配置的 shell 不存在）时启动阶段直接报错退出，不进入 REPL。走内置解释器时命令按 bash 写法书写，**不支持的构造直接报错**（`case`/`[[ ]]`/反引号/`<<<`/`(( ))`/进程替换/数组/函数内改全局变量/`${V:off:len}`/算术 `n++` 与 `**`/`set -o pipefail`/`$RANDOM`），工具描述里已给出对应的替代写法（`if`/`[ ]`/`$( )`/heredoc/`$(( ))`）；`interactive: true` 的命令不受影响，仍借终端直跑。属实验特性：已知与真 bash 的语义差异（如函数内改全局变量不回传、`${V:off:len}` 报错、`set -o pipefail` 被忽略）见 battlelab 的 `docs/vbash-capability.md` §3.3。

`reasoning_effort` 配置项（env `TANYA_REASONING_EFFORT`）设置思考等级，随请求发送 OpenAI 标准字段（o 系 / gpt-5 及兼容网关支持），可选 `minimal` / `low` / `medium` / `high` / `max`，留空不发送；REPL 内 `/think` 可运行时切换。`responses` 协议下映射为 `reasoning.effort`，`chat` 协议下为 `reasoning_effort`。设置思考等级后请求不再发送 `temperature`（两协议一致），以兼容 o 系 / gpt-5 等仅支持 `temperature=1` 的推理模型。

`show_reasoning` 配置项（仅 yaml，默认 `false`）让思维链随对话显示：思维链以与正文一致的 markdown 渲染呈现在 `─── 思考 ───` 与 `─── 思考结束 · 3.2s ───` 两条分隔符之间（`Think` 语义色，时长取该段思考耗时），同时不再打印 `» 思考中` 状态行——`» 等待响应` 心跳也在首个思维链片段到达时收尾。仅 REPL 的 rich 输出档生效（stdout 非终端、`-p`、`-p --verbose`、`ask` 一律不显示），REPL 内 `/reasoning on|off` 可运行时切换；**流式输出期间可按 `Ctrl+O` 即时开关**（与 `/reason` 同一开关、效果跨回合持续）：关→开时按段首重放已到达的思维链整段（markdown 从头解析），开→关时立即收尾补「思考结束」分隔；段已结束时空按只提示「下一段生效」。工具执行期读者让出终端（普通命令与 `interactive` 借出都不响应、按键归子进程），命令结束即恢复，故工具后的第二轮思考期仍可按；非 posix 平台暂不启用。门禁外 `/reasoning on` 会提示「当前输出档不显示思维链」（开关记忆仍保留，切回富档即生效）。

`bell` 配置项（仅 yaml，默认 `false`）在需要把人叫回终端时发声：对话回合结束（成功与报错都响，`^C` 中断不响）与 `run_shell` 声明 `interactive`、终端即将借出时各响一声，响声写入控制终端（`/dev/tty`），因此不进 stdout、不受 `-p` 与重定向影响。仅 REPL 的 rich 输出档生效（stdout 非终端、`-p`、`ask` 一律不响）。提示音时点是「工具开始执行」而非「子进程真的在等输入」，且是否真能听见取决于终端设置（部分终端配为静音或闪烁）。设计见 `docs/design.md`《终端通知》。

`notify_osc` 配置项（仅 yaml，默认 `false`）把通知发给终端本身：写一帧 `ESC ] 9 ; 文本 BEL` 到控制终端，由终端决定怎么呈现（iTerm2 / WezTerm / Ghostty / Windows Terminal 系支持，弹系统通知或角标；Terminal.app 与传统 xterm 系不认，写了就是没有效果）。适合终端在别的桌面/分屏、人不在跟前的场景。与 `bell` 同一门禁、同一写入通道（`/dev/tty`），因此同样不进 stdout、不受重定向影响；tmux/screen 下未做透传、通常会被吞掉。无 env、无 REPL 命令。

`notify_cmd` 配置项（仅 yaml，默认空即关闭）调用外部程序发通知，适合要弹桌面通知中心、发到手机、放自定义音效的场合：

```yaml
notify_cmd: notify-send -a tanya {title} {content}          # Linux
notify_cmd: osascript -e 'display notification "{content}" with title "{title}"'   # macOS
notify_cmd: /path/to/hook {kind} {title} {content}          # 自写脚本，按类别分流
```

命令交给与 `run_shell` 同一个 shell 执行（`shell` 配置或平台探测的结果），所以管道、重定向、多命令都可用；`shell: vbash` 时命令同样由内置解释器执行，**不回落系统 shell**（内置解释器的语法边界同样适用于通知脚本）。可用的占位符只有三个：`{title}`（固定 `tanya`）、`{content}`（已处理好的单行文本：`回合结束 · 12.3s` / `回合失败 · 12.3s` / `run_shell 等待输入`，剥掉控制序列、压成一行、超长截断）、`{kind}`（`done` / `failed` / `input`，便于脚本分别处理成功与失败）。**占位符自带引号，配置里直接写 `{content}` 即可，不要再自己加引号**——`"{content}"` 会多出一层字面引号（启动时会报错提示）；写错占位符、花括号不配对同样在启动时报错退出。**`notify_cmd` 里的花括号是保留语法**：命令中出现的任何 `{...}` 都必须正好是这三个占位符，因此 `${VAR}`、awk 的 `'{print $1}'`、brace expansion 这类含花括号的 shell 写法会被启动校验拒绝——复杂逻辑放进外部脚本，配置里只写脚本路径。

外部程序异步执行，不阻塞对话；上一次还没结束就丢弃本次通知（避免堆积），3 秒超时后强制结束，stdout/stderr 一律丢弃（不会污染对话界面），失败静默——程序不存在、没有 D-Bus、没有通知权限都只是"没有效果"。与 `notify_osc` 可以同时开启（各发一份）。设计见 `docs/design.md`《终端通知》。

`theme` 配置项（env `TANYA_THEME`）选择内置配色主题，REPL 内 `/theme` 可运行时切换；`colors`（auto/on/off）控制是否着色；`palette` 可覆盖单个语义色。可用主题与色名见 `config.example.yaml`。

`log_file` 配置项（默认 `~/.local/state/tanya/tanya.log`，**默认开启**）是诊断日志：warning 与错误一行一条追加进去（`<时间> <级别> <来源> pid=<pid> ws=<工作区绝对路径> session=<会话 id> <内容>`——同一份日志被所有工作区与会话共用，靠 `pid`/`ws`/`session` 三列定位到具体某个进程的某次会话，多行内容压成一行），未捕获的 panic 与其他 fatal error 的完整 traceback 落在同目录的 `crash.log`（每次启动先写一行 `=== tanya <版本> pid=… cwd=… started=… ===` 区分实例，traceback 紧随其后）。**纯追加、不轮转、不限制大小**，需要清理时自行删除或截断；权限 `0600`、目录 `0700`。写 `log_file: off` 关闭（`tanya.log` 与 `crash.log` 一并关掉），写不进去时静默降级、绝不影响使用。

`responses` 协议以思维链回传为核心特性（OpenAI Responses API 兼容形态，各供应商实现不完全一致）：响应中的 reasoning item 正文随会话保存并在后续请求中原样回传，保持多轮工具调用间推理链完整。正文按上游分两派——明文 `content[].reasoning_text`（GLM / DeepSeek / LongCat）与摘要 `summary[].summary_text`（Kimi / 火山方舟 / Opencode），落盘只记正文，回传时与来源无关地**双写**到两侧（同一份正文，上游 `id` 原样带回），`summary` 键恒在且为数组（缺失会被部分上游以 `input[].summary: expected an array` 拒收）；请求固定 `store: false`，不携带 `include`/`encrypted_content` 等 OpenAI 专有字段（故对 OpenAI 官方 Responses API 的推理模型不完整支持）。回传内容须逐字节一致（不截断、不改写）。`chat` 协议下同一能力经 `delta.reasoning_content` 捕获、随会话落盘，并在后续请求中折叠为 assistant 消息的顶层 `reasoning_content` 字段回传（DeepSeek 思考模式携带 `tools` 时官方要求历史推理链完整回传）。

## 使用

```bash
tanya                 # 交互 REPL
tanya ask "问题"      # 单发模式（默认纯文本+verbose：无状态行心跳/无光标控制，保留工具块与状态行）
tanya init            # 新工作区脚手架：建 .tanya/ 与 AGENTS.md 骨架，随后进入 REPL
tanya config          # 输出内置默认配置示例（含注释），可重定向为配置文件
tanya attach          # 接管同一工作区里正在运行的实例（对方平滑退出，本进程继续该会话）
tanya -r              # 恢复当前工作区最近使用的会话（按修改时间，同 --resume）；它在别的实例里则直接接管
tanya -n              # 只读会话：可载入历史，不写入
tanya -n ask "问题"   # 单发且不写入会话历史
tanya -c x.yaml       # 指定配置文件（同 --config）
tanya -C ~/proj       # 指定工作区（同 --workspace；启动时注入到 argv，ps 里可直接复制复跑）
tanya --session-mode local  # 会话存到当前目录 .tanya/（不常用，无短名）
tanya --model gpt-5   # 本次运行使用指定模型（只影响本次进程，不写配置文件）
tanya -p              # 纯文本输出：无颜色/状态行/工具块，stdout 只留答案与命令反馈（同 --plain）
tanya -p --verbose    # 纯文本输出但保留工具块与状态行（仍无颜色与光标控制）
tanya -v              # 显示版本号（同 --version）
tanya -h              # 用法：五种运行模式与全局选项（--help 同）
```

选项**常用者长短名成对、两写法等价**：`-c`/`--config`、`-C`/`--workspace`、`-n`/`--no-save`、`-p`/`--plain`、`-r`/`--resume`、`-v`/`--version`；不常用者只留长名：`--session-mode`、`--model`、`--verbose`。`attach` 子命令同理（`-l`/`--list`、`-f`/`--force`、`--pid`/`--prune`）。

`-r`/`--resume` 的取法是**按修改时间**挑最近一个活动会话（不是按 id）：用 `/load` 回到老会话续聊过之后，`-r` 回到的是那个老会话。没有可打开的会话就照常开新会话；若该会话正在同一工作区的另一个实例里跑着，则直接接管那个实例（对方平滑退出，本进程续写同一会话文件）。

`-C <目录>` 是**真实生效的参数**（启动时切到该目录一次，此后不再 chdir），仅 Linux 上的交互 REPL 会自动注入当前目录，使 `ps` 显示的命令行合法可执行：

```
$ ps -eo pid,args
 531013 tanya -C /home/user/proj-a
 531062 tanya -C /home/user/proj-b
```

子命令（`ask`/`init`/`config`/`attach`）不注入；注入失败静默忽略，不影响启动。

模型来源优先级（从高到低）：命令行 `--model <name>` > env `TANYA_MODEL` > 配置文件 `model`。`--model` 只覆盖本次运行，空值或纯空白视为未指定、回落下层；运行期仍可用 `/model` 或让模型经 `agent_custom` 的 `set model` 再切换。

启动安全检查：以 root（euid 0）运行直接报错退出（stderr 一行，退出码 1），`ask`/`init`/`config`/`-v` 在 root 下同样被拒；容器等确实需要 root 的场景设 `TANYA_ALLOW_ROOT=1` 放行（只认精确值 `1`，静默放行）。`-h`/`--help` 与用法报错不受影响，Windows 无此检查。

会话存储模式（`--session-mode` 参数 / 配置项 `session_mode` / env `TANYA_SESSION_MODE`，优先级从高到低）：

| 模式 | 会话目录 |
|---|---|
| `auto`（默认） | 当前目录存在 `.tanya/` 则用 `<cwd>/.tanya/sessions/`，否则用全局（`tanya init` 建出 `.tanya/` 后即落本地） |
| `local` | `<启动目录>/.tanya/sessions/` |
| `global` | `<data_dir>/workspaces/<workspace-id>/sessions/`（`data_dir` 默认 `~/.local/share/tanya`） |

`data_dir` 配置项（env `TANYA_DATA_DIR`，默认 `~/.local/share/tanya`，支持 `~` 展开）是 global 模式的数据根：每个启动目录在其下 `workspaces/<workspace-id>/` 有一个工作区目录，内含并列的 `sessions/`（活动会话）与 `archive/`（归档卷）。**旧布局不兼容**：`global_session` 配置项与 `<global_session>/<workspace-id>/` 目录形态已废弃，旧目录（如 `~/.local/share/tanya/sessions/`）需手工删除。

只读会话（`-n` / `--no-save`，只由命令行开启，配置文件与 env 均无法设置）：`ask` 单发与 REPL 通用。历史会话照常列出与载入，之后的对话只存在于内存、不写入会话文件，也不创建会话目录（REPL 启动时在欢迎屏下方显示黄色警告，`ask` 保持静默）。

新工作区初始化（`tanya init`，无参数）：为空白目录搭好工作区骨架后进入普通 REPL——建 `<cwd>/.tanya/sessions/`（使 `session_mode: auto` 落到本地工作区，首个会话即写入此处）、建 `<cwd>/AGENTS.md` 骨架（已存在则不动），并询问是否为 `.tanya/` 建立忽略文件（内容 `*`，避免会话与历史入库；提示为 `[Y/n]`，**直接回车即同意创建**，`n` 拒绝；非交互场合不询问也不创建，输出里给出手动命令）。不做项目探测、不调用模型；每一项幂等、不覆盖既有文件，任一项失败即以 1 退出。生成的 `AGENTS.md` 会进入本次会话的 system prompt，可随后让 AI 读完目录补全。

默认配置输出（`tanya config`，无参数）：把编译期嵌在二进制里的 `config.example.yaml` 原样写到 stdout（逐字节等于仓库里那份，含全部可配项与中文注释，无任何额外提示行），可直接 `tanya config > ~/.config/tanya/config.yaml`。不读配置文件、不探测终端，配置文件损坏或缺失、无控制终端、被重定向时同样可用；带多余参数以 1 退出。

纯文本输出（`-p` / `--plain`，只由命令行开启，配置文件与 env 均无法设置）：`ask` 单发与 REPL 通用，供本程序作为子 agent 被调用时拿到可解析的输出——stdout 只承载 assistant 正文与命令反馈（无颜色、无状态行与心跳、无光标控制、无 markdown 装饰、无工具块与状态行），stderr 承载错误与诊断；`ask` 结束时若正文已以换行结尾则不再补空行，stdout 严格等于答案。`--verbose` 必须与 `--plain` 同用，作用是在该模式下恢复工具块与状态行的**纯文本**形态（仍不启用颜色与光标控制；工具块为追加式，标题只在开始行出现一次）。

`ask` 单发默认即 plain+verbose 档（`repl.SingleShot` 把 rich 降到该档）：无状态行心跳与光标控制，工具块以追加式纯文本呈现（标题只在开始行出现一次），正文原样直出（不渲染 markdown），颜色仍按终端能力保留；显式 `-p` 可进一步压成纯答案（stdout 严格等于答案），REPL 默认档位不受影响。

REPL 输入按前缀分发：

| 输入 | 行为 |
|---|---|
| `内容` / `:内容`（全角 `：` 亦可） | 与 AI 对话（两种写法等价） |
| `/命令` | 斜杠命令（见下表）；未命中的 `/` 开头输入按对话内容处理 |
| `exit` / `quit` | 退出（等价 `/exit`） |

退出（`exit`/`quit`/`/exit`/`/quit`、Ctrl-D 或终端挂断）时打印本次运行的收尾三行：会话 id · 运行时长 · 消息条数、累计用量与缓存命中率、已落盘的会话文件路径（本次没产生对话则不落盘，末行省略；`-n` 只读模式末行改为「会话文件 未写入（不落盘模式）」）。`/switch` 成功切换工作区时也会先打印同一收尾块（旧会话的 id/时长/用量/落盘路径），再打印切换报告，并把「运行时长」的起点重置为切换时刻。收尾块属装饰输出，`-p` 与 `-p --verbose` 下不打印。

文件用**行内 `@路径`** 引用（对话行与 `tanya ask` 同口径）：`@shot.png 这张图里有什么？`、`@my shot.png 说明`（路径含空格直接写，解析按最长存在路径匹配；`@"my shot.png"` 引号写法也兼容）、`@src/main.go`。只认行首或空白后的 `@`，`@` 与路径原样保留在消息文本里；路径不存在时按普通文本处理（静默），成功则打印一行 `[引用 shot.png 541B]` 便于确认。**tanya 不读内容、不上传图像**——`@` 只是把路径告诉模型，读什么、怎么读由模型自己决定（图交给 `read_image`，见下）；所以含图会话不会因此变大。输入 `@` 后可按 Tab 补全路径（ghost 同步提示）：只列目录（可逐级下钻）与常规文件，名字含空格时**原样**补进来（`@my shot.png`），与手打同一形态——不需要引号也不需要转义。图像一律由模型**主动读图**取：`read_image` 工具读取本地图像文件（JPEG/PNG/GIF/WebP，单次一张；`path` 支持 `~` 与相对当前工作区，`detail` 缺省用配置 `image_detail`，`region` 可只读一块），受 `image_max_bytes` 限制、按 `image_resize` 预缩放（`image_detail: low` 时长边缩到 512，否则 1300，只缩不放；GIF/WebP 原样，带 EXIF 方向的 JPEG 跳过），读到的图附在结果里、工具块在结果后显示 `[图 名 大小]`。`image_detail`（默认 `low`）随请求下发，`low` 时由上游把图降到 512×512 处理。超大图带 `region`（`{x,y,width,height}`，原图像素坐标、左上原点）只读一个矩形区域——区域不超过目标长边时不缩放返回（PNG 无损、JPEG q85 重编码，非字节级原样），可分块查看细节；仅 PNG/JPEG 支持，坐标越界自动裁到图内，不相交则报错并附原图尺寸。

直通 shell 执行面已归档（恢复步骤见 `docs/design.md`）：agent 需要执行命令时经 `run_shell` 工具完成（输出截断与超时策略见其工具说明）。进程 cwd 恒为 tanya 启动目录、全程不变；`run_shell` 默认在**当前工作区**（启动时即启动目录，`/switch` 后可换）执行，也可用 `cwd` 参数为单次命令指定其它目录（不影响后续调用）。

REPL 斜杠命令：

| 命令 | 说明 |
|---|---|
| `/help` | 帮助 |
| `/new` | 开启新会话（当前会话自动保存） |
| `/switch <dir>` | 切换工作区（先打印旧会话收尾块，再放弃当前会话并重读 AGENTS.md；`~`/相对路径可用，必须是已存在目录；Tab/ghost 补全目录，含空白的目录名不补） |
| `/load [id]` | 无参打开会话选择菜单；带 id 直接载入 |
| `/archive [n\|时长]` | 归档历史会话（先出报告、`y` 确认才落卷；无参 = 保留 `auto_archive_keep` 个，纯数字 = 保留 n 个（`0` = 除当前会话外全部），`7d`/`12h` = 按未活动时长） |
| `/fork` | 以当前上下文另开新会话（继承历史、立即落盘；原会话保留，可 `/load` 回切） |
| `/next [指令]` | 交接上下文并开启新会话：无参先让 AI 总结进度（交接后停在新会话等输入）；带指令时把指令作为新会话的第一条输入并立即执行 |
| `/stat` | 查看会话统计（工作区、token 用量、缓存） |
| `/history [n\|all]` | 无参截断列表；n 全量查看单条（0 = 最后一条，-n = 最近 n 条全文）；all 全量显示 |
| `/model [name]` | 查看/切换模型 |
| `/think [level]` | 查看/设置思考等级（`off` 关闭） |
| `/reasoning [on\|off]` | 查看/切换思维链显示（开启后以 markdown 渲染并夹分隔符） |
| `/theme [name]` | 查看/切换配色主题 |
| `/exit`（`/quit`、`exit`、`quit`） | 退出 |

会话按工作区划分（global 模式按启动目录，`auto` 模式下有 `.tanya/` 的目录落本地），`/load` 的会话选择菜单只显示当前工作区的会话。`/switch <dir>` 可换工作区（`/switch` 无参看当前值与用法）：切换即**放弃当前会话**（不 fork、不询问；先按退出收尾同款打印旧会话三行——会话 id、时长、累计用量与已落盘文件路径——再打印 `已切换工作区：<旧> → <新>` 与 `新会话目录: <新落点>`，旧会话文件保持原样），随后按新目录重建——`run_shell` 默认目录、system 提示里的项目 `AGENTS.md`、会话落点（`auto` 依新目录是否含 `.tanya/` 判定）；提示符 `{cwd}` 与 `/stat` 工作区行随之变化（环境段不含工作区事实，system 前缀不受切区影响），进程 cwd 不变（`os.Chdir` 全程不参与）。目标目录不存在、不是目录，或与当前工作区相同（含 `sub/` 这类等价写法）都会被拒绝且不改动任何状态。归档只读会话下也能切换（切走即离开只读）。

### 会话归档与 fork

`/archive` 把历史会话打包成标准 zip 卷（落 `<workspace>/archive/archive-<时间戳>.zip`），把活动区清出来；**归档只做无损压缩**：卷内 entry 名 `<会话 id>.jsonl`、数据是原 jsonl 逐字节（不裁剪、不重排，思维链与工具调用原样保留），entry 注释与卷注释带条数、首条 user 摘要与来源目录，因此列会话不用解压（只读 zip 中央目录）。一次 `/archive` 生成一卷、写入后不可变，也不提供「解档回活动区」。

- 归档筛选：无参按 `auto_archive_keep`（默认 16）保留最近 N 个、其余入选；`/archive 20` 指定保留数量（`0` = 除当前会话外全部）；`/archive 7d`、`/archive 12h` 按未活动时长筛选（单段单单位 `d`/`h`/`m`/`s`，复合时长如 `12h30m` 不接受）；恒排除当前会话，5 分钟内动过的会话跳过（防另一实例正在追加），已在卷内的 id 跳过（幂等）
- 二次确认：`/archive` 一律先出预览（`当前活跃会话 A 个；将归档 N 个（约 X[，保留最近 K 个]）。`，附跳过/失败行）再问 `现在归档？[Y/n]`，`y`/`yes` 与**直接回车**都落卷、`n`/`no` 与其它输入取消（`^D` 无输入亦取消）；命令只在完整交互环境（rich 输出且 stdin/stdout 都是终端）可用，`-p`/ask/管道/非终端只提示不可用，没有跳过确认的开关
- `/load` 的候选里归档项带 `[归档] ` 标记；载入归档会话为**只读**：可查看 `/history`、`/stat`，但对话被拒（提示先 `/fork`），原文件不会重建、卷不会被改写
- `/fork` 与 `/new` 的分工：`/new` 清空历史重开，`/fork` 带着当前上下文另开——任何会话都能用（新 id、当前 AGENTS.md 快照、历史原样继承），立即落盘、之后按普通会话增量追加；**原会话文件不动**，可随时 `/load` 回切（分支语义）。归档只读态下它同时解除只读；`-n` 下同样可 fork，只是不落盘

### 会话交接（`/next` 与 `next_session`）

上下文攒到一定规模、或某个阶段目标已完成时，不必把整段历史拖进新会话：让模型用 `next_session`（或自己敲 `/next`）提交一份**交接摘要**（当前进度、必要上下文、下一阶段目标），当前会话就此结束、新会话从摘要起步。

- 交接生效在**回合结束时**（模型先收到 `已请求会话交接`，写完收尾发言才切）：旧会话文件**保持追加语义**——原内容不动，只在末尾追加一行 `[会话已移交至 <新 id>]`；新会话首行仍是当前 system 快照，其第一条消息是 `[会话交接] 上一个会话（<旧 id>）移交的进度摘要：…`，因此 `/load` 回看旧会话时能顺着 id 找到新会话
- 续跑规则：`/next` 无参 = 交接后停在新会话等你输入；`/next <指令>` = 把 `<指令>` 作为新会话的**第一条 user 输入**并立刻跑一轮；模型自调的 `next_session` 用 `continue` 参数控制（缺省 `true` 自动继续执行，`false` 等用户）——命令路径一律忽略该参数，续跑与否只由你敲的命令决定
- 与 `/fork` 的分工：`/fork` 继承**全量历史**（分支，旧会话可回切），`/next` 只继承**摘要**（交接，旧会话终止）；与 `/archive` 无耦合——归档仍是你手动或启动时提示的另一件事
- 摘要上限 128K 字符（兜底防爆，超限报错要求精简）；`-n` 下交接照常但提示未写入；归档只读会话不能 `/next`（先 `/fork`）
- 自动提醒（`handoff_hint_tokens`，仅 yaml，默认 `196000`，`0` 关闭）：会话上下文取「最近一次请求实报 prompt tokens」与「本地估算」的较大值，达到阈值时在**下一轮请求前**自动向模型注入一条交接建议（提示收尾后调 `next_session`，并说明目标马上完成时可先做完当前步骤），屏幕上同时打一行提示说明已注入；**同一会话只提醒一次**，`/new`、`/load`、`/switch`、`/fork` 与交接换会话后重新计。只提醒、不拦请求、不做强制——是否交接由模型判断、由你决定，阈值按所用模型的上下文窗口调整（如 128K 窗口设 `96000`、1M 窗口设 `800000`）；`ask` 单发不参与
- 卷用 `unzip -l/-p/-z` 即可浏览与提取（`unzip -z` 打印注释时可能因本地码页转换显示乱码，不影响数据）
- 只读（`-n`）与归档只读是两回事：`-n` 允许继续对话（只存内存），归档只读则必须 `/fork` 才有落点

### 接管运行中的实例（`tanya attach`）

在另一个终端里接管同一工作区正在运行的实例：接管方成为该会话的后续写者，被接管方执行一个交接点后**自行退出**（退出码 0）。接管的是**会话**（全量历史，不生成摘要），适合在长任务中途换终端、把会话搬到更顺手的环境继续。

```bash
tanya attach --list          # 只列出当前工作区的实例：PID / TTY / 状态 / 标题 · 会话
tanya attach                 # 同工作区唯一实例时直接接管
tanya attach 41234           # 有多个实例时指定 pid（等价 --pid 41234）
tanya attach --force         # 目标正在执行时立即中断并接管（默认等它跑完这一回合）
tanya attach --prune         # 清理本工作区里陈旧实例留下的注册残渣（崩溃/SIGKILL 残留）
```

- 选项写在子命令之后；指定实例可以裸写 pid（`tanya attach 41234`）或写 `--pid 41234`，两者等价、同时给则报错。全局选项仍在前面（`tanya -c cfg attach`）。
- 发现范围只限**当前工作区**（同一目录、同一 `session_mode`）：实例的注册表与 `sessions/` 同源（`local`/`auto` 落 `<cwd>/.tanya/run/`，`global` 落 `$DataDir/workspaces/<id>/run/`），`-n` 不落盘故不注册、不可被接管。
- 默认**等待**目标当前回合结束再交接（等待期会定期显示它的执行时长，`^C` 可取消等待；取消不会改动对方会话）；`--force` 则是立即中断接管。
- 接管方继承会话 id、历史、工作区、模型与思考等级，并接着写**同一个**会话文件；接管后它自己也照常可被再次接管。
- 明确不支持：跨工作区/跨机接管、接管 `tanya ask` 单发进程、接管进行中的流式回合（`--force` 中断后从最后一个完整边界继续）。
- 实例被 SIGKILL/崩溃后会在本工作区留下陈旧注册（`--list` 标「陈旧」）；`--prune` 显式清理，只删**连接探测无响应**的项（活实例一律保留），顺带清掉孤儿 socket 与半截临时文件。模型也可经 `agent_custom` 的 `get attach` / `prune attach` 使用同一能力。

### 启动自动归档

启动自动归档默认开启（`auto_archive_threshold` 默认 64、`auto_archive_keep` 默认 16；写 `auto_archive: false` 关闭）：REPL 启动时若当前工作区活跃会话数达到阈值，会在欢迎屏后询问：

```
当前活跃会话 68 个；将归档 52 个（约 12.3M，保留最近 16 个）。
现在归档？[Y/n]
```

输入 `y`/`yes` **或直接回车**立即归档（`[Y/n]` 即「回车默认同意」；只保留最近 `auto_archive_keep` 个，其余打包成一卷），`n`/`no` 与其它输入显示 `已取消，未归档`（`^D` 无输入同样取消）。这条提示与 `/archive` 无参走的是同一条线路：同样的预览口径（活跃总数、将归档几个、多大体积、保留几个）与同样的确认读法，区别只在触发条件（`auto_archive` + 阈值）。跳过不做记忆，下次启动仍会问，想彻底关掉提示设 `auto_archive: false`。

只走配置文件，没有对应环境变量；仅 REPL 启动会问——`ask` 单发、`-p`、stdout 非终端、无控制终端、`-n`（不落盘）一律不提示（纯文本模式、stdout 非终端与拿不到控制终端都在读提示之前静默返回，不会把提示写进管道、也不会阻塞在 `/dev/tty` 上）。阈值需 `>= 2`，保留数需 `>= 0` 且小于阈值（`0` = 除当前会话外全部归档），越界会在启动时报错。

## AGENTS.md 注入

系统提示 = 内置默认提示（原文在仓库根 `system_prompt.md`，编译期嵌入、改后需重新编译；不可配）+ 全局说明 + 项目说明，后两者来自：

| 层级 | 路径 | 标题 |
|---|---|---|
| 全局 | `~/.config/tanya/AGENTS.md` | `# 全局说明（~/.config/tanya/AGENTS.md）` |
| 工作区 | `<启动目录>/AGENTS.md` | `# 项目说明（AGENTS.md）` |

- 文件不存在或内容为空白则跳过该层；组装在会话开始（`/new`、`/load`、启动）时刻快照，会话进行中不再读取文件
- 内置默认提示词含破坏性操作纪律（`.tanya/` 用途说明、破坏性操作单独一步并检查回显、路径用途不明时先查看再动手），随发行版下发、不可配；改动需重新编译
- 环境段（OS + 超时/输出截断契约；**不含 CWD 与 shell 名**——前者按需 `pwd` 自探，后者由 `run_shell` 工具描述给出）由 `main` 组装，紧随内置提示词之后、两层 AGENTS.md 之前，作为 agent 的初始化基座一次注入；随快照落进会话首行、会话期间不变，模型可据此构造 `run_shell` 命令（工作区路径按需 `pwd` 自探）
- history 全程追加，同一会话内请求前缀逐字节不变，prompt cache（DeepSeek/OpenAI）逐轮命中；该保证只覆盖**同一个二进制**——升级 tanya 后默认提示词或工具描述变化，`/load` 旧会话首轮会 cache miss（会话照常可用、`/fork` 不受影响），属预期行为，不构成限制改动的理由
- 提示符模板内置固定（不可配），占位符：`{cwd}` 短路径 / `{model}` 模型 / `{effort}` 思考等级（未设置渲染为空）/ 用量与命中率按「单次请求」与「本次运行累计」两组提供，**加 `_total` 后缀即累计**：`{usage}` 上下文用量（如 `12.3k`）/ `{cache}` 本次命中量 / `{cache_rate}` 本次命中率（如 `81.67%`）/ `{usage_total}` 累计用量 / `{cache_total}` 累计命中量（如 `1.6k`）/ `{cache_rate_total}` 累计命中率（如 `65.83%`）/ `{usage_summary}` 组合显示（混合口径：前段单次用量、后段累计命中率）——`{usage}` 其后在有累计缓存数据时追加 `{cache_rate_total}`（如 `12.3k 81.67%`），独立占位符无数据均渲染为空；`/stat` 固定显示累计口径，单次请求的命中率另在响应回显行给出

## 工具

工具执行以块状格式显示（stdout 为终端时整块暗灰 `\x1b[90m` 与主输出区分，否则纯文本）：标题行 + 缩进输出行（stderr 行加 `2|` 前缀）+ 亮蓝状态行 `↳ exit 0 · 0.3s · 12 行`（退出码/超时/中断 · 耗时 · 输出行数），默认最多显示 20 行（`tool_output_lines` 可配，1-1000），超出仅保留头 3 行 + 尾 2 行（状态行显示 `共 N 行`）；执行开始即打印标题行（无进行中标记，标题只出现一次，结束时追加正文块与 `↳` 状态行）。

**标题区显示调用参数**：`run_shell` 的标题是**实际 shell 名 + `$`**（取 `shell` 配置解析结果，默认配置显示 `▸ vbash$`，`shell: bash` 时显示 `▸ bash$`，Windows 上为 `▸ pwsh$` / `▸ cmd$`）；命令短到能与标题同行时内联一行（`▸ vbash$ ls -la`）；放不下或原本多行（heredoc、多行脚本、长管道）时转块形态——首行只有标题，其后是显式 `cwd` 行（`  cwd: ~/proj`，不缩写）、`timeout` 行（`  timeout: 90s`，仅显式指定时）与**按显示宽度折行的命令区**（每行 `  $ ` 前缀，与原输出区的 `  ` / `  2| ` 缩进区分），制表符按 4 空格摊平、空行与缩进照原样保留；行数上限 8 行，超出保留头 6 行 + 尾 1 行并提示 `… 省略 N 行（完整命令见 /history）`。

其余工具（`get_env`、`calc`、`agent_custom` 等）同样显示参数：内联形如 `▸ calc expression: (1+2)*3/4`、`▸ agent_custom action: set · key: model · value: gpt-5`，多参数以 ` · ` 连接，放不下或多行时转块形态逐项一行（`  key: value`）；数组值逗号连接（`names: HOME, PATH`）、对象压成紧凑 JSON、参数为空只显示工具名。通用参数的行数上限与省略提示同上，提示文案为 `… 省略 N 行（完整参数见 /history）`。折行只切分不改写内容、不做词级折行，因此参数一定能看全，且任何一行都不超过终端宽度。

TTY 下的状态展示是**追加式**（不重绘、不移动光标，终端被交互命令占用时也不会擦掉对方输出）：LLM 请求等待期间打印 `» 等待响应 0s`，随后**每秒往当前行追加一个点（与行首同色）**，满 10 个点换行并以当时秒数开新行（如 `» 等待响应 10s ..........`，秒数与点之间留一个空格位）；思维链 delta 到达时切换到 `» 思考中`（同色系语义色 `Think`，秒数继续累计，只多开一行）；工具执行期间同样以 `» 执行中 0s` 起行（`interactive: true` 与交互桥接不计时）。行首的秒数在开行时写定，之后不再改写。每轮请求完成打印状态行 `  ↳ TTFT 0.8s · 3.2s · prompt 12.3k · completion 1.2k · 缓存 81.67%`（无 usage 时显示本地估算上下文，字段缺失自动省略）。stdout 非终端、`-p` 与 `-p --verbose` 下状态行与心跳均不输出。打开思维链显示（`show_reasoning` 或 `/reasoning on`）后不再出现 `» 思考中` 相位：思维链本身以 markdown 渲染，夹在 `─── 思考 ───` 与 `─── 思考结束 · 3.2s ───` 之间，正文紧随下分隔符之后。

所有工具免确认执行：

| 工具 | 说明 |
|---|---|
| `run_shell` | shell 执行命令（默认内置 vbash 解释器，关闭 `vbash` 后按平台自动选择）；`cwd` 指定执行目录（默认当前工作区，不存在则快速失败）；`timeout` 默认 60s、`interactive: true` 时 300s，上限 900s；输出截断 30000 字节 |
| `read_image` | 读取本地图像文件交给模型查看（JPEG/PNG/GIF/WebP，单次一张；`path` 支持 `~` 与相对当前工作区，`detail` 缺省用配置，`region` 可只读一块）；格式/大小/缩放与用户附图同口径 |
| `get_time` | 当前时间 |
| `get_env` | 环境变量查询（敏感变量名拒绝） |
| `calc` | 四则运算求值 |
| `next_session` | 交接上下文并开启新会话：`summary` 写进度/关键上下文/下一阶段目标（必填，上限 128K 字符），`continue` 缺省 `true`（交接后自动继续执行）、`false` 则等用户输入，`workspace` 可选（把新会话开到另一工作区：绝对路径/`~`/相对当前工作区；省略或等于当前工作区即不切换）；旧会话结束、原文件只追加一行移交事实行（切换工作区时事实行与交接消息标注目标） |
| `agent_custom` | 按 `key` 读取或修改：可写 `model`、`reasoning_effort`（`set` 需给 `value`）；只读 `models`（可用模型）、`usage`（上下文/缓存）、`stat`（会话统计）、`sessions`（会话列表 + jsonl 路径）、`config_path`（生效配置文件路径，改动需重启生效）、`attach`（本工作区运行实例列表）；`action=prune` 配 `key=attach` 清理陈旧注册残渣。改动对下一次请求生效，仅本次会话有效 |

### 终端与信号行为

默认 shell（vbash）下普通命令不接触真实终端：tanya 自始至终是真实终端的前台作业；外部命令统一交**会话宿主**执行——宿主是自建虚拟 pty 的会话首进程，命令各建进程组、前台命令按需设为该 pty 的前台组，未重定向的 stdin 就接这台虚拟 tty（`tty`/`test -t 0` 为真）。因此需要应答的程序（`sudo`/`ssh`/`gpg`/`read`）**必须显式 `interactive: true`**——漏标时写 `/dev/tty` 的提示进虚拟 tty，不上屏、也不进结果；读 `/dev/tty` 是合法前台读，只是无人喂输入，于是静默挂到工具超时被组杀。配 `shell: bash` 等系统 shell 时保持旧语义：子进程 stdin 接空设备（`/dev/null`），读 `/dev/tty` 通常立即 `EIO`（子进程继承 tanya 的 `SIGTTIN/SIGTTOU=Ignore`），若命令链中的程序把这两个信号恢复默认处置（GNU `timeout` 默认模式即如此），该次读会转成 `SIGTTIN` 停止、静默挂到超时或 `^C` 强杀。

`interactive: true` 把虚拟 tty 经双向泵接到真实终端：命令写 `/dev/tty` 的提示实时上屏、用户按键直达，输出同时也进工具结果；真实 tty 切 raw（ISIG 一并关闭），`^C` 作为按键泵进虚拟 tty、由其行规程投给命令的前台组（`^Z` 在桥接下不挂起子进程）；中间的桥 pty 为哑管道模式（无回显、无行缓冲、无信号、输出直通），回显与行编辑完全由虚拟 tty 承担——`sudo`/`ssh` 关掉的回显端到端生效，密码不上屏。全屏交互程序（`top`/`vim` 类）不在支持范围。Linux 下借不出终端（无控制终端等）时 vbash 退化为不接终端执行（提示只进工具结果、不报错）；macOS 的 pty 泵未实现，同此退化；系统 shell 的 interactive **借不出即报错**（`error: interactive 不支持（无法借出终端）`），不再回退成普通执行。Windows 不走 pty：子进程 stdin 接控制台（`CONIN$`）可直接应答、输出直上屏，运行期 tanya 屏蔽自身 `^C`（`Ctrl+Break` 仍可中断），interactive 时去除 PowerShell 的 `-NonInteractive`（Read-Host 可用）。细节见 `docs/interactive-tty.md`、`docs/terminal-console.md` 与 `docs/terminal-caps.md` §8.6。

信号语义：

- 普通命令执行期间 Ctrl+C 中断**整个回合**并杀子进程组（终端前台始终是 tanya，`^C` 归一为中断事件）；`interactive: true` 借出期则由子进程独占 `^C`（等价在它自己的 pty 里按）
- Ctrl+Z 全面无响应：tanya 自身吞没 `SIGTSTP`，命令间隙与执行期都不会挂起；子进程被显式停住（如脚本内 `kill -STOP $$`）不再被检测，会静默等到超时强杀
- Ctrl+\ 保持 Go 默认行为（全栈转储）


## 开发

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

设计文档见 `docs/design.md`。
