package users

import (
	"net"
	"time"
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
	Conn        net.Conn
	UserName    string
	Chat        string
	Color       Color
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
