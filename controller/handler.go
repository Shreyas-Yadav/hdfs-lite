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

		case *pb.Wrapper_DeleteFileReq:
			req := m.DeleteFileReq
			if req == nil || req.Filename == "" {
				if err := handler.Send(&pb.DeleteFileResponse{Ok: false, Message: "invalid delete request"}); err != nil {
					log.Error("failed to send DeleteFileResponse: %v", err)
					return
				}
				continue
			}

			log.Info("delete request: filename=%s", req.Filename)

			placements, ok := controller.allPlacementsForFile(req.Filename)
			if !ok {
				if err := handler.Send(&pb.DeleteFileResponse{Ok: false, Message: "file not found"}); err != nil {
					log.Error("failed to send DeleteFileResponse: %v", err)
					return
				}
				continue
			}

			for _, placement := range placements {
				for _, node := range placement.Nodes {
					conn, err := net.Dial("tcp", node.Address)
					if err != nil {
						log.Error("delete: failed to connect to %s: %v", node.Address, err)
						if err := handler.Send(&pb.DeleteFileResponse{
							Ok:      false,
							Message: "failed to contact storage node during delete",
						}); err != nil {
							log.Error("failed to send DeleteFileResponse: %v", err)
						}
						return
					}

					h := messages.NewMessageHandler(conn)
					err = h.Send(&pb.DeleteFileRequest{Filename: req.Filename})
					if err != nil {
						conn.Close()
						log.Error("delete: failed sending delete to %s: %v", node.Address, err)
						if err := handler.Send(&pb.DeleteFileResponse{
							Ok:      false,
							Message: "failed to send delete request to storage node",
						}); err != nil {
							log.Error("failed to send DeleteFileResponse: %v", err)
						}
						return
					}

					resp, err := h.ReceiveDeleteFileResponse()
					conn.Close()
					if err != nil || !resp.Ok {
						log.Error("delete failed on node %s: %v", node.Address, err)
						if err := handler.Send(&pb.DeleteFileResponse{
							Ok:      false,
							Message: "storage node failed deleting file",
						}); err != nil {
							log.Error("failed to send DeleteFileResponse: %v", err)
						}
						return
					}
				}
			}

			controller.deletePlacements(req.Filename)

			if err := handler.Send(&pb.DeleteFileResponse{
				Ok:      true,
				Message: "file deleted successfully",
			}); err != nil {
				log.Error("failed to send DeleteFileResponse: %v", err)
				return
			}

		case *pb.Wrapper_ListFilesReq:
			files := controller.listFiles()

			if err := handler.Send(&pb.ListFilesResponse{
				Ok:        true,
				Message:   "files listed successfully",
				Filenames: files,
			}); err != nil {
				log.Error("failed to send ListFilesResponse: %v", err)
				return
			}
		
		case *pb.Wrapper_Heartbeat:
			hb := m.Heartbeat
			if hb == nil || hb.NodeId == "" {
				if err := handler.Send(&pb.HeartbeatAck{
					Ok:      false,
					Message: "invalid heartbeat",
				}); err != nil {
					log.Error("failed to send HeartbeatAck: %v", err)
					return
				}
				continue
			}

			controller.updateHeartbeat(hb)
			log.Info("heartbeat: node=%s free=%d requests=%d",
				hb.NodeId, hb.FreeSpaceBytes, hb.RequestsHandled)

			if err := handler.Send(&pb.HeartbeatAck{
				Ok:      true,
				Message: "heartbeat received",
			}); err != nil {
				log.Error("failed to send HeartbeatAck: %v", err)
				return
			}
		case *pb.Wrapper_ListNodesReq:
			nodes := controller.listNodeStatuses()

			if err := handler.Send(&pb.ListNodesResponse{
				Ok:      true,
				Message: "node list retrieved successfully",
				Nodes:   nodes,
			}); err != nil {
				log.Error("failed to send ListNodesResponse: %v", err)
				return
			}
		default:
			log.Warn("unknown message type: %T", msg.Msg)
			return
		}
	}
}
