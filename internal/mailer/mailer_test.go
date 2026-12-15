package mailer

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func startFakeSMTP(t *testing.T) (string, int, <-chan string) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	received := make(chan string, 1)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		reader := bufio.NewReader(conn)
		reply := func(line string) { fmt.Fprintf(conn, "%s\r\n", line) }

		reply("220 fake ESMTP")

		var data strings.Builder

		inData := false

		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}

			line = strings.TrimRight(line, "\r\n")

			if inData {
				if line == "." {
					inData = false

					reply("250 queued")

					received <- data.String()

					continue
				}

				data.WriteString(strings.TrimPrefix(line, ".") + "\r\n")

				continue
			}

			command := strings.ToUpper(line)

			switch {
			case strings.HasPrefix(command, "EHLO"):
				reply("250-fake")
				reply("250 8BITMIME")
			case command == "DATA":
				reply("354 go ahead")

				inData = true
			case command == "QUIT":
				reply("221 bye")

				return
			default:
				reply("250 ok")
			}
		}
	}()

	address := listener.Addr().(*net.TCPAddr)

	return address.IP.String(), address.Port, received
}

func TestSendDeliversMultipartMessage(t *testing.T) {
	host, port, received := startFakeSMTP(t)

	cfg := Config{
		Host: host, Port: port, Security: SecurityNone,
		FromAddress: "noreply@alpha.example", FromName: "Альфа Workspace",
		Timeout: 5 * time.Second,
	}

	err := Send(context.Background(), cfg, Message{
		To:      "ivan@alpha.example",
		Subject: "Приглашение в «Альфа»",
		Text:    "Ссылка: https://workspace.example/invite/abc\n",
		HTML:    `<p><a href="https://workspace.example/invite/abc">Принять</a></p>`,
	})
	if err != nil {
		t.Fatalf("Send() = %v", err)
	}

	var raw string

	select {
	case raw = <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("the fake server received nothing")
	}

	parsed, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}

	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != "Приглашение в «Альфа»" {
		t.Errorf("subject = %q, %v", subject, err)
	}

	if !strings.Contains(parsed.Header.Get("From"), "noreply@alpha.example") ||
		!strings.Contains(parsed.Header.Get("To"), "ivan@alpha.example") {
		t.Errorf("addresses: from=%q to=%q", parsed.Header.Get("From"), parsed.Header.Get("To"))
	}

	_, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}

	reader := multipart.NewReader(parsed.Body, params["boundary"])
	bodies := map[string]string{}

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}

		content, err := io.ReadAll(quotedprintable.NewReader(part))
		if err != nil {
			t.Fatal(err)
		}

		mediaType, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		bodies[mediaType] = string(content)
	}

	if !strings.Contains(bodies["text/plain"], "https://workspace.example/invite/abc") ||
		!strings.Contains(bodies["text/html"], `href="https://workspace.example/invite/abc"`) {
		t.Errorf("bodies: %+v", bodies)
	}
}

func TestSendSetsReplyTo(t *testing.T) {
	host, port, received := startFakeSMTP(t)

	cfg := Config{
		Host: host, Port: port, Security: SecurityNone,
		FromAddress: "noreply@alpha.example", FromName: "Альфа Workspace",
		Timeout: 5 * time.Second,
	}

	err := Send(context.Background(), cfg, Message{
		To:      "ivan@alpha.example",
		ReplyTo: "author@alpha.example",
		Subject: "Рассылка",
		Text:    "Текст",
	})
	if err != nil {
		t.Fatalf("Send() = %v", err)
	}

	var raw string

	select {
	case raw = <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("the fake server received nothing")
	}

	parsed, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}

	if replyTo := parsed.Header.Get("Reply-To"); !strings.Contains(replyTo, "author@alpha.example") {
		t.Errorf("Reply-To = %q, want author@alpha.example", replyTo)
	}

	if from := parsed.Header.Get("From"); !strings.Contains(from, "noreply@alpha.example") {
		t.Errorf("From = %q, want the company account", from)
	}
}

func TestSendRejectsHeaderInjectionAndBadAddresses(t *testing.T) {
	cfg := Config{Host: "127.0.0.1", Port: 1, Security: SecurityNone, FromAddress: "noreply@alpha.example"}

	cases := map[string]Message{
		"subject injection":   {To: "a@b.example", Subject: "x\r\nBcc: evil@example.com"},
		"recipient injection": {To: "a@b.example\r\nBcc: evil@example.com", Subject: "x"},
		"reply-to injection":  {To: "a@b.example", ReplyTo: "a@b.example\r\nBcc: evil@example.com", Subject: "x"},
		"two recipients":      {To: "a@b.example, c@d.example", Subject: "x"},
		"display name":        {To: "Имя <a@b.example>", Subject: "x"},
	}

	for name, message := range cases {
		if err := Send(context.Background(), cfg, message); !errors.Is(err, ErrInvalidMessage) {
			t.Errorf("%s: error = %v, want ErrInvalidMessage", name, err)
		}
	}

	bad := cfg
	bad.FromName = "A\r\nBcc: evil@example.com"

	if err := Send(context.Background(), bad, Message{To: "a@b.example", Subject: "x"}); !errors.Is(err, ErrInvalidMessage) {
		t.Errorf("sender name injection: got %v", err)
	}
}
