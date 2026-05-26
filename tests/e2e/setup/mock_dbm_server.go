// Package setup provides environment bootstrap helpers for E2E tests.
package setup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
)

type mockDBMResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Result  bool        `json:"result"`
	Data    interface{} `json:"data,omitempty"`
}

// MockDBMServer mocks the DBM HTTP API used by E2E tests.
type MockDBMServer struct {
	Server *httptest.Server

	nextTicketID atomic.Int64
}

// NewCurrentMockDBMServer creates a mock DBM server that returns successful
// ticket and polling responses for the current E2E workflow.
func NewCurrentMockDBMServer() *MockDBMServer {
	m := &MockDBMServer{}

	mux := http.NewServeMux()
	mux.HandleFunc("/", m.handle)

	m.Server = httptest.NewServer(mux)
	return m
}

// URL returns the mock server base URL.
func (m *MockDBMServer) URL() string {
	return m.Server.URL
}

// Close shuts down the mock server.
func (m *MockDBMServer) Close() {
	if m.Server != nil {
		m.Server.Close()
	}
}

func (m *MockDBMServer) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	path := strings.TrimSuffix(r.URL.Path, "/")
	ticketID := m.nextTicketID.Add(1)

	switch r.Method {
	case http.MethodPost:
		writeMockDBMResponse(w, http.StatusOK, map[string]interface{}{
			"ticket_id": ticketID,
			"id":        ticketID,
			"flow_id":   ticketID,
			"status":    "finished",
			"url":       m.Server.URL + "/tickets/" + strings.TrimSpace(path),
		})
	case http.MethodGet:
		writeMockDBMResponse(w, http.StatusOK, map[string]interface{}{
			"ticket_id": ticketID,
			"id":        ticketID,
			"flow_id":   ticketID,
			"status":    "finished",
			"finished":  true,
			"done":      true,
		})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(mockDBMResponse{
			Code:    http.StatusMethodNotAllowed,
			Message: "method not allowed",
			Result:  false,
		})
	}
}

func writeMockDBMResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(mockDBMResponse{
		Code:    0,
		Message: "ok",
		Result:  true,
		Data:    data,
	})
}
