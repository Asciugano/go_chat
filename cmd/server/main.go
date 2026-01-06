package main

import (
	"fmt"
	"log"
	"net"
	"time"
	"unicode/utf8"
)

const (
	Port        = "4444"
	SafeMode    = true
	MessageRate = 1.0
	BanLimit    = 10 * 60.0
	StrikeLimit = 10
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
	if s.Banned != nil {
		s.Strike()
		if s.Striked >= BanLimit {
			s.Banned = time.Now()
			return true
		}
	}
	return false
}

type Server struct {
	Chats map[string]Chat
}

func (s *Server) ClientConnected(author net.Conn, chatName, userName string) {
	authorAddr := author.RemoteAddr().(*net.TCPAddr)
	now := time.Now()

	if sinner := s.Chats[chatName].Sinners[authorAddr]; sinner != nil {
		if bannedAt := sinner.Banned; bannedAt != nil {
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
			log.Printf("[INFO]: client %s sent %s", sensitive(author.Addr.String()), string(buf[:n]))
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
				log.Printf("[ERROR]: could not close the connection of %s: %s", sensitive(client.Addr.String()), sensitive(err.Error()))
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

func server(msgs chan Message) {
	clients := map[string]*User{}
	bannedUsers := map[string]time.Time{}
	for {
		msg := <-msgs
		switch msg.Type {
		case ClientConnected:
			addr := msg.Author.Conn.RemoteAddr().(*net.TCPAddr)
			bannedAt, banned := bannedUsers[addr.IP.String()]
			now := time.Now()
			if banned {
				if now.Sub(bannedAt).Seconds() >= BanLimit {
					delete(bannedUsers, addr.IP.String())
					banned = false
				}
			}

			if !banned {
				log.Printf("Client %s connected", sensitive(addr.String()))
				clients[msg.Author.Conn.RemoteAddr().String()] = &User{
					Conn:        msg.Author.Conn,
					LastMessage: time.Now(),
				}
			} else {
				msg.Author.Conn.Write(fmt.Appendf(nil, "You are banned: %f secs left\n", BanLimit-now.Sub(bannedAt).Seconds()))
				msg.Author.Conn.Close()
			}
		case ClientDisconnected:
			addr := msg.Author.Conn.RemoteAddr().(*net.TCPAddr)
			log.Printf("Client %s disconnected", sensitive(addr.String()))
			delete(clients, addr.String())
		case NewMessage:
			authorAddr := msg.Author.Conn.RemoteAddr().(*net.TCPAddr)
			author := clients[authorAddr.String()]
			now := time.Now()
			if author != nil {
				if now.Sub(author.LastMessage).Seconds() >= MessageRate {
					if utf8.ValidString(string(msg.Text)) {
						author.LastMessage = now
						author.StrikeCount = 0
						log.Printf("Client %s sent message %s", sensitive(authorAddr.String()), msg.Text)
						for _, client := range clients {
							if client.Conn.RemoteAddr().String() != authorAddr.String() {
								client.Conn.Write(msg.Text)
							}
						}
					} else {
						author.StrikeCount += 1
						if author.StrikeCount >= StrikeLimit {
							bannedUsers[authorAddr.IP.String()] = now
							author.Conn.Write([]byte("You are banned\n"))
							author.Conn.Close()
						}
					}
				} else {
					author.StrikeCount += 1
					if author.StrikeCount >= StrikeLimit {
						bannedUsers[authorAddr.IP.String()] = now
						author.Conn.Write([]byte("You are banned\n"))
						author.Conn.Close()
					}
				}
			} else {
				msg.Author.Conn.Close()
			}
		}
	}
}

func client(conn net.Conn, msgs chan Message) {
	buffer := make([]byte, 64)
	for {
		n, err := conn.Read(buffer)
		if err != nil {
			conn.Close()
			msgs <- Message{
				Type: ClientDisconnected,
				Author: User{
					Conn: conn,
				},
			}
			return
		}
		msgs <- Message{
			Type: NewMessage,
			Text: buffer[:n],
			Author: User{
				Conn: conn,
			},
		}
	}
}

func main() {
	ln, err := net.Listen("tcp", ":"+Port)
	if err != nil {
		log.Fatalf("Could not listen to epic port %s: %s\n", Port, sensitive(err.Error()))
	}
	log.Printf("Listening to TCP connections on port %s ...\n", Port)

	msgs := make(chan Message)
	go server(msgs)

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("Could not accept a connection: %s\n", sensitive(err.Error()))
			continue
		}
		msgs <- Message{
			Type: ClientConnected,
			Author: User{
				Conn: conn,
			},
		}
		go client(conn, msgs)
	}
}
