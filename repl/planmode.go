package repl

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/texts"
)

// PlanMode 是 plan 模式的进程态：状态、注入与「关闭需用户确认」的闸门都在本包，
// battlelab 只经 agent.ControlKey 转发读写（库不感知 plan 语义）。
//
// 三个写入面：
//   - ControlKey.Read/Write：agent_custom 的 get/set（模型侧唯一入口）
//   - Guard：关闭方向先过用户确认；每回合一次询问机会，绑定回合时复位
//   - BeforeRequest：本回合首个请求前补注入（历史缺入口指令时注入完整指令，否则一行提醒）
type PlanMode struct {
	mu      sync.Mutex
	on      bool
	asked   bool
	confirm func(prompt string) (bool, error)
}

func NewPlanMode() *PlanMode { return &PlanMode{} }

func (p *PlanMode) Active() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.on
}

func (p *PlanMode) set(on bool) {
	p.mu.Lock()
	p.on = on
	p.mu.Unlock()
}

func (p *PlanMode) ControlKey() agent.ControlKey {
	return agent.ControlKey{
		Name:     "plan",
		Writable: true,
		Desc:     texts.MsgPlanKeyDesc,
		Read:     p.read,
		Guard:    p.guard,
		Write:    p.write,
	}
}

func (p *PlanMode) read(*agent.Agent) string {
	if p.Active() {
		return texts.MsgPlanGetOn
	}
	return texts.MsgPlanGetOff
}

func (p *PlanMode) write(a *agent.Agent, v string) (string, error) {
	want, ok := planValue(v)
	if !ok {
		return "", errors.New(texts.MsgPlanBadValue)
	}
	if want == p.Active() {
		if want {
			return texts.MsgPlanAlreadyOn, nil
		}
		return texts.MsgPlanAlreadyOff, nil
	}
	p.set(want)
	notice, out := texts.MsgPlanNoticeOn, texts.MsgPlanOnDone
	if !want {
		notice, out = texts.MsgPlanNoticeOff, texts.MsgPlanOffDone
	}
	if err := a.AppendNotice(notice); err != nil {
		out += fmt.Sprintf(texts.MsgPlanNoticeFailFmt, err)
	}
	return out, nil
}

func (p *PlanMode) guard(_ context.Context, _ *agent.Agent, v string) error {
	want, ok := planValue(v)
	if !ok {
		return errors.New(texts.MsgPlanBadValue)
	}
	if want || !p.Active() {
		return nil
	}
	p.mu.Lock()
	asked, confirm := p.asked, p.confirm
	p.asked = true
	p.mu.Unlock()
	if asked {
		return errors.New(texts.MsgPlanAskOnce)
	}
	if confirm == nil {
		return errors.New(texts.MsgPlanNoConfirm)
	}
	ok, err := confirm(texts.MsgPlanConfirmPrompt)
	if err != nil {
		return fmt.Errorf(texts.MsgPlanConfirmBadFmt, err)
	}
	if !ok {
		return errors.New(texts.MsgPlanDeclined)
	}
	return nil
}

// render 绑定本回合的确认通道（与 HandoffHint.render 同法：回合开始绑定、结束解绑）；
// 绑定即复位「本回合已询问」标记。
func (p *PlanMode) render(fn func(prompt string) (bool, error)) {
	p.mu.Lock()
	p.confirm = fn
	p.asked = false
	p.mu.Unlock()
}

// BeforeRequest 在本回合首个请求前保证「状态为开 ⇒ 历史里有入口指令」。
func (p *PlanMode) BeforeRequest(ctx context.Context, in agent.RequestInfo) {
	if in.Turn != 0 || ctx.Err() != nil || !p.Active() {
		return
	}
	a, ok := agent.FromContext(ctx)
	if !ok {
		return
	}
	line := texts.MsgPlanNoticeRemind
	if !planMarkedOn(a.History()) {
		line = texts.MsgPlanNoticeOn
	}
	_ = a.AppendNotice(line)
}

// SessionEvent 在每个会话边界维持状态与历史一致：载入/接管按历史尾部标记推导，
// 新会话复位；其余边界保持，历史缺入口指令时补注入。
func (p *PlanMode) SessionEvent(ctx context.Context, in agent.SessionEvent) {
	a, ok := agent.FromContext(ctx)
	if !ok {
		return
	}
	switch in.Kind {
	case agent.SessionNew:
		p.set(false)
	case agent.SessionLoad, agent.SessionAdopt:
		p.set(planMarkedOn(a.History()))
	}
	if p.Active() && !planMarkedOn(a.History()) {
		_ = a.AppendNotice(texts.MsgPlanNoticeOn)
	}
}

func planValue(v string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on":
		return true, true
	case "off":
		return false, true
	}
	return false, false
}

// planConfirm 读一行确认：只认 y/yes，其余（含空行）取消；不记命令历史。
func (r *REPL) planConfirm(prompt string) (bool, error) {
	r.ed.SetHistoryFilter(func(string) bool { return false })
	defer r.ed.SetHistoryFilter(nil)
	line, err := r.ed.Readline(prompt)
	if err != nil {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

// planMarkedOn 报告历史里最近一条 plan 事实行是否是「进入」。
func planMarkedOn(hist []agent.Message) bool {
	for i := len(hist) - 1; i >= 0; i-- {
		c := hist[i].Content
		switch {
		case strings.HasPrefix(c, texts.MsgPlanNoticeOnPrefix):
			return true
		case strings.HasPrefix(c, texts.MsgPlanNoticeOffPrefix):
			return false
		}
	}
	return false
}
