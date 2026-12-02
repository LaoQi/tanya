package repl

import (
	"fmt"
	"strings"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

func imagesText(images []agent.ImageRef) string {
	if len(images) == 0 {
		return ""
	}
	parts := make([]string, 0, len(images))
	for _, img := range images {
		parts = append(parts, fmt.Sprintf(texts.MsgImageItemFmt, term.OneLine(img.Name), formatBytes(int64(img.Bytes))))
	}
	return fmt.Sprintf(texts.MsgImageListFmt, strings.Join(parts, texts.MsgImageSep))
}
