package messages

import "net"

type Message struct {
	Text []byte
	Conn net.Conn
	Type MessageType
}

type MessageType int

const (
	ClientConnected MessageType = iota + 1
	ClientDisconnected
	NewMessage
)
