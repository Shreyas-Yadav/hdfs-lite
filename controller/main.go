package main

import (
	"fmt"
	"net"
	"os"

	"project-1-bay-bridge/logger"
)

var log = logger.New("controller")

func main() {
	if len(os.Args) != 2 {
		fmt.Println("Usage: ./controller <listen-port>")
		fmt.Println("Example: ./controller 25000")
		os.Exit(1)
	}

	port := os.Args[1]
	listenAddr := fmt.Sprintf(":%s", port)

	logFile := fmt.Sprintf("logs/controller-%s.log", port)
	if err := os.MkdirAll("logs", 0755); err == nil {
		if err := log.SetOutputFile(logFile); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not open log file: %v\n", err)
		}
	}

	controller := NewController("controller_state.json")

	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatal("failed to listen on %s: %v", listenAddr, err)
	}
	defer listener.Close()

	log.Info("controller listening on %s", listenAddr)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Error("accept error: %v", err)
			continue
		}
		go handleConnection(conn, controller)
	}
}
