package main

import (
	"fmt"
	"io"
	"os"

	pb "project-1-bay-bridge/proto"
)

func storeFile(controllerAddr, filePath string, chunkSize int32) error {
	// --- Step 1: Open file and compute metadata ---
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat file: %w", err)
	}

	fileSize := info.Size()
	filename := info.Name() // just the base name, not the full path

	if fileSize == 0 {
		return fmt.Errorf("cannot store empty file: %s", filename)
	}

	// ceil(fileSize / chunkSize)
	numChunks := int32((fileSize + int64(chunkSize) - 1) / int64(chunkSize))

	log.Info("storing %s: size=%d chunkSize=%d numChunks=%d", filename, fileSize, chunkSize, numChunks)

	// --- Step 2: Ask controller for chunk placement plan ---
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.StoreFileRequest{
		Filename:  filename,
		FileSize:  fileSize,
		ChunkSize: chunkSize,
		NumChunks: numChunks,
	}); err != nil {
		return fmt.Errorf("failed to send StoreFileRequest: %w", err)
	}

	res, err := handler.ReceiveStoreFileResponse()
	if err != nil {
		return fmt.Errorf("failed to receive StoreFileResponse: %w", err)
	}
	if !res.Ok {
		return fmt.Errorf("controller rejected store request: %s", res.Message)
	}

	log.Info("controller assigned %d chunk placements", len(res.Placements))

	// --- Step 3: Send each chunk to primary; primary pipelines to replicas ---
	buf := make([]byte, chunkSize)

	for _, placement := range res.Placements {
		if len(placement.Nodes) == 0 {
			return fmt.Errorf("no node assigned for chunk %d", placement.ChunkIndex)
		}

		// Read the next chunk from the file (must stay sequential)
		n, err := io.ReadFull(f, buf)
		if err != nil && err != io.ErrUnexpectedEOF {
			return fmt.Errorf("failed to read chunk %d: %w", placement.ChunkIndex, err)
		}
		chunkData := buf[:n]

		primary := placement.Nodes[0]
		replicas := placement.Nodes[1:] // forwarded by primary down the pipeline

		log.Debug("sending chunk %d (%d bytes) -> %s (pipeline replicas: %d)",
			placement.ChunkIndex, n, primary.Address, len(replicas))

		storageHandler, storageConn, err := connectToStorageNode(primary.Address)
		if err != nil {
			return fmt.Errorf("chunk %d: connect to primary %s: %w", placement.ChunkIndex, primary.Address, err)
		}

		if err := storageHandler.Send(&pb.StoreChunkRequest{
			Filename:   filename,
			ChunkIndex: placement.ChunkIndex,
			Data:       chunkData,
			Replicas:   replicas,
		}); err != nil {
			storageConn.Close()
			return fmt.Errorf("chunk %d: send to primary: %w", placement.ChunkIndex, err)
		}

		ack, err := storageHandler.ReceiveStoreChunkResponse()
		storageConn.Close()
		if err != nil {
			return fmt.Errorf("chunk %d: ack from primary: %w", placement.ChunkIndex, err)
		}
		if !ack.Ok {
			return fmt.Errorf("chunk %d: pipeline failed: %s", placement.ChunkIndex, ack.Message)
		}

		log.Info("chunk %d stored on %s + %d replica(s)", placement.ChunkIndex, primary.Address, len(replicas))
	}

	return nil
}
