package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"project-1-bay-bridge/logger"
	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

var log = logger.New("storagenode")

type StorageNode struct {
	nodeID            string
	address           string
	storageDir        string
	controllerHandler *messages.MessageHandler // persistent connection to controller

	mu sync.Mutex
}

func NewStorageNode(nodeID, address, storageDir string) *StorageNode {
	return &StorageNode{
		nodeID:     nodeID,
		address:    address,
		storageDir: storageDir,
	}
}

func chunkKey(filename string, chunkIndex int32) string {
	return fmt.Sprintf("%s_chunk_%d", filename, chunkIndex)
}

func (s *StorageNode) chunkPath(filename string, chunkIndex int32) string {
	return filepath.Join(s.storageDir, chunkKey(filename, chunkIndex))
}

func (s *StorageNode) storeChunk(filename string, chunkIndex int32, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.chunkPath(filename, chunkIndex)
	return os.WriteFile(path, data, 0644)
}

func (s *StorageNode) getChunk(filename string, chunkIndex int32) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := s.chunkPath(filename, chunkIndex)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return data, true
}

// registerWithController opens a persistent TCP connection to the controller,
// sends RegisterNode, and stores the handler for future use (e.g. heartbeats).
func (s *StorageNode) registerWithController(controllerAddr string) error {
	conn, err := net.Dial("tcp", controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	// Note: connection is intentionally kept open — stored in s.controllerHandler

	handler := messages.NewMessageHandler(conn)

	if err := handler.Send(&pb.RegisterNode{
		Node: &pb.NodeInfo{
			NodeId:  s.nodeID,
			Address: s.address,
		},
	}); err != nil {
		conn.Close()
		return fmt.Errorf("failed to send RegisterNode: %w", err)
	}

	ack, err := handler.ReceiveRegisterAck()
	if err != nil {
		conn.Close()
		return fmt.Errorf("failed to receive RegisterAck: %w", err)
	}

	if !ack.Ok {
		conn.Close()
		return fmt.Errorf("controller rejected registration: %s", ack.Message)
	}

	log.Info("registered with controller: %s", ack.Message)
	s.controllerHandler = handler
	return nil
}

// handleControllerMessages keeps the controller connection alive and processes
// any messages sent from the controller (placeholder for heartbeat responses, etc.)
func (s *StorageNode) handleControllerMessages() {
	for {
		msg, err := s.controllerHandler.ReadMsg()
		if err != nil {
			log.Info("controller connection closed: %v", err)
			return
		}
		log.Debug("received message from controller: %T", msg.Msg)
	}
}

func handleStorageConnection(conn net.Conn, node *StorageNode) {
	defer conn.Close()

	handler := messages.NewMessageHandler(conn)

	for {
		msg, err := handler.ReadMsg()
		if err != nil {
			log.Debug("client connection closed: %v", err)
			return
		}

		switch m := msg.Msg.(type) {

		case *pb.Wrapper_StoreChunkReq:
			req := m.StoreChunkReq
			if req == nil {
				_ = handler.Send(&pb.StoreChunkResponse{Ok: false, Message: "nil StoreChunkRequest"})
				continue
			}

			if err := node.storeChunk(req.Filename, req.ChunkIndex, req.Data); err != nil {
				log.Error("failed to store chunk %d of %s: %v", req.ChunkIndex, req.Filename, err)
				_ = handler.Send(&pb.StoreChunkResponse{Ok: false, Message: "failed to store chunk"})
				continue
			}

			log.Info("stored chunk: file=%s chunk=%d bytes=%d", req.Filename, req.ChunkIndex, len(req.Data))

			if err := handler.Send(&pb.StoreChunkResponse{Ok: true, Message: "chunk stored"}); err != nil {
				log.Error("failed to send StoreChunkResponse: %v", err)
				return
			}

		case *pb.Wrapper_GetChunkReq:
			req := m.GetChunkReq
			if req == nil {
				_ = handler.Send(&pb.StoreChunkResponse{Ok: false, Message: "nil GetChunkRequest"})
				continue
			}

			data, ok := node.getChunk(req.Filename, req.ChunkIndex)
			if !ok {
				log.Warn("chunk not found: file=%s chunk=%d", req.Filename, req.ChunkIndex)
				// Send StoreChunkResponse with Ok=false so the client can detect the error
				// instead of receiving ChunkData with nil bytes and silently producing a corrupt file.
				if err := handler.Send(&pb.StoreChunkResponse{
					Ok:      false,
					Message: fmt.Sprintf("chunk %d of %s not found", req.ChunkIndex, req.Filename),
				}); err != nil {
					log.Error("failed to send error response: %v", err)
					return
				}
				continue
			}

			log.Info("serving chunk: file=%s chunk=%d bytes=%d", req.Filename, req.ChunkIndex, len(data))

			if err := handler.Send(&pb.ChunkData{
				Filename:   req.Filename,
				ChunkIndex: req.ChunkIndex,
				Data:       data,
			}); err != nil {
				log.Error("failed to send ChunkData: %v", err)
				return
			}

		default:
			log.Warn("unknown message type: %T", msg.Msg)
			return
		}
	}
}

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
	go node.handleControllerMessages()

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
