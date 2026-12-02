package texts

const UsageHead = `用法: tanya [模式] [选项]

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
`

const HelpHead = `用法: tanya help <子命令>

子命令:
  ask     单发提问后退出
  init    初始化工作区
  config  输出默认配置
  attach  接管运行中的实例
  options 全部命令行选项
  help    本命令
`

const HelpOptionsHead = "选项:\n"

const (
	MsgHelpUnknownFmt = "未知子命令 %q（可用: ask init config attach options help）\n"
)

const helpPageAsk = `tanya ask "问题"

单发提问：跑一轮就退出，不进 REPL。
输出固定 plain + verbose：无状态行与心跳、无光标控制，工具块与状态行是纯文本追加；颜色随终端能力保留。
给脚本与父代理解析用。会话照常落盘（-n/--no-save 时不写），失败以非 0 退出。
`

const helpPageInit = `tanya init

在当前目录建脚手架，幂等、不覆盖既有文件：
  .tanya/sessions/   会话与历史
  .tanya/README      目录用途说明
  .tanya/.gitignore  内容 *（终端里问一次，答 n 则跳过）
  AGENTS.md          项目说明骨架
建完即退出，不进 REPL。session_mode 为 global 时会话落全局目录，.tanya/ 标记照建。
`

const helpPageConfig = `tanya config

把内置的默认配置示例原样写到 stdout（与仓库 config.example.yaml 一致）。
重定向即得一份带注释的可用配置：tanya config > ~/.config/tanya/config.yaml
不读现有配置、不写文件。
`

const helpPageAttach = `tanya attach [N|--pid N] [--list] [--force] [--prune]

接管本工作区运行中的实例：对方平滑退出，本进程续写同一会话文件。
  N / --pid N  指定实例；不给则列出后选
  --list       只列出，不接管
  --force      立即中断目标回合后接管
  --prune      清理探测无响应的陈旧注册
接管需要落盘：不能与 -n/--no-save 同用。
`

const helpPageHelp = `tanya help [子命令]

不带参数列出可用子命令；带子命令名只解释该子命令。
子命令: ask init config attach options help
`

var helpPages = map[string]string{
	"ask":    helpPageAsk,
	"init":   helpPageInit,
	"config": helpPageConfig,
	"attach": helpPageAttach,
	"help":   helpPageHelp,
}

func HelpPage(name string) (string, bool) {
	page, ok := helpPages[name]
	return page, ok
}
