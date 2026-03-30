package main

import (
	"fmt"
	"net"
	"os"
	"strings"

	"project-1-bay-bridge/logger"
)

var log = logger.New("storagenode")

func main() {
	if len(os.Args) < 4 || len(os.Args) > 5 {
		fmt.Println("Usage: ./storagenode <port> <storage-dir> <controller-address> [host]")
		fmt.Println("Example (cluster): ./storagenode 25001 ./data orion01:25000")
		fmt.Println("Example (local):   ./storagenode 25001 ./data localhost:25000 localhost")
		os.Exit(1)
	}

	port := os.Args[1]
	storageDir := os.Args[2]
	controllerAddr := os.Args[3]

	// Optional 4th arg overrides the advertised host.
	// On the cluster, hostname resolves fine so no override needed.
	// Locally, pass "localhost" so clients can reach the node.
	var host string
	if len(os.Args) == 5 {
		host = os.Args[4]
	} else {
		hostname, err := os.Hostname()
		if err != nil {
			log.Fatal("failed to get hostname: %v", err)
		}
		host = strings.Split(hostname, ".")[0]
	}

	if err := os.MkdirAll(storageDir, 0755); err != nil {
		log.Fatal("failed to create storage directory %s: %v", storageDir, err)
	}

	logFile := fmt.Sprintf("logs/storagenode-%s.log", port)
	if err := os.MkdirAll("logs", 0755); err == nil {
		if err := log.SetOutputFile(logFile); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not open log file: %v\n", err)
		}
	}

	address := fmt.Sprintf("%s:%s", host, port)
	nodeID := fmt.Sprintf("%s:%s", host, port)

	node := NewStorageNode(nodeID, address, storageDir)

	if err := node.registerWithController(controllerAddr); err != nil {
		log.Fatal("failed to register with controller: %v", err)
	}

	// Keep the controller connection alive in background
	// go node.handleControllerMessages()
	go node.heartbeatLoop()
	
	listenAddr := fmt.Sprintf(":%s", port)
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatal("failed to listen on %s: %v", listenAddr, err)
	}
	defer listener.Close()

	log.Info("storage node %s listening on %s, storing data in %s", nodeID, address, storageDir)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Error("accept error: %v", err)
			continue
		}
		go handleStorageConnection(conn, node)
	}
}
