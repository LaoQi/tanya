// Package diag 是 tanya 的本地诊断日志：warning / error 追加到 log_file，
// 进程崩溃（未捕获 panic 与 fatal error）由 runtime 追加完整 traceback 到同目录的 crash.log。
//
// 每行带定位信息：`RFC3339 级别 来源 pid=<pid> ws=<工作区> session=<会话 id> 内容`——
// 同一份日志被所有工作区与会话共用，靠这三列才能追到具体某次会话（ws/session 未知记 -）。
//
// 设计取舍：
//   - 纯追加，不轮转、不管理大小（清理由使用者按需做）；
//   - 写失败静默并自禁用：日志不得影响主流程，也不得二次打扰用户；
//   - 行式：消息内的换行转义成字面 \n，保证一行一条（崩溃栈不走这里，见 SetupCrash）；
//   - nil *Logger 安全：未开启日志时调用点不判空。
package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

// Off 是 log_file 的关闭值（大小写不敏感）。
const Off = "off"

// CrashName 是崩溃日志文件名，固定落在 log_file 所在目录。
const CrashName = "crash.log"

const (
	levelWarn  = "WARN"
	levelError = "ERROR"
	fileMode   = 0o600
	dirMode    = 0o700
)

// Logger 是行式日志出口：Open 构造，Close 收尾；nil 与已关闭状态下的方法都是空操作。
type Logger struct {
	mu       sync.Mutex
	f        *os.File
	disabled bool
	now      func() time.Time
	pid      func() int
	ctx      func() Context
}

// Context 是一条日志的定位信息（工作区 + 会话 id）：进程内只有一个工作区，
// 会话会切换（/new、/load、/fork、交接、接管），故每次都现取。
type Context struct {
	Workspace string
	Session   string
}

// Open 打开（不存在则创建）日志文件，纯追加。父目录一并创建。
func Open(path string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return nil, err
	}
	return &Logger{f: f}, nil
}

// Warn 记一条 WARN。source 是发出方（包/子系统名，如 config、repl、attach）。
func (l *Logger) Warn(source, msg string) { l.logf(levelWarn, source, msg) }

// Error 记一条 ERROR。
func (l *Logger) Error(source, msg string) { l.logf(levelError, source, msg) }

// Log 按级别记录（级别由调用方给出，用于 repl 的 KindError 通道）。
func (l *Logger) Log(level, source, msg string) { l.logf(level, source, msg) }

// SetContext 注入定位信息来源（nil = 一律记 -）。回调在每行写盘前调用，须便宜。
func (l *Logger) SetContext(fn func() Context) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ctx = fn
}

func (l *Logger) logf(level, source, msg string) {
	if l == nil {
		return
	}
	now := time.Now
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.disabled || l.f == nil {
		return
	}
	if l.now != nil {
		now = l.now
	}
	var ctx Context
	if l.ctx != nil {
		ctx = l.ctx()
	}
	// 首尾换行是排版而非内容（repl 的提示文案普遍自带 \n）：削掉再压成一行。
	line := fmt.Sprintf("%s %-5s %-8s pid=%d ws=%s session=%s %s\n",
		now().Format(time.RFC3339), level, escapeField(source), l.getpid(),
		escapeField(ctx.Workspace), escapeField(ctx.Session), OneLine(strings.Trim(msg, "\r\n")))
	if _, err := l.f.WriteString(line); err != nil {
		// 一次写失败就自禁用：磁盘满/权限变化等情况下不再逐条重试。
		l.disabled = true
	}
}

// Close 关闭日志文件；重复调用与 nil 安全。
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// OneLine 把多行消息压成一条：\r 丢弃，\n 转义成字面 \n（保留原文信息，不吞行）。
func OneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "")
	return strings.ReplaceAll(s, "\n", `\n`)
}

// getpid 返回进程号（测试可替换），把日志行与 crash.log 的启动 header 对成同一进程。
func (l *Logger) getpid() int {
	if l.pid != nil {
		return l.pid()
	}
	return os.Getpid()
}

// escapeField 把列里禁止的空白换成下划线、空值记 -：列按 token 分隔，路径带空格不能撑出两列。
func escapeField(s string) string {
	if s == "" {
		return "-"
	}
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' {
			return '_'
		}
		return r
	}, s)
}

// SetupCrash 让运行时把未处理 panic 与其他 fatal error 的完整 traceback
// 追加到 path（同时照常写 stderr，退出行为不变）。header 先写一行，用于区分
// 是哪个进程实例崩的；崩溃时的栈就紧随其后。
//
// 它覆盖任意 goroutine（主 goroutine 的 recover 抓不到别的 goroutine），
// 是 panic 落盘的唯一可靠口子。
func SetupCrash(path, header string) error {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return err
	}
	defer f.Close() // SetCrashOutput 会 dup fd，返回后即可关
	if header != "" {
		if _, err := f.WriteString(header + "\n"); err != nil {
			return err
		}
	}
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}

// DisableCrash 关闭崩溃落盘（log_file: off）。
func DisableCrash() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) }
