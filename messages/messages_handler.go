package messages

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"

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

// sendWrapper serializes a Wrapper and writes it to the connection using a
// 4-byte big-endian length prefix followed by the protobuf-encoded body.
// This is an internal method — callers should use Send() instead.
func (h *MessageHandler) sendWrapper(msg *pb.Wrapper) error {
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

	if err := writeExact(h.conn, header); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}
	if err := writeExact(h.conn, data); err != nil {
		return fmt.Errorf("failed to write body: %w", err)
	}

	return nil
}

// ReadMsg reads one length-prefixed message from the connection and returns
// the decoded Wrapper. Used in message-loop goroutines that need to handle
// multiple message types via a type switch.
func (h *MessageHandler) ReadMsg() (*pb.Wrapper, error) {
	if h.conn == nil {
		return nil, fmt.Errorf("connection is nil")
	}

	header := make([]byte, 4)
	if err := readExact(h.conn, header); err != nil {
		return nil, fmt.Errorf("failed to read header: %w", err)
	}

	size := binary.BigEndian.Uint32(header)
	if size == 0 {
		return nil, fmt.Errorf("invalid message size 0")
	}

	data := make([]byte, size)
	if err := readExact(h.conn, data); err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	var wrapper pb.Wrapper
	if err := proto.Unmarshal(data, &wrapper); err != nil {
		return nil, fmt.Errorf("failed to unmarshal wrapper: %w", err)
	}

	return &wrapper, nil
}

// --------------------
// Sending
// --------------------

// Send wraps any known proto message into a Wrapper and writes it to the
// connection. Returns an error if the message type is not recognized.
func (h *MessageHandler) Send(m proto.Message) error {
	var w *pb.Wrapper
	switch v := m.(type) {
	case *pb.RegisterNode:
		w = &pb.Wrapper{Msg: &pb.Wrapper_RegisterNode{RegisterNode: v}}
	case *pb.RegisterAck:
		w = &pb.Wrapper{Msg: &pb.Wrapper_RegisterAck{RegisterAck: v}}
	case *pb.StoreFileRequest:
		w = &pb.Wrapper{Msg: &pb.Wrapper_StoreFileReq{StoreFileReq: v}}
	case *pb.StoreFileResponse:
		w = &pb.Wrapper{Msg: &pb.Wrapper_StoreFileRes{StoreFileRes: v}}
	case *pb.GetFileRequest:
		w = &pb.Wrapper{Msg: &pb.Wrapper_GetFileReq{GetFileReq: v}}
	case *pb.GetFileResponse:
		w = &pb.Wrapper{Msg: &pb.Wrapper_GetFileRes{GetFileRes: v}}
	case *pb.StoreChunkRequest:
		w = &pb.Wrapper{Msg: &pb.Wrapper_StoreChunkReq{StoreChunkReq: v}}
	case *pb.StoreChunkResponse:
		w = &pb.Wrapper{Msg: &pb.Wrapper_StoreChunkRes{StoreChunkRes: v}}
	case *pb.GetChunkRequest:
		w = &pb.Wrapper{Msg: &pb.Wrapper_GetChunkReq{GetChunkReq: v}}
	case *pb.ChunkData:
		w = &pb.Wrapper{Msg: &pb.Wrapper_ChunkData{ChunkData: v}}
	case *pb.DeleteFileRequest:
		w = &pb.Wrapper{Msg: &pb.Wrapper_DeleteFileReq{DeleteFileReq: v}}
	case *pb.DeleteFileResponse:
		w = &pb.Wrapper{Msg: &pb.Wrapper_DeleteFileRes{DeleteFileRes: v}}
	case *pb.ListFilesRequest:
		w = &pb.Wrapper{Msg: &pb.Wrapper_ListFilesReq{ListFilesReq: v}}
	case *pb.ListFilesResponse:
		w = &pb.Wrapper{Msg: &pb.Wrapper_ListFilesRes{ListFilesRes: v}}
	case *pb.Heartbeat:
		w = &pb.Wrapper{Msg: &pb.Wrapper_Heartbeat{Heartbeat: v}}
	case *pb.HeartbeatAck:
		w = &pb.Wrapper{Msg: &pb.Wrapper_HeartbeatAck{HeartbeatAck: v}}
	case *pb.ListNodesRequest:
		w = &pb.Wrapper{Msg: &pb.Wrapper_ListNodesReq{ListNodesReq: v}}
	case *pb.ListNodesResponse:
		w = &pb.Wrapper{Msg: &pb.Wrapper_ListNodesRes{ListNodesRes: v}}
	default:
		return fmt.Errorf("unknown message type: %T", m)
	}
	return h.sendWrapper(w)
}

// --------------------
// Receiving
// --------------------

// receiveTyped is a generic helper that calls ReadMsg and extracts a specific
// inner type from the Wrapper using the caller-supplied extract function.
// Returns an error if the arrived message is not the expected type.
func receiveTyped[T any](h *MessageHandler, extract func(*pb.Wrapper) (T, bool)) (T, error) {
	var zero T
	w, err := h.ReadMsg()
	if err != nil {
		return zero, err
	}
	v, ok := extract(w)
	if !ok {
		return zero, fmt.Errorf("unexpected message type: %T", w.Msg)
	}
	return v, nil
}

func (h *MessageHandler) ReceiveRegisterNode() (*pb.RegisterNode, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.RegisterNode, bool) {
		m, ok := w.Msg.(*pb.Wrapper_RegisterNode)
		if !ok {
			return nil, false
		}
		return m.RegisterNode, true
	})
}

func (h *MessageHandler) ReceiveRegisterAck() (*pb.RegisterAck, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.RegisterAck, bool) {
		m, ok := w.Msg.(*pb.Wrapper_RegisterAck)
		if !ok {
			return nil, false
		}
		return m.RegisterAck, true
	})
}

func (h *MessageHandler) ReceiveStoreFileRequest() (*pb.StoreFileRequest, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.StoreFileRequest, bool) {
		m, ok := w.Msg.(*pb.Wrapper_StoreFileReq)
		if !ok {
			return nil, false
		}
		return m.StoreFileReq, true
	})
}

func (h *MessageHandler) ReceiveStoreFileResponse() (*pb.StoreFileResponse, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.StoreFileResponse, bool) {
		m, ok := w.Msg.(*pb.Wrapper_StoreFileRes)
		if !ok {
			return nil, false
		}
		return m.StoreFileRes, true
	})
}

func (h *MessageHandler) ReceiveGetFileRequest() (*pb.GetFileRequest, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.GetFileRequest, bool) {
		m, ok := w.Msg.(*pb.Wrapper_GetFileReq)
		if !ok {
			return nil, false
		}
		return m.GetFileReq, true
	})
}

func (h *MessageHandler) ReceiveGetFileResponse() (*pb.GetFileResponse, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.GetFileResponse, bool) {
		m, ok := w.Msg.(*pb.Wrapper_GetFileRes)
		if !ok {
			return nil, false
		}
		return m.GetFileRes, true
	})
}

func (h *MessageHandler) ReceiveStoreChunkRequest() (*pb.StoreChunkRequest, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.StoreChunkRequest, bool) {
		m, ok := w.Msg.(*pb.Wrapper_StoreChunkReq)
		if !ok {
			return nil, false
		}
		return m.StoreChunkReq, true
	})
}

func (h *MessageHandler) ReceiveStoreChunkResponse() (*pb.StoreChunkResponse, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.StoreChunkResponse, bool) {
		m, ok := w.Msg.(*pb.Wrapper_StoreChunkRes)
		if !ok {
			return nil, false
		}
		return m.StoreChunkRes, true
	})
}

func (h *MessageHandler) ReceiveGetChunkRequest() (*pb.GetChunkRequest, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.GetChunkRequest, bool) {
		m, ok := w.Msg.(*pb.Wrapper_GetChunkReq)
		if !ok {
			return nil, false
		}
		return m.GetChunkReq, true
	})
}

func (h *MessageHandler) ReceiveChunkData() (*pb.ChunkData, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.ChunkData, bool) {
		m, ok := w.Msg.(*pb.Wrapper_ChunkData)
		if !ok {
			return nil, false
		}
		return m.ChunkData, true
	})
}


func (h *MessageHandler) ReceiveDeleteFileResponse() (*pb.DeleteFileResponse, error) {
	msg, err := h.ReadMsg()
	if err != nil {
		return nil, err
	}

	switch m := msg.Msg.(type) {
	case *pb.Wrapper_DeleteFileRes:
		return m.DeleteFileRes, nil
	default:
		return nil, fmt.Errorf("expected DeleteFileResponse, got %T", msg.Msg)
	}
}


func (h *MessageHandler) ReceiveListFilesResponse() (*pb.ListFilesResponse, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.ListFilesResponse, bool) {
		m, ok := w.Msg.(*pb.Wrapper_ListFilesRes)
		if !ok {
			return nil, false
		}
		return m.ListFilesRes, true
	})
}

func (h *MessageHandler) ReceiveHeartbeat() (*pb.Heartbeat, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.Heartbeat, bool) {
		m, ok := w.Msg.(*pb.Wrapper_Heartbeat)
		if !ok {
			return nil, false
		}
		return m.Heartbeat, true
	})
}

func (h *MessageHandler) ReceiveHeartbeatAck() (*pb.HeartbeatAck, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.HeartbeatAck, bool) {
		m, ok := w.Msg.(*pb.Wrapper_HeartbeatAck)
		if !ok {
			return nil, false
		}
		return m.HeartbeatAck, true
	})
}

func (h *MessageHandler) ReceiveListNodesResponse() (*pb.ListNodesResponse, error) {
	return receiveTyped(h, func(w *pb.Wrapper) (*pb.ListNodesResponse, bool) {
		m, ok := w.Msg.(*pb.Wrapper_ListNodesRes)
		if !ok {
			return nil, false
		}
		return m.ListNodesRes, true
	})
}

// --------------------
// Internal helpers
// --------------------

// readExact reads from r until buf is completely filled, looping if needed
// since a single TCP Read call may return fewer bytes than requested.
func readExact(r io.Reader, buf []byte) error {
	_, err := io.ReadFull(r, buf)
	return err
}

// writeExact writes all bytes in buf to w, looping until every byte is sent
// since a single TCP Write call may send fewer bytes than requested.
func writeExact(w io.Writer, buf []byte) error {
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
