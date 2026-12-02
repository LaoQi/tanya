package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/battlelab/ctty"

	"github.com/LaoQi/tanya/attach"
	"github.com/LaoQi/tanya/render/term"
	"github.com/LaoQi/tanya/texts"
)

func RunAttach(out Out, cfg *agent.Config, args AttachArgs, warn func(source, msg string)) (*attach.Result, bool, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, false, err
	}
	dir := agent.RunDirFor(cfg, cwd)
	if args.Prune {
		rep, err := attach.Prune(dir)
		if err != nil {
			return nil, false, err
		}
		logPrune(warn, rep)
		printAttachPrune(out, rep)
		return nil, true, nil
	}
	rows, err := attach.Snapshot(dir)
	if err != nil {
		return nil, false, err
	}
	alive := make([]attach.Entry, 0, len(rows))
	for _, r := range rows {
		if r.Alive {
			alive = append(alive, r.Entry)
		}
	}
	if args.List {
		printAttachList(out, dir, rows)
		return nil, true, nil
	}
	var target attach.Entry
	switch {
	case args.PID > 0:
		found := false
		for _, e := range alive {
			if e.PID == args.PID {
				target, found = e, true
				break
			}
		}
		if !found {
			for _, r := range rows {
				if r.Entry.PID == args.PID {
					return nil, false, fmt.Errorf(texts.MsgAttachStaleFmt, args.PID)
				}
			}
			return nil, false, fmt.Errorf(texts.MsgAttachNoPIDFmt, args.PID)
		}
	case len(alive) == 1:
		target = alive[0]
	case len(alive) == 0:
		return nil, false, errors.New(texts.MsgAttachNone)
	default:
		printAttachList(out, dir, rows)
		return nil, false, fmt.Errorf(texts.MsgAttachManyFmt, len(alive))
	}
	res, err := takeOver(target, args.Force, out)
	if err != nil {
		return nil, false, err
	}
	if !res.OK {
		return nil, false, fmt.Errorf(texts.MsgAttachRefusedFmt, attachRefused(res.Code))
	}
	if res.Protocol != cfg.ApiProtocol {
		return nil, false, fmt.Errorf(texts.MsgAttachProtocolFmt, res.Protocol, cfg.ApiProtocol)
	}
	if res.File == "" {
		return nil, false, errors.New(texts.MsgAttachNoSessionFmt)
	}
	return &res, false, nil
}

// attachWaitRefresh 是等待接管期间刷新进度行的周期（var 便于测试缩短）。
var attachWaitRefresh = 5 * time.Second

// takeOver 发起接管并等待结果：目标忙碌时按本地注册项刷新进度，^C 取消等待（关闭连接）。
func takeOver(target attach.Entry, force bool, out Out) (attach.Result, error) {
	c, err := attach.Open(target)
	if err != nil {
		return attach.Result{}, err
	}
	defer c.Close()
	ctty.WatchSignals()
	done := make(chan struct{})
	var res attach.Result
	var terr error
	go func() {
		defer close(done)
		res, terr = c.Takeover(force)
	}()
	var tick <-chan time.Time
	if !force {
		if target.State == attach.StateBusy {
			out.Print(texts.MsgAttachWaiting)
		}
		t := time.NewTicker(attachWaitRefresh)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-done:
			return res, terr
		case <-tick:
			e, err := c.State()
			if err != nil || e.State != attach.StateBusy || e.TurnStarted.IsZero() {
				continue
			}
			out.Print(fmt.Sprintf(texts.MsgAttachWaitingFmt, shortDur(time.Since(e.TurnStarted))))
		case <-ctty.Interrupted():
			out.Print(texts.MsgAttachCanceled)
			c.Close()
			<-done
			return attach.Result{}, errors.New(texts.MsgAttachCanceled)
		}
	}
}

func attachRefused(code string) string {
	switch code {
	case attach.CodeNoSave:
		return "对方处于不落盘模式"
	case attach.CodeReadOnly:
		return "对方是归档只读会话，请在其上 /fork"
	case attach.CodeInProgress:
		return "对方已有接管请求在处理"
	case attach.CodeNoSession:
		return "对方没有可接管的会话"
	case attach.CodeIOError:
		return "对方写入会话失败，接管未成立"
	case attach.CodeVersion:
		return "协议版本不匹配"
	case attach.CodeBadRequest:
		return "对方输入设备不支持接管注入"
	}
	return code
}

// attachOps 把 attach 发现域能力交给 agent_custom（agent 侧不感知 attach）；
// 工作区经闭包活取，/switch 后自动跟随。
type AttachOps struct {
	runDir func() (string, bool)
	warn   func(source, msg string)
}

func NewAttachOps(runDir func() (string, bool), warn func(source, msg string)) AttachOps {
	return AttachOps{runDir: runDir, warn: warn}
}

func (o AttachOps) dir() (string, error) {
	dir, ok := o.runDir()
	if !ok || dir == "" {
		return "", errors.New(texts.MsgAttachPruneNoSave)
	}
	return dir, nil
}

func (o AttachOps) List() (string, error) {
	dir, err := o.dir()
	if err != nil {
		return "", err
	}
	rows, err := attach.Snapshot(dir)
	if err != nil {
		return "", err
	}
	return attachListText(dir, rows), nil
}

func (o AttachOps) Prune() (string, error) {
	dir, err := o.dir()
	if err != nil {
		return "", err
	}
	rep, err := attach.Prune(dir)
	if err != nil {
		return "", err
	}
	logPrune(o.warn, rep)
	return attachPruneText(rep), nil
}

func printAttachList(out Out, dir string, rows []attach.Row) {
	out.Print(attachListText(dir, rows))
}

// attachListText 渲染运行实例列表（CLI --list 与 agent_custom get attach 共用同一份文本）。
func attachListText(dir string, rows []attach.Row) string {
	var b strings.Builder
	fmt.Fprintf(&b, texts.MsgAttachListHead, dir)
	if len(rows) == 0 {
		b.WriteString(texts.MsgAttachListNone)
		return b.String()
	}
	b.WriteString(texts.MsgAttachHeader)
	for _, r := range rows {
		fmt.Fprintf(&b, texts.MsgAttachRowFmt, r.Entry.PID, padCol(r.Entry.TTY, 7), padCol(attachStateLabel(r), 12), term.Truncate(attachTitle(r.Entry), 60))
	}
	return b.String()
}

func attachStateLabel(r attach.Row) string {
	if !r.Alive {
		return texts.MsgAttachListStale
	}
	switch r.Entry.State {
	case attach.StateBusy:
		if !r.Entry.TurnStarted.IsZero() {
			return "执行中 " + shortDur(time.Since(r.Entry.TurnStarted))
		}
		return "执行中"
	case attach.StateReadOnly:
		return "归档只读"
	}
	return "空闲"
}

func attachTitle(e attach.Entry) string {
	if e.Title == "" {
		return e.Session
	}
	if e.Session == "" {
		return e.Title
	}
	return e.Title + " · " + e.Session
}

// logPrune 把清理结果记进诊断日志：屏幕报告只在本进程可见，
// 事后要回答「谁在什么时候清了实例」靠这条记录。
func logPrune(warn func(source, msg string), rep attach.PruneReport) {
	if warn == nil || len(rep.Removed) == 0 {
		return
	}
	warn("attach", fmt.Sprintf("清理陈旧实例 %d 条: %s", len(rep.Removed), rep.Dir))
}

func printAttachPrune(out Out, rep attach.PruneReport) {
	out.Print(attachPruneText(rep))
}

// attachPruneText 渲染清理报告（CLI --prune 与 agent_custom prune attach 共用）。
func attachPruneText(rep attach.PruneReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, texts.MsgAttachPruneHead, rep.Dir)
	if len(rep.Removed) == 0 && len(rep.Kept) == 0 {
		b.WriteString(texts.MsgAttachPruneNone)
		return b.String()
	}
	if len(rep.Removed) == 0 {
		b.WriteString(texts.MsgAttachPruneNone)
	}
	for _, it := range rep.Removed {
		fmt.Fprintf(&b, texts.MsgAttachPruneRowFmt, it.PID, padCol(attachKindLabel(it.Kind), 12), attachItemDesc(it))
	}
	for _, it := range rep.Kept {
		fmt.Fprintf(&b, texts.MsgAttachPruneKeptFmt, it.PID, padCol(attachKeptLabel(it.Kind), 12), attachItemDesc(it))
	}
	fmt.Fprintf(&b, texts.MsgAttachPruneTailFmt, len(rep.Removed), len(rep.Kept))
	return b.String()
}

func attachKindLabel(kind string) string {
	switch kind {
	case attach.KindEntry:
		return "陈旧注册"
	case attach.KindSock:
		return "孤儿 socket"
	case attach.KindCorrupt:
		return "损坏注册项"
	case attach.KindTmp:
		return "临时残渣"
	}
	return kind
}

func attachKeptLabel(kind string) string {
	switch kind {
	case attach.KindEntry:
		return "运行实例"
	case attach.KindSock:
		return "socket 有响应"
	case attach.KindCorrupt:
		return "损坏项有响应"
	}
	return kind
}

func attachItemDesc(it attach.PrunedItem) string {
	parts := make([]string, 0, 2)
	if s := attachTitle(attach.Entry{Title: it.Title, Session: it.Session}); s != "" {
		parts = append(parts, s)
	}
	if it.Sock != "" {
		parts = append(parts, it.Sock)
	}
	return strings.Join(parts, "  ")
}

func padCol(s string, w int) string {
	if d := w - term.Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func shortDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d/time.Hour), int(d/time.Minute)%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm%02ds", int(d/time.Minute), int(d/time.Second)%60)
	case d >= time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dms", d.Milliseconds())
}

// maybeReinject 在仅有 REPL 模式且未给 -C 时，把当前工作区写进 argv 后重启自身，
