package main

import (
	"sync"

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
