package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"project-1-bay-bridge/messages"
)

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
