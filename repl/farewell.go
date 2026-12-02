package repl

import (
	"fmt"
	"strings"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/texts"
)

type farewellInfo struct {
	session  string
	duration time.Duration
	stats    agent.Stats
	file     string
	noSave   bool
}

func (r *REPL) quit() error {
	r.farewell()
	return nil
}

func (r *REPL) farewell() {
	if r.agent == nil {
		return
	}
	r.st.out.emit(KindDecor, farewellText(r.farewellData()))
}

func (r *REPL) farewellData() farewellInfo {
	started := r.started
	if started.IsZero() {
		started = time.Now()
	}
	return farewellInfo{
		session:  r.agent.SessionID(),
		duration: time.Since(started),
		stats:    r.agent.Stats(),
		file:     r.agent.SessionFile(),
		noSave:   r.agent.NoSave(),
	}
}

func farewellText(f farewellInfo) string {
	var b strings.Builder
	dur := turnDuration(f.duration)
	if f.session != "" {
		fmt.Fprintf(&b, texts.MsgFarewellSessionFmt+"\n", f.session, dur, f.stats.Messages)
	} else {
		fmt.Fprintf(&b, texts.MsgFarewellTimeFmt+"\n", dur, f.stats.Messages)
	}
	usage := fmt.Sprintf(texts.MsgFarewellUsageFmt, totalsText(f.stats))
	if c := cacheRateTotalText(f.stats); c != "" {
		usage += fmt.Sprintf(texts.MsgFarewellCacheTail, c)
	}
	b.WriteString(usage + "\n")
	switch {
	case f.file != "":
		fmt.Fprintf(&b, texts.MsgFarewellFileFmt+"\n", texts.HomePath(f.file))
	case f.noSave:
		b.WriteString(texts.MsgFarewellNoFile + "\n")
	}
	return b.String()
}
