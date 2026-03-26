package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"

	"project-1-bay-bridge/logger"
	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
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

func storeFile(controllerAddr, filePath string, chunkSize int32) error {
	// --- Step 1: Open file and compute metadata ---
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat file: %w", err)
	}

	fileSize := info.Size()
	filename := info.Name() // just the base name, not the full path

	if fileSize == 0 {
		return fmt.Errorf("cannot store empty file: %s", filename)
	}

	// ceil(fileSize / chunkSize)
	numChunks := int32((fileSize + int64(chunkSize) - 1) / int64(chunkSize))

	log.Info("storing %s: size=%d chunkSize=%d numChunks=%d", filename, fileSize, chunkSize, numChunks)

	// --- Step 2: Ask controller for chunk placement plan ---
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.StoreFileRequest{
		Filename:  filename,
		FileSize:  fileSize,
		ChunkSize: chunkSize,
		NumChunks: numChunks,
	}); err != nil {
		return fmt.Errorf("failed to send StoreFileRequest: %w", err)
	}

	res, err := handler.ReceiveStoreFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive StoreFileResponse: %w", err)
	}
	if !res.Ok {
		return fmt.Errorf("controller rejected store request: %s", res.Message)
	}

	log.Info("controller assigned %d chunk placements", len(res.Placements))

	// --- Step 3: Send each chunk to its assigned storage node ---
	buf := make([]byte, chunkSize)

	for _, placement := range res.Placements {
		if len(placement.Nodes) == 0 {
			return fmt.Errorf("no node assigned for chunk %d", placement.ChunkIndex)
		}

		// Read the next chunk from the file
		n, err := io.ReadFull(f, buf)
		if err != nil && err != io.ErrUnexpectedEOF {
			// ErrUnexpectedEOF is expected for the last chunk (smaller than chunkSize)
			return fmt.Errorf("failed to read chunk %d: %w", placement.ChunkIndex, err)
		}
		chunkData := buf[:n] // last chunk may be smaller than chunkSize

		nodeAddr := placement.Nodes[0].Address
		log.Debug("sending chunk %d (%d bytes) -> %s", placement.ChunkIndex, n, nodeAddr)

		storageHandler, storageConn, err := connectToStorageNode(nodeAddr)
		if err != nil {
			return fmt.Errorf("failed to connect to storage node %s: %w", nodeAddr, err)
		}

		if err := storageHandler.Send(&pb.StoreChunkRequest{
			Filename:   filename,
			ChunkIndex: placement.ChunkIndex,
			Data:       chunkData,
		}); err != nil {
			storageConn.Close()
			return fmt.Errorf("chunk %d: failed to send: %w", placement.ChunkIndex, err)
		}

		ack, err := storageHandler.ReceiveStoreChunkResponse()
		storageConn.Close()
		if err != nil {
			return fmt.Errorf("chunk %d: failed to receive ack: %w", placement.ChunkIndex, err)
		}
		if !ack.Ok {
			return fmt.Errorf("chunk %d: storage node rejected: %s", placement.ChunkIndex, ack.Message)
		}

		log.Info("chunk %d stored successfully on %s", placement.ChunkIndex, nodeAddr)
	}

	return nil
}

func getFileMetadata(controllerAddr, filename string) error {
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.GetFileRequest{Filename: filename}); err != nil {
		return fmt.Errorf("failed to send GetFileRequest: %w", err)
	}

	res, err := handler.ReceiveGetFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive GetFileResponse: %w", err)
	}
	if !res.Ok {
		return fmt.Errorf("controller error: %s", res.Message)
	}

	log.Info("file=%s num_chunks=%d", filename, res.NumChunks)
	for _, p := range res.Placements {
		addrs := make([]string, 0, len(p.Nodes))
		for _, n := range p.Nodes {
			addrs = append(addrs, fmt.Sprintf("%s(%s)", n.NodeId, n.Address))
		}
		log.Info("  chunk %d -> %s", p.ChunkIndex, strings.Join(addrs, ", "))
	}

	return nil
}

func printUsage() {
	fmt.Println("Usage:")
	fmt.Println("  ./client store   <controller-address> <filepath> <chunk-size-bytes>")
	fmt.Println("  ./client getmeta <controller-address> <filename>")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ./client store   orion01:25000 ./video.mp4 1048576")
	fmt.Println("  ./client getmeta orion01:25000 video.mp4")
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

	case "getmeta":
		if len(os.Args) != 4 {
			printUsage()
			os.Exit(1)
		}
		if err := getFileMetadata(os.Args[2], os.Args[3]); err != nil {
			log.Fatal("%v", err)
		}

	default:
		log.Fatal("unknown command %q", os.Args[1])
	}
}
