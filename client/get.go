package main

import (
	"fmt"
	"os"
	"sort"
	"sync"

	"project-1-bay-bridge/messages"
	pb "project-1-bay-bridge/proto"
)

type chunkResult struct {
	data     []byte
	badNodes []string
}

func getFile(controllerAddr, filename, outputPath string) error {
	// Step 1: Ask controller for chunk placements
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.GetFileRequest{Filename: filename}); err != nil {
		return fmt.Errorf("failed to send GetFileRequest: %w", err)
	}

	res, err := handler.ReceiveGetFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive GetFileResponse: %w", err)
	}
	if !res.Ok {
		return fmt.Errorf("controller error: %s", res.Message)
	}

	log.Info("retrieving %s: %d chunks -> %s", filename, res.NumChunks, outputPath)

	// Sort by chunk index — controller sends them in order but be safe
	placements := res.Placements
	sort.Slice(placements, func(i, j int) bool {
		return placements[i].ChunkIndex < placements[j].ChunkIndex
	})

	// Step 2: Create output file
	if info, err := os.Stat(outputPath); err == nil && info.IsDir() {
		outputPath = outputPath + "/" + filename
	}
	out, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("failed to create output file %s: %w", outputPath, err)
	}
	defer out.Close()

	// Step 3: Fetch all chunks in parallel
	chunks := make([]chunkResult, len(placements))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex

	for idx, placement := range placements {
		wg.Add(1)
		sem <- struct{}{}

		go func(idx int, p *pb.ChunkPlacement) {
			defer wg.Done()
			defer func() { <-sem }()

			data, badNodes, err := fetchChunkWithFallback(filename, p)
			if err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
				return
			}

			chunks[idx].data = data
			chunks[idx].badNodes = badNodes
			log.Info("chunk %d retrieved (%d bytes)", p.ChunkIndex, len(data))

			// Repair any failed replicas using the known-good chunk data
			for _, badAddr := range badNodes {
				if err := repairChunkOnNode(filename, p.ChunkIndex, badAddr, data); err != nil {
					log.Warn("chunk %d: repair on %s failed: %v", p.ChunkIndex, badAddr, err)
				} else {
					log.Info("chunk %d: repaired replica on %s", p.ChunkIndex, badAddr)
				}
			}
		}(idx, placement)
	}

	wg.Wait()

	if firstErr != nil {
		return firstErr
	}

	// Step 4: Write chunks in order
	for i, cr := range chunks {
		if _, err := out.Write(cr.data); err != nil {
			return fmt.Errorf("chunk %d: write to output file: %w", i, err)
		}
	}

	return nil
}

// fetchChunkFromNode attempts to retrieve a single chunk from one storage node.
func fetchChunkFromNode(filename string, chunkIndex int32, nodeAddr string) ([]byte, error) {
	conn, err := connectRaw(nodeAddr)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	h := messages.NewMessageHandler(conn)
	if err := h.Send(&pb.GetChunkRequest{
		Filename:   filename,
		ChunkIndex: chunkIndex,
	}); err != nil {
		return nil, fmt.Errorf("send: %w", err)
	}

	msg, err := h.ReadMsg()
	if err != nil {
		return nil, fmt.Errorf("recv: %w", err)
	}

	switch m := msg.Msg.(type) {
	case *pb.Wrapper_ChunkData:
		return m.ChunkData.Data, nil
	case *pb.Wrapper_StoreChunkRes:
		return nil, fmt.Errorf("node error: %s", m.StoreChunkRes.Message)
	default:
		return nil, fmt.Errorf("unexpected message type: %T", msg.Msg)
	}
}

// fetchChunkWithFallback tries replicas in order.
// It returns the good chunk data plus a list of replica addresses that failed.
func fetchChunkWithFallback(filename string, placement *pb.ChunkPlacement) ([]byte, []string, error) {
	var lastErr error
	badNodes := make([]string, 0)

	for _, node := range placement.Nodes {
		data, err := fetchChunkFromNode(filename, placement.ChunkIndex, node.Address)
		if err == nil {
			return data, badNodes, nil
		}

		log.Warn("chunk %d: %s failed (%v), trying next replica", placement.ChunkIndex, node.Address, err)
		badNodes = append(badNodes, node.Address)
		lastErr = err
	}

	return nil, badNodes, fmt.Errorf(
		"chunk %d: all %d replica(s) failed, last: %w",
		placement.ChunkIndex,
		len(placement.Nodes),
		lastErr,
	)
}

// repairChunkOnNode sends the known-good chunk back to a failed replica node.
// Replicas is empty because this is a local repair only, not a new pipeline write.
func repairChunkOnNode(filename string, chunkIndex int32, nodeAddr string, data []byte) error {
	handler, conn, err := connectToStorageNode(nodeAddr)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.StoreChunkRequest{
		Filename:   filename,
		ChunkIndex: chunkIndex,
		Data:       data,
		Replicas:   nil, // no further replication, just repair this node
	}); err != nil {
		return fmt.Errorf("send repair chunk: %w", err)
	}

	ack, err := handler.ReceiveStoreChunkResponse()
	if err != nil {
		return fmt.Errorf("receive repair ack: %w", err)
	}

	if !ack.Ok {
		return fmt.Errorf("repair rejected: %s", ack.Message)
	}

	return nil
}