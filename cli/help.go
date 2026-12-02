package cli

import (
	"fmt"
	"strings"

	"github.com/LaoQi/tanya/texts"
)

func PrintHelp(out Out, rest string) error {
	if rest == "" {
		out.Print(texts.HelpHead)
		return nil
	}
	if rest == "options" {
		var b strings.Builder
		b.WriteString(texts.HelpOptionsHead)
		WriteUsageRows(&b, true)
		out.Print(b.String())
		return nil
	}
	page, ok := texts.HelpPage(rest)
	if !ok {
		return fmt.Errorf(texts.MsgHelpUnknownFmt, rest)
	}
	out.Print(page)
	return nil
}
