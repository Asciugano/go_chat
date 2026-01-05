package messages

import "net"

type Message struct {
	text   []byte
	author net.Addr
}
