package main

import (
	"log"
	"net"
)

func Sensitive(msg string) string {
	if SAFE_MODE {
		return "[REDACTED]"
	}

	return msg
}

const (
	SAFE_MODE = true
	PORT      = "4444"
)

func main() {
	listener, err := net.Listen("tcp", ":"+PORT)
	if err != nil {
		log.Fatalf("[ERROR]: could not start the server on port: %s: %s\n", PORT, err)
	}
	log.Printf("[INFO]: server is listening on port: %s\n", PORT)

	defer listener.Close()

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("[ERROR]: could not accept %s: %s\n", Sensitive(conn.LocalAddr().String()), err)
		}

		log.Printf("[INFO]: %s connected\n", Sensitive(conn.LocalAddr().String()))

		n, err := conn.Write([]byte("Hello Man\n"))
		if err != nil {
			log.Printf("[ERROR]: could not send the welcome message to %s: %s\n", Sensitive(conn.LocalAddr().String()), err)
		}
		if n <= 0 {
			log.Printf("[ERROR]: could not send the welcome message to %s: %s\n", Sensitive(conn.LocalAddr().String()), err)
		}
	}
}
