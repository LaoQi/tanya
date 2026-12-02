// Package notify 实现通知行为：把成品载荷交给终端提示（bell/OSC）或外部程序。
// 载荷类型 Notification 也在此定义——agent/tools 等库侧只消费事件，不定义通知语义。
package notify

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Notification 是通知载荷的成品形态：已清洗为单行、已截断，由触发方（repl）生成、
// 行为方（终端提示音/OSC/外部程序）只读。
type Notification struct {
	Title   string
	Content string
	Kind    string
}

const (
	NotifyCmdTimeout  = 3 * time.Second
	notifyPlaceholder = "{title}"
)

var notifyPlaceholders = []string{"{title}", "{content}", "{kind}"}

// Command 按配置调用外部程序：异步、单飞（上一次未结束就丢弃本次）、固定超时、失败静默。
// 执行入口与引号规则由调用方注入——命令经与 run_shell 同一个 shell 跑，本包不认任何 shell 类型。
type Command struct {
	tmpl    string
	timeout time.Duration
	run     func(context.Context, string) error
	quote   func(string) string
	sem     chan struct{}
}

// NewCommand 校验模板（未知占位符、花括号不配对、占位符紧邻引号）后构造通知行为。
// run 负责实际执行（工作目录、环境与 stdio 由注入方决定），quote 按目标 shell 的规则把占位符值包成字面量。
func NewCommand(tmpl string, run func(context.Context, string) error, quote func(string) string) (*Command, error) {
	if err := ValidateTemplate(tmpl); err != nil {
		return nil, err
	}
	return &Command{
		tmpl:    tmpl,
		timeout: NotifyCmdTimeout,
		run:     run,
		quote:   quote,
		sem:     make(chan struct{}, 1),
	}, nil
}

func (c *Command) Notify(n Notification) {
	select {
	case c.sem <- struct{}{}:
	default:
		return
	}
	script := c.Render(n)
	go func() {
		defer func() { <-c.sem }()
		ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
		defer cancel()
		_ = c.run(ctx, script)
	}()
}

// Render 单趟替换占位符：替换值按注入的引号规则包成字面量（值自带引号，配置里不必也不该再加）。
func (c *Command) Render(n Notification) string {
	return strings.NewReplacer(
		"{title}", c.quote(n.Title),
		"{content}", c.quote(n.Content),
		"{kind}", c.quote(n.Kind),
	).Replace(c.tmpl)
}

func ValidateTemplate(tmpl string) error {
	for i := 0; i < len(tmpl); i++ {
		switch tmpl[i] {
		case '{':
			j := strings.IndexByte(tmpl[i:], '}')
			if j < 0 {
				return fmt.Errorf(msgBraceFmt, tmpl[i:])
			}
			name := tmpl[i : i+j+1]
			if !isPlaceholder(name) {
				return fmt.Errorf(msgPlaceholderFmt, name)
			}
			if quotedPlaceholder(tmpl, i, i+j) {
				return fmt.Errorf(msgQuotedFmt, name)
			}
			i += j
		case '}':
			return fmt.Errorf(msgBraceFmt, tmpl[i:])
		}
	}
	return nil
}

const (
	msgPlaceholderFmt = "notify_cmd 含未知占位符 %s（可用: {title} {content} {kind}）"
	msgBraceFmt       = "notify_cmd 花括号不配对: %s"
	msgQuotedFmt      = "notify_cmd 的占位符 %s 紧邻引号：占位符自带引号，去掉外层引号"
)

func isPlaceholder(name string) bool {
	for _, p := range notifyPlaceholders {
		if p == name {
			return true
		}
	}
	return false
}

func quotedPlaceholder(tmpl string, start, end int) bool {
	if start > 0 && isQuoteByte(tmpl[start-1]) {
		return true
	}
	return end+1 < len(tmpl) && isQuoteByte(tmpl[end+1])
}

func isQuoteByte(c byte) bool { return c == '"' || c == '\'' }
