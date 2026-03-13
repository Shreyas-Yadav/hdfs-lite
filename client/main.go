package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"

	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

func connectToController(addr string) (*messages.MessageHandler, net.Conn, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	handler := messages.NewMessageHandler(conn)
	return handler, conn, nil
}

func connectToStorageNode(addr string) (*messages.MessageHandler, net.Conn, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	handler := messages.NewMessageHandler(conn)
	return handler, conn, nil
}

func storeFile(controllerAddr, filename string, fileSize int64, chunkSize, numChunks int32) error {
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	req := &pb.StoreFileRequest{
		Filename:  filename,
		FileSize:  fileSize,
		ChunkSize: chunkSize,
		NumChunks: numChunks,
	}

	if err := handler.SendStoreFileRequest(req); err != nil {
		return fmt.Errorf("failed to send StoreFileRequest: %w", err)
	}

	res, err := handler.ReceiveStoreFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive StoreFileResponse: %w", err)
	}

	if !res.Ok {
		return fmt.Errorf("controller rejected store request: %s", res.Message)
	}

	log.Printf("controller response: %s", res.Message)

	for _, p := range res.Placements {
		if len(p.Nodes) == 0 {
			return fmt.Errorf("no node assigned for chunk %d", p.ChunkIndex)
		}

		nodeAddr := p.Nodes[0].Address
		log.Printf("chunk %d -> %s", p.ChunkIndex, nodeAddr)

		storageHandler, storageConn, err := connectToStorageNode(nodeAddr)
		if err != nil {
			return fmt.Errorf("failed to connect to storage node %s: %w", nodeAddr, err)
		}

		fakeData := []byte(fmt.Sprintf("DATA for %s chunk %d", filename, p.ChunkIndex))

		if err := storageHandler.SendStoreChunkRequest(&pb.StoreChunkRequest{
			Filename:   filename,
			ChunkIndex: p.ChunkIndex,
			Data:       fakeData,
		}); err != nil {
			storageConn.Close()
			return fmt.Errorf("failed to send StoreChunkRequest: %w", err)
		}

		ack, err := storageHandler.ReceiveStoreChunkResponse()
		storageConn.Close()
		if err != nil {
			return fmt.Errorf("failed to receive StoreChunkResponse: %w", err)
		}

		if !ack.Ok {
			return fmt.Errorf("storage node failed to store chunk %d: %s", p.ChunkIndex, ack.Message)
		}

		log.Printf("stored chunk %d successfully", p.ChunkIndex)
	}

	return nil
}

func getFileMetadata(controllerAddr, filename string) error {
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.SendGetFileRequest(&pb.GetFileRequest{
		Filename: filename,
	}); err != nil {
		return fmt.Errorf("failed to send GetFileRequest: %w", err)
	}

	res, err := handler.ReceiveGetFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive GetFileResponse: %w", err)
	}

	if !res.Ok {
		return fmt.Errorf("controller error: %s", res.Message)
	}

	log.Printf("file=%s num_chunks=%d", filename, res.NumChunks)
	for _, p := range res.Placements {
		addresses := make([]string, 0, len(p.Nodes))
		for _, n := range p.Nodes {
			addresses = append(addresses, fmt.Sprintf("%s(%s)", n.NodeId, n.Address))
		}
		log.Printf("chunk %d -> %s", p.ChunkIndex, strings.Join(addresses, ", "))
	}

	return nil
}

func printUsage() {
	fmt.Println("Usage:")
	fmt.Println("  ./client store <controller-address> <filename> <file-size> <chunk-size> <num-chunks>")
	fmt.Println("  ./client getmeta <controller-address> <filename>")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ./client store orion01:25000 test.txt 300 100 3")
	fmt.Println("  ./client getmeta orion01:25000 test.txt")
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "store":
		if len(os.Args) != 7 {
			printUsage()
			os.Exit(1)
		}

		controllerAddr := os.Args[2]
		filename := os.Args[3]

		fileSize, err := strconv.ParseInt(os.Args[4], 10, 64)
		if err != nil {
			log.Fatalf("invalid file-size: %v", err)
		}

		chunkSizeInt, err := strconv.Atoi(os.Args[5])
		if err != nil {
			log.Fatalf("invalid chunk-size: %v", err)
		}

		numChunksInt, err := strconv.Atoi(os.Args[6])
		if err != nil {
			log.Fatalf("invalid num-chunks: %v", err)
		}

		if err := storeFile(controllerAddr, filename, fileSize, int32(chunkSizeInt), int32(numChunksInt)); err != nil {
			log.Fatal(err)
		}
		log.Println("store completed")

	case "getmeta":
		if len(os.Args) != 4 {
			printUsage()
			os.Exit(1)
		}

		controllerAddr := os.Args[2]
		filename := os.Args[3]

		if err := getFileMetadata(controllerAddr, filename); err != nil {
			log.Fatal(err)
		}

	default:
		log.Fatalf("unknown command %q", command)
	}
}
