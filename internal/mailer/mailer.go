package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
	SecurityNone     = "none"

	defaultTimeout = 15 * time.Second
)

var ErrInvalidMessage = errors.New("invalid message")

type Config struct {
	Host        string
	Port        int
	Security    string
	Username    string
	Password    string
	FromAddress string
	FromName    string
	Timeout     time.Duration
}

type Message struct {
	To      string
	ReplyTo string
	Subject string
	Text    string
	HTML    string
}

// Send delivers one message over a fresh SMTP connection.
func Send(ctx context.Context, cfg Config, message Message) error {
	payload, from, to, err := buildMessage(cfg, message, time.Now())
	if err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: timeout}

	var conn net.Conn

	if cfg.Security == SecurityTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", address, tlsConfig(cfg.Host))
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}

	if err != nil {
		return fmt.Errorf("connect to %s: %w", address, err)
	}

	_ = conn.SetDeadline(time.Now().Add(2 * timeout))

	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		_ = conn.Close()

		return fmt.Errorf("smtp handshake: %w", err)
	}
	defer client.Close()

	if cfg.Security == SecurityStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("the server does not support STARTTLS")
		}

		if err := client.StartTLS(tlsConfig(cfg.Host)); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}

	if cfg.Username != "" {
		if ok, _ := client.Extension("AUTH"); !ok {
			return errors.New("the server does not support authentication")
		}

		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp MAIL FROM: %w", err)
	}

	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp RCPT TO: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}

	if _, err := writer.Write(payload); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("smtp finish: %w", err)
	}

	return client.Quit()
}

func tlsConfig(host string) *tls.Config {
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}

func hasLineBreak(values ...string) bool {
	for _, value := range values {
		if strings.ContainsAny(value, "\r\n") {
			return true
		}
	}

	return false
}

func singleAddress(value string) (string, error) {
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return "", fmt.Errorf("%w: address %q", ErrInvalidMessage, value)
	}

	return address.Address, nil
}

func randomHex(size int) (string, error) {
	raw := make([]byte, size)

	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}

// buildMessage renders a multipart/alternative message and returns the
// envelope sender and recipient. Line breaks in any header value are rejected
// to rule out header injection.
func buildMessage(
	cfg Config,
	message Message,
	now time.Time,
) (payload []byte, from, to string, err error) {
	if hasLineBreak(cfg.FromAddress, cfg.FromName, message.To, message.ReplyTo, message.Subject) {
		return nil, "", "", fmt.Errorf("%w: line break in a header", ErrInvalidMessage)
	}

	if from, err = singleAddress(cfg.FromAddress); err != nil {
		return nil, "", "", err
	}

	if to, err = singleAddress(message.To); err != nil {
		return nil, "", "", err
	}

	replyTo := ""

	if message.ReplyTo != "" {
		if replyTo, err = singleAddress(message.ReplyTo); err != nil {
			return nil, "", "", err
		}
	}

	messageID, err := randomHex(16)
	if err != nil {
		return nil, "", "", err
	}

	domain := from[strings.LastIndex(from, "@")+1:]

	var body bytes.Buffer

	parts := multipart.NewWriter(&body)

	writePart := func(contentType, content string) error {
		header := textproto.MIMEHeader{}
		header.Set("Content-Type", contentType+"; charset=utf-8")
		header.Set("Content-Transfer-Encoding", "quoted-printable")

		part, err := parts.CreatePart(header)
		if err != nil {
			return err
		}

		encoder := quotedprintable.NewWriter(part)

		if _, err := encoder.Write([]byte(content)); err != nil {
			return err
		}

		return encoder.Close()
	}

	if err := writePart("text/plain", message.Text); err != nil {
		return nil, "", "", err
	}

	if err := writePart("text/html", message.HTML); err != nil {
		return nil, "", "", err
	}

	if err := parts.Close(); err != nil {
		return nil, "", "", err
	}

	sender := mail.Address{Name: cfg.FromName, Address: from}
	recipient := mail.Address{Address: to}

	var out bytes.Buffer

	fmt.Fprintf(&out, "From: %s\r\n", sender.String())
	fmt.Fprintf(&out, "To: %s\r\n", recipient.String())
	if replyTo != "" {
		fmt.Fprintf(&out, "Reply-To: %s\r\n", replyTo)
	}
	fmt.Fprintf(&out, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", message.Subject))
	fmt.Fprintf(&out, "Date: %s\r\n", now.Format(time.RFC1123Z))
	fmt.Fprintf(&out, "Message-ID: <%s@%s>\r\n", messageID, domain)
	fmt.Fprintf(&out, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&out, "Auto-Submitted: auto-generated\r\n")
	fmt.Fprintf(&out, "Content-Type: multipart/alternative; boundary=%s\r\n\r\n", parts.Boundary())
	out.Write(body.Bytes())

	return out.Bytes(), from, to, nil
}
