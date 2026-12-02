package types

import "time"

const (
	StateIdle     = "idle"
	StateBusy     = "busy"
	StateReadOnly = "readonly"
)

const (
	KindEntry   = "entry"
	KindSock    = "sock"
	KindTmp     = "tmp"
	KindCorrupt = "corrupt"
)

// Entry 是 run 目录里的一份运行实例快照：机器用 pid/sock，人看 title/tty/state。
type Entry struct {
	V           int       `json:"v"`
	PID         int       `json:"pid"`
	Sock        string    `json:"sock"`
	TTY         string    `json:"tty,omitempty"`
	Title       string    `json:"title,omitempty"`
	State       string    `json:"state"`
	TurnStarted time.Time `json:"turn_started,omitempty"`
	Session     string    `json:"session,omitempty"`
	Messages    int       `json:"messages,omitempty"`
	Archived    string    `json:"archived,omitempty"`
	Started     time.Time `json:"started"`
	Updated     time.Time `json:"updated"`

	Path string `json:"-"`
}

// Peer 是接管请求的对端连接：Gone 在对端关闭连接时关闭。
type Peer interface {
	Gone() <-chan struct{}
}

// Handler 由被接管方实现：Takeover 受理一次接管请求，reply 在交接点调用并阻塞到结果写出，
// 返回错误表示未送达（调用方据此回滚并继续运行）。
type Handler interface {
	Takeover(force bool, peer Peer, reply func(Result) error)
}

// Server 是被接管方的监听句柄。
type Server interface {
	SockPath() string
	Close() error
}

// Host 是运行实例的本地注册与监听设施，由前台实现（tanya 在 cli）。
type Host interface {
	TTYName() string
	Start(handler Handler) (Server, error)
	Register(Entry) error
}

// HostFactory 按工作区 run 目录构造 Host（/switch 后重建）。
type HostFactory func(runDir string) Host
