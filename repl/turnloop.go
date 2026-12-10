package repl

import (
	"context"
	"errors"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/readline"
	"github.com/LaoQi/tanya/texts"
)

// errSeamHandover 是回合被移交给接管方后 runTurn 的返回值：runPrompt 据此跳过回合结算。
var errSeamHandover = errors.New("turn handed over at request seam")

type turnInKind uint8

const (
	inAgent turnInKind = iota + 1
	inHint
	inConfirm
	inDone
)

// hintLine 是钩子在回合内投来的一行：屏幕提示（isErr 假）或注入失败的错误行。
type hintLine struct {
	text  string
	isErr bool
}

type confirmReply struct {
	ok  bool
	err error
}

// confirmAsk 是回合内的一次行内确认（plan 模式关闭前询问）：提示符交给行编辑器，
// 结果经 reply 回给发起方（agent 回合 goroutine 上的写前闸门）。
type confirmAsk struct {
	prompt string
	reply  chan confirmReply
}

type turnIn struct {
	kind turnInKind
	ev   agent.Event
	hint hintLine
	ask  *confirmAsk
	ack  chan struct{}
	err  error
}

type sinkWrap struct {
	ch  chan turnIn
	ctx context.Context
}

func (w sinkWrap) Emit(e agent.Event) {
	var ack chan struct{}
	if e.Kind == agent.EventToolStart || e.Kind == agent.EventRequestStart {
		ack = make(chan struct{})
	}
	select {
	case w.ch <- turnIn{kind: inAgent, ev: e, ack: ack}:
	case <-w.ctx.Done():
		return
	}
	if ack != nil {
		select {
		case <-ack:
		case <-w.ctx.Done():
		}
	}
}

const hotkeyQueue = 8

func (r *REPL) startHotkeys() (<-chan readline.KeyEvent, func()) {
	if !hotkeysSupported || !r.keys || !r.reasonVisible() {
		return nil, func() {}
	}
	keys := make(chan readline.KeyEvent, hotkeyQueue)
	cancel := r.con.SubscribeKeys(func(ev readline.Event) {
		if ev.Kind != readline.EventKey || ev.Key.Code != readline.KeyCtrlO {
			return
		}
		select {
		case keys <- ev.Key:
		default:
		}
	})
	return keys, cancel
}

func (r *REPL) runTurn(ctx context.Context, in string, t *turn, cont bool) error {
	ch := make(chan turnIn, 64)
	if r.hint != nil {
		// 钩子在 agent 的回合 goroutine 上跑，渲染只在 REPL goroutine（心跳状态行同处），
		// 故提示行经本回合的通道排队——顺序落在 EventRequestStart 之后、请求构造之前。
		r.hint.render(func(text string, isErr bool) bool {
			ack := make(chan struct{})
			select {
			case ch <- turnIn{kind: inHint, hint: hintLine{text: text, isErr: isErr}, ack: ack}:
			case <-ctx.Done():
				return false
			}
			select {
			case <-ack:
			case <-ctx.Done():
			}
			return true
		})
		defer r.hint.render(nil)
	}
	if r.plan != nil {
		r.plan.render(func(prompt string) (bool, error) {
			ask := confirmAsk{prompt: prompt, reply: make(chan confirmReply, 1)}
			select {
			case ch <- turnIn{kind: inConfirm, ask: &ask}:
			case <-ctx.Done():
				return false, ctx.Err()
			}
			select {
			case rep := <-ask.reply:
				return rep.ok, rep.err
			case <-ctx.Done():
				return false, ctx.Err()
			}
		})
		defer r.plan.render(nil)
	}
	sink := agent.Sinks(sinkWrap{ch: ch, ctx: ctx}.Emit, notifySink{r: r}.Emit)
	go func() {
		defer close(ch)
		var err error
		if cont {
			err = r.agent.Continue(ctx, sink)
		} else {
			err = r.agent.Ask(ctx, in, sink)
		}
		ch <- turnIn{kind: inDone, err: err}
	}()
	keys, cancel := r.startHotkeys()
	defer cancel()
	round := 0
	for {
		select {
		case in := <-ch:
			switch in.kind {
			case inAgent:
				t.Handle(in.ev)
				if in.ev.Kind == agent.EventRequestStart {
					handed := r.trySeamTakeover(round)
					round++
					if handed {
						r.cancelTurn()
						if in.ack != nil {
							close(in.ack)
						}
						return errSeamHandover
					}
				}
				if in.ack != nil {
					close(in.ack)
				}
			case inHint:
				t.hint(in.hint)
				if in.ack != nil {
					close(in.ack)
				}
			case inConfirm:
				t.r.view.Stop()
				ok, err := r.planConfirm(in.ask.prompt)
				if errors.Is(err, readline.ErrInterrupt) {
					r.cancelTurn()
					err = errors.New(texts.MsgPlanInterrupted)
				}
				t.r.view.Waiting()
				in.ask.reply <- confirmReply{ok: ok, err: err}
			case inDone:
				return in.err
			}
		case k := <-keys:
			t.Hotkey(k)
		}
	}
}
