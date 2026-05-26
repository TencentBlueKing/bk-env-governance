// Package server provides HTTP and gRPC server utilities.
package server

import (
	"io"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/protobuf/encoding/protojson"
)

// dataWrapperMarshaler wraps successful gRPC-Gateway responses in {"data": ...} format
// per the BlueKing HTTP API protocol. Error responses bypass the marshaler because
// customErrorHandler writes directly to the ResponseWriter.
type dataWrapperMarshaler struct {
	inner runtime.Marshaler
}

// NewDataWrapperMarshaler creates a new marshaler that wraps responses in {"data": ...}.
func NewDataWrapperMarshaler() runtime.Marshaler {
	return &dataWrapperMarshaler{
		inner: &runtime.JSONPb{
			MarshalOptions: protojson.MarshalOptions{
				EmitUnpopulated: true,
				UseProtoNames:   true,
			},
		},
	}
}

// ContentType returns the content type of the inner marshaler.
func (m *dataWrapperMarshaler) ContentType(_ interface{}) string {
	return "application/json"
}

// Marshal wraps the value in {"data": ...} for the response.
func (m *dataWrapperMarshaler) Marshal(v interface{}) ([]byte, error) {
	innerBytes, err := m.inner.Marshal(v)
	if err != nil {
		return nil, err
	}

	// Wrap in {"data": <inner>}
	result := make([]byte, 0, len(innerBytes)+9)
	result = append(result, `{"data":`...)
	result = append(result, innerBytes...)
	result = append(result, '}')
	return result, nil
}

// Unmarshal delegates to the inner marshaler (used for request bodies, no wrapping needed).
func (m *dataWrapperMarshaler) Unmarshal(data []byte, v interface{}) error {
	return m.inner.Unmarshal(data, v)
}

// NewDecoder delegates to the inner marshaler.
func (m *dataWrapperMarshaler) NewDecoder(r io.Reader) runtime.Decoder {
	return m.inner.NewDecoder(r)
}

// NewEncoder returns an encoder that wraps output in {"data": ...}.
func (m *dataWrapperMarshaler) NewEncoder(w io.Writer) runtime.Encoder {
	return &dataWrapperEncoder{
		inner: m.inner.NewEncoder(w),
		w:     w,
		m:     m,
	}
}

// dataWrapperEncoder wraps the streaming encoder output in {"data": ...}.
type dataWrapperEncoder struct {
	inner runtime.Encoder
	w     io.Writer
	m     *dataWrapperMarshaler
}

// Encode marshals the value with data wrapping and writes to the writer.
func (e *dataWrapperEncoder) Encode(v interface{}) error {
	b, err := e.m.Marshal(v)
	if err != nil {
		return err
	}
	_, err = e.w.Write(b)
	return err
}
