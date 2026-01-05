package users

import (
	"net"
)

type Color string

const (
	ColorPurple Color = "PURPLE"
	ColorYellow Color = "YELLOW"
	ColorGreen  Color = "GREEN"
	ColorRed    Color = "RED"
	ColorBlue   Color = "BULE"
)

type User struct {
	Conn     net.TCPAddr
	UserName string
	Chat     string
	Color    Color
}

func (u *User) SendMessage([]byte) (bool, error) {
	return true, nil
}

func newUser(userName string) *User {
	return &User{
		UserName: userName,
	}
}
