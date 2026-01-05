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

type Chat struct {
	Name   string
	Users  []User
	Banned map[string]time.Time
}

type User struct {
	Conn        net.Conn
	Chat        string
	LastMessage time.Time
	StrikeCount int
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
