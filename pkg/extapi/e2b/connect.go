package e2b

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Connect 协议流式信封：1 字节标志 + 4 字节大端长度 + 消息体。
const (
	envelopeHeaderSize    = 5
	flagCompressed        = 0x01
	flagEndStream         = 0x02
	maxEnvelopeSize       = 16 << 20
	contentTypeConnectRPC = "application/connect+json"
)

// encodeEnvelope 将消息序列化为单个未压缩信封。
func encodeEnvelope(msg any) ([]byte, error) {
	payload, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, envelopeHeaderSize+len(payload))
	binary.BigEndian.PutUint32(buf[1:envelopeHeaderSize], uint32(len(payload)))
	copy(buf[envelopeHeaderSize:], payload)
	return buf, nil
}

// envelope 解码后的单个信封。
type envelope struct {
	flags   byte
	payload []byte
}

func (e envelope) endStream() bool { return e.flags&flagEndStream != 0 }

// readEnvelope 从流中读取一个信封；流在信封边界处结束时返回 io.EOF。
func readEnvelope(r io.Reader) (envelope, error) {
	var header [envelopeHeaderSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return envelope{}, fmt.Errorf("e2b: truncated envelope header")
		}
		return envelope{}, err
	}
	if header[0]&flagCompressed != 0 {
		return envelope{}, fmt.Errorf("e2b: compressed envelope is not supported")
	}
	size := binary.BigEndian.Uint32(header[1:])
	if size > maxEnvelopeSize {
		return envelope{}, fmt.Errorf("e2b: envelope too large: %d bytes", size)
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		return envelope{}, fmt.Errorf("e2b: truncated envelope: %w", err)
	}
	return envelope{flags: header[0], payload: payload}, nil
}

// endStreamError 解析 end-stream 消息，携带 error 时返回对应错误。
func endStreamError(payload []byte) error {
	if len(payload) == 0 {
		return nil
	}
	var end struct {
		Error *RPCError `json:"error"`
	}
	if err := json.Unmarshal(payload, &end); err != nil {
		return fmt.Errorf("e2b: decode end-stream: %w", err)
	}
	if end.Error != nil {
		return end.Error
	}
	return nil
}
