// Package types 是 tanya 前台之间的公共契约：接管协议的线上类型与运行实例的注入接口。
// 零内部依赖——cli 提供实现，repl 只依赖本包的接口与数据类型。
package types

import "time"

const (
	Magic   = "tanya-attach"
	Version = 1

	HandshakeTimeout = 3 * time.Second
	WriteTimeout     = 3 * time.Second
	ProbeTimeout     = 300 * time.Millisecond
)

// ForceWaitTimeout 是 force 接管等待对端响应的上限。
var ForceWaitTimeout = 15 * time.Second

const (
	CodeNoSave     = "no-save"
	CodeReadOnly   = "read-only"
	CodeInProgress = "in-progress"
	CodeNoSession  = "no-session"
	CodeIOError    = "io-error"
	CodeVersion    = "version-mismatch"
	CodeBadRequest = "bad-request"
)

const (
	MsgBadMagic   = "attach: 握手失败（魔数不符）"
	MsgBadVersion = "attach: 协议版本不匹配（本机 %d，对端 %d）"
	MsgPeerGone   = "attach: 目标已断开或退出: %w"
	MsgDial       = "attach: 连接目标失败: %w"
	MsgListen     = "attach: 监听运行实例失败: %w"

	MsgForceTimeout = "attach: force 接管超时——目标未响应中断（回合可能已卡死）"
)

type Hello struct {
	Magic string `json:"magic"`
	V     int    `json:"v"`
	PID   int    `json:"pid,omitempty"`
}

type Request struct {
	Force bool `json:"force,omitempty"`
}

type Result struct {
	OK         bool   `json:"ok"`
	Code       string `json:"code,omitempty"`
	Session    string `json:"session,omitempty"`
	File       string `json:"file,omitempty"`
	SessionDir string `json:"session_dir,omitempty"`
	ArchiveDir string `json:"archive_dir,omitempty"`
	Workspace  string `json:"workspace,omitempty"`
	Model      string `json:"model,omitempty"`
	Effort     string `json:"effort,omitempty"`
	Protocol   string `json:"protocol,omitempty"`
	Messages   int    `json:"messages,omitempty"`
	MidTurn    bool   `json:"mid_turn,omitempty"`
}
