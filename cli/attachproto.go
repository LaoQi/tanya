// 运行实例登记与本地接管控制协议（被接管方监听、接管方发起）：本文件是线上帧类型与常量，
// 数据契约在 types 包，工作区域内的实例通过 run 目录互相发现。
package cli

import (
	"encoding/json"
	"net"
	"time"

	"github.com/LaoQi/tanya/types"
)

type (
	Hello   = types.Hello
	Request = types.Request
	Result  = types.Result
	Peer    = types.Peer
	Handler = types.Handler
)

const (
	Magic   = types.Magic
	Version = types.Version

	HandshakeTimeout = types.HandshakeTimeout
	WriteTimeout     = types.WriteTimeout
	ProbeTimeout     = types.ProbeTimeout

	CodeNoSave     = types.CodeNoSave
	CodeReadOnly   = types.CodeReadOnly
	CodeInProgress = types.CodeInProgress
	CodeNoSession  = types.CodeNoSession
	CodeIOError    = types.CodeIOError
	CodeVersion    = types.CodeVersion
	CodeBadRequest = types.CodeBadRequest

	MsgBadMagic     = types.MsgBadMagic
	MsgBadVersion   = types.MsgBadVersion
	MsgPeerGone     = types.MsgPeerGone
	MsgDial         = types.MsgDial
	MsgListen       = types.MsgListen
	MsgForceTimeout = types.MsgForceTimeout
)

// peer 是连接本身的权利：对端关闭时 gone 关闭。
type peer struct{ gone <-chan struct{} }

func (p peer) Gone() <-chan struct{} { return p.gone }

type message struct {
	Hello    *Hello   `json:"hello,omitempty"`
	Takeover *Request `json:"takeover,omitempty"`
	Result   *Result  `json:"result,omitempty"`
}

type conn struct {
	net.Conn
	dec *json.Decoder
	enc *json.Encoder
}

func newConn(c net.Conn) *conn {
	return &conn{Conn: c, dec: json.NewDecoder(c), enc: json.NewEncoder(c)}
}

func (c *conn) send(m message) error {
	if err := c.SetWriteDeadline(time.Now().Add(WriteTimeout)); err != nil {
		return err
	}
	return c.enc.Encode(m)
}

func (c *conn) recv() (message, error) {
	var m message
	err := c.dec.Decode(&m)
	return m, err
}
