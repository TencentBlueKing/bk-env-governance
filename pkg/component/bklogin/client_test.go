// Package bklogin provides package functionality.
package bklogin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestClientGetUserInfoSuccess(t *testing.T) {
	t.Parallel()

	const expectedPath = "/user/is_login/"
	const expectedTicket = "ticket"
	const expectedBkUID = "bk_uid_001"
	const expectedUsername = "joe"
	const expectedDisplayName = "Joe Chen"
	const expectedDepartment = "Platform"
	const expectedEmail = "joe.chen@example.com"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != expectedPath {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("bk_ticket") != expectedTicket {
			t.Errorf("unexpected bk_ticket: %s", r.URL.Query().Get("bk_ticket"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"ret":0,"msg":"success","data":{"bk_uid":"bk_uid_001","bk_username":"joe",` +
				`"chname":"Joe Chen","department_name":"Platform","email":"joe.chen@example.com"}}`,
		))
	}))
	defer server.Close()

	client, err := NewClient(LoginConfig{
		InnerHost: server.URL,
	})
	if err != nil {
		t.Fatalf("init client failed: %v", err)
	}

	user, err := client.GetUserInfo(context.Background(), expectedUsername, expectedTicket)
	if err != nil {
		t.Fatalf("GetUserInfo failed: %v", err)
	}
	if user.BkUID != expectedBkUID {
		t.Fatalf("unexpected bk_uid: %s", user.BkUID)
	}
	if user.Username != expectedUsername {
		t.Fatalf("unexpected username: %s", user.Username)
	}
	if user.DisplayName != expectedDisplayName {
		t.Fatalf("unexpected display name: %s", user.DisplayName)
	}
	if user.Department != expectedDepartment {
		t.Fatalf("unexpected department: %s", user.Department)
	}
	if user.Email != expectedEmail {
		t.Fatalf("unexpected email: %s", user.Email)
	}
}

func TestClientGetUserInfoCustomPath(t *testing.T) {
	t.Parallel()

	const expectedPath = "/custom/is_login"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != expectedPath {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ret":0,"msg":"success"}`))
	}))
	defer server.Close()

	client, err := NewClient(LoginConfig{
		InnerHost:    server.URL,
		UserInfoPath: "/custom/is_login",
	})
	if err != nil {
		t.Fatalf("init client failed: %v", err)
	}

	_, err = client.GetUserInfo(context.Background(), "joe", "ticket")
	if err != nil {
		t.Fatalf("GetUserInfo failed: %v", err)
	}
}

func TestClientGetUserInfoExpired(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ret":1,"msg":"invalid"}`))
	}))
	defer server.Close()

	client, err := NewClient(LoginConfig{
		InnerHost: server.URL,
	})
	if err != nil {
		t.Fatalf("init client failed: %v", err)
	}

	_, err = client.GetUserInfo(context.Background(), "joe", "ticket")
	if err == nil || !errors.Is(err, ErrTicketExpired) {
		t.Fatalf("expected ErrTicketExpired, got %v", err)
	}
}

func TestClientGetUserInfoFallbackToHostOnNotFound(t *testing.T) {
	t.Parallel()

	const expectedTicket = "ticket"

	innerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer innerServer.Close()

	var fallbackHit atomic.Bool
	hostServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bk_ticket") != expectedTicket {
			t.Errorf("unexpected bk_ticket: %s", r.URL.Query().Get("bk_ticket"))
		}
		fallbackHit.Store(true)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ret":0,"msg":"success"}`))
	}))
	defer hostServer.Close()

	client, err := NewClient(LoginConfig{
		InnerHost: innerServer.URL,
		Host:      hostServer.URL,
	})
	if err != nil {
		t.Fatalf("init client failed: %v", err)
	}

	_, err = client.GetUserInfo(context.Background(), "joe", expectedTicket)
	if err != nil {
		t.Fatalf("GetUserInfo failed: %v", err)
	}
	if !fallbackHit.Load() {
		t.Fatalf("expected fallback host to be called")
	}
}

func TestClientGetUserInfoByTokenSuccess(t *testing.T) {
	t.Parallel()

	const expectedToken = "my-bk-token"
	const expectedUsername = "admin"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts/is_login/" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("bk_token") != expectedToken {
			t.Errorf("unexpected bk_token: %s", r.URL.Query().Get("bk_token"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"result":true,"code":"00","message":"user authentication succeeded",` +
				`"data":{"username":"admin"}}`,
		))
	}))
	defer server.Close()

	client, err := NewClient(LoginConfig{
		InnerHost: server.URL,
	})
	if err != nil {
		t.Fatalf("init client failed: %v", err)
	}

	user, err := client.GetUserInfoByToken(context.Background(), expectedToken)
	if err != nil {
		t.Fatalf("GetUserInfoByToken failed: %v", err)
	}
	if user.BkUID != expectedUsername {
		t.Fatalf("unexpected bk_uid: %s", user.BkUID)
	}
	if user.Username != expectedUsername {
		t.Fatalf("unexpected username: %s", user.Username)
	}
	if user.DisplayName != expectedUsername {
		t.Fatalf("unexpected display_name: %s", user.DisplayName)
	}
}

func TestClientGetUserInfoByTokenExpired(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":false,"code":"01","message":"user authentication failed","data":{}}`))
	}))
	defer server.Close()

	client, err := NewClient(LoginConfig{
		InnerHost: server.URL,
	})
	if err != nil {
		t.Fatalf("init client failed: %v", err)
	}

	_, err = client.GetUserInfoByToken(context.Background(), "expired-token")
	if err == nil || !errors.Is(err, ErrTicketExpired) {
		t.Fatalf("expected ErrTicketExpired, got %v", err)
	}
}

func TestClientGetUserInfoByTokenFallbackToHostOnNotFound(t *testing.T) {
	t.Parallel()

	const expectedToken = "my-token"

	innerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer innerServer.Close()

	var fallbackHit atomic.Bool
	hostServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bk_token") != expectedToken {
			t.Errorf("unexpected bk_token: %s", r.URL.Query().Get("bk_token"))
		}
		fallbackHit.Store(true)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":true,"code":"00","message":"success","data":{"username":"admin"}}`))
	}))
	defer hostServer.Close()

	client, err := NewClient(LoginConfig{
		InnerHost: innerServer.URL,
		Host:      hostServer.URL,
	})
	if err != nil {
		t.Fatalf("init client failed: %v", err)
	}

	user, err := client.GetUserInfoByToken(context.Background(), expectedToken)
	if err != nil {
		t.Fatalf("GetUserInfoByToken failed: %v", err)
	}
	if user.Username != "admin" {
		t.Fatalf("unexpected username: %s", user.Username)
	}
	if !fallbackHit.Load() {
		t.Fatalf("expected fallback host to be called")
	}
}
