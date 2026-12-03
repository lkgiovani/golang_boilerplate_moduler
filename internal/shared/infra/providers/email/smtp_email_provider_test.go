package email

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"golang_boilerplate_module/internal/config"
)

func TestParseRecipient(t *testing.T) {
	valid := []string{"user@example.com", "first.last+tag@sub.example.com"}
	for _, to := range valid {
		if got, err := parseRecipient(to); err != nil || got != to {
			t.Errorf("parseRecipient(%q) = %q, %v; want accepted", to, got, err)
		}
	}

	invalid := []string{
		"",
		"not-an-address",
		"a@example.com\r\nBcc: victim@example.com",
		"a@example.com\nBcc: victim@example.com",
		"a@example.com,b@example.com",
		"a@example.com; b@example.com",
		"Name <a@example.com>",
		"a @example.com",
	}
	for _, to := range invalid {
		if _, err := parseRecipient(to); !errors.Is(err, ErrInvalidRecipient) {
			t.Errorf("parseRecipient(%q) error = %v, want ErrInvalidRecipient", to, err)
		}
	}
}

func TestBuildMessage_HeaderInjectionIsNeutralized(t *testing.T) {
	payload := string(buildMessage(
		"Sender\r\nBcc: evil@example.com", "from@example.com",
		"to@example.com", "Hello\r\nBcc: evil@example.com", "<p>body</p>",
	))

	headers, body, found := strings.Cut(payload, "\r\n\r\n")
	if !found {
		t.Fatalf("message has no header/body separator: %q", payload)
	}
	if body != "<p>body</p>" {
		t.Errorf("body = %q", body)
	}
	for _, line := range strings.Split(headers, "\r\n") {
		if strings.HasPrefix(strings.ToLower(line), "bcc:") {
			t.Errorf("injected header reached the message: %q", line)
		}
	}
	if got := len(strings.Split(headers, "\r\n")); got != 5 {
		t.Errorf("message has %d header lines, want 5:\n%s", got, headers)
	}
}

// plainSMTPServer answers like a server that has no STARTTLS and records
// whether the client tried to hand over the envelope.
func plainSMTPServer(t *testing.T) (addr string, sawMail func() bool) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	mailSeen := make(chan bool, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			mailSeen <- false
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

		seen := false
		reader := bufio.NewReader(conn)
		_, _ = conn.Write([]byte("220 test ESMTP\r\n"))
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				break
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
				_, _ = conn.Write([]byte("250-test\r\n250 8BITMIME\r\n"))
			case strings.HasPrefix(command, "MAIL"):
				seen = true
				_, _ = conn.Write([]byte("250 ok\r\n"))
			case strings.HasPrefix(command, "QUIT"):
				_, _ = conn.Write([]byte("221 bye\r\n"))
			default:
				_, _ = conn.Write([]byte("250 ok\r\n"))
			}
		}
		mailSeen <- seen
	}()

	return listener.Addr().String(), func() bool {
		select {
		case seen := <-mailSeen:
			return seen
		case <-time.After(5 * time.Second):
			t.Fatal("smtp test server did not finish")
			return false
		}
	}
}

func providerFor(t *testing.T, addr string, requireTLS bool) *SMTPEmailProvider {
	t.Helper()
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %q: %v", addr, err)
	}
	port, err := net.LookupPort("tcp", portText)
	if err != nil {
		t.Fatalf("port %q: %v", portText, err)
	}
	return &SMTPEmailProvider{cfg: config.EmailConfig{
		SMTPHost: host, SMTPPort: port, FromAddress: "from@example.com", FromName: "Sender",
		RequireTLS: requireTLS, TimeoutSeconds: 2,
	}}
}

func TestDeliver_RequireTLSRefusesPlaintextServer(t *testing.T) {
	addr, sawMail := plainSMTPServer(t)
	provider := providerFor(t, addr, true)

	err := provider.deliver(context.Background(), "to@example.com", []byte("Subject: x\r\n\r\nbody"))
	if !errors.Is(err, ErrTLSUnavailable) {
		t.Fatalf("deliver error = %v, want ErrTLSUnavailable", err)
	}
	if sawMail() {
		t.Error("the envelope was sent over a plaintext connection")
	}
}

func TestDeliver_TimesOutOnSilentServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		// Never greet: hold the connection open.
		t.Cleanup(func() { _ = conn.Close() })
	}()

	provider := providerFor(t, listener.Addr().String(), false)
	provider.cfg.TimeoutSeconds = 1

	start := time.Now()
	err = provider.deliver(context.Background(), "to@example.com", []byte("x"))
	if err == nil {
		t.Fatal("deliver must fail when the server never answers")
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("deliver took %v, want it bounded by the timeout", elapsed)
	}
}

func TestSend_ErrorDoesNotNameTheRecipient(t *testing.T) {
	addr, _ := plainSMTPServer(t)
	provider := providerFor(t, addr, true)

	err := provider.deliver(context.Background(), "private.person@example.com", []byte("x"))
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "private.person") {
		t.Errorf("error names the recipient: %v", err)
	}
}
