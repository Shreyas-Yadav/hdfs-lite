package main

import (
	"syscall"
	"time"

	pb "project-1-bay-bridge/proto"
)

func (s *StorageNode) freeSpaceBytes() int64 {
	var stat syscall.Statfs_t
	err := syscall.Statfs(s.storageDir, &stat)
	if err != nil {
		return -1
	}
	return int64(stat.Bavail) * int64(stat.Bsize)
}

func (s *StorageNode) sendHeartbeat() error {
	hb := &pb.Heartbeat{
		NodeId:          s.nodeID,
		Address:         s.address,
		FreeSpaceBytes:  s.freeSpaceBytes(),
		RequestsHandled: s.getRequestsHandled(),
	}

	if err := s.controllerHandler.Send(hb); err != nil {
		return err
	}

	ack, err := s.controllerHandler.ReceiveHeartbeatAck()
	if err != nil {
		return err
	}
	if !ack.Ok {
		log.Warn("heartbeat rejected: %s", ack.Message)
		return nil
	}

	log.Debug("heartbeat sent: free=%d requests=%d", hb.FreeSpaceBytes, hb.RequestsHandled)
	return nil
}

func (s *StorageNode) heartbeatLoop() {
	// Send a heartbeat immediately on startup, then every 5 seconds
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		if err := s.sendHeartbeat(); err != nil {
			log.Warn("heartbeat failed: %v", err)
			return
		}
	}
}