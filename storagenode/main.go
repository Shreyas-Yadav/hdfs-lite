package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"strings"

	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

type StorageNode struct {
	nodeID     string
	address    string
	storageDir string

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

func (s *StorageNode) registerWithController(controllerAddr string) error {
	conn, err := net.Dial("tcp", controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	handler := messages.NewMessageHandler(conn)

	req := &pb.RegisterNode{
		Node: &pb.NodeInfo{
			NodeId:  s.nodeID,
			Address: s.address,
		},
	}

	if err := handler.SendRegisterNode(req); err != nil {
		return fmt.Errorf("failed to send RegisterNode: %w", err)
	}

	ack, err := handler.ReceiveRegisterAck()
	if err != nil {
		return fmt.Errorf("failed to receive RegisterAck: %w", err)
	}

	if !ack.Ok {
		return fmt.Errorf("controller rejected registration: %s", ack.Message)
	}

	log.Printf("controller ack: %s", ack.Message)
	return nil
}

func handleStorageConnection(conn net.Conn, node *StorageNode) {
	defer conn.Close()

	handler := messages.NewMessageHandler(conn)

	for {
		msg, err := handler.Receive()
		if err != nil {
			log.Printf("storage connection closed / receive error: %v", err)
			return
		}

		switch m := msg.Msg.(type) {

		case *pb.Wrapper_StoreChunkReq:
			req := m.StoreChunkReq
			if req == nil {
				_ = handler.SendStoreChunkResponse(&pb.StoreChunkResponse{
					Ok:      false,
					Message: "nil StoreChunkRequest",
				})
				continue
			}

			err := node.storeChunk(req.Filename, req.ChunkIndex, req.Data)
			if err != nil {
				log.Printf("failed to store chunk: %v", err)
				_ = handler.SendStoreChunkResponse(&pb.StoreChunkResponse{
					Ok:      false,
					Message: "failed to store chunk",
				})
				continue
			}

			log.Printf("stored chunk: filename=%s chunk=%d bytes=%d",
				req.Filename, req.ChunkIndex, len(req.Data))

			if err := handler.SendStoreChunkResponse(&pb.StoreChunkResponse{
				Ok:      true,
				Message: "chunk stored",
			}); err != nil {
				log.Printf("failed to send StoreChunkResponse: %v", err)
				return
			}

		case *pb.Wrapper_GetChunkReq:
			req := m.GetChunkReq
			if req == nil {
				_ = handler.SendChunkData(&pb.ChunkData{
					Filename:   "",
					ChunkIndex: -1,
					Data:       nil,
				})
				continue
			}

			data, ok := node.getChunk(req.Filename, req.ChunkIndex)
			if !ok {
				log.Printf("chunk not found: filename=%s chunk=%d", req.Filename, req.ChunkIndex)
				if err := handler.SendChunkData(&pb.ChunkData{
					Filename:   req.Filename,
					ChunkIndex: req.ChunkIndex,
					Data:       nil,
				}); err != nil {
					log.Printf("failed to send ChunkData: %v", err)
					return
				}
				continue
			}

			if err := handler.SendChunkData(&pb.ChunkData{
				Filename:   req.Filename,
				ChunkIndex: req.ChunkIndex,
				Data:       data,
			}); err != nil {
				log.Printf("failed to send ChunkData: %v", err)
				return
			}

		default:
			log.Printf("unknown message type on storage node: %T", msg.Msg)
			return
		}
	}
}

func main() {
	if len(os.Args) != 4 {
		fmt.Println("Usage: ./storagenode <port> <storage-dir> <controller-address>")
		fmt.Println("Example: ./storagenode 25001 ./data orion01:25000")
		os.Exit(1)
	}

	port := os.Args[1]
	storageDir := os.Args[2]
	controllerAddr := os.Args[3]


	hostname, err := os.Hostname()
	if err != nil {
		log.Fatalf("failed to get hostname: %v", err)
	}

	hostname = strings.Split(hostname, ".")[0]



	if err := os.MkdirAll(storageDir, 0755); err != nil {
		log.Fatalf("failed to create storage directory %s: %v", storageDir, err)
	}

	address := fmt.Sprintf("%s:%s", hostname, port)
	nodeID := fmt.Sprintf("%s:%s", hostname, port)

	node := NewStorageNode(nodeID, address, storageDir)

	if err := node.registerWithController(controllerAddr); err != nil {
		log.Fatalf("failed to register node: %v", err)
	}

	listenAddr := fmt.Sprintf(":%s", port)

	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", listenAddr, err)
	}
	defer listener.Close()

	log.Printf("storage node %s listening on %s storing data in %s",
		node.nodeID, address, storageDir)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}

		go handleStorageConnection(conn, node)
	}
}
