package cli

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/attach"
	"github.com/LaoQi/tanya/texts"
)

// PickLast 从会话列表里挑出「最近使用」的活动会话（-r/--resume 用）：按 ModTime 降序，同 mtime 再按 ID 降序。
// 归档项不参与（其 mtime 取自卷内 entry，与活动文件不同源，且载入后为只读态）。
func PickLast(list []agent.SessionInfo) (agent.SessionInfo, bool) {
	cands := make([]agent.SessionInfo, 0, len(list))
	for _, si := range list {
		if si.Archived {
			continue
		}
		cands = append(cands, si)
	}
	if len(cands) == 0 {
		return agent.SessionInfo{}, false
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if !cands[i].ModTime.Equal(cands[j].ModTime) {
			return cands[i].ModTime.After(cands[j].ModTime)
		}
		return cands[i].ID > cands[j].ID
	})
	return cands[0], true
}

// SessionHolders 返回持有指定会话的活体实例（陈旧注册项不算）。
func SessionHolders(rows []attach.Row, id string) []attach.Entry {
	if id == "" {
		return nil
	}
	var out []attach.Entry
	for _, r := range rows {
		if !r.Alive || r.Entry.Session != id {
			continue
		}
		out = append(out, r.Entry)
	}
	return out
}

func ValidateResumeFlag(cmd Cmd, resume bool) error {
	if !resume {
		return nil
	}
	if cmd == CmdREPL {
		return nil
	}
	return errors.New(texts.FlagResumeMode)
}

// ResumeSession 实现 --resume：先定会话（mtime 最新的活动会话），再查它是否被别的实例持有。
// 无候选返回空 id（开新会话）；被持有则走 attach 路径接管，返回接管结果。
func ResumeSession(out Out, cfg *agent.Config, a *agent.Agent, warn func(source, msg string)) (*attach.Result, string, error) {
	list, err := a.ListSessions()
	if err != nil {
		return nil, "", err
	}
	target, ok := PickLast(list)
	if !ok {
		return nil, "", nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	rows, err := attach.Snapshot(agent.RunDirFor(cfg, cwd))
	if err != nil {
		return nil, "", err
	}
	holders := SessionHolders(rows, target.ID)
	switch len(holders) {
	case 0:
		if err := a.LoadSession(target.ID); err != nil {
			return nil, "", err
		}
		return nil, target.ID, nil
	case 1:
	default:
		return nil, "", fmt.Errorf(texts.FlagResumeManyFmt, target.ID, len(holders))
	}
	if a.NoSave() {
		return nil, "", fmt.Errorf(texts.FlagResumeNoSaveFmt, target.ID)
	}
	res, listed, err := RunAttach(out, cfg, AttachArgs{PID: holders[0].PID}, warn)
	if err != nil {
		// 竞态：快照时还活着、到接管时已退出。此时没有并发写者，与「无人持有」同态，
		// 回落直接载入而不是让用户重跑一次命令。
		if !attach.Alive(holders[0]) {
			if lerr := a.LoadSession(target.ID); lerr != nil {
				return nil, "", lerr
			}
			out.Print(fmt.Sprintf(texts.FlagResumeGoneFmt+"\n", target.ID))
			return nil, target.ID, nil
		}
		return nil, "", err
	}
	if listed || res == nil {
		return nil, "", errors.New(texts.MsgAttachNone)
	}
	return res, "", nil
}
