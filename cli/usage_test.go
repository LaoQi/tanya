package cli

import (
	"strings"
	"testing"

	"github.com/LaoQi/tanya/texts"
)

func TestUsageMentionsEverySubcommand(t *testing.T) {
	for _, name := range []string{"ask", "init", "config", "attach"} {
		if cmd, _ := ParseCommand([]string{name}); cmd == CmdREPL {
			t.Fatalf("%s 是子命令，用例表已过期", name)
		}
		if !strings.Contains(texts.UsageHead, "tanya "+name) {
			t.Errorf("用法应说明 tanya %s 模式:\n%s", name, texts.UsageHead)
		}
	}
}
