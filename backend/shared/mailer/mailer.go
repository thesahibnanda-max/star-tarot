package mailer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"github.com/wneessen/go-mail"
)

var errInvalidMessage = errors.New("invalid message")

type Account struct {
	Email    string `json:"email" yaml:"email" validate:"required,email"`
	Host     string `json:"host" yaml:"host" validate:"required,hostname"`
	Port     int    `json:"port" yaml:"port" validate:"gte=1,lte=65535"`
	Username string `json:"username" yaml:"username" validate:"required"`
	Password string `json:"password" yaml:"password" validate:"required"`
}

type Config struct {
	FromName string        `json:"from_name" yaml:"from_name" validate:"required,singleline,max=60"`
	Timeout  time.Duration `json:"timeout" yaml:"timeout" validate:"gte=1000000000,lte=120000000000"`
	Senders  []Account     `json:"senders" yaml:"senders" validate:"required,min=1,max=10,unique=Email,dive"`
}

type Attachment struct {
	Filename    string `json:"filename" yaml:"filename"`
	ContentType string `json:"content_type" yaml:"content_type"`
	Data        []byte `json:"data" yaml:"data"`
}

type Message struct {
	To          string       `json:"to" yaml:"to"`
	ReplyTo     string       `json:"reply_to" yaml:"reply_to"`
	Subject     string       `json:"subject" yaml:"subject"`
	Text        string       `json:"text" yaml:"text"`
	HTML        string       `json:"html" yaml:"html"`
	Attachments []Attachment `json:"attachments" yaml:"attachments"`
}

type Sender interface {
	Send(ctx context.Context, messages ...Message) []error
}

type SMTPSender struct {
	config    Config
	tlsPolicy mail.TLSPolicy
	next      atomic.Uint64
}

func NewSMTPSender(config Config) (*SMTPSender, error) {
	if err := validation.Struct(config); err != nil {
		return nil, fmt.Errorf("mailer: %w", err)
	}
	return &SMTPSender{config: config, tlsPolicy: mail.TLSMandatory}, nil
}

func (s *SMTPSender) Send(ctx context.Context, messages ...Message) []error {
	errs := make([]error, len(messages))
	pending := make([]int, len(messages))
	for i := range messages {
		pending[i] = i
	}

	accounts := len(s.config.Senders)
	start := int((s.next.Add(1) - 1) % uint64(accounts))

	for attempt := 0; attempt < accounts && len(pending) > 0 && ctx.Err() == nil; attempt++ {
		account := s.config.Senders[(start+attempt)%accounts]
		attemptErrs := s.sendWith(ctx, account, messages, pending)

		var retry []int
		for position, index := range pending {
			errs[index] = attemptErrs[position]
			if attemptErrs[position] != nil && retryable(attemptErrs[position]) {
				retry = append(retry, index)
			}
		}
		pending = retry
	}
	return errs
}

func (s *SMTPSender) sendWith(ctx context.Context, account Account, messages []Message, indexes []int) []error {
	errs := make([]error, len(indexes))
	built := make([]*mail.Msg, 0, len(indexes))
	builtPositions := make([]int, 0, len(indexes))

	for position, index := range indexes {
		msg, err := s.build(account, messages[index])
		if err != nil {
			errs[position] = err
			continue
		}
		built = append(built, msg)
		builtPositions = append(builtPositions, position)
	}
	if len(built) == 0 {
		return errs
	}

	client, err := mail.NewClient(account.Host,
		mail.WithPort(account.Port),
		mail.WithTLSPolicy(s.tlsPolicy),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername(account.Username),
		mail.WithPassword(account.Password),
		mail.WithTimeout(s.config.Timeout),
	)
	if err != nil {
		return fillMissing(errs, builtPositions, fmt.Errorf("mailer: %s: create client: %w", account.Email, err))
	}

	sendErr := client.DialAndSendWithContext(ctx, built...)
	anyMarked := false
	for i, msg := range built {
		if msg.HasSendError() {
			errs[builtPositions[i]] = fmt.Errorf("mailer: %s: %w", account.Email, msg.SendError())
			anyMarked = true
		}
	}
	if sendErr != nil && !anyMarked {
		return fillMissing(errs, builtPositions, fmt.Errorf("mailer: %s: %w", account.Email, sendErr))
	}
	return errs
}

func (s *SMTPSender) build(account Account, message Message) (*mail.Msg, error) {
	msg := mail.NewMsg()
	if err := msg.FromFormat(s.config.FromName, account.Email); err != nil {
		return nil, fmt.Errorf("mailer: from: %w", err)
	}
	if err := msg.To(message.To); err != nil {
		return nil, fmt.Errorf("mailer: to: %w: %w", errInvalidMessage, err)
	}
	if message.ReplyTo != "" {
		if err := msg.ReplyTo(message.ReplyTo); err != nil {
			return nil, fmt.Errorf("mailer: reply-to: %w: %w", errInvalidMessage, err)
		}
	}
	msg.Subject(message.Subject)
	msg.SetDate()
	msg.SetMessageID()
	msg.SetBodyString(mail.TypeTextPlain, message.Text)
	if message.HTML != "" {
		msg.AddAlternativeString(mail.TypeTextHTML, message.HTML)
	}
	for _, attachment := range message.Attachments {
		msg.AttachReadSeeker(attachment.Filename, bytes.NewReader(attachment.Data), mail.WithFileContentType(mail.ContentType(attachment.ContentType)))
	}
	return msg, nil
}

func retryable(err error) bool {
	if errors.Is(err, errInvalidMessage) {
		return false
	}
	var sendErr *mail.SendError
	if errors.As(err, &sendErr) && sendErr.Reason == mail.ErrSMTPRcptTo && !sendErr.IsTemp() {
		return false
	}
	return true
}

func fillMissing(errs []error, positions []int, err error) []error {
	for _, position := range positions {
		if errs[position] == nil {
			errs[position] = err
		}
	}
	return errs
}
