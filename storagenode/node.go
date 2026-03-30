package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"project-1-bay-bridge/messages"
)

type StorageNode struct {
	nodeID            string
	address           string
	storageDir        string
	controllerHandler *messages.MessageHandler // persistent connection to controller

	mu sync.Mutex
	requestsHandled int64
}

func NewStorageNode(nodeID, address, storageDir string) *StorageNode {
	return &StorageNode{
		nodeID:     nodeID,
		address:    address,
		storageDir: storageDir,
	}
}
// Heartbeat: This method constructs a Heartbeat message containing the node's ID, address, free space, and number of requests handled, and sends it to the controller using the persistent connection. The controller can use this information to monitor the health and load of the storage node.
// Heartbeat sends a heartbeat message to the controller with the current status of the node.
func (s *StorageNode) incrementRequests() {
	atomic.AddInt64(&s.requestsHandled, 1)
}
// getRequestsHandled returns the total number of requests handled by this node, as tracked by the incrementRequests method.
func (s *StorageNode) getRequestsHandled() int64 {
	return atomic.LoadInt64(&s.requestsHandled)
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
