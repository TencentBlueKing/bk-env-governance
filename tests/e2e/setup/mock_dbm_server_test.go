package setup

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockDBMServer_SetTicketStatusAndLookup(t *testing.T) {
	server := NewMockDBMServer()
	t.Cleanup(server.Close)

	ticketID := createMockTicket(t, server, "MYSQL_HA_APPLY", "mysql-ticket-status")

	server.SetTicketStatus(ticketID, "TERMINATED")

	assert.Equal(t, "TERMINATED", getMockTicketStatus(t, server, ticketID))
	assert.Equal(t, 1, server.GetTicketCallCount(ticketID))

	cluster := server.GetClusterByTicketID(ticketID)
	require.NotNil(t, cluster)
	assert.Equal(t, "mysql-ticket-status", cluster.domainKey)
	assert.Equal(t, 30000, cluster.port)
}

func TestMockDBMServer_SetTicketDelay(t *testing.T) {
	server := NewMockDBMServer()
	t.Cleanup(server.Close)

	ticketID := createMockTicket(t, server, "KAFKA_APPLY", "kafka-ticket-delay")

	server.SetTicketDelay(ticketID, 100*time.Millisecond)

	assert.Equal(t, "RUNNING", getMockTicketStatus(t, server, ticketID))
	time.Sleep(150 * time.Millisecond)
	assert.Equal(t, "SUCCEEDED", getMockTicketStatus(t, server, ticketID))
	assert.Equal(t, 2, server.GetTicketCallCount(ticketID))
}

func createMockTicket(t *testing.T, server *MockDBMServer, ticketType, clusterName string) string {
	t.Helper()

	payload := map[string]any{
		"bk_biz_id":   2000000037,
		"ticket_type": ticketType,
		"details": map[string]any{
			"cluster_name": clusterName,
			"cluster_type": "kafka",
			"domains": []map[string]any{
				{"key": clusterName},
			},
		},
	}

	body, err := json.Marshal(payload)
	require.NoError(t, err)

	resp, err := http.Post(server.URL()+"/tickets/", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))

	ticketID, ok := result.Data["id"].(float64)
	require.True(t, ok, "ticket id should be returned as a JSON number")

	return strconv.Itoa(int(ticketID))
}

func getMockTicketStatus(t *testing.T, server *MockDBMServer, ticketID string) string {
	t.Helper()

	resp, err := http.Get(server.URL() + "/tickets/" + ticketID + "/")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))

	status, _ := result.Data["status"].(string)
	return status
}
