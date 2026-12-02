package cli

import (
	"os"

	"github.com/LaoQi/tanya/types"
)

// NewAttachHost 按工作区 run 目录构造运行实例设施（main 装配给 repl；不注入则不注册、不可被接管）。
func NewAttachHost(runDir string) types.Host { return attachHost{dir: runDir} }

type attachHost struct{ dir string }

func (h attachHost) TTYName() string { return TTYName() }

func (h attachHost) Start(handler types.Handler) (types.Server, error) {
	return Serve(h.dir, os.Getpid(), handler)
}

func (h attachHost) Register(e types.Entry) error { return WriteEntry(h.dir, e) }
