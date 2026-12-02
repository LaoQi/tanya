package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaoQi/battlelab/agent"
	"github.com/LaoQi/tanya/texts"
)

type scaffoldAction uint8

const (
	scaffoldCreated scaffoldAction = iota
	scaffoldExists
	scaffoldSkipped
)

type scaffoldEntry struct {
	Path   string
	Action scaffoldAction
	Reason string
}

type scaffoldReport struct {
	Workspace  string
	Entries    []scaffoldEntry
	SessionDir string
}

type scaffoldOptions struct {
	ConfirmIgnore func() bool
}

const ignoreFileContent = "*\n"

const readmeFileContent = `# .tanya

本目录由 tanya（终端 AI 编码代理）创建，用于存放当前项目的会话数据，请勿删除。

- sessions/  历史会话（每轮对话追加一条记录）
- archive/   归档会话卷（打包为 zip，归档时生成）
- run/       运行实例注册（供 attach 接管运行中的实例，运行时生成）

会话记录删除后无法恢复。会话数据仅供本地使用，建议以 .tanya/.gitignore（内容 *）忽略，避免进入版本库。
`

func scaffoldWorkspace(cfg *agent.Config, o scaffoldOptions) (*scaffoldReport, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	rep := &scaffoldReport{Workspace: cwd}

	if strings.TrimSpace(cfg.LocalDir) == "" {
		return nil, errors.New(texts.MsgInitNoLocalDir)
	}
	local := filepath.Join(cwd, cfg.LocalDir)
	e, err := ensureInitDir(filepath.Join(local, "sessions"))
	if err != nil {
		return nil, err
	}
	rep.Entries = append(rep.Entries, e)

	e, err = ensureInitFile(filepath.Join(local, "README"), readmeFileContent)
	if err != nil {
		return nil, err
	}
	rep.Entries = append(rep.Entries, e)

	e, err = ensureInitFile(filepath.Join(cwd, "AGENTS.md"), agentsSkeleton(filepath.Base(cwd)))
	if err != nil {
		return nil, err
	}
	rep.Entries = append(rep.Entries, e)

	e, err = scaffoldIgnore(filepath.Join(local, ".gitignore"), o.ConfirmIgnore)
	if err != nil {
		return nil, err
	}
	rep.Entries = append(rep.Entries, e)

	rep.SessionDir = agent.SessionDirFor(cfg, cwd)
	return rep, nil
}

func scaffoldIgnore(path string, confirm func() bool) (scaffoldEntry, error) {
	e := scaffoldEntry{Path: path}
	if fi, err := os.Stat(path); err == nil {
		if fi.Mode().IsRegular() {
			e.Action = scaffoldExists
			return e, nil
		}
		return e, fmt.Errorf(texts.MsgInitFailFmt, path, errors.New(texts.MsgInitNotFile))
	}
	if confirm == nil {
		return ensureInitFile(path, ignoreFileContent)
	}
	if !confirm() {
		e.Action = scaffoldSkipped
		e.Reason = texts.MsgInitSkipDeclined
		return e, nil
	}
	return ensureInitFile(path, ignoreFileContent)
}

func ensureInitDir(path string) (scaffoldEntry, error) {
	e := scaffoldEntry{Path: path}
	fi, err := os.Stat(path)
	switch {
	case err == nil && fi.IsDir():
		e.Action = scaffoldExists
		return e, nil
	case err == nil:
		return e, fmt.Errorf(texts.MsgInitFailFmt, path, errors.New(texts.MsgInitNotDir))
	case !os.IsNotExist(err):
		return e, fmt.Errorf(texts.MsgInitFailFmt, path, err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return e, fmt.Errorf(texts.MsgInitFailFmt, path, err)
	}
	e.Action = scaffoldCreated
	return e, nil
}

func ensureInitFile(path, content string) (scaffoldEntry, error) {
	e := scaffoldEntry{Path: path}
	fi, err := os.Stat(path)
	switch {
	case err == nil && fi.Mode().IsRegular():
		e.Action = scaffoldExists
		return e, nil
	case err == nil:
		return e, fmt.Errorf(texts.MsgInitFailFmt, path, errors.New(texts.MsgInitNotFile))
	case !os.IsNotExist(err):
		return e, fmt.Errorf(texts.MsgInitFailFmt, path, err)
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return e, fmt.Errorf(texts.MsgInitFailFmt, path, err)
		}
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return e, fmt.Errorf(texts.MsgInitFailFmt, path, err)
	}
	e.Action = scaffoldCreated
	return e, nil
}

const agentsSkeletonFmt = `# %s

<!-- 由 tanya init 创建；请补全下面各节，AI 每次会话都会读到本文件 -->

## 项目说明

## 构建与测试
`

func agentsSkeleton(name string) string {
	return fmt.Sprintf(agentsSkeletonFmt, name)
}
