package main

import (
	"fmt"

	pb "project-1-bay-bridge/proto"
)

func listFiles(controllerAddr string) error {
	handler, conn, err := connectToController(controllerAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to controller: %w", err)
	}
	defer conn.Close()

	if err := handler.Send(&pb.ListFilesRequest{}); err != nil {
		return fmt.Errorf("failed to send ListFilesRequest: %w", err)
	}

	resp, err := handler.ReceiveListFilesResponse()
	if err != nil {
		return fmt.Errorf("failed to receive ListFilesResponse: %w", err)
	}
	if !resp.Ok {
		return fmt.Errorf("list failed: %s", resp.Message)
	}

	if len(resp.Filenames) == 0 {
		fmt.Println("no files stored")
		return nil
	}

	for _, name := range resp.Filenames {
		fmt.Println(name)
	}
	return nil
}