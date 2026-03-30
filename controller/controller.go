package main

import (
	"sort"
	"sync"
	"time"

	pb "project-1-bay-bridge/proto"
)

type NodeStatus struct {
	Info            *pb.NodeInfo
	FreeSpaceBytes  int64
	RequestsHandled int64
	LastHeartbeat   time.Time
}

type Controller struct {
	mu sync.Mutex

	nodes map[string]*NodeStatus
	files map[string][]*pb.ChunkPlacement

	stateFile string
}

func NewController(stateFile string) *Controller {
	c := &Controller{
		nodes:     make(map[string]*NodeStatus),
		files:     make(map[string][]*pb.ChunkPlacement),
		stateFile: stateFile,
	}

	if err := c.loadState(); err != nil {
		log.Warn("failed to load controller state: %v", err)
	} else {
		log.Info("loaded controller state from %s", stateFile)
	}

	return c
}

func (c *Controller) registerNode(node *pb.NodeInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.nodes[node.NodeId] = &NodeStatus{
		Info:          node,
		LastHeartbeat: time.Now(),
	}
}

func (c *Controller) updateHeartbeat(hb *pb.Heartbeat) {
	c.mu.Lock()
	defer c.mu.Unlock()

	ns, ok := c.nodes[hb.NodeId]
	if !ok {
		c.nodes[hb.NodeId] = &NodeStatus{
			Info: &pb.NodeInfo{
				NodeId:  hb.NodeId,
				Address: hb.Address,
			},
			FreeSpaceBytes:  hb.FreeSpaceBytes,
			RequestsHandled: hb.RequestsHandled,
			LastHeartbeat:   time.Now(),
		}
		return
	}

	ns.FreeSpaceBytes = hb.FreeSpaceBytes
	ns.RequestsHandled = hb.RequestsHandled
	ns.LastHeartbeat = time.Now()
	if hb.Address != "" {
		ns.Info.Address = hb.Address
	}
}

func (c *Controller) getNodes() []*pb.NodeInfo {
	c.mu.Lock()
	defer c.mu.Unlock()

	result := make([]*pb.NodeInfo, 0, len(c.nodes))
	for _, n := range c.nodes {
		result = append(result, n.Info)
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
	c.files[filename] = placements
	c.mu.Unlock()

	if err := c.saveState(); err != nil {
		log.Error("failed to save controller state: %v", err)
	}
}

func (c *Controller) getPlacements(filename string) ([]*pb.ChunkPlacement, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	placements, ok := c.files[filename]
	return placements, ok
}


func (c *Controller) deletePlacements(filename string) {
	c.mu.Lock()
	delete(c.files, filename)
	c.mu.Unlock()

	if err := c.saveState(); err != nil {
		log.Error("failed to save controller state: %v", err)
	}
}

func (c *Controller) allPlacementsForFile(filename string) ([]*pb.ChunkPlacement, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	placements, ok := c.files[filename]
	if !ok {
		return nil, false
	}

	out := make([]*pb.ChunkPlacement, len(placements))
	copy(out, placements)
	return out, true
}


func (c *Controller) listFiles() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make([]string, 0, len(c.files))
	for filename := range c.files {
		out = append(out, filename)
	}
	sort.Strings(out)
	return out
}

func (c *Controller) listNodeStatuses() []*pb.NodeStatus {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make([]*pb.NodeStatus, 0, len(c.nodes))
	for _, ns := range c.nodes {
		out = append(out, &pb.NodeStatus{
			NodeId:          ns.Info.NodeId,
			Address:         ns.Info.Address,
			FreeSpaceBytes:  ns.FreeSpaceBytes,
			RequestsHandled: ns.RequestsHandled,
		})
	}
	return out
}