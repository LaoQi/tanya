package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

// WorkspaceFlag / WorkspaceLongFlag 是携带工作区目录的选项名（-C / --workspace）。
const (
	WorkspaceFlag     = "C"
	WorkspaceLongFlag = "workspace"
)

type Flags struct {
	ShowVersion *bool
	Workspace   *string
	ConfigPath  *string
	SessionMode *string
	Model       *string
	NoSave      *bool
	Plain       *bool
	Verbose     *bool
	Resume      *bool
}

// RegisterFlags 登记全部命令行选项（main 与用法测试共用同一份定义）。
func RegisterFlags(fs *flag.FlagSet) *Flags {
	f := &Flags{}
	f.ShowVersion = fs.Bool("v", false, texts.FlagVersion)
	fs.BoolVar(f.ShowVersion, "version", false, texts.FlagVersion)
	f.Workspace = fs.String(WorkspaceFlag, "", texts.FlagWorkspace)
	fs.StringVar(f.Workspace, WorkspaceLongFlag, "", texts.FlagWorkspace)
	f.ConfigPath = fs.String("c", "", texts.FlagConfig)
	fs.StringVar(f.ConfigPath, "config", "", texts.FlagConfig)
	f.SessionMode = fs.String("session-mode", "", texts.FlagMode)
	f.Model = fs.String("model", "", texts.FlagModel)
	f.NoSave = fs.Bool("n", false, texts.FlagNoSave)
	fs.BoolVar(f.NoSave, "no-save", false, texts.FlagNoSave)
	f.Plain = fs.Bool("p", false, texts.FlagPlain)
	fs.BoolVar(f.Plain, "plain", false, texts.FlagPlain)
	f.Verbose = fs.Bool("verbose", false, texts.FlagVerbose)
	f.Resume = fs.Bool("r", false, texts.FlagResume)
	fs.BoolVar(f.Resume, "resume", false, texts.FlagResume)
	return f
}

type usageRow struct{ spec, short, long string }

// usageRows 是帮助屏的选项清单（手排）：**只有长名的排前面、长短名成对的排后面**，组内保持原有顺序。
// 与 RegisterFlags 的对应关系由测试的「每个已登记选项都出现在用法里」守护。
var usageRows = []usageRow{
	{"--session-mode <mode>", texts.FlagMode, texts.FlagModeLong},
	{"--model <name>", texts.FlagModel, texts.FlagModelLong},
	{"--verbose", texts.FlagVerbose, texts.FlagVerboseLong},
	{"-c, --config <path>", texts.FlagConfig, texts.FlagConfigLong},
	{"-C, --workspace <dir>", texts.FlagWorkspace, texts.FlagWorkspaceLong},
	{"-n, --no-save", texts.FlagNoSave, texts.FlagNoSaveLong},
	{"-p, --plain", texts.FlagPlain, texts.FlagPlainLong},
	{"-r, --resume", texts.FlagResume, texts.FlagResumeLong},
	{"-v, --version", texts.FlagVersion, texts.FlagVersionLong},
}

// WriteUsage 打印 -h 精简屏：texts.UsageHead 的模式段 + 选项段的短描述。
func WriteUsage(w io.Writer) {
	fmt.Fprint(w, texts.UsageHead)
	WriteUsageRows(w, false)
}

// WriteUsageRows 打印选项段（spec 按显示宽度对齐）：full 为真取长描述（`tanya help options`），
// 否则取短描述（-h 精简屏）。
func WriteUsageRows(w io.Writer, full bool) {
	col := 0
	for _, r := range usageRows {
		if n := term.Width(r.spec); n > col {
			col = n
		}
	}
	col += 2
	for _, r := range usageRows {
		desc := r.short
		if full {
			desc = r.long
		}
		pad := col - term.Width(r.spec)
		if pad < 1 {
			pad = 1
		}
		fmt.Fprintf(w, "  %s%s%s\n", r.spec, strings.Repeat(" ", pad), desc)
	}
}
