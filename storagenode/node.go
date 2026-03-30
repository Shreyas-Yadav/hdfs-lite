package main

import (
	"crypto/sha256"
	"encoding/hex"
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

func (s *StorageNode) checksumPath(filename string, chunkIndex int32) string {
	return s.chunkPath(filename, chunkIndex) + ".checksum"
}

func computeChecksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *StorageNode) storeChunk(filename string, chunkIndex int32, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	chunkPath := s.chunkPath(filename, chunkIndex)
	checksumPath := s.checksumPath(filename, chunkIndex)

	if err := os.WriteFile(chunkPath, data, 0644); err != nil {
		return err
	}

	checksum := computeChecksum(data)
	if err := os.WriteFile(checksumPath, []byte(checksum), 0644); err != nil {
		return err
	}

	return nil
}

func (s *StorageNode) getChunk(filename string, chunkIndex int32) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	chunkPath := s.chunkPath(filename, chunkIndex)
	data, err := os.ReadFile(chunkPath)
	if err != nil {
		return nil, false
	}

	return data, true
}

func (s *StorageNode) verifyChunkChecksum(filename string, chunkIndex int32, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	checksumPath := s.checksumPath(filename, chunkIndex)

	storedChecksumBytes, err := os.ReadFile(checksumPath)
	if err != nil {
		return fmt.Errorf("failed to read checksum file: %w", err)
	}

	storedChecksum := string(storedChecksumBytes)
	actualChecksum := computeChecksum(data)

	if storedChecksum != actualChecksum {
		return fmt.Errorf("checksum mismatch: stored=%s actual=%s", storedChecksum, actualChecksum)
	}

	return nil
}