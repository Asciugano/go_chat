package users

import (
	"net"
	"time"

	"github.com/gdamore/tcell"
)

type Color string

type User struct {
	Conn        net.Conn
	UserName    string
	Chat        string
	Color       tcell.Color
	LastMessage time.Time
	StrikeCount int
}

func (u *User) SendMessage([]byte) (bool, error) {
	return true, nil
}

func newUser(userName string) *User {
	return &User{
		UserName: userName,
	}
}
