package main

import (
	"fmt"
	"net"
	"os"

	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

// forwardChunk connects to the next replica node and sends the chunk with the
// remaining pipeline list (req.Replicas[1:]). Waits for ack before returning.
func forwardChunk(addr string, req *pb.StoreChunkRequest) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	h := messages.NewMessageHandler(conn)
	if err := h.Send(&pb.StoreChunkRequest{
		Filename:   req.Filename,
		ChunkIndex: req.ChunkIndex,
		Data:       req.Data,
		Replicas:   req.Replicas[1:], // strip the node we're forwarding to
	}); err != nil {
		return fmt.Errorf("send: %w", err)
	}

	ack, err := h.ReceiveStoreChunkResponse()
	if err != nil {
		return fmt.Errorf("ack: %w", err)
	}
	if !ack.Ok {
		return fmt.Errorf("replica rejected: %s", ack.Message)
	}
	return nil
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

			node.incrementRequests()

			if err := node.storeChunk(req.Filename, req.ChunkIndex, req.Data); err != nil {
				log.Error("failed to store chunk %d of %s: %v", req.ChunkIndex, req.Filename, err)
				_ = handler.Send(&pb.StoreChunkResponse{Ok: false, Message: "failed to store chunk"})
				continue
			}

			log.Info("stored chunk: file=%s chunk=%d bytes=%d", req.Filename, req.ChunkIndex, len(req.Data))

			// Pipeline replication: forward to next replica if any remain
			if len(req.Replicas) > 0 {
				next := req.Replicas[0]
				if err := forwardChunk(next.Address, req); err != nil {
					log.Error("pipeline forward to %s failed: %v", next.Address, err)
					_ = handler.Send(&pb.StoreChunkResponse{
						Ok:      false,
						Message: fmt.Sprintf("pipeline forward to %s failed: %v", next.Address, err),
					})
					continue
				}
				log.Info("chunk %d forwarded to %s (%d replicas remaining)",
					req.ChunkIndex, next.Address, len(req.Replicas)-1)
			}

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

			node.incrementRequests()

			data, ok := node.getChunk(req.Filename, req.ChunkIndex)
			if !ok {
				log.Warn("chunk not found: file=%s chunk=%d", req.Filename, req.ChunkIndex)
				if err := handler.Send(&pb.StoreChunkResponse{
					Ok:      false,
					Message: fmt.Sprintf("chunk %d of %s not found", req.ChunkIndex, req.Filename),
				}); err != nil {
					log.Error("failed to send error response: %v", err)
					return
				}
				continue
			}

			if err := node.verifyChunkChecksum(req.Filename, req.ChunkIndex, data); err != nil {
				log.Error("corruption detected for file=%s chunk=%d: %v", req.Filename, req.ChunkIndex, err)
				if err := handler.Send(&pb.StoreChunkResponse{
					Ok:      false,
					Message: fmt.Sprintf("chunk %d of %s failed checksum verification", req.ChunkIndex, req.Filename),
				}); err != nil {
					log.Error("failed to send checksum error response: %v", err)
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

		case *pb.Wrapper_DeleteFileReq:
			req := m.DeleteFileReq
			if req == nil || req.Filename == "" {
				_ = handler.Send(&pb.DeleteFileResponse{Ok: false, Message: "invalid delete request"})
				continue
			}

			node.incrementRequests()

			deletedAny := false
			for chunkIndex := 0; ; chunkIndex++ {
				chunkPath := node.chunkPath(req.Filename, int32(chunkIndex))
				checksumPath := node.checksumPath(req.Filename, int32(chunkIndex))

				err := os.Remove(chunkPath)
				if err != nil {
					if os.IsNotExist(err) {
						break
					}
					log.Error("delete failed for %s: %v", chunkPath, err)
					_ = handler.Send(&pb.DeleteFileResponse{Ok: false, Message: "failed deleting local chunks"})
					continue
				}

				_ = os.Remove(checksumPath)

				deletedAny = true
				log.Info("deleted chunk file %s", chunkPath)
				log.Info("deleted checksum file %s", checksumPath)
			}

			if !deletedAny {
				_ = handler.Send(&pb.DeleteFileResponse{Ok: true, Message: "no local chunks found"})
				continue
			}

			if err := handler.Send(&pb.DeleteFileResponse{Ok: true, Message: "file chunks deleted"}); err != nil {
				log.Error("failed to send DeleteFileResponse: %v", err)
				return
			}

		default:
			log.Warn("unknown message type: %T", msg.Msg)
			return
		}
	}
}
