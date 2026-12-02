package repl

import (
	"fmt"
	"strings"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/render/present"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

const (
	outputHeadLines = 3
	outputTailLines = 2
)

type tagLine struct {
	text   string
	stderr bool
}

// outputView 把工具返回的结构化执行事实渲成正文与状态行：合并 stdout/stderr（stderr 行带 `2| ` 前缀）、
// 按总行数截断，状态行 = 退出/中断/超时状态 · 耗时 · 行数。只读 Output 的字段，不认具体工具。
func outputView(out *agent.Output, width, maxLines int) (present.View, bool) {
	if out == nil {
		return present.View{}, false
	}
	lines, status, total, trunc := outputLines(out, width, maxLines)
	parts := []string{status, present.Duration(out.Duration)}
	switch {
	case trunc:
		parts = append(parts, fmt.Sprintf(texts.MsgLinesTotal, total))
	case total > 0:
		parts = append(parts, fmt.Sprintf(texts.MsgToolLinesFmt, total))
	}
	return present.View{Body: present.Indent(lines), Status: strings.Join(parts, " · ")}, true
}

func outputLines(out *agent.Output, width, maxLines int) ([]string, string, int, bool) {
	var tagged []tagLine
	for _, s := range out.Streams {
		for _, l := range chunkLines(s.Chunks) {
			tagged = append(tagged, tagLine{l, s.Stderr})
		}
	}
	total := len(tagged)
	view := tagged
	trunc := false
	if total > maxLines {
		if outputHeadLines+outputTailLines >= total {
			view = tagged
		} else {
			view = append(append([]tagLine{}, tagged[:outputHeadLines]...), tagged[total-outputTailLines:]...)
			trunc = true
		}
	}
	lines := make([]string, 0, len(view))
	for _, t := range view {
		s := t.text
		if t.stderr {
			s = "2| " + s
		}
		lines = append(lines, term.Truncate(s, width-2))
	}
	return lines, outputStatus(out), total, trunc
}

func chunkLines(chunks []agent.Chunk) []string {
	var out []string
	for _, c := range chunks {
		if c.Truncated > 0 {
			out = append(out, fmt.Sprintf(texts.MsgToolTruncBytesFmt, c.Truncated))
		}
		if c.Data == "" {
			continue
		}
		out = append(out, strings.Split(strings.TrimRight(c.Data, "\n"), "\n")...)
	}
	return out
}

func outputStatus(out *agent.Output) string {
	switch {
	case out.Interrupted && out.NotStarted:
		return texts.MsgToolNotStarted
	case out.Interrupted:
		return texts.MsgToolInterrupted
	case out.TimedOut:
		return texts.MsgToolTimedOut
	case out.Err != "":
		return fmt.Sprintf(texts.MsgToolErrFmt, out.Err)
	}
	return fmt.Sprintf(texts.MsgToolExitFmt, out.ExitCode)
}
