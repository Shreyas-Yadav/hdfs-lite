package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"sync"

	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

type Controller struct {
	mu sync.Mutex

	// nodeID -> NodeInfo
	nodes map[string]*pb.NodeInfo

	// filename -> chunk placements
	files map[string][]*pb.ChunkPlacement
}

func NewController() *Controller {
	return &Controller{
		nodes: make(map[string]*pb.NodeInfo),
		files: make(map[string][]*pb.ChunkPlacement),
	}
}

func (c *Controller) registerNode(node *pb.NodeInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nodes[node.NodeId] = node
}

func (c *Controller) getNodes() []*pb.NodeInfo {
	c.mu.Lock()
	defer c.mu.Unlock()

	result := make([]*pb.NodeInfo, 0, len(c.nodes))
	for _, n := range c.nodes {
		result = append(result, n)
	}
	return result
}

func (c *Controller) fileExists(filename string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.files[filename]
	return ok
}

func (c *Controller) savePlacements(filename string, placements []*pb.ChunkPlacement) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files[filename] = placements
}

func (c *Controller) getPlacements(filename string) ([]*pb.ChunkPlacement, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	placements, ok := c.files[filename]
	return placements, ok
}

func (c *Controller) makePlacements(filename string, numChunks int32) ([]*pb.ChunkPlacement, error) {
	nodes := c.getNodes()
	if len(nodes) == 0 {
		return nil, fmt.Errorf("no storage nodes registered")
	}

	placements := make([]*pb.ChunkPlacement, 0, numChunks)

	for i := int32(0); i < numChunks; i++ {
		node := nodes[int(i)%len(nodes)]

		p := &pb.ChunkPlacement{
			Filename:   filename,
			ChunkIndex: i,
			Nodes:      []*pb.NodeInfo{node}, // only 1 node for now
		}
		placements = append(placements, p)
	}

	return placements, nil
}

func handleConnection(conn net.Conn, controller *Controller) {
	defer conn.Close()

	handler := messages.NewMessageHandler(conn)

	for {
		msg, err := handler.Receive()
		if err != nil {
			log.Printf("connection closed / receive error: %v", err)
			return
		}

		switch m := msg.Msg.(type) {

		case *pb.Wrapper_RegisterNode:
			if m.RegisterNode == nil || m.RegisterNode.Node == nil {
				_ = handler.SendRegisterAck(&pb.RegisterAck{
					Ok:      false,
					Message: "missing node info",
				})
				continue
			}

			node := m.RegisterNode.Node
			controller.registerNode(node)

			log.Printf("registered node: id=%s address=%s", node.NodeId, node.Address)

			if err := handler.SendRegisterAck(&pb.RegisterAck{
				Ok:      true,
				Message: "node registered successfully",
			}); err != nil {
				log.Printf("failed to send RegisterAck: %v", err)
				return
			}

		case *pb.Wrapper_StoreFileReq:
			req := m.StoreFileReq
			if req == nil {
				if err := handler.SendStoreFileResponse(&pb.StoreFileResponse{
					Ok:      false,
					Message: "nil StoreFileRequest",
				}); err != nil {
					log.Printf("failed to send StoreFileResponse: %v", err)
					return
				}
				continue
			}

			log.Printf("store request: filename=%s file_size=%d chunk_size=%d num_chunks=%d",
				req.Filename, req.FileSize, req.ChunkSize, req.NumChunks)

			if controller.fileExists(req.Filename) {
				if err := handler.SendStoreFileResponse(&pb.StoreFileResponse{
					Ok:      false,
					Message: "file already exists",
				}); err != nil {
					log.Printf("failed to send StoreFileResponse: %v", err)
					return
				}
				continue
			}

			placements, err := controller.makePlacements(req.Filename, req.NumChunks)
			if err != nil {
				if err2 := handler.SendStoreFileResponse(&pb.StoreFileResponse{
					Ok:      false,
					Message: err.Error(),
				}); err2 != nil {
					log.Printf("failed to send StoreFileResponse: %v", err2)
					return
				}
				continue
			}

			controller.savePlacements(req.Filename, placements)

			if err := handler.SendStoreFileResponse(&pb.StoreFileResponse{
				Ok:         true,
				Message:    "placements created",
				Placements: placements,
			}); err != nil {
				log.Printf("failed to send StoreFileResponse: %v", err)
				return
			}

		case *pb.Wrapper_GetFileReq:
			req := m.GetFileReq
			if req == nil {
				if err := handler.SendGetFileResponse(&pb.GetFileResponse{
					Ok:      false,
					Message: "nil GetFileRequest",
				}); err != nil {
					log.Printf("failed to send GetFileResponse: %v", err)
					return
				}
				continue
			}

			log.Printf("get request: filename=%s", req.Filename)

			placements, ok := controller.getPlacements(req.Filename)
			if !ok {
				if err := handler.SendGetFileResponse(&pb.GetFileResponse{
					Ok:      false,
					Message: "file not found",
				}); err != nil {
					log.Printf("failed to send GetFileResponse: %v", err)
					return
				}
				continue
			}

			if err := handler.SendGetFileResponse(&pb.GetFileResponse{
				Ok:         true,
				Message:    "file metadata found",
				NumChunks:  int32(len(placements)),
				Placements: placements,
			}); err != nil {
				log.Printf("failed to send GetFileResponse: %v", err)
				return
			}

		default:
			log.Printf("unknown message type: %T", msg.Msg)
			return
		}
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Println("Usage: ./controller <listen-port>")
		fmt.Println("Example: ./controller 25000")
		os.Exit(1)
	}

	port := os.Args[1]
	listenAddr := fmt.Sprintf(":%s", port)

	controller := NewController()

	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", listenAddr, err)
	}
	defer listener.Close()

	log.Printf("controller listening on %s", listenAddr)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}
		go handleConnection(conn, controller)
	}
}
