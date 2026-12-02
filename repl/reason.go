package repl

import (
	"fmt"
	"strings"
	"time"

	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/render/theme"
	"github.com/LaoQi/tanya/texts"
)

// reasonSep 渲染思维链的上下分隔符（Think 语义色，前后各三条横线），收尾一侧附时长。
func reasonSep(sem theme.Semantics, prof term.Profile, label string, d time.Duration) string {
	text := label
	if d > 0 {
		text += fmt.Sprintf(texts.MsgReasonDurFmt, turnDuration(d))
	}
	return sem.Think.With(prof).Sprint(texts.ReasonRuleLeft+text+texts.ReasonRuleRight) + "\n"
}

// reasonVisible 报告当前输出档能否显示思维链：TTY 且 KindReasoning 过门禁（仅 rich 档）。
func (r *REPL) reasonVisible() bool {
	return r.prof.TTY && r.st.out.allows(KindReasoning)
}

func reasoningTag(on bool) string {
	if on {
		return texts.MsgReasoningOnTag
	}
	return texts.MsgReasoningOffTag
}

func (r *REPL) handleReasoning(args []string) {
	if len(args) == 0 {
		r.st.out.emit(KindNotice, fmt.Sprintf(texts.MsgCurReasoning, reasoningTag(r.showReasoning)))
		return
	}
	switch strings.ToLower(args[0]) {
	case "on":
		r.showReasoning = true
		if r.reasonVisible() {
			r.st.out.emit(KindNotice, texts.MsgReasoningOn)
		} else {
			r.st.out.emit(KindNotice, texts.MsgReasoningHidden)
		}
	case "off":
		r.showReasoning = false
		r.st.out.emit(KindNotice, texts.MsgReasoningOff)
	default:
		r.failErr(fmt.Errorf(texts.MsgReasoningBad, args[0]))
	}
}
