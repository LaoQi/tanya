package cli

import "strings"

func RunConfig(out Out, text string) {
	if text == "" {
		return
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	out.Print(text)
}
