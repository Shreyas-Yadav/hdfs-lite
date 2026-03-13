package messages

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"

	// "project-1-bay-bridge/messages"
    pb "project-1-bay-bridge/proto"

	"google.golang.org/protobuf/proto"
)

type MessageHandler struct {
	conn net.Conn
}

func NewMessageHandler(conn net.Conn) *MessageHandler {
	return &MessageHandler{conn: conn}
}

func (h *MessageHandler) Close() error {
	if h.conn == nil {
		return nil
	}
	return h.conn.Close()
}

// Send wraps any protobuf message inside pb.Wrapper and sends it
// using a 4-byte big-endian length prefix.
func (h *MessageHandler) Send(msg *pb.Wrapper) error {
	if h.conn == nil {
		return fmt.Errorf("connection is nil")
	}
	if msg == nil {
		return fmt.Errorf("wrapper message is nil")
	}

	data, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal wrapper: %w", err)
	}

	header := make([]byte, 4)
	binary.BigEndian.PutUint32(header, uint32(len(data)))

	if err := writeN(h.conn, header); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}
	if err := writeN(h.conn, data); err != nil {
		return fmt.Errorf("failed to write body: %w", err)
	}

	return nil
}

// Receive reads one length-prefixed protobuf wrapper from the connection.
func (h *MessageHandler) Receive() (*pb.Wrapper, error) {
	if h.conn == nil {
		return nil, fmt.Errorf("connection is nil")
	}

	header := make([]byte, 4)
	if err := readN(h.conn, header); err != nil {
		return nil, fmt.Errorf("failed to read header: %w", err)
	}

	size := binary.BigEndian.Uint32(header)
	if size == 0 {
		return nil, fmt.Errorf("invalid message size 0")
	}

	data := make([]byte, size)
	if err := readN(h.conn, data); err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	var wrapper pb.Wrapper
	if err := proto.Unmarshal(data, &wrapper); err != nil {
		return nil, fmt.Errorf("failed to unmarshal wrapper: %w", err)
	}

	return &wrapper, nil
}

// --------------------
// Convenience senders
// --------------------

func (h *MessageHandler) SendRegisterNode(node *pb.RegisterNode) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_RegisterNode{
			RegisterNode: node,
		},
	})
}

func (h *MessageHandler) SendRegisterAck(ack *pb.RegisterAck) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_RegisterAck{
			RegisterAck: ack,
		},
	})
}

func (h *MessageHandler) SendStoreFileRequest(req *pb.StoreFileRequest) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_StoreFileReq{
			StoreFileReq: req,
		},
	})
}

func (h *MessageHandler) SendStoreFileResponse(res *pb.StoreFileResponse) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_StoreFileRes{
			StoreFileRes: res,
		},
	})
}

func (h *MessageHandler) SendGetFileRequest(req *pb.GetFileRequest) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_GetFileReq{
			GetFileReq: req,
		},
	})
}

func (h *MessageHandler) SendGetFileResponse(res *pb.GetFileResponse) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_GetFileRes{
			GetFileRes: res,
		},
	})
}

func (h *MessageHandler) SendStoreChunkRequest(req *pb.StoreChunkRequest) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_StoreChunkReq{
			StoreChunkReq: req,
		},
	})
}

func (h *MessageHandler) SendStoreChunkResponse(res *pb.StoreChunkResponse) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_StoreChunkRes{
			StoreChunkRes: res,
		},
	})
}

func (h *MessageHandler) SendGetChunkRequest(req *pb.GetChunkRequest) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_GetChunkReq{
			GetChunkReq: req,
		},
	})
}

func (h *MessageHandler) SendChunkData(chunk *pb.ChunkData) error {
	return h.Send(&pb.Wrapper{
		Msg: &pb.Wrapper_ChunkData{
			ChunkData: chunk,
		},
	})
}

// --------------------
// Convenience readers
// --------------------

func (h *MessageHandler) ReceiveRegisterNode() (*pb.RegisterNode, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_RegisterNode)
	if !ok {
		return nil, fmt.Errorf("expected RegisterNode, got %T", msg.Msg)
	}
	return m.RegisterNode, nil
}

func (h *MessageHandler) ReceiveRegisterAck() (*pb.RegisterAck, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_RegisterAck)
	if !ok {
		return nil, fmt.Errorf("expected RegisterAck, got %T", msg.Msg)
	}
	return m.RegisterAck, nil
}

func (h *MessageHandler) ReceiveStoreFileRequest() (*pb.StoreFileRequest, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_StoreFileReq)
	if !ok {
		return nil, fmt.Errorf("expected StoreFileRequest, got %T", msg.Msg)
	}
	return m.StoreFileReq, nil
}

func (h *MessageHandler) ReceiveStoreFileResponse() (*pb.StoreFileResponse, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_StoreFileRes)
	if !ok {
		return nil, fmt.Errorf("expected StoreFileResponse, got %T", msg.Msg)
	}
	return m.StoreFileRes, nil
}

func (h *MessageHandler) ReceiveGetFileRequest() (*pb.GetFileRequest, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_GetFileReq)
	if !ok {
		return nil, fmt.Errorf("expected GetFileRequest, got %T", msg.Msg)
	}
	return m.GetFileReq, nil
}

func (h *MessageHandler) ReceiveGetFileResponse() (*pb.GetFileResponse, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_GetFileRes)
	if !ok {
		return nil, fmt.Errorf("expected GetFileResponse, got %T", msg.Msg)
	}
	return m.GetFileRes, nil
}

func (h *MessageHandler) ReceiveStoreChunkRequest() (*pb.StoreChunkRequest, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_StoreChunkReq)
	if !ok {
		return nil, fmt.Errorf("expected StoreChunkRequest, got %T", msg.Msg)
	}
	return m.StoreChunkReq, nil
}

func (h *MessageHandler) ReceiveStoreChunkResponse() (*pb.StoreChunkResponse, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_StoreChunkRes)
	if !ok {
		return nil, fmt.Errorf("expected StoreChunkResponse, got %T", msg.Msg)
	}
	return m.StoreChunkRes, nil
}

func (h *MessageHandler) ReceiveGetChunkRequest() (*pb.GetChunkRequest, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_GetChunkReq)
	if !ok {
		return nil, fmt.Errorf("expected GetChunkRequest, got %T", msg.Msg)
	}
	return m.GetChunkReq, nil
}

func (h *MessageHandler) ReceiveChunkData() (*pb.ChunkData, error) {
	msg, err := h.Receive()
	if err != nil {
		return nil, err
	}

	m, ok := msg.Msg.(*pb.Wrapper_ChunkData)
	if !ok {
		return nil, fmt.Errorf("expected ChunkData, got %T", msg.Msg)
	}
	return m.ChunkData, nil
}

// --------------------
// Internal helpers
// --------------------

func readN(r io.Reader, buf []byte) error {
	_, err := io.ReadFull(r, buf)
	return err
}

func writeN(w io.Writer, buf []byte) error {
	total := 0
	for total < len(buf) {
		n, err := w.Write(buf[total:])
		if err != nil {
			return err
		}
		total += n
	}
	return nil
}
