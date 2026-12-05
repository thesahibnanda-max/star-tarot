package mailer

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	netmail "net/mail"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wneessen/go-mail"
)

type receivedMail struct {
	From string
	To   []string
	Data string
}

type smtpBackend struct {
	mu           sync.Mutex
	received     []receivedMail
	username     string
	password     string
	rejectRcpt   string
	authAttempts int
}

func (b *smtpBackend) NewSession(*smtp.Conn) (smtp.Session, error) {
	return &smtpSession{backend: b}, nil
}

func (b *smtpBackend) Received() []receivedMail {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]receivedMail(nil), b.received...)
}

type smtpSession struct {
	backend *smtpBackend
	current receivedMail
	authed  bool
}

func (s *smtpSession) AuthMechanisms() []string {
	return []string{sasl.Plain}
}

func (s *smtpSession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, username, password string) error {
		s.backend.mu.Lock()
		s.backend.authAttempts++
		s.backend.mu.Unlock()
		if username != s.backend.username || password != s.backend.password {
			return errors.New("invalid credentials")
		}
		s.authed = true
		return nil
	}), nil
}

func (s *smtpSession) Mail(from string, _ *smtp.MailOptions) error {
	if !s.authed {
		return errors.New("auth required")
	}
	s.current = receivedMail{From: from}
	return nil
}

func (s *smtpSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	if to == s.backend.rejectRcpt {
		return &smtp.SMTPError{Code: 550, Message: "mailbox unavailable"}
	}
	s.current.To = append(s.current.To, to)
	return nil
}

func (s *smtpSession) Data(r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.current.Data = string(data)
	s.backend.mu.Lock()
	s.backend.received = append(s.backend.received, s.current)
	s.backend.mu.Unlock()
	return nil
}

func (s *smtpSession) Reset() {
	s.current = receivedMail{}
}

func (s *smtpSession) Logout() error {
	return nil
}

func startSMTPServer(t *testing.T, backend *smtpBackend) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := smtp.NewServer(backend)
	server.Domain = "localhost"
	server.AllowInsecureAuth = true
	server.ReadTimeout = 5 * time.Second
	server.WriteTimeout = 5 * time.Second

	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	return listener.Addr().(*net.TCPAddr).Port
}

func account(email string, port int, password string) Account {
	return Account{Email: email, Host: "localhost", Port: port, Username: email, Password: password}
}

func validConfig() Config {
	return Config{
		FromName: "Star Tarot",
		Timeout:  15 * time.Second,
		Senders: []Account{
			{Email: "first@gmail.com", Host: "smtp.gmail.com", Port: 587, Username: "first@gmail.com", Password: "app-password-1"},
			{Email: "second@gmail.com", Host: "smtp.gmail.com", Port: 587, Username: "second@gmail.com", Password: "app-password-2"},
		},
	}
}

func newLocalSender(t *testing.T, accounts ...Account) *SMTPSender {
	t.Helper()
	sender, err := NewSMTPSender(Config{FromName: "Star Tarot", Timeout: 5 * time.Second, Senders: accounts})
	require.NoError(t, err)
	sender.tlsPolicy = mail.NoTLS
	return sender
}

func closedPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	return port
}

func TestNewSMTPSender_ValidatesConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"no senders", func(c *Config) { c.Senders = nil }},
		{"duplicate sender email", func(c *Config) { c.Senders[1].Email = c.Senders[0].Email }},
		{"missing host", func(c *Config) { c.Senders[0].Host = "" }},
		{"bad port", func(c *Config) { c.Senders[1].Port = 0 }},
		{"email not email", func(c *Config) { c.Senders[0].Email = "bookings" }},
		{"missing username", func(c *Config) { c.Senders[0].Username = "" }},
		{"missing password", func(c *Config) { c.Senders[1].Password = "" }},
		{"missing from name", func(c *Config) { c.FromName = "" }},
		{"from name with newline", func(c *Config) { c.FromName = "Star\nBcc: x@y.z" }},
		{"tiny timeout", func(c *Config) { c.Timeout = time.Millisecond }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			config := validConfig()
			tc.mutate(&config)
			sender, err := NewSMTPSender(config)
			assert.ErrorContains(t, err, "mailer:")
			assert.Nil(t, sender)
		})
	}
}

func TestNewSMTPSender_DefaultsToMandatoryTLS(t *testing.T) {
	t.Parallel()

	sender, err := NewSMTPSender(validConfig())
	require.NoError(t, err)
	assert.Equal(t, mail.TLSMandatory, sender.tlsPolicy)
}

func TestBuild_Headers(t *testing.T) {
	t.Parallel()

	sender, err := NewSMTPSender(validConfig())
	require.NoError(t, err)

	msg, err := sender.build(sender.config.Senders[1], Message{
		To:      "owner@example.com",
		ReplyTo: "client@example.com",
		Subject: "[FIRST-TIME OFFER CLAIMED] New booking",
		Text:    "plain body",
		HTML:    "<p>html body</p>",
	})
	require.NoError(t, err)

	var buf bytes.Buffer
	_, err = msg.WriteTo(&buf)
	require.NoError(t, err)
	raw := buf.String()

	assert.Contains(t, raw, `From: "Star Tarot" <second@gmail.com>`)
	assert.Contains(t, raw, "To: <owner@example.com>")
	assert.Contains(t, raw, "Reply-To: <client@example.com>")
	assert.Contains(t, raw, "Subject: [FIRST-TIME OFFER CLAIMED] New booking")
	assert.Contains(t, raw, "multipart/alternative")
	assert.Contains(t, raw, "plain body")
	assert.Contains(t, raw, "<p>html body</p>")
	assert.Contains(t, raw, "Message-ID:")
	assert.Contains(t, raw, "Date:")
}

func TestBuild_TextOnlyWithoutReplyTo(t *testing.T) {
	t.Parallel()

	sender, err := NewSMTPSender(validConfig())
	require.NoError(t, err)

	msg, err := sender.build(sender.config.Senders[0], Message{To: "client@example.com", Subject: "Hi", Text: "only text"})
	require.NoError(t, err)

	var buf bytes.Buffer
	_, err = msg.WriteTo(&buf)
	require.NoError(t, err)
	assert.NotContains(t, buf.String(), "Reply-To:")
	assert.NotContains(t, buf.String(), "multipart/alternative")
}

func TestBuild_RejectsBadAddresses(t *testing.T) {
	t.Parallel()

	sender, err := NewSMTPSender(validConfig())
	require.NoError(t, err)
	first := sender.config.Senders[0]

	_, err = sender.build(first, Message{To: "not an address", Subject: "x", Text: "x"})
	assert.ErrorContains(t, err, "mailer: to")
	assert.False(t, retryable(err))

	_, err = sender.build(first, Message{To: "a@b.co", ReplyTo: "bad reply", Subject: "x", Text: "x"})
	assert.ErrorContains(t, err, "mailer: reply-to")
	assert.False(t, retryable(err))

	_, err = sender.build(Account{Email: ""}, Message{To: "a@b.co"})
	assert.ErrorContains(t, err, "mailer: from")
	assert.True(t, retryable(err))
}

func TestSend_DeliversBothMessagesInOneSession(t *testing.T) {
	t.Parallel()

	backend := &smtpBackend{username: "first@gmail.com", password: "pw"}
	sender := newLocalSender(t, account("first@gmail.com", startSMTPServer(t, backend), "pw"))

	errs := sender.Send(context.Background(),
		Message{To: "owner@example.com", ReplyTo: "client@example.com", Subject: "New booking", Text: "owner text", HTML: "<b>owner</b>"},
		Message{To: "client@example.com", Subject: "We received your request", Text: "client text"},
	)
	require.Len(t, errs, 2)
	assert.NoError(t, errs[0])
	assert.NoError(t, errs[1])

	received := backend.Received()
	require.Len(t, received, 2)
	assert.Equal(t, "first@gmail.com", received[0].From)
	assert.Equal(t, []string{"owner@example.com"}, received[0].To)
	assert.Contains(t, received[0].Data, "Reply-To: <client@example.com>")
	assert.Equal(t, []string{"client@example.com"}, received[1].To)
	assert.Contains(t, received[1].Data, "client text")
	assert.Equal(t, 1, backend.authAttempts, "both messages share one authenticated session")
}

func TestSend_RoundRobinsAcrossAccounts(t *testing.T) {
	t.Parallel()

	first := &smtpBackend{username: "first@gmail.com", password: "pw1"}
	second := &smtpBackend{username: "second@gmail.com", password: "pw2"}
	sender := newLocalSender(t,
		account("first@gmail.com", startSMTPServer(t, first), "pw1"),
		account("second@gmail.com", startSMTPServer(t, second), "pw2"),
	)

	for i := 0; i < 4; i++ {
		errs := sender.Send(context.Background(), Message{To: "owner@example.com", Subject: "booking", Text: "x"})
		require.NoError(t, errs[0])
	}

	assert.Len(t, first.Received(), 2)
	assert.Len(t, second.Received(), 2)
	assert.Equal(t, "first@gmail.com", first.Received()[0].From)
	assert.Equal(t, "second@gmail.com", second.Received()[0].From)
}

func TestSend_FailsOverWhenAnAccountIsBroken(t *testing.T) {
	t.Parallel()

	healthy := &smtpBackend{username: "second@gmail.com", password: "pw2"}
	sender := newLocalSender(t,
		account("first@gmail.com", closedPort(t), "pw1"),
		account("second@gmail.com", startSMTPServer(t, healthy), "pw2"),
	)

	for i := 0; i < 3; i++ {
		errs := sender.Send(context.Background(),
			Message{To: "owner@example.com", Subject: "booking", Text: "x"},
			Message{To: "client@example.com", Subject: "confirm", Text: "y"},
		)
		require.NoError(t, errs[0], "attempt %d", i)
		require.NoError(t, errs[1], "attempt %d", i)
	}
	assert.Len(t, healthy.Received(), 6)
	for _, delivered := range healthy.Received() {
		assert.Equal(t, "second@gmail.com", delivered.From)
	}
}

func TestSend_FailsOverOnWrongPassword(t *testing.T) {
	t.Parallel()

	first := &smtpBackend{username: "first@gmail.com", password: "rotated"}
	second := &smtpBackend{username: "second@gmail.com", password: "pw2"}
	sender := newLocalSender(t,
		account("first@gmail.com", startSMTPServer(t, first), "stale"),
		account("second@gmail.com", startSMTPServer(t, second), "pw2"),
	)

	errs := sender.Send(context.Background(), Message{To: "owner@example.com", Subject: "booking", Text: "x"})
	assert.NoError(t, errs[0])
	assert.Empty(t, first.Received())
	assert.Len(t, second.Received(), 1)
}

func TestSend_AllAccountsBrokenReportsLastError(t *testing.T) {
	t.Parallel()

	first := &smtpBackend{username: "first@gmail.com", password: "other"}
	sender := newLocalSender(t,
		account("first@gmail.com", startSMTPServer(t, first), "wrong"),
		account("second@gmail.com", closedPort(t), "pw2"),
	)

	errs := sender.Send(context.Background(),
		Message{To: "owner@example.com", Subject: "a", Text: "a"},
		Message{To: "client@example.com", Subject: "b", Text: "b"},
	)
	require.Error(t, errs[0])
	require.Error(t, errs[1])
	assert.Contains(t, errs[0].Error(), "mailer: second@gmail.com")
	assert.Empty(t, first.Received())
}

func TestSend_RejectedRecipientIsNotRetriedOnOtherAccounts(t *testing.T) {
	t.Parallel()

	first := &smtpBackend{username: "first@gmail.com", password: "pw1", rejectRcpt: "bounce@example.com"}
	second := &smtpBackend{username: "second@gmail.com", password: "pw2", rejectRcpt: "bounce@example.com"}
	sender := newLocalSender(t,
		account("first@gmail.com", startSMTPServer(t, first), "pw1"),
		account("second@gmail.com", startSMTPServer(t, second), "pw2"),
	)

	errs := sender.Send(context.Background(),
		Message{To: "owner@example.com", Subject: "ok", Text: "ok"},
		Message{To: "bounce@example.com", Subject: "fails", Text: "fails"},
	)
	assert.NoError(t, errs[0])
	assert.Error(t, errs[1])
	assert.Len(t, first.Received(), 1)
	assert.Empty(t, second.Received(), "a permanent recipient rejection must not hop to the next account")
}

func TestSend_InvalidMessageIsSkippedOthersStillSend(t *testing.T) {
	t.Parallel()

	backend := &smtpBackend{username: "first@gmail.com", password: "pw"}
	sender := newLocalSender(t, account("first@gmail.com", startSMTPServer(t, backend), "pw"))

	errs := sender.Send(context.Background(),
		Message{To: "not an address", Subject: "a", Text: "a"},
		Message{To: "owner@example.com", Subject: "b", Text: "b"},
	)
	assert.ErrorContains(t, errs[0], "mailer: to")
	assert.NoError(t, errs[1])
	assert.Len(t, backend.Received(), 1)
}

func TestSend_AllInvalidSkipsNetwork(t *testing.T) {
	t.Parallel()

	sender, err := NewSMTPSender(validConfig())
	require.NoError(t, err)

	errs := sender.Send(context.Background(), Message{To: "nope", Subject: "a", Text: "a"})
	assert.ErrorContains(t, errs[0], "mailer: to")
}

func TestSend_CancelledContextStopsFailover(t *testing.T) {
	t.Parallel()

	sender := newLocalSender(t,
		account("first@gmail.com", closedPort(t), "pw1"),
		account("second@gmail.com", closedPort(t), "pw2"),
	)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	errs := sender.Send(ctx, Message{To: "owner@example.com", Subject: "a", Text: "a"})
	assert.Nil(t, errs[0], "nothing was attempted after cancellation")
}

func TestSendWith_ClientCreationError(t *testing.T) {
	t.Parallel()

	sender := newLocalSender(t, account("first@gmail.com", 2525, "pw"))
	errs := sender.sendWith(context.Background(), Account{Email: "x@gmail.com", Host: "", Port: 2525, Username: "x", Password: "y"}, []Message{{To: "a@b.co", Subject: "s", Text: "t"}}, []int{0})
	assert.ErrorContains(t, errs[0], "create client")
}

func attachmentsOf(t *testing.T, raw string) map[string][]byte {
	t.Helper()
	message, err := netmail.ReadMessage(strings.NewReader(raw))
	require.NoError(t, err)
	found := map[string][]byte{}
	var walk func(header textproto.MIMEHeader, body io.Reader)
	walk = func(header textproto.MIMEHeader, body io.Reader) {
		mediaType, params, err := mime.ParseMediaType(header.Get("Content-Type"))
		require.NoError(t, err)
		if strings.HasPrefix(mediaType, "multipart/") {
			reader := multipart.NewReader(body, params["boundary"])
			for {
				part, err := reader.NextPart()
				if errors.Is(err, io.EOF) {
					return
				}
				require.NoError(t, err)
				walk(part.Header, part)
			}
		}
		_, dispositionParams, err := mime.ParseMediaType(header.Get("Content-Disposition"))
		if err != nil || dispositionParams["filename"] == "" {
			return
		}
		data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, body))
		require.NoError(t, err)
		found[dispositionParams["filename"]] = data
	}
	walk(textproto.MIMEHeader(message.Header), message.Body)
	return found
}

func TestSend_AttachmentsArriveIntactEvenAfterFailover(t *testing.T) {
	t.Parallel()

	healthy := &smtpBackend{username: "second@gmail.com", password: "pw2"}
	sender := newLocalSender(t,
		account("first@gmail.com", closedPort(t), "pw1"),
		account("second@gmail.com", startSMTPServer(t, healthy), "pw2"),
	)

	csvData := []byte("\uFEFFenquiry_id,question_1\r\n01ABC,\"क्या मुझे नौकरी मिलेगी?, हाँ\"\r\n")
	errs := sender.Send(context.Background(), Message{
		To:          "owner@example.com",
		Subject:     "3 new enquiries",
		Text:        "see attached",
		Attachments: []Attachment{{Filename: "enquiries-2026-12-05-1005.csv", ContentType: "text/csv", Data: csvData}},
	})
	require.NoError(t, errs[0])

	received := healthy.Received()
	require.Len(t, received, 1)
	assert.Contains(t, received[0].Data, "text/csv")
	assert.Equal(t, map[string][]byte{"enquiries-2026-12-05-1005.csv": csvData}, attachmentsOf(t, received[0].Data))
}
