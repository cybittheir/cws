package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendTelegramMessageViaProxy(t *testing.T) {
	var (
		method       string
		path         string
		queryTC      string
		queryOther   string
		contentType  string
		gotChatID    string
		gotText      string
		disablePrev  bool
		payloadValid bool
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		path = r.URL.Path
		queryTC = r.URL.Query().Get("tc")
		queryOther = r.URL.Query().Get("foo")
		contentType = r.Header.Get("Content-Type")

		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err == nil {
			payloadValid = true
			gotChatID, _ = payload["chat_id"].(string)
			gotText, _ = payload["text"].(string)
			disablePrev, _ = payload["disable_web_page_preview"].(bool)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer server.Close()

	err := SendTelegramMessage(
		context.Background(),
		TelegramConfig{
			ProxyURL: server.URL + "/itsend.php?foo=1",
			Token:    "123:bot-token",
		},
		"123456789",
		"Добрый день, Николай!",
	)
	if err != nil {
		t.Fatalf("SendTelegramMessage() = %v", err)
	}

	if method != http.MethodPost || path != "/itsend.php" {
		t.Errorf("request = %s %s, want POST /itsend.php", method, path)
	}
	if queryTC != "123:bot-token" {
		t.Errorf("tc query param = %q, want the proxy token", queryTC)
	}
	if queryOther != "1" {
		t.Errorf("existing proxy query param was lost: foo=%q", queryOther)
	}
	if !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}
	if !payloadValid || gotChatID != "123456789" || gotText != "Добрый день, Николай!" || !disablePrev {
		t.Errorf("payload = chat_id:%q text:%q disable_preview:%v valid:%v",
			gotChatID, gotText, disablePrev, payloadValid)
	}
}

func TestSendTelegramMessageReportsErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("tc") {
		case "api-error":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":false,"description":"chat not found"}`))
		case "http-error":
			http.Error(w, "proxy down", http.StatusBadGateway)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	config := func(token string) TelegramConfig {
		return TelegramConfig{ProxyURL: server.URL + "/itsend.php", Token: token}
	}

	err := SendTelegramMessage(context.Background(), config("api-error"), "1", "hello")
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("api error = %v, want description from proxy", err)
	}

	err = SendTelegramMessage(context.Background(), config("http-error"), "1", "hello")
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("http error = %v, want status 502", err)
	}

	if err := SendTelegramMessage(
		context.Background(), config(""), "1", "hello",
	); !errors.Is(err, ErrTelegramNotConfigured) {
		t.Fatalf("missing token error = %v, want ErrTelegramNotConfigured", err)
	}

	if err := SendTelegramMessage(
		context.Background(), config("ok"), "", "hello",
	); err == nil {
		t.Fatal("empty chat id must be rejected")
	}

	if err := SendTelegramMessage(
		context.Background(), config("ok"), "1", "   ",
	); err == nil {
		t.Fatal("empty message must be rejected")
	}

	if err := SendTelegramMessage(
		context.Background(),
		TelegramConfig{ProxyURL: "://bad", Token: "ok"},
		"1", "hello",
	); err == nil {
		t.Fatal("invalid proxy URL must be rejected")
	}
}

type telegramRoundTripFunc func(*http.Request) (*http.Response, error)

func (f telegramRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSendTelegramMessageDirectUsesBotAPI(t *testing.T) {
	var (
		gotURL   string
		gotQuery string
		gotChat  string
		gotText  string
	)

	client := &http.Client{Transport: telegramRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		gotQuery = r.URL.RawQuery

		body, _ := io.ReadAll(r.Body)
		var payload map[string]string
		_ = json.Unmarshal(body, &payload)
		gotChat = payload["chat_id"]
		gotText = payload["text"]

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"ok":true,"result":{"message_id":2}}`)),
			Request:    r,
		}, nil
	})}

	err := sendTelegram(
		context.Background(),
		client,
		TelegramConfig{Token: "123:direct-token"},
		"777",
		"Прямое сообщение",
	)
	if err != nil {
		t.Fatalf("sendTelegram() = %v", err)
	}

	if !strings.HasPrefix(gotURL, "https://api.telegram.org/bot") ||
		!strings.HasSuffix(gotURL, "/sendMessage") {
		t.Errorf("direct endpoint = %q", gotURL)
	}
	if !strings.Contains(gotURL, "123") || gotQuery != "" {
		t.Errorf("direct endpoint token/query = %q / %q", gotURL, gotQuery)
	}
	if gotChat != "777" || gotText != "Прямое сообщение" {
		t.Errorf("direct payload = chat_id:%q text:%q", gotChat, gotText)
	}
}
