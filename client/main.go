package main

import (
	"fmt"
	"net"
	"os"
	"strconv"

	"project-1-bay-bridge/logger"
	"project-1-bay-bridge/messages"
)

var log = logger.New("client")

func connectToController(addr string) (*messages.MessageHandler, net.Conn, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	return messages.NewMessageHandler(conn), conn, nil
}

func connectToStorageNode(addr string) (*messages.MessageHandler, net.Conn, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	return messages.NewMessageHandler(conn), conn, nil
}

// connectRaw returns a plain net.Conn for callers that build their own MessageHandler.
func connectRaw(addr string) (net.Conn, error) {
	return net.Dial("tcp", addr)
}

func printUsage() {
	fmt.Println("Usage:")
	fmt.Println("  ./client store   <controller-address> <filepath> <chunk-size-bytes>")
	fmt.Println("  ./client get     <controller-address> <filename> <output-path>")
	fmt.Println("  ./client getmeta <controller-address> <filename>")
	fmt.Println("  ./client delete  <controller-address> <filename>")
	fmt.Println("  ./client ls      <controller-address>")
	fmt.Println("  ./client nodes   <controller-address>")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ./client store   orion01:25000 ./video.mp4 1048576")
	fmt.Println("  ./client get     orion01:25000 video.mp4 ./retrieved.mp4")
	fmt.Println("  ./client getmeta orion01:25000 video.mp4")
	fmt.Println("  ./client delete  orion01:25000 video.mp4")
	fmt.Println("  ./client ls      orion01:25000")
	fmt.Println("  ./client nodes   orion01:25000")
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	logFile := "logs/client.log"
	if err := os.MkdirAll("logs", 0755); err == nil {
		if err := log.SetOutputFile(logFile); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not open log file: %v\n", err)
		}
	}

	switch os.Args[1] {
	case "store":
		if len(os.Args) != 5 {
			printUsage()
			os.Exit(1)
		}
		controllerAddr := os.Args[2]
		filePath := os.Args[3]
		chunkSize, err := strconv.Atoi(os.Args[4])
		if err != nil || chunkSize <= 0 {
			log.Fatal("invalid chunk-size: %v", err)
		}
		if err := storeFile(controllerAddr, filePath, int32(chunkSize)); err != nil {
			log.Fatal("%v", err)
		}
		log.Info("store completed successfully")

	case "get":
		if len(os.Args) != 5 {
			printUsage()
			os.Exit(1)
		}
		if err := getFile(os.Args[2], os.Args[3], os.Args[4]); err != nil {
			log.Fatal("%v", err)
		}
		log.Info("get completed successfully")

	case "getmeta":
		if len(os.Args) != 4 {
			printUsage()
			os.Exit(1)
		}
		if err := getFileMetadata(os.Args[2], os.Args[3]); err != nil {
			log.Fatal("%v", err)
		}

	case "delete":
		if len(os.Args) != 4 {
			printUsage()
			os.Exit(1)
		}
		if err := deleteFile(os.Args[2], os.Args[3]); err != nil {
			log.Fatal("%v", err)
		}
		log.Info("delete completed successfully")


	case "ls":
		if len(os.Args) != 3 {
			printUsage()
			os.Exit(1)
		}
		if err := listFiles(os.Args[2]); err != nil {
			log.Fatal("%v", err)
		}

	case "nodes":
		if len(os.Args) != 3 {
			printUsage()
			os.Exit(1)
		}
		if err := listNodes(os.Args[2]); err != nil {
			log.Fatal("%v", err)
		}
	default:
		log.Fatal("unknown command %q", os.Args[1])
	}
}
