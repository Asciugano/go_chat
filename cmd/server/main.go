package main

import (
	"fmt"
	"log"
	"net"
	"time"
	"unicode/utf8"

	"github.com/Asciugano/go_chat/internal/messages"
	"github.com/Asciugano/go_chat/internal/users"
)

const (
	Port        = "4444"
	SafeMode    = true
	MessageRate = 1.0
	BanLimit    = 10 * 60.0
	StrikeLimit = 10
)

func sensitive(message string) string {
	if SafeMode {
		return "[REDACTED]"
	} else {
		return message
	}
}

func server(msgs chan messages.Message) {
	clients := map[string]*users.User{}
	bannedUsers := map[string]time.Time{}
	for {
		msg := <-msgs
		switch msg.Type {
		case messages.ClientConnected:
			addr := msg.Conn.RemoteAddr().(*net.TCPAddr)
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
				clients[msg.Conn.RemoteAddr().String()] = &users.User{
					Conn:        msg.Conn,
					LastMessage: time.Now(),
				}
			} else {
				msg.Conn.Write(fmt.Appendf(nil, "You are banned: %f secs left\n", BanLimit-now.Sub(bannedAt).Seconds()))
				msg.Conn.Close()
			}
		case messages.ClientDisconnected:
			addr := msg.Conn.RemoteAddr().(*net.TCPAddr)
			log.Printf("Client %s disconnected", sensitive(addr.String()))
			delete(clients, addr.String())
		case messages.NewMessage:
			authorAddr := msg.Conn.RemoteAddr().(*net.TCPAddr)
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
				msg.Conn.Close()
			}
		}
	}
}

func client(conn net.Conn, msgs chan messages.Message) {
	buffer := make([]byte, 64)
	for {
		n, err := conn.Read(buffer)
		if err != nil {
			conn.Close()
			msgs <- messages.Message{
				Type: messages.ClientDisconnected,
				Conn: conn,
			}
			return
		}
		msgs <- messages.Message{
			Type: messages.NewMessage,
			Text: buffer[:n],
			Conn: conn,
		}
	}
}

func main() {
	ln, err := net.Listen("tcp", ":"+Port)
	if err != nil {
		log.Fatalf("Could not listen to epic port %s: %s\n", Port, sensitive(err.Error()))
	}
	log.Printf("Listening to TCP connections on port %s ...\n", Port)

	msgs := make(chan messages.Message)
	go server(msgs)

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("Could not accept a connection: %s\n", sensitive(err.Error()))
			continue
		}
		msgs <- messages.Message{
			Type: messages.ClientConnected,
			Conn: conn,
		}
		go client(conn, msgs)
	}
}
