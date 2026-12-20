package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendMattermostMessageFlow(t *testing.T) {
	type request struct {
		method string
		path   string
		auth   string
		body   string
	}

	var requests []request

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body strings.Builder
		if r.Body != nil {
			buf := make([]byte, 512)
			n, _ := r.Body.Read(buf)
			body.Write(buf[:n])
		}

		requests = append(requests, request{
			method: r.Method,
			path:   r.URL.Path,
			auth:   r.Header.Get("Authorization"),
			body:   body.String(),
		})

		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v4/users/me":
			_, _ = w.Write([]byte(`{"id":"bot-id"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v4/users/username/ivan":
			_, _ = w.Write([]byte(`{"id":"user-id"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v4/channels/direct":
			_, _ = w.Write([]byte(`{"id":"channel-id"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v4/posts":
			_, _ = w.Write([]byte(`{"id":"post-id"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	err := SendMattermostMessage(
		context.Background(),
		MattermostConfig{BaseURL: server.URL + "/", Token: "bot-token"},
		"ivan",
		"Привет из Mattermost",
	)
	if err != nil {
		t.Fatalf("SendMattermostMessage() = %v", err)
	}

	if len(requests) != 4 {
		t.Fatalf("requests = %d, want 4: %+v", len(requests), requests)
	}

	for _, got := range requests {
		if got.auth != "Bearer bot-token" {
			t.Errorf("%s %s Authorization = %q", got.method, got.path, got.auth)
		}
	}

	wantOrder := []string{
		"GET /api/v4/users/me",
		"GET /api/v4/users/username/ivan",
		"POST /api/v4/channels/direct",
		"POST /api/v4/posts",
	}
	for i, want := range wantOrder {
		got := requests[i].method + " " + requests[i].path
		if got != want {
			t.Errorf("request %d = %q, want %q", i, got, want)
		}
	}

	var direct []string
	if err := json.Unmarshal([]byte(requests[2].body), &direct); err != nil {
		t.Fatalf("direct channel body = %q: %v", requests[2].body, err)
	}
	if len(direct) != 2 || direct[0] != "bot-id" || direct[1] != "user-id" {
		t.Errorf("direct channel users = %v", direct)
	}

	var post map[string]string
	if err := json.Unmarshal([]byte(requests[3].body), &post); err != nil {
		t.Fatalf("post body = %q: %v", requests[3].body, err)
	}
	if post["channel_id"] != "channel-id" || post["message"] != "Привет из Mattermost" {
		t.Errorf("post = %v", post)
	}
}

func TestSendMattermostMessageReportsErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v4/users/me" {
			_, _ = w.Write([]byte(`{"id":"bot-id"}`))
			return
		}

		http.Error(w, "user not found", http.StatusNotFound)
	}))
	defer server.Close()

	err := SendMattermostMessage(
		context.Background(),
		MattermostConfig{BaseURL: server.URL, Token: "bot-token"},
		"missing",
		"hello",
	)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("SendMattermostMessage() error = %v, want HTTP 404", err)
	}

	if err := SendMattermostMessage(
		context.Background(),
		MattermostConfig{BaseURL: server.URL},
		"ivan",
		"hello",
	); err != ErrMattermostNotConfigured {
		t.Fatalf("missing token error = %v, want ErrMattermostNotConfigured", err)
	}

	if err := SendMattermostMessage(
		context.Background(),
		MattermostConfig{BaseURL: server.URL, Token: "bot-token"},
		"",
		"hello",
	); err == nil {
		t.Fatal("empty username must be rejected")
	}
}
