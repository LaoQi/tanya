package texts

const (
	MsgErrLineFmt   = "错误: %v"
	MsgRootRefused  = "拒绝以 root 身份运行（如确需，设 TANYA_ALLOW_ROOT=1）"
	MsgAskUsage     = "用法: tanya ask \"问题\"\n"
	MsgNoSessions   = "(无历史会话)\n"
	MsgNoHistoryMsg = "(当前会话无消息)\n"

	MsgExportUsage       = "用法: /export <路径>（把内存中的完整历史写成同构 jsonl；相对路径落在工作区）\n"
	MsgExportTooManyArgs = "参数过多：/export 只接受一个目标路径\n"
	MsgExportDone        = "已导出 %d 条消息 → %s\n"
	MsgCancelled         = "已取消\n"

	MsgDialogueEmpty = "用法: 直接输入内容与 AI 对话（: 前缀亦可）\n"

	MsgRetryNoticeFmt = "%s 后重试（第 %d/%d 次）"
	// MsgRetryLogFmt 是重试提示的落盘形态（诊断日志一行一条，多行错误由 diag.OneLine 转义）
	MsgRetryLogFmt = "请求重试 %d/%d（%s 后）: %s"
)

const (
	MsgInitHead       = "初始化工作区 %s\n"
	MsgInitAskIgnore  = "是否为 .tanya/ 建立忽略文件（内容 *，避免会话入库）？[Y/n] "
	MsgInitTagNew     = "新建"
	MsgInitTagOld     = "已有"
	MsgInitTagSkip    = "跳过"
	MsgInitEntryFmt   = "  %s  %s\n"
	MsgInitSkipFmt    = "  %s  %s  %s\n"
	MsgInitSessionFmt = "  会话目录 %s\n"
	MsgInitUsage      = "用法: tanya init\n"
	MsgConfigUsage    = "用法: tanya config\n"

	MsgInitFailFmt      = "初始化失败 %s: %w"
	MsgInitNotDir       = "已存在但不是目录"
	MsgInitNotFile      = "已存在但不是普通文件"
	MsgInitSkipDeclined = "如需：echo '*' > .tanya/.gitignore"
	MsgInitNoLocalDir   = "初始化需要本地会话目录名（Config.LocalDir 为空）"
)

const (
	NotifyTitle        = "tanya"
	MsgNotifyDoneFmt   = "回合结束 · %s"
	MsgNotifyFailedFmt = "回合失败 · %s"
	MsgNotifyInputFmt  = "%s 等待输入"
)

const (
	MsgInterruptKept = "已中断，本回合已完成步骤已保留，继续输入可续接\n"
	MsgInterruptBare = "已中断\n"
)

const (
	MsgNewSession  = "已开启新会话\n"
	MsgLoadedSess  = "已载入会话 %s\n"
	MsgCurModel    = "当前模型: %s\n"
	MsgModelsFail  = "获取可用模型失败: %v\n"
	MsgModelsEmpty = "(接口未返回可用模型)\n"
	MsgModelsHead  = "可用模型:\n"
	MsgMarkCurrent = "* "
	MsgMarkPlain   = "  "

	MsgCurReasoning    = "思维链显示: %s\n"
	MsgReasoningOn     = "思维链显示已开启\n"
	MsgReasoningHidden = "思维链显示已开启（当前输出档不显示思维链）\n"
	MsgReasoningOff    = "思维链显示已关闭\n"
	MsgReasoningBad    = "无效参数 %q（可用: on / off）"
	MsgReasoningOnTag  = "开"
	MsgReasoningOffTag = "关"
	MsgReasonOnNext    = "思维链显示已开启（下一段生效）\n"
	MsgReasonHead      = "思考"
	MsgReasonTail      = "思考结束"
	MsgReasonDurFmt    = " · %s"

	ReasonRuleLeft  = "─── "
	ReasonRuleRight = " ───"

	MsgThinkUnset = "思考等级: 未设置\n"
	MsgCurEffort  = "思考等级: %s\n"
	MsgEffortSet  = "思考等级已设为 %s\n"
	MsgEffortOff  = "思考等级已关闭\n"

	MsgCurTheme  = "当前主题: %s\n"
	MsgThemeHead = "可用主题:\n"
	MsgThemeSet  = "主题已切换为 %s（%s）\n"
	MsgThemeBad  = "无效主题 %q（可用: %s）"
)

const (
	MsgArchiveDone          = "已归档 %d 个会话 → %s（%s → %s）\n"
	MsgArchivePreview       = "当前活跃会话 %d 个；将归档 %d 个（约 %s%s）。\n"
	MsgArchiveKeepTail      = "，保留最近 %d 个"
	MsgArchiveNone          = "没有符合条件的会话\n"
	MsgArchiveNoneKeep      = "没有需要归档的会话（活跃会话数未超过保留数）\n"
	MsgArchiveNoneWindow    = "没有早于 %s 未活动的会话\n"
	MsgArchiveConfirm       = "现在归档？[Y/n] "
	MsgArchiveCancel        = "已取消，未归档\n"
	MsgArchiveOnlyTTY       = "归档仅在交互终端下可用（当前为非交互或纯文本模式）\n"
	MsgArchiveSkipFmt       = "  跳过 %s（%s）\n"
	MsgArchiveFailFmt       = "  失败 %s（%v）\n"
	MsgArchiveBadArg        = "无效的归档参数 %q（保留数量如 20、0，或时长如 7d、12h）"
	MsgForkDone             = "已 fork 为新会话 %s（继承 %d 条历史）\n"
	MsgHandoffBlockFmt      = "已移交新会话 %s（交接 %d 行）\n"
	MsgHandoffWsFmt         = "工作区已切换: %s → %s\n"
	MsgHandoffFailedFmt     = "工作区切换失败（%s），本次交接未成立；当前会话继续（工作区仍为 %s）"
	MsgHandoffNone          = "未生成交接摘要，本回合按普通对话处理\n"
	MsgHandoffReadOnlyFmt   = "当前为归档只读会话（%s）；交接请先用 /fork 开新会话\n"
	MsgHandoffHintNoticeFmt = "系统提示：本会话上下文约 %s tokens（提醒阈值 %s）。建议在本阶段收尾后调用 next_session 交接进度（summary 写清已完成内容、关键结论与下一步）；若目标马上就能完成，可先把当前步骤做完再交接。"
	MsgHandoffHintFmt       = "上下文约 %s tokens 达提醒阈值 %s，已向模型注入交接建议\n"
	MsgHandoffHintFailedFmt = "注入交接建议失败: %v\n"
	MsgSwitchDone           = "已切换工作区：%s → %s\n"
	MsgSwitchDir            = "新会话目录: %s\n"
	MsgSwitchUsage          = "用法: /switch <目录>（当前工作区: %s）\n"
	MsgForkNoSave           = "（不落盘模式，未写入）\n"
	MsgLoadArchived         = "已载入会话 %s（归档只读，继续对话请 /fork）\n"
	MsgArchiveReadOnlyFmt   = "当前为归档只读会话（%s）；继续对话请 /fork 开新会话\n"
	SessArchMark            = "[归档] "
)

const (
	MsgInvalidIndex     = "序号无效（1-%d、-1~-%d、0 或 all）\n"
	MsgTotalMsgs        = "共 %d 条消息\n"
	MsgTotalMsgsTailFmt = "共 %d 条消息（仅显示最近 %d 条）\n"
	MsgCallLabel        = "[调用 %s]"
	MsgLegacyHint       = "提示: 旧版本会话已冻结历史环境信息；建议 /new 开启新会话\n"
)

const (
	PickTitle        = "选择会话（%d/%d，↑/↓ 移动，Enter 确认，q 取消）:"
	PickNumTitle     = "输入序号选择会话（回车取消）:\n"
	PickNumPrompt    = "序号: "
	SessRow          = "%s%s  %s  %3d条  %s"
	PickCompleteItem = "/load %s  %s  %3d条  %s"
)

const (
	TurnSepTimeFmt = "──── %s"
	TurnSepDurFmt  = " · 回合 %s"
)

const (
	MsgStatWorkspace      = "工作区: %s"
	MsgStatSession        = "会话文件: %s"
	MsgStatSessionArchive = "会话文件: 归档只读 %s（未写入）"
	MsgStatMessages       = "消息: %d 条"
	MsgStatTotals         = "总用量: %s"
	MsgStatTotalsFmt      = "%s（%s）"
	MsgStatContext        = "上下文: %s"
	MsgStatContextAPI     = "%s（API 实报）"
	MsgStatContextEst     = "~%s（本地估算）"
	MsgStatCache          = "缓存: %s"
	MsgStatHitRate        = "命中率: %s"
	MsgStatNoUsage        = "无（未收到 API usage）"
	MsgStatNoCache        = "无数据"
)

const (
	MsgLinesTotal = "共 %d 行"
	MsgCachePct   = "缓存 %s"
	MsgCtxTokens  = "上下文 ~%s"

	MsgUsagePairFmt = "%s/+%s"  // prompt/+completion：斜杠分隔，`+` 标出本次新增输出
	MsgTpsFmt       = "%.1ft/s" // 单次请求的输出速度（completion tokens / 首字之后的窗口）

	MsgInteractiveHint   = "  ⏎ 等待终端输入，请在下方直接应答\n"
	MsgToolCmdOmittedFmt = "… 省略 %d 行（完整命令见 /history）"
	MsgToolTimeoutSecFmt = "%ds"

	MsgToolLinesFmt      = "%d 行"
	MsgToolExitFmt       = "exit %d"
	MsgToolErrFmt        = "错误: %s"
	MsgToolInterrupted   = "已中断"
	MsgToolNotStarted    = "未执行"
	MsgToolTimedOut      = "执行超时"
	MsgToolTruncBytesFmt = "…中间省略 %d 字节…"
	MsgArgsOmittedFmt    = "… 省略 %d 行（完整参数见 /history）"
	MsgArgPairFmt        = "%s: %s"
)

const (
	MsgRefItemFmt = "%s %s"
	MsgRefListFmt = "[引用 %s]"
	MsgRefSep     = ", "

	MsgImageItemFmt = "%s %s"
	MsgImageListFmt = "[图 %s]"
	MsgImageSep     = ", "
	MsgBadTheme     = "无效主题 %q（可用: %s）"
)

const (
	MsgStatusWaiting  = "» 等待响应"
	MsgStatusThinking = "» 思考中"
	MsgStatusRunning  = "» 执行中"
)

const (
	MsgFarewellSessionFmt = "会话 %s · 时长 %s · 消息 %d 条"
	MsgFarewellTimeFmt    = "时长 %s · 消息 %d 条"
	MsgFarewellUsageFmt   = "用量 %s"
	MsgFarewellCacheTail  = "· 缓存 %s"
	MsgFarewellFileFmt    = "会话文件 %s"
	MsgFarewellNoFile     = "会话文件 未写入（不落盘模式）"
)

// plan 模式：文案既进 history（模型可见、跨进程状态推导的依据），也上屏（提示符标记与确认提示）。
const (
	MsgPlanMark = "[plan] "

	MsgPlanKeyDesc    = "plan：取值 on/off。开启后只调研与给方案，不做任何改动；实现路径未确认时开启，用户要求实施后才关闭（关闭需用户确认）。"
	MsgPlanGetOn      = "plan：开启（只调研与给方案）"
	MsgPlanGetOff     = "plan：关闭"
	MsgPlanOnDone     = "plan 模式已开启：只调研与给方案，不做改动。"
	MsgPlanOffDone    = "plan 模式已关闭：可以按已确认的方案实施。"
	MsgPlanAlreadyOn  = "plan 模式已是开启。"
	MsgPlanAlreadyOff = "plan 模式已是关闭。"
	MsgPlanBadValue   = "plan 只接受 on/off"

	MsgPlanDeclined      = "未关闭：用户取消了确认。"
	MsgPlanAskOnce       = "未关闭：本回合已询问过用户，不再重复询问。"
	MsgPlanNoConfirm     = "未关闭：当前会话无法向用户确认。"
	MsgPlanConfirmBadFmt = "未关闭：终端读不到确认（%v）。"
	MsgPlanInterrupted   = "未关闭：用户中断了确认。"

	MsgPlanConfirmPrompt = "[plan] 退出 plan 模式并开始实施？(y/N) > "

	MsgPlanNoticeOnPrefix  = "系统提示：已进入 plan 模式"
	MsgPlanNoticeOffPrefix = "系统提示：已退出 plan 模式"
	MsgPlanNoticeOn        = MsgPlanNoticeOnPrefix + "——只调研与给方案，不改动任何东西（写文件、改配置、提交、删除都先不做）。方案写清改动点与文件、验证方式、风险与待确认项。用户要求实施后用 agent_custom set plan=off 关闭（需用户确认）。"
	MsgPlanNoticeOff       = MsgPlanNoticeOffPrefix + "，可以按已确认的方案实施。"
	MsgPlanNoticeRemind    = "系统提示：plan 模式仍在——只调研、只给方案，不改动。"
	MsgPlanNoticeFailFmt   = "（提示行未写入会话文件：%v）"

	// MsgPlanSystemLine 在 plan 键可用时追加进系统提示：只写开启判据，plan 的语义见 agent_custom 参数描述。
	MsgPlanSystemLine = "用户决定先规划方案时，主动打开 plan 模式。"
)

const HelpText = `斜杠命令：
  /help               显示帮助
  /new                开启新会话（当前会话自动保存）
  /load [id]          无参打开会话选择菜单，带 id 直接载入
  /archive [n|<时长>] 归档历史会话（先出报告再确认；无参 = 保留 auto_archive_keep 个，纯数字 = 保留 n 个（0 = 全部），7d/12h = 按未活动时长）
  /fork               以当前上下文另开新会话（继承历史，原会话保留）
  /next [指令]        交接上下文并开启新会话（无参先让 AI 总结，交接后等待输入）
  /switch <dir>       切换工作区（先收尾旧会话，重读 AGENTS.md）
  /stat               会话统计（工作区/用量/缓存）
  /history [n|all]    无参截断列表；n 全文查看单条（0 = 最后一条，-n = 最近 n 条全文），all 全量显示
  /export <路径>      把内存中的完整历史写成同构 jsonl（抢救会话文件丢失时用）
  /model [name]       显示或切换模型
  /think [level]      显示或设置思考等级（minimal/low/medium/high/max/off）
  /reasoning [on|off] 显示或切换思维链回传
  /theme [name]       显示或切换内置主题
提示符的 [plan] 表示 plan 模式（需要规划时 AI 自行开启，说「开始实施」后它会请你确认关闭）
直接输入内容即可与 AI 对话
`

const welcomLogo = `
██████ ▄████▄ ███  ██ ██  ██ ▄████▄ 
  ██   ██▄▄██ ██ ▀▄██  ▀██▀  ██▄▄██ 
  ██   ██  ██ ██   ██   ██   ██  ██ 
`

const MsgNoSaveWarn = "不落盘模式：本次会话不写入会话文件"

const (
	MsgAttachHandedOver     = "已交由另一进程接管本次会话，本进程退出\n"
	MsgAttachCanceled       = "接管请求已取消\n"
	MsgAttachTakeoverFailed = "接管未成立（对端未确认），本进程继续运行\n"
	MsgAttachDisabled       = "attach: 运行实例注册失败，本进程不可被接管\n"
	MsgAttachTakenOverFmt   = "已接管会话 %s（来自另一进程 · %s）\n"
	MsgAttachSeamFmt        = "本回合已在请求间隙移交（已跑完 %d 轮，回合未完成）\n"
	MsgAttachResume         = "接管于回合中途，继续执行未完成的回合…\n"
	MsgAttachWaiting        = "目标正在执行中，等待请求间隙…（^C 取消等待）\n"
	MsgAttachWaitingFmt     = "目标仍在执行中（已 %s）…\n"
)

const (
	FlagConfig    = "配置文件"
	FlagWorkspace = "工作区目录"

	MsgBadWorkspaceDirFmt = "无效工作区 %q: %v"
	FlagMode              = "会话存储模式"
	FlagModel             = "模型"
	FlagNoSave            = "不写会话文件"
	FlagPlain             = "纯文本输出"
	FlagVerbose           = "需与 --plain 同用"

	FlagConfigLong    = "配置文件路径（默认 ~/.config/tanya/config.yaml）"
	FlagWorkspaceLong = "工作区目录（默认当前目录；启动时注入到 argv，ps 里可直接复制复跑）"
	FlagModeLong      = "会话存储 local/global/auto（默认 auto）"
	FlagModelLong     = "本次运行使用的模型（默认取配置 model / TANYA_MODEL）"
	FlagNoSaveLong    = "会话只读：不写入会话文件（历史会话仍可列出与载入）"
	FlagPlainLong     = "纯文本输出：无颜色/动画与工具块，stdout 只留答案与命令反馈"
	FlagVerboseLong   = "与 --plain 同用：恢复工具块与状态行的纯文本形态"

	MsgVerboseRequiresPlain = "--verbose 需与 --plain 同用"
	FlagVersion             = "显示版本号"
	FlagVersionLong         = "显示版本号并退出"
	FlagResume              = "恢复最近的会话"
	FlagResumeLong          = "恢复本工作区最近的会话（按 mtime）；被别的实例占用则直接接管，无则开新会话"
	FlagResumeMode          = "-r/--resume 只适用于交互 REPL（不能与 ask/init/config/attach/help 同用）"
	FlagResumeNoSaveFmt     = "-r/--resume 命中的会话 %s 正在另一实例中运行，接管需要落盘：不能与 -n/--no-save 同用"
	FlagResumeManyFmt       = "-r/--resume 命中的会话 %s 被 %d 个实例同时持有，请用 tanya attach --pid 指定"
	FlagResumeGoneFmt       = "实例已退出，直接载入会话 %s"

	MsgAttachUsage         = "用法: tanya attach [N] [--pid N] [--force] [--list] [--prune]\n"
	MsgAttachBadPID        = "无效 pid %q"
	MsgAttachBadArg        = "未知参数 %q（用法: tanya attach [N] [--pid N] [--force] [--list] [--prune]）"
	MsgAttachDupPID        = "重复指定 pid %q（只能给一个）"
	MsgAttachPruneConflict = "--prune 与其他选项互斥（用法: tanya attach --prune）"
)

const (
	MsgAttachNone         = "当前工作区没有正在运行的实例（tanya attach --list 可查看）"
	MsgAttachListHead     = "当前工作区的运行实例（%s）:\n"
	MsgAttachListNone     = "（无）\n"
	MsgAttachListStale    = "陈旧"
	MsgAttachNoPIDFmt     = "没有 pid %d 的运行实例"
	MsgAttachStaleFmt     = "pid %d 的实例已退出（陈旧记录）"
	MsgAttachManyFmt      = "当前工作区有 %d 个运行实例，请用 --pid 指定；也可先 tanya attach --list 查看"
	MsgAttachRefusedFmt   = "目标拒绝接管（%s）"
	MsgAttachProtocolFmt  = "目标使用 %s 协议，本进程为 %s，无法接管"
	MsgAttachNoSessionFmt = "目标没有可接管的会话"
	MsgAttachNoSave       = "接管需要落盘：不能与 -n/--no-save 同用"
	MsgAttachHeader       = "   PID  TTY      状态          标题 / 会话\n"
	MsgAttachPruneHead    = "当前工作区的陈旧注册（%s）:\n"
	MsgAttachPruneNone    = "（无陈旧记录）\n"
	MsgAttachPruneRowFmt  = "  清理 %5d  %s  %s\n"
	MsgAttachPruneKeptFmt = "  保留 %5d  %s  %s\n"
	MsgAttachPruneTailFmt = "清理 %d 项；保留 %d 项（探测有响应的一律不动）\n"
	MsgAttachPruneNoSave  = "本进程不落盘（-n），不参与 attach 发现域"
	MsgAttachRowFmt       = "  %5d  %-7s  %-12s  %s\n"
)
