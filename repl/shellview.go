package repl

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

const (
	commandPrefix = "  $ "
	cwdPrefix     = "  cwd: "
	timeoutPrefix = "  timeout: "
)

// ShellView 是 run_shell 自带的标题与参数区视图：标题是实际执行器名加 `$` 提示符记号
// （配置解析结果，如 vbash/bash/zsh/pwsh；为空时回落工具名），参数区按 command/cwd/timeout 排版。
// 结果区不在这里：它只读 Output 的事实，对任何工具都是同一套渲染（outputView）。
func ShellView(shellName string) present.ToolView {
	return present.ToolView{Title: shellTitle(shellName), Args: shellArgsView}
}

func shellTitle(shellName string) string {
	name := strings.TrimSpace(shellName)
	if name == "" {
		return ""
	}
	return name + "$"
}

// shellArgsView 渲染 run_shell 参数：cwd 行（显式指定时）、timeout 行（显式指定时）与折行的命令区。
// 内联只在「无 cwd、无 timeout、命令单行且非空」时成立，其余情形转块形态——附加参数是块形态的判据。
func shellArgsView(args string, width int) (present.ArgsView, bool) {
	var a struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
		Timeout int    `json:"timeout"`
	}
	if err := json.Unmarshal([]byte(args), &a); err != nil {
		return present.PlainArgsView(present.TrimBlankEdges(args), commandPrefix, texts.MsgToolCmdOmittedFmt, width), true
	}
	cwd := strings.TrimSpace(a.Cwd)
	cmd := present.ExpandTabs(present.TrimBlankEdges(a.Command))
	var opts []string
	if cwd != "" {
		opts = append(opts, term.Truncate(cwdPrefix+cwd, width-2))
	}
	if a.Timeout > 0 {
		opts = append(opts, term.Truncate(timeoutPrefix+fmt.Sprintf(texts.MsgToolTimeoutSecFmt, a.Timeout), width-2))
	}
	v := present.ArgsView{Body: append(opts, present.Prefixed(commandLines(cmd, width-len(commandPrefix)), commandPrefix)...)}
	if cwd == "" && a.Timeout <= 0 && cmd != "" && !strings.Contains(cmd, "\n") {
		v.Inline = cmd
	}
	return v, true
}

// commandLines 把命令折成显示行（制表符已摊平、保留原换行结构）；超过上限时保留头尾，
// 中段换成省略提示——命令是有序脚本，省略中段比省略尾部更不易误读收尾的 done/EOF。
func commandLines(cmd string, width int) []string {
	if cmd == "" {
		return nil
	}
	return present.CapLines(term.Wrap(cmd, width), width, texts.MsgToolCmdOmittedFmt)
}
