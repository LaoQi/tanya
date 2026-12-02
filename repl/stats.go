package repl

import (
	"fmt"
	"strings"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/texts"
)

func formatTokens(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return fmt.Sprintf("%.1fk", float64(n)/1000)
}

func cacheRate(hit, prompt int) (float64, bool) {
	if hit <= 0 || prompt <= 0 {
		return 0, false
	}
	return float64(hit) / float64(prompt) * 100, true
}

func formatRate(hit, prompt int) string {
	rate, ok := cacheRate(hit, prompt)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%.2f%%", rate)
}

// formatTPS 分母取 Duration - TTFT（剔除首字等待），窗口非正退化用 Duration；
// completion 含思维链 token，故读数是总输出速度。口径详见 docs/design.md《状态行》。
func formatTPS(completion int, dur, ttft time.Duration) string {
	if completion <= 0 || dur <= 0 {
		return ""
	}
	window := dur - ttft
	if window <= 0 {
		window = dur
	}
	return fmt.Sprintf(texts.MsgTpsFmt, float64(completion)/window.Seconds())
}

func usagePair(prompt, completion int) string {
	if completion > 0 {
		return fmt.Sprintf(texts.MsgUsagePairFmt, formatTokens(prompt), formatTokens(completion))
	}
	return formatTokens(prompt)
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1fk", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%dB", n)
}

func usageText(st agent.Stats) string {
	if st.HasContext && st.ContextTokens > 0 {
		return formatTokens(st.ContextTokens)
	}
	return "~" + formatTokens(st.Est)
}

func cacheText(st agent.Stats) string {
	if _, ok := cacheRate(st.ContextHit, st.ContextTokens); !ok {
		return ""
	}
	return formatTokens(st.ContextHit)
}

func cacheRateText(st agent.Stats) string {
	return formatRate(st.ContextHit, st.ContextTokens)
}

func usageTotalText(st agent.Stats) string {
	if st.PromptTokens == 0 && st.CompletionTokens == 0 && st.TotalTokens == 0 {
		return ""
	}
	return formatTokens(st.TotalTokens)
}

func cacheTotalText(st agent.Stats) string {
	if _, ok := cacheRate(st.CacheHitTokens, st.PromptTokens); !ok {
		return ""
	}
	return formatTokens(st.CacheHitTokens)
}

func cacheRateTotalText(st agent.Stats) string {
	return formatRate(st.CacheHitTokens, st.PromptTokens)
}

func summaryText(st agent.Stats) string {
	text := usageText(st)
	if rate := cacheRateTotalText(st); rate != "" {
		return text + " " + rate
	}
	return text
}

func totalsText(st agent.Stats) string {
	if st.PromptTokens == 0 && st.CompletionTokens == 0 && st.TotalTokens == 0 {
		return texts.MsgStatNoUsage
	}
	return fmt.Sprintf(texts.MsgStatTotalsFmt,
		formatTokens(st.TotalTokens),
		usagePair(st.PromptTokens, st.CompletionTokens))
}

func contextText(st agent.Stats) string {
	if st.HasContext && st.ContextTokens > 0 {
		return fmt.Sprintf(texts.MsgStatContextAPI, formatTokens(st.ContextTokens))
	}
	return fmt.Sprintf(texts.MsgStatContextEst, formatTokens(st.Est))
}

func statInfo(st agent.Stats) string {
	var b strings.Builder
	fmt.Fprintf(&b, texts.MsgStatWorkspace+"\n", st.Workspace)
	if st.Archived != "" {
		fmt.Fprintf(&b, texts.MsgStatSessionArchive+"\n", st.Archived)
	} else {
		fmt.Fprintf(&b, texts.MsgStatSession+"\n", st.Session)
	}
	fmt.Fprintf(&b, texts.MsgStatMessages+"\n", st.Messages)
	fmt.Fprintf(&b, texts.MsgStatTotals+"\n", totalsText(st))
	fmt.Fprintf(&b, texts.MsgStatContext+"\n", contextText(st))
	fmt.Fprintf(&b, texts.MsgStatCache+"\n", cacheTextOrNone(st))
	fmt.Fprintf(&b, texts.MsgStatHitRate, rateTextOrNone(st))
	return b.String()
}

func cacheTextOrNone(st agent.Stats) string {
	if c := cacheTotalText(st); c != "" {
		return c
	}
	return texts.MsgStatNoCache
}

func rateTextOrNone(st agent.Stats) string {
	if r := cacheRateTotalText(st); r != "" {
		return r
	}
	return texts.MsgStatNoCache
}
