package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/shared/domain/providers"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("email.provider")

// implicitTLSPort is the SMTPS port: TLS starts with the connection instead
// of with STARTTLS.
const implicitTLSPort = 465

// ErrInvalidRecipient is returned for a recipient that is not one plain
// address. It guards the message headers and the SMTP envelope against
// injection (CR/LF, address lists).
var ErrInvalidRecipient = errors.New("invalid email recipient")

// ErrTLSUnavailable is returned when SMTP_REQUIRE_TLS is set and the server
// does not offer an encrypted session.
var ErrTLSUnavailable = errors.New("smtp server does not offer STARTTLS and SMTP_REQUIRE_TLS is enabled")

// SMTPEmailProvider sends emails via SMTP using Go's net/smtp package.
type SMTPEmailProvider struct {
	cfg config.EmailConfig
}

// NewSMTPEmailProvider creates a new SMTP-based EmailProvider.
func NewSMTPEmailProvider(cfg *config.Config) providers.EmailProvider {
	return &SMTPEmailProvider{cfg: cfg.Email}
}

// Send renders and delivers msg. The recipient and the subject never reach
// spans, logs or error messages: they are personal data.
func (p *SMTPEmailProvider) Send(ctx context.Context, msg providers.EmailMessage) error {
	ctx, span := tracer.Start(ctx, "SMTPEmailProvider.Send",
		trace.WithAttributes(
			attribute.String("email.template", msg.TemplateName),
		),
	)
	defer span.End()

	recipient, err := parseRecipient(msg.To)
	if err != nil {
		span.SetStatus(codes.Error, "invalid recipient")
		return err
	}

	body, err := RenderTemplate(msg.TemplateName, msg.Data)
	if err != nil {
		span.SetStatus(codes.Error, "render template failed")
		span.RecordError(err)
		return fmt.Errorf("render template %s: %w", msg.TemplateName, err)
	}

	payload := buildMessage(p.cfg.FromName, p.cfg.FromAddress, recipient, msg.Subject, body)

	if err := p.deliver(ctx, recipient, payload); err != nil {
		span.SetStatus(codes.Error, "send email failed")
		span.RecordError(err)
		return fmt.Errorf("send email (%s): %w", msg.TemplateName, err)
	}

	span.SetStatus(codes.Ok, "email sent")
	return nil
}

// parseRecipient accepts exactly one bare address.
func parseRecipient(to string) (string, error) {
	if strings.ContainsAny(to, "\r\n,;<> \t") {
		return "", ErrInvalidRecipient
	}
	address, err := mail.ParseAddress(to)
	if err != nil || address.Address != to {
		return "", ErrInvalidRecipient
	}
	return address.Address, nil
}

// buildMessage assembles the MIME message. Header values are encoded, so a
// line break in the subject or in the sender name cannot add headers.
func buildMessage(fromName, fromAddress, to, subject, body string) []byte {
	from := (&mail.Address{Name: stripLineBreaks(fromName), Address: stripLineBreaks(fromAddress)}).String()

	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", stripLineBreaks(subject)) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	return []byte(b.String())
}

func stripLineBreaks(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

// deliver runs the SMTP exchange. One deadline covers dial, TLS handshake
// and data, so a server that stops answering cannot hold the caller.
func (p *SMTPEmailProvider) deliver(ctx context.Context, recipient string, payload []byte) error {
	timeout := time.Duration(p.cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()

	addr := net.JoinHostPort(p.cfg.SMTPHost, strconv.Itoa(p.cfg.SMTPPort))
	tlsConfig := &tls.Config{ServerName: p.cfg.SMTPHost, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{}

	var (
		conn      net.Conn
		err       error
		encrypted bool
	)
	if p.cfg.SMTPPort == implicitTLSPort {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", addr)
		encrypted = true
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connect to smtp server: %w", err)
	}
	defer conn.Close()

	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set smtp deadline: %w", err)
	}

	client, err := smtp.NewClient(conn, p.cfg.SMTPHost)
	if err != nil {
		return fmt.Errorf("smtp greeting: %w", err)
	}
	defer client.Close()

	if !encrypted {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
			encrypted = true
		}
	}
	if !encrypted && p.cfg.RequireTLS {
		return ErrTLSUnavailable
	}

	if p.cfg.SMTPUser != "" {
		// PlainAuth itself refuses to send the password over a plaintext
		// connection to a host other than localhost.
		auth := smtp.PlainAuth("", p.cfg.SMTPUser, p.cfg.SMTPPassword, p.cfg.SMTPHost)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}

	if err := client.Mail(p.cfg.FromAddress); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(recipient); err != nil {
		return errors.New("smtp server rejected the recipient")
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := writer.Write(payload); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("smtp end of data: %w", err)
	}
	return client.Quit()
}
