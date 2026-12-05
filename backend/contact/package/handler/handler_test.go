package handler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/contact/package/booking"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

type fakeSender struct {
	mu        sync.Mutex
	sent      [][]mailer.Message
	ownerErr  error
	clientErr error
}

func (f *fakeSender) Send(_ context.Context, messages ...mailer.Message) []error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, messages)
	return []error{f.ownerErr, f.clientErr}
}

func (f *fakeSender) Calls() [][]mailer.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]mailer.Message(nil), f.sent...)
}

type limits struct {
	attempts int
	ipSends  int
	email    int
	global   int
}

func defaultLimits() limits {
	return limits{attempts: 20, ipSends: 3, email: 2, global: 150}
}

func newLimiter(t *testing.T, l limits) *ratelimit.Limiter {
	t.Helper()
	limiter, err := ratelimit.New(ratelimit.Config{
		CacheSize: 1000,
		TTL:       24 * time.Hour,
		Rules: map[string]ratelimit.Rule{
			GroupAttempts: {Requests: l.attempts, Per: time.Hour, Burst: l.attempts},
			GroupIPSends:  {Requests: l.ipSends, Per: time.Hour, Burst: l.ipSends},
			GroupEmail:    {Requests: l.email, Per: 24 * time.Hour, Burst: l.email},
			GroupGlobal:   {Requests: l.global, Per: 24 * time.Hour, Burst: l.global},
		},
	})
	require.NoError(t, err)
	return limiter
}

func newHandler(t *testing.T, sender mailer.Sender, l limits) *Handler {
	t.Helper()
	site, err := content.Load()
	require.NoError(t, err)
	h, err := New(Config{OwnerEmail: "owner@example.com", BodyLimitBytes: 32768}, site, newLimiter(t, l), sender, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	h.now = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) }
	return h
}

func validBody(t *testing.T) string {
	t.Helper()
	return bodyFor(t, func(*booking.Request) {})
}

func bodyFor(t *testing.T, mutate func(*booking.Request)) string {
	t.Helper()
	request := booking.Request{
		PackageID:   "single",
		ReadingType: "love",
		Language:    "english",
		Questions:   []string{"Will we get back together?"},
		Email:       "client@example.com",
		ElapsedMs:   12000,
	}
	mutate(&request)
	body, err := utils.ObjectToStringJSON(request)
	require.NoError(t, err)
	return body
}

func post(h http.Handler, body string, contentType string, remoteAddr string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(body))
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if remoteAddr != "" {
		r.RemoteAddr = remoteAddr
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) ErrorResponse {
	t.Helper()
	response, err := utils.StringToObjectJSON[ErrorResponse](w.Body.String())
	require.NoError(t, err)
	return response
}

func TestNew_Validation(t *testing.T) {
	t.Parallel()

	site, err := content.Load()
	require.NoError(t, err)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	_, err = New(Config{OwnerEmail: "bad", BodyLimitBytes: 32768}, site, newLimiter(t, defaultLimits()), &fakeSender{}, logger)
	assert.ErrorContains(t, err, "contact:")

	partial, err := ratelimit.New(ratelimit.Config{CacheSize: 10, TTL: time.Hour, Rules: map[string]ratelimit.Rule{
		GroupAttempts: {Requests: 1, Per: time.Hour, Burst: 1},
	}})
	require.NoError(t, err)
	_, err = New(Config{OwnerEmail: "owner@example.com", BodyLimitBytes: 32768}, site, partial, &fakeSender{}, logger)
	assert.ErrorContains(t, err, "missing rules: contact_email, contact_global, contact_ip_sends")
}

func TestServeHTTP_Success(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	w := post(newHandler(t, sender, defaultLimits()), validBody(t), "application/json; charset=utf-8", "")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"status":"sent"}`, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.Contains(t, w.Header().Get("Content-Type"), "application/json")

	calls := sender.Calls()
	require.Len(t, calls, 1)
	require.Len(t, calls[0], 2)
	assert.Equal(t, "owner@example.com", calls[0][0].To)
	assert.Equal(t, "client@example.com", calls[0][0].ReplyTo)
	assert.Equal(t, "client@example.com", calls[0][1].To)
}

func TestServeHTTP_UsesForwardedIPFromLoopbackProxy(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	h := newHandler(t, sender, defaultLimits())
	r := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(validBody(t)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", "203.0.113.50")
	r.RemoteAddr = "127.0.0.1:40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, sender.Calls()[0][0].Text, "203.0.113.50")
}

func TestServeHTTP_RequestErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		body        string
		contentType string
		status      int
		code        string
	}{
		{"missing content type", `{}`, "", http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"form content type", `a=b`, "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"body too large", `{"details":"` + strings.Repeat("x", 40000) + `"}`, "application/json", http.StatusRequestEntityTooLarge, "body_too_large"},
		{"malformed json", `{"package_id":`, "application/json", http.StatusBadRequest, "malformed_json"},
		{"wrong json type", `{"questions":"not an array"}`, "application/json", http.StatusBadRequest, "malformed_json"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sender := &fakeSender{}
			w := post(newHandler(t, sender, defaultLimits()), tc.body, tc.contentType, "")
			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, tc.code, decodeError(t, w).Error)
			assert.Empty(t, sender.Calls())
		})
	}
}

func TestServeHTTP_ValidationErrorsReturnFieldCodes(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	body := bodyFor(t, func(r *booking.Request) {
		r.PackageID = "triple"
		r.Email = "nope"
	})
	w := post(newHandler(t, sender, defaultLimits()), body, "application/json", "")

	require.Equal(t, http.StatusBadRequest, w.Code)
	response := decodeError(t, w)
	assert.Equal(t, "invalid_request", response.Error)
	assert.Equal(t, "wrong_count", response.Fields["questions"])
	assert.Equal(t, "invalid_email", response.Fields["email"])
	assert.Empty(t, sender.Calls())
}

func TestServeHTTP_BotsGetFakeSuccessAndNothingIsSent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*booking.Request)
	}{
		{"honeypot filled", func(r *booking.Request) { r.Website = "https://spam.example" }},
		{"filled too fast", func(r *booking.Request) { r.ElapsedMs = 500 }},
		{"bot with invalid data", func(r *booking.Request) { r.Website = "x"; r.Email = "bad" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sender := &fakeSender{}
			w := post(newHandler(t, sender, defaultLimits()), bodyFor(t, tc.mutate), "application/json", "")
			assert.Equal(t, http.StatusOK, w.Code)
			assert.JSONEq(t, `{"status":"sent"}`, w.Body.String())
			assert.Empty(t, sender.Calls())
		})
	}
}

func TestServeHTTP_AttemptLimitCountsInvalidRequests(t *testing.T) {
	t.Parallel()

	l := defaultLimits()
	l.attempts = 2
	sender := &fakeSender{}
	h := newHandler(t, sender, l)

	for i := 0; i < 2; i++ {
		w := post(h, `{"broken":`, "application/json", "")
		require.Equal(t, http.StatusBadRequest, w.Code)
	}

	w := post(h, validBody(t), "application/json", "")
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	response := decodeError(t, w)
	assert.Equal(t, "rate_limited", response.Error)
	assert.Equal(t, 1800, response.RetryAfterSeconds)
	assert.Equal(t, "1800", w.Header().Get("Retry-After"))
	assert.Empty(t, sender.Calls())

	other := post(h, validBody(t), "application/json", "198.51.100.1:5000")
	assert.Equal(t, http.StatusOK, other.Code, "another ip is unaffected")
}

func TestServeHTTP_SendLimitPerIP(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	h := newHandler(t, sender, defaultLimits())

	for i, email := range []string{"a@example.com", "b@example.com", "c@example.com"} {
		w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = email }), "application/json", "")
		require.Equal(t, http.StatusOK, w.Code, "send %d", i)
	}

	w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = "d@example.com" }), "application/json", "")
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "rate_limited", decodeError(t, w).Error)
	assert.Len(t, sender.Calls(), 3)
}

func TestServeHTTP_SendLimitPerEmailAcrossIPs(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	h := newHandler(t, sender, defaultLimits())

	for i, ip := range []string{"198.51.100.1:1", "198.51.100.2:1"} {
		w := post(h, validBody(t), "application/json", ip)
		require.Equal(t, http.StatusOK, w.Code, "send %d", i)
	}

	w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = "  CLIENT@example.com " }), "application/json", "198.51.100.3:1")
	require.Equal(t, http.StatusTooManyRequests, w.Code, "email is normalised before limiting")
	assert.Equal(t, "rate_limited", decodeError(t, w).Error)
	assert.Equal(t, 43200, decodeError(t, w).RetryAfterSeconds)
}

func TestServeHTTP_GlobalDailyLimit(t *testing.T) {
	t.Parallel()

	l := defaultLimits()
	l.global = 1
	sender := &fakeSender{}
	h := newHandler(t, sender, l)

	require.Equal(t, http.StatusOK, post(h, validBody(t), "application/json", "198.51.100.1:1").Code)

	w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = "other@example.com" }), "application/json", "198.51.100.2:1")
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "daily_limit", decodeError(t, w).Error)
}

func TestServeHTTP_RejectedSendRefundsOtherBuckets(t *testing.T) {
	t.Parallel()

	l := defaultLimits()
	l.email = 1
	sender := &fakeSender{}
	h := newHandler(t, sender, l)

	require.Equal(t, http.StatusOK, post(h, validBody(t), "application/json", "").Code)
	require.Equal(t, http.StatusTooManyRequests, post(h, validBody(t), "application/json", "").Code)
	require.Equal(t, http.StatusTooManyRequests, post(h, validBody(t), "application/json", "").Code)

	for i, email := range []string{"x@example.com", "y@example.com"} {
		w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = email }), "application/json", "")
		assert.Equal(t, http.StatusOK, w.Code, "ip send %d must still be available", i)
	}
}

func TestServeHTTP_OwnerEmailFailureIs503(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{ownerErr: errors.New("smtp down")}
	w := post(newHandler(t, sender, defaultLimits()), validBody(t), "application/json", "")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "mail_unavailable", decodeError(t, w).Error)
}

func TestServeHTTP_ConfirmationFailureStillSucceeds(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{clientErr: errors.New("mailbox full")}
	w := post(newHandler(t, sender, defaultLimits()), validBody(t), "application/json", "")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"status":"sent"}`, w.Body.String())
}

func TestServeHTTP_FirstTimeOfferSubject(t *testing.T) {
	t.Parallel()

	sender := &fakeSender{}
	body := bodyFor(t, func(r *booking.Request) { r.PackageID = "first_time" })
	w := post(newHandler(t, sender, defaultLimits()), body, "application/json", "")

	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, strings.HasPrefix(sender.Calls()[0][0].Subject, "[FIRST-TIME OFFER CLAIMED]"))
}

func TestWriteJSON_EncodeFailure(t *testing.T) {
	t.Parallel()

	w := httptest.NewRecorder()
	writeJSON(w, http.StatusOK, func() {})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal"}`, w.Body.String())
}
