# tanya

极简命令行 AI Agent。Go 编写，单二进制，无 GUI/WebUI/TUI：一个交互式 REPL 加一个单发模式。

给它一个模型端点，它就能在你的终端里干活——执行 shell 命令、读写代码、跑构建和测试、看图片、查环境，多轮对话直到任务完成。会话落盘可恢复，能把进度交接给新会话，也能在另一个终端接管正在跑的那个。

## 特性

- **以 shell 为核心**：模型通过 `run_shell` 执行命令，默认交内置 bash 子集解释器（`vbash`）进程内跑，也可指定系统 shell；需要人应答的程序（`sudo`/`ssh`/`gpg`）用 `interactive: true` 借出真实终端，结束后终端状态自动复原
- **OpenAI 兼容双协议**：`responses`（默认）与 `chat`，SSE 流式输出；思维链随会话保存并回传，多轮工具调用间推理链不断
- **会话可管理**：JSONL 持久化、`/load` 恢复、`/fork` 分支、`/archive` 归档成 zip 卷、`/next` 交接摘要、`tanya attach` 跨终端接管
- **计划模式**：模型可自己进「只调研、只给方案、不动手」的状态（提示符显示 `[plan]`），退出时先向你确认一行，之后才按方案实施；没有任何开关命令，直接用人话指挥——你说「先规划方案」，它会主动进
- **项目上下文**：`AGENTS.md` 全局 + 工作区两层自动注入系统提示，会话级快照便于 prompt cache 命中
- **读图**：模型可用 `read_image` 主动读本地图片，你在输入里用 `@路径` 给它指路
- **终端体验**：流式 markdown 渲染、七套配色主题、实时 token 用量与缓存命中、可选思维链显示、回合结束通知
- **安全默认**：以 root 运行直接拒绝（容器里设 `TANYA_ALLOW_ROOT=1` 放行）；工具免确认执行，破坏性操作靠提示词纪律约束
- **平台**：Linux / Windows 为主，macOS 尽力

## 安装

```bash
go install github.com/LaoQi/tanya@latest
```

从源码构建（需要 Go 1.26+）：

```bash
git clone https://github.com/LaoQi/tanya.git && cd tanya
make build
```

`make build` 经 ldflags 注入版本号与构建时间，欢迎屏与 `-v` 可见；直接 `go build` 时版本为 `dev`。

## 快速开始

配置模型端点（`~/.config/tanya/config.yaml`）：

```yaml
base_url: https://api.deepseek.com/v1
api_key: "sk-..."
model: deepseek-v4-flash
```

然后：

```bash
tanya                        # 进交互 REPL
tanya ask "这段报错什么意思"   # 单发提问，输出后退出
```

`tanya config > ~/.config/tanya/config.yaml` 可落一份带中文注释的完整默认配置。

## 使用

### 运行模式

```bash
tanya                 # 交互 REPL（默认）：多轮对话，流式输出，会话落盘
tanya ask "问题"      # 单发提问后退出（纯文本 + verbose 档，供父代理解析）
tanya init            # 新工作区脚手架：建 .tanya/ 与 AGENTS.md 骨架（幂等，建完即退出）
tanya config          # 把内置默认配置示例写到 stdout（可重定向为配置文件）
tanya attach          # 接管同一工作区里正在运行的实例
tanya help [子命令]   # 命令行完整说明；带 ask/init/config/attach/help 时只解释该子命令
```

### 常用选项

```bash
-c, --config <path>    配置文件路径（默认 ~/.config/tanya/config.yaml）
-C, --workspace <dir>  工作区目录（默认当前目录）
--session-mode <mode>  会话存储模式 auto/local/global（默认 auto）
--model <name>         本次运行使用的模型（不写配置文件）
-n, --no-save          只读会话：可载入历史，不写入会话文件
-p, --plain            纯文本输出：stdout 只留答案与命令反馈（供父代理解析）
--verbose              与 --plain 同用：恢复工具块与状态行的纯文本形态
-r, --resume           恢复当前工作区最近使用的会话（按修改时间）
-v, --version          显示版本号
-h, --help             用法（精简一屏）
```

`tanya help` 是同一份说明的完整版（带默认值与各子命令细节），`-h` 只求认得出来。

- `-r` 按**修改时间**挑最近活动的会话；该会话正在同一工作区的另一实例里跑时，直接接管那个实例。
- `-C` 在 Linux 交互 REPL 下会注入进程 argv，`ps` 里能看到可直接复跑的命令行。
- 输出档位：`-p` 无颜色、无状态行、无工具块，stdout 只留答案与命令反馈；`-p --verbose` 恢复工具块与状态行的纯文本形态（仍无颜色与光标控制）；`ask` 默认就是 verbose 纯文本档（颜色仍按终端能力保留）。REPL 默认档不受影响。

### 会话与工作区

会话按**工作区**（启动目录）划分，`/load` 只列当前工作区的会话：

| `session_mode` | 会话落点 |
|---|---|
| `auto`（默认） | 当前目录有 `.tanya/` 就用 `<cwd>/.tanya/sessions/`，否则用全局 |
| `local` | `<启动目录>/.tanya/sessions/` |
| `global` | `<data_dir>/workspaces/<workspace-id>/sessions/`（`data_dir` 默认 `~/.local/share/tanya`） |

`tanya init` 在空白目录建出 `.tanya/` 后，`auto` 模式即落到本地工作区。

## 配置

全部可配项与注释见 `tanya config` 的输出（等同仓库里的 `config.example.yaml`）。常用项：

| 配置项 | 默认 | 说明 |
|---|---|---|
| `base_url` | `https://api.openai.com/v1` | API 地址 |
| `api_key` | 空 | 密钥，建议用 env 注入 |
| `model` | `deepseek-v4-flash` | 模型名 |
| `temperature` | `0.7` | 采样温度；设了 `reasoning_effort` 后不再发送 |
| `api_protocol` | `responses` | `responses` / `chat` |
| `reasoning_effort` | 空 | `minimal`/`low`/`medium`/`high`/`max`，留空不发送 |
| `shell` | `vbash` | `run_shell` 用的 shell：`vbash` 或 `bash`/`zsh`/绝对路径；留空按平台探测 |
| `theme` | `nord` | 配色主题 `default`/`minimal`/`solar`/`vivid`/`nord`/`gruv`/`dusk`；`colors: auto/on/off` 控着色 |
| `session_mode` | `auto` | 见上表 |
| `data_dir` | `~/.local/share/tanya` | global 模式的数据根 |
| `tool_output_lines` | `20` | 工具输出显示行数（1–1000） |
| `max_retries` | `2` | 请求失败自动重试次数（`0` 关闭） |
| `log_file` | `~/.local/state/tanya/tanya.log` | 诊断日志（warning/错误 + panic 栈），`off` 关闭 |
| `show_reasoning` | `false` | 思维链随对话显示 |
| `bell` / `notify_osc` / `notify_cmd` | 关 | 回合结束与等待输入时的终端通知，三者可同开 |
| `handoff_hint_tokens` | `196000` | 上下文达到该值时提醒交接，`0` 关闭 |
| `auto_archive` / `_threshold` / `_keep` | 开 / `64` / `16` | 启动时活跃会话过多则询问归档 |
| `image_detail` / `image_max_bytes` / `image_resize` | `low` / 10 MiB / `true` | 读图档位、单文件上限、本地预缩放 |

**环境变量**（优先级高于配置文件）：`TANYA_BASE_URL` `TANYA_API_KEY` `TANYA_MODEL` `TANYA_TEMPERATURE` `TANYA_REASONING_EFFORT` `TANYA_IMAGE_DETAIL` `TANYA_API_PROTOCOL` `TANYA_MAX_RETRIES` `TANYA_DATA_DIR` `TANYA_SESSION_MODE` `TANYA_THEME` `TANYA_USER_AGENT` `TANYA_SHELL` `TANYA_TOOL_OUTPUT_LINES`；另有 `TANYA_COLOR=1/0` 强制开关颜色、`TANYA_ALLOW_ROOT=1` 放行 root。

几点说明：

- `api_protocol`：端点路径为 `/responses` 时用默认值；只提供 `/chat/completions` 的端点（Ollama、vLLM 等）遇 404 时改为 `chat`。
- `shell`：`vbash` 只是 `shell` 的一个取值，没有独立开关。走内置解释器时命令按 bash 写法书写，不支持的构造（`case`、`[[ ]]`、`(( ))`、数组等）直接报错、不回落系统 shell（完整边界见 battlelab 仓库的 `docs/vbash-capability.md`）；`interactive: true` 的命令不受影响，仍借终端直跑。
- `max_retries`：网络错误、`408`/`425`/`429`/`5xx` 与「尚未输出任何内容时的流中断」会重试；一旦已有内容上屏就不再重试。
- `log_file`：纯追加、不轮转、不限制大小，需要清理时自行删除或截断。

## REPL

输入按前缀分发：

| 输入 | 行为 |
|---|---|
| `内容` / `:内容`（全角 `：` 亦可） | 与 AI 对话 |
| `/命令` | 斜杠命令，未命中的 `/` 开头输入按对话内容处理 |
| `exit` / `quit` / Ctrl-D | 退出（打印会话 id、时长、用量与落盘路径） |

斜杠命令：

| 命令 | 说明 |
|---|---|
| `/help` | 显示帮助 |
| `/new` | 开启新会话（当前会话自动保存） |
| `/load [id]` | 无参打开会话选择菜单，带 id 直接载入 |
| `/fork` | 以当前上下文另开新会话（继承全量历史，原会话保留可回切） |
| `/next [指令]` | 交接摘要并开启新会话；带指令时立即在新会话执行 |
| `/switch <dir>` | 切换工作区（放弃当前会话，重读 AGENTS.md） |
| `/archive [n\|时长]` | 归档历史会话（仅交互终端；先出预览，`y` 或回车才落卷） |
| `/stat` | 会话统计（工作区、token 用量、缓存） |
| `/history [n\|all]` | 查看历史消息 |
| `/export <路径>` | 把内存中的完整历史导出成同构 jsonl（会话文件丢了时抢救用） |
| `/model [name]` | 查看/切换模型 |
| `/think [level]` | 查看/设置思考等级（`off` 关闭） |
| `/reasoning [on\|off]` | 思维链显示开关（流式输出期间可按 `Ctrl+O` 即时开关） |
| `/theme [name]` | 查看/切换配色主题 |
| `/exit` | 退出（`/quit`、`exit`、`quit` 同） |

### `@` 引用文件

对话行里写 `@路径` 即可把文件指给模型：`@shot.png 这张图里有什么？`、`@src/main.go 解释这段`。路径含空格直接写（`@my shot.png`），输入 `@` 后可按 Tab 逐级补全。

tanya 本身不读内容也不上传图片：`@` 只是把路径告诉模型，读什么、怎么读由它决定（图片交给 `read_image`），所以会话不会因此变大。路径不存在时静默按普通文本处理。

## 会话管理

- **恢复与分支**：`-r` 或 `/load` 回到旧会话；`/fork` 带着当前上下文另开新会话，原会话保持不动，可随时 `/load` 回切。
- **归档**：`/archive` 把旧会话打包成 zip 卷（`<workspace>/archive/archive-<时间戳>.zip`，卷内是原始 jsonl 逐字节），活动区清出来。归档会话在 `/load` 菜单里带 `[归档]` 标记，载入只读，要继续先 `/fork`。无参保留 `auto_archive_keep` 个；`/archive 20` 指定保留数量（`0` = 除当前外全部）；`/archive 7d` 按未活动时长。
- **启动自动归档**：默认开启，活跃会话数达到 `auto_archive_threshold` 时在欢迎屏后询问，回车即归档。
- **交接**：`/next`（或模型自己调 `next_session`）把进度、关键上下文与下一步目标写成摘要移交新会话——旧会话在末尾追加一行移交记录后结束，新会话从摘要起步。与 `/fork` 的区别：fork 继承全量历史，交接只继承摘要。

### 接管运行中的实例

```bash
tanya attach --list      # 列出当前工作区的实例：PID / TTY / 状态 / 标题 · 会话
tanya attach             # 唯一实例时直接接管
tanya attach 41234       # 多个实例时指定 pid（等价 --pid 41234）
tanya attach --force     # 目标正在执行时立即中断并接管（默认等它到下一个请求间隙，不等整回合）
tanya attach --clear     # 清理崩溃/SIGKILL 留下的陈旧注册
```

接管的是**会话**：接管方继承会话 id、历史、工作区、模型与思考等级，接着写同一个会话文件；被接管方平滑退出（退出码 0）。发现范围只限当前工作区；`-n` 不落盘故不可被接管。目标忙碌时默认等**回合内的下一个请求间隙**（上一轮工具结果已落盘、下一轮请求未发出），不等整回合跑完；若恰在回合中途接手，接管方先把该回合跑完再进提示符。细节见 [docs/attach.md](docs/attach.md)。

## AGENTS.md 注入

系统提示 = 内置默认提示（编译期嵌入）+ 全局说明 + 项目说明：

| 层级 | 路径 |
|---|---|
| 全局 | `~/.config/tanya/AGENTS.md` |
| 工作区 | `<启动目录>/AGENTS.md` |

- 文件不存在或内容空白则跳过该层；在会话开始（`/new`、`/load`、启动）时快照，会话中进行改动不影响本次会话。
- `tanya init` 会为新目录建 `AGENTS.md` 骨架与 `.tanya/.gitignore`（终端里问一句，回车即同意；非交互直接建），建完即退出；再运行 `tanya` 即可开工，可让 AI 读完目录补全。

## 工具

所有工具免确认执行：

| 工具 | 说明 |
|---|---|
| `run_shell` | 执行 shell 命令。`cwd` 指定执行目录（默认当前工作区），`timeout` 默认 60s（`interactive` 时 300s，上限 900s），输出超 30000 字节截断 |
| `read_image` | 读取本地图片交给模型查看（JPEG/PNG/GIF/WebP，单次一张；`region` 可只读局部） |
| `get_time` | 当前时间 |
| `get_env` | 环境变量查询（疑似敏感变量拒绝） |
| `calc` | 四则运算求值 |
| `next_session` | 交接上下文并开启新会话（`summary` 必填，`continue` 缺省自动继续，`workspace` 可把新会话开到另一个项目目录） |
| `agent_custom` | 运行时自调：读写 `model`/`reasoning_effort`/`plan`，只读 `models`/`usage`/`stat`/`sessions`/`config_path`/`attach`（改动仅本次会话有效；`plan` 退出需用户确认） |

**`interactive: true` 是硬要求**：需要人应答的程序（`sudo`/`ssh`/`gpg`/`read`）必须显式标记，否则命令拿不到终端、会静默挂到超时。全屏交互程序（`vim`/`top` 类）不在支持范围。

## 终端与信号

- 默认（`shell: vbash`）tanya 始终是终端前台，前台命令在自建虚拟 pty 里执行；`interactive: true` 时把它双向桥到真实终端，命令的提示与输出实时上屏（Linux 起 stdout/stderr 也上屏，显示尽力而为、工具结果仍完整捕获）、按键直达，密码不上屏。`&` 起的后台命令不经虚拟 pty，从 tanya 直接启动并走独立进程组，默认 stdin 为空，可跨轮存活（进程退出时由围栏收割）。
- 配系统 shell（`bash`/`zsh` 等）时普通命令的 stdin 是空设备（`/dev/null`），需要应答仍须 `interactive: true`；借不出终端时报错而不降级执行。
- 普通命令执行期间 `^C` 中断整个回合并杀子进程组；`interactive` 借出期 `^C` 交给子进程。`^Z` 一律无响应，`Ctrl+\` 保持 Go 默认行为（全栈转储）。
- 显示能力取决于 stdout 是否终端、输入能力取决于 stdin 是否终端，互不连带；stdout 非终端时自动降级（去颜色、去动画、旁路 markdown）。

## 文档与开发

| 文档 | 内容 |
|---|---|
| [docs/design.md](docs/design.md) | 核心设计与各模块行为细节（权威） |
| [docs/attach.md](docs/attach.md) | 接管运行实例 |
| [docs/plan-mode.md](docs/plan-mode.md) | plan 模式（只给方案不动手，退出需确认） |
| [docs/multimodal.md](docs/multimodal.md) | 读图与 `@` 引用 |
| [docs/interactive-tty.md](docs/interactive-tty.md) | 交互命令与终端借出 |
| [docs/terminal-caps.md](docs/terminal-caps.md) | 平台与终端能力降级矩阵 |
| [config.example.yaml](config.example.yaml) | 全量配置项与中文注释 |
| [CHANGELOG.md](CHANGELOG.md) | 变更记录 |

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
make build     # 注入版本号，产出 ./tanya
```
