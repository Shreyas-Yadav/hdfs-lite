package main

import (
	"net"

	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

func handleConnection(conn net.Conn, controller *Controller) {
	defer conn.Close()

	handler := messages.NewMessageHandler(conn)

	for {
		msg, err := handler.ReadMsg()
		if err != nil {
			log.Debug("connection closed: %v", err)
			return
		}

		switch m := msg.Msg.(type) {

		case *pb.Wrapper_RegisterNode:
			if m.RegisterNode == nil || m.RegisterNode.Node == nil {
				_ = handler.Send(&pb.RegisterAck{Ok: false, Message: "missing node info"})
				continue
			}

			node := m.RegisterNode.Node
			if node.NodeId == "" || node.Address == "" {
				log.Warn("rejecting registration with empty nodeID or address")
				_ = handler.Send(&pb.RegisterAck{Ok: false, Message: "nodeID and address must not be empty"})
				continue
			}

			controller.registerNode(node)
			log.Info("registered node: id=%s address=%s", node.NodeId, node.Address)

			if err := handler.Send(&pb.RegisterAck{Ok: true, Message: "node registered successfully"}); err != nil {
				log.Error("failed to send RegisterAck: %v", err)
				return
			}

		case *pb.Wrapper_StoreFileReq:
			req := m.StoreFileReq
			if req == nil {
				if err := handler.Send(&pb.StoreFileResponse{Ok: false, Message: "nil StoreFileRequest"}); err != nil {
					log.Error("failed to send StoreFileResponse: %v", err)
					return
				}
				continue
			}

			log.Info("store request: filename=%s size=%d chunkSize=%d numChunks=%d",
				req.Filename, req.FileSize, req.ChunkSize, req.NumChunks)

			if req.Filename == "" || req.NumChunks <= 0 || req.FileSize <= 0 || req.ChunkSize <= 0 {
				log.Warn("invalid store request fields: filename=%q numChunks=%d fileSize=%d chunkSize=%d",
					req.Filename, req.NumChunks, req.FileSize, req.ChunkSize)
				if err := handler.Send(&pb.StoreFileResponse{Ok: false, Message: "invalid request: filename, numChunks, fileSize and chunkSize must all be positive"}); err != nil {
					log.Error("failed to send StoreFileResponse: %v", err)
					return
				}
				continue
			}

			if controller.fileExists(req.Filename) {
				log.Warn("file already exists: %s", req.Filename)
				if err := handler.Send(&pb.StoreFileResponse{Ok: false, Message: "file already exists"}); err != nil {
					log.Error("failed to send StoreFileResponse: %v", err)
					return
				}
				continue
			}

			placements, err := controller.makePlacements(req.Filename, req.NumChunks)
			if err != nil {
				log.Error("failed to make placements: %v", err)
				if err2 := handler.Send(&pb.StoreFileResponse{Ok: false, Message: err.Error()}); err2 != nil {
					log.Error("failed to send StoreFileResponse: %v", err2)
					return
				}
				continue
			}

			controller.savePlacements(req.Filename, placements)
			log.Debug("saved placements for %s (%d chunks)", req.Filename, len(placements))

			if err := handler.Send(&pb.StoreFileResponse{
				Ok:         true,
				Message:    "placements created",
				Placements: placements,
			}); err != nil {
				log.Error("failed to send StoreFileResponse: %v", err)
				return
			}

		case *pb.Wrapper_GetFileReq:
			req := m.GetFileReq
			if req == nil {
				if err := handler.Send(&pb.GetFileResponse{Ok: false, Message: "nil GetFileRequest"}); err != nil {
					log.Error("failed to send GetFileResponse: %v", err)
					return
				}
				continue
			}

			log.Info("get request: filename=%s", req.Filename)

			placements, ok := controller.getPlacements(req.Filename)
			if !ok {
				log.Warn("file not found: %s", req.Filename)
				if err := handler.Send(&pb.GetFileResponse{Ok: false, Message: "file not found"}); err != nil {
					log.Error("failed to send GetFileResponse: %v", err)
					return
				}
				continue
			}

			if err := handler.Send(&pb.GetFileResponse{
				Ok:         true,
				Message:    "file metadata found",
				NumChunks:  int32(len(placements)),
				Placements: placements,
			}); err != nil {
				log.Error("failed to send GetFileResponse: %v", err)
				return
			}

		default:
			log.Warn("unknown message type: %T", msg.Msg)
			return
		}
	}
}
