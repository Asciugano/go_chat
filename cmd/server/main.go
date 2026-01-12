package main

import (
	"fmt"
	"log"
	"net"
	"time"
	"unicode/utf8"
)

const (
	Port         = "4444"
	SafeMode     = true
	MessageRate  = 1.0
	BanLimit     = 10 * 60.0
	StrikeLimit  = 10
	SlowrisLimit = time.Microsecond * 200
	DefaultChat  = "default"
)

type Sinner struct {
	Striked int
	Banned  time.Time
}

func NewSinner() *Sinner {
	return &Sinner{
		Striked: 0,
	}
}

func (s *Sinner) Forgive() {
	s.Striked = 0
}

func (s *Sinner) Strike() bool {
	if s.Banned.IsZero() {
		s.Strike()
		if s.Striked >= BanLimit {
			s.Banned = time.Now()
			return true
		}
	}
	return false
}

type Server struct {
	Chats map[string]*Chat
}

func (s *Server) ClientConnected(author net.Conn, chatName, userName string) {
	authorAddr := author.RemoteAddr().(*net.TCPAddr)
	now := time.Now()

	if sinner := s.Chats[chatName].Sinners[authorAddr]; sinner != nil {
		if bannedAt := sinner.Banned; bannedAt.IsZero() {
			diff := now.Sub(bannedAt)
			if diff < BanLimit {
				secs := (BanLimit - float64(bannedAt.Second()))
				log.Printf("[INFO]: user %s tried to connect, but is banned for %.3f\n", sensitive(authorAddr.String()), secs)
				author.Write(fmt.Appendf(nil, "You are banned: %.3f secs left\n", secs))
				author.Close()
			} else {
				sinner.Forgive()
			}
		}
	} else {
		log.Printf("client %s connected", sensitive(authorAddr.String()))
		s.Chats[chatName].Users[userName] = &User{
			Conn:        author,
			LastMessage: now,
			ConnectedAt: now,
			Addr:        authorAddr,
		}
	}
}

func (s *Server) ClientRead(chatName, userName string) {
	if author := s.Chats[chatName].Users[userName]; author != nil {
		buf := make([]byte, 64)
		n, err := author.Conn.Read(buf)
		if err != nil {
			log.Printf("[ERROR]: could not read message for %s: %s", sensitive(author.Addr.String()), sensitive(err.Error()))
			delete(s.Chats[chatName].Users, userName)

			return
		}
		if n <= 0 {
			log.Printf("[INFO]: client %s disconnected\n", sensitive(author.Addr.String()))
			delete(s.Chats[chatName].Users, userName)

			return
		}

		now := time.Now()
		diff := now.Sub(author.LastMessage)
		if diff < MessageRate {
			s.StrikeIP(chatName, author.Addr)

			return
		}

		s.Chats[chatName].Sinners[author.Addr] = NewSinner()
		s.Chats[chatName].Sinners[author.Addr].Forgive()
		author.LastMessage = now

		var msg string
		if utf8.Valid(buf[:n]) {
			msg = string(buf[:n])
		} else {
			// TODO: Strike
		}

		if author.UserName != "" {
			log.Printf("[INFO]: client %s sent %s to %s", sensitive(author.Addr.String()), string(buf[:n]), chatName)
			for userName, client := range s.Chats[chatName].Users {
				if userName != author.UserName {
					_, err := client.Conn.Write(fmt.Appendf(nil, "%s: %s", author.UserName, msg))
					if err != nil {
						log.Printf("[ERROR]: could not broadcast message to all the clients from %s: %s", sensitive(author.Addr.String()), sensitive(err.Error()))
					}
				}
			}
		} else {
			author.UserName = msg
			_, err := author.Conn.Write(fmt.Appendf(nil, "Welcome %s\n", author.UserName))
			if err != nil {
				log.Printf("[ERROR]: could not notify the client %s about invalid token: %s", sensitive(author.Addr.String()), sensitive(err.Error()))
			}
			err = author.Conn.Close()
			if err != nil {
				log.Printf("[ERROR]: could not close the connection of %s: %s", sensitive(author.Addr.String()), sensitive(err.Error()))
			}
			delete(s.Chats[chatName].Users, userName)
			s.StrikeIP(chatName, author.Addr)

			return
		}
	}
}

func (s *Server) StrikeIP(chatName string, ip *net.TCPAddr) {
	sinner := s.Chats[chatName].Sinners[ip]
	if sinner == nil {
		sinner = NewSinner()
	}

	if sinner.Strike() {
		log.Fatalf("[INFO]: IP %s got banned!\n", sensitive(ip.String()))
		for userName, client := range s.Chats[chatName].Users {
			if client.Addr == ip {
				_, err := client.Conn.Write([]byte("You are banned\n"))
				if err != nil {
					log.Printf("[ERROR]: could not send the banne message to %s: %s\n", sensitive(client.Addr.String()), sensitive(err.Error()))
					err := client.Conn.Close()
					if err != nil {
						log.Printf("[ERROR]: could not close the connection of %s: %s", sensitive(client.Addr.String()), sensitive(err.Error()))
					}

					delete(s.Chats[chatName].Users, userName)
				}
			}
		}
	}
}

func (s *Server) Update(chatName, userName string) {
	s.ClientRead(chatName, userName)
	for _, client := range s.Chats[chatName].Users {
		if client.UserName == "" {
			now := time.Now()
			diff := now.Sub(client.ConnectedAt)
			if diff > SlowrisLimit {
				s.Chats[chatName].Sinners[client.Addr] = NewSinner()
				err := client.Conn.Close()
				if err != nil {
					log.Printf("[ERROR]: could not close the connection of %s: %s", sensitive(client.Addr.String()), sensitive(err.Error()))
				}
			}
		}
	}
}

func (s *Server) CreateChat(chatName string, client *User) {
	if chat := s.Chats[chatName]; chat != nil {
		log.Printf("[INFO]: Impossible create a chat %s: Because there is already a chat witih this name", chatName)
	} else {
		s.Chats[chatName] = NewChat(chatName)
		if client != nil {
			s.ClientConnected(client.Conn, chatName, client.UserName)
		}
	}
}

func NewChat(chatName string) *Chat {
	return &Chat{
		Name:    chatName,
		Users:   make(map[string]*User),
		Sinners: make(map[*net.TCPAddr]*Sinner),
	}
}

type Chat struct {
	Name    string
	Users   map[string]*User
	Sinners map[*net.TCPAddr]*Sinner
}

type User struct {
	Conn        net.Conn
	Chat        string
	ConnectedAt time.Time
	LastMessage time.Time
	StrikeCount int
	Addr        *net.TCPAddr
	UserName    string
}

type Message struct {
	Text   []byte
	Author User
	To     Chat
	Type   MessageType
}

type MessageType int

const (
	ClientConnected MessageType = iota + 1
	ClientDisconnected
	NewMessage
)

func sensitive(message string) string {
	if SafeMode {
		return "[REDACTED]"
	} else {
		return message
	}
}

func main() {
	log.Printf("[INFO]: Created default Chat: %s", DefaultChat)
	address := fmt.Sprintf("0.0.0.0:%s", Port)
	ln, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatalf("[ERROR]: could not Listen on %s: %s", address, err)
	}

	defer ln.Close()

	log.Printf("[INFO]: Servr is listening on : %s", address)

	server := Server{
		Chats: make(map[string]*Chat),
	}
	server.CreateChat(DefaultChat, nil)
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("[ERROR]: could not accept the connection")
			continue
		}

		go func(c net.Conn) {
			server.ClientConnected(conn, DefaultChat, "test")
			time.Sleep(10 * time.Millisecond)
		}(conn)
	}
}
