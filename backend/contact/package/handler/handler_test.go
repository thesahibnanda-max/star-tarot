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
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

type fakeSaver struct {
	mu       sync.Mutex
	saved    []enquiry.Enquiry
	err      error
	deadline time.Duration
}

func (f *fakeSaver) Save(ctx context.Context, e enquiry.Enquiry) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if deadline, ok := ctx.Deadline(); ok {
		f.deadline = time.Until(deadline)
	}
	if f.err != nil {
		return "", f.err
	}
	f.saved = append(f.saved, e)
	return enquiry.MongoStore, nil
}

func (f *fakeSaver) Calls() []enquiry.Enquiry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]enquiry.Enquiry(nil), f.saved...)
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

func newHandler(t *testing.T, saver enquiry.Saver, l limits) *Handler {
	t.Helper()
	site, err := content.Load()
	require.NoError(t, err)
	h, err := New(Config{BodyLimitBytes: 32768, SaveTimeout: 10 * time.Second}, site, newLimiter(t, l), saver, slog.New(slog.NewTextHandler(io.Discard, nil)))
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

	_, err = New(Config{BodyLimitBytes: 32768}, site, newLimiter(t, defaultLimits()), &fakeSaver{}, logger)
	assert.ErrorContains(t, err, "contact:")

	partial, err := ratelimit.New(ratelimit.Config{CacheSize: 10, TTL: time.Hour, Rules: map[string]ratelimit.Rule{
		GroupAttempts: {Requests: 1, Per: time.Hour, Burst: 1},
	}})
	require.NoError(t, err)
	_, err = New(Config{BodyLimitBytes: 32768, SaveTimeout: time.Second}, site, partial, &fakeSaver{}, logger)
	assert.ErrorContains(t, err, "missing rules: contact_email, contact_global, contact_ip_sends")
}

func TestServeHTTP_Success(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{}
	age := 31
	body := bodyFor(t, func(r *booking.Request) {
		r.PackageID = "triple"
		r.ReadingType = "career"
		r.Language = "hindi"
		r.Questions = []string{"  Will I get the job?  ", "Should I move cities?", "What is blocking me?"}
		r.Name = " Asha "
		r.Age = &age
		r.Email = " Client@Example.com "
		r.Phone = "+91 98765 43210"
		r.Details = "Born in March"
	})
	w := post(newHandler(t, saver, defaultLimits()), body, "application/json; charset=utf-8", "198.51.100.7:1234")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"status":"received"}`, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.Contains(t, w.Header().Get("Content-Type"), "application/json")

	calls := saver.Calls()
	require.Len(t, calls, 1)
	saved := calls[0]
	assert.Len(t, saved.ID, 26, "a ULID")
	assert.Equal(t, time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), saved.ReceivedAt)
	assert.Equal(t, enquiry.Enquiry{
		ID:             saved.ID,
		ReceivedAt:     saved.ReceivedAt,
		PackageID:      "triple",
		PackageLabel:   "3 questions",
		Price:          349,
		FirstTimeOffer: false,
		ReadingType:    "Career",
		Language:       "Hindi",
		Questions:      []string{"Will I get the job?", "Should I move cities?", "What is blocking me?"},
		Name:           "Asha",
		Age:            &age,
		Email:          "client@example.com",
		Phone:          "+91 98765 43210",
		Details:        "Born in March",
		ClientIP:       "198.51.100.7",
	}, saved)
	assert.InDelta(t, (10 * time.Second).Seconds(), saver.deadline.Seconds(), 1, "save gets the configured timeout")
}

func TestServeHTTP_EveryEnquiryGetsItsOwnID(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{}
	h := newHandler(t, saver, defaultLimits())
	for _, email := range []string{"a@example.com", "b@example.com"} {
		require.Equal(t, http.StatusOK, post(h, bodyFor(t, func(r *booking.Request) { r.Email = email }), "application/json", "").Code)
	}
	calls := saver.Calls()
	require.Len(t, calls, 2)
	assert.NotEqual(t, calls[0].ID, calls[1].ID)
	assert.Less(t, calls[0].ID, calls[1].ID, "ids sort in arrival order")
}

func TestServeHTTP_UsesForwardedIPFromLoopbackProxy(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{}
	h := newHandler(t, saver, defaultLimits())
	r := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(validBody(t)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", "203.0.113.50")
	r.RemoteAddr = "127.0.0.1:40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "203.0.113.50", saver.Calls()[0].ClientIP)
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
			saver := &fakeSaver{}
			w := post(newHandler(t, saver, defaultLimits()), tc.body, tc.contentType, "")
			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, tc.code, decodeError(t, w).Error)
			assert.Empty(t, saver.Calls())
		})
	}
}

func TestServeHTTP_ValidationErrorsReturnFieldCodes(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{}
	body := bodyFor(t, func(r *booking.Request) {
		r.PackageID = "triple"
		r.Email = "nope"
	})
	w := post(newHandler(t, saver, defaultLimits()), body, "application/json", "")

	require.Equal(t, http.StatusBadRequest, w.Code)
	response := decodeError(t, w)
	assert.Equal(t, "invalid_request", response.Error)
	assert.Equal(t, "wrong_count", response.Fields["questions"])
	assert.Equal(t, "invalid_email", response.Fields["email"])
	assert.Empty(t, saver.Calls())
}

func TestServeHTTP_BotsGetFakeSuccessAndNothingIsSaved(t *testing.T) {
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
			saver := &fakeSaver{}
			w := post(newHandler(t, saver, defaultLimits()), bodyFor(t, tc.mutate), "application/json", "")
			assert.Equal(t, http.StatusOK, w.Code)
			assert.JSONEq(t, `{"status":"received"}`, w.Body.String())
			assert.Empty(t, saver.Calls())
		})
	}
}

func TestServeHTTP_AttemptLimitCountsInvalidRequests(t *testing.T) {
	t.Parallel()

	l := defaultLimits()
	l.attempts = 2
	saver := &fakeSaver{}
	h := newHandler(t, saver, l)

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
	assert.Empty(t, saver.Calls())

	other := post(h, validBody(t), "application/json", "198.51.100.1:5000")
	assert.Equal(t, http.StatusOK, other.Code, "another ip is unaffected")
}

func TestServeHTTP_SendLimitPerIP(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{}
	h := newHandler(t, saver, defaultLimits())

	for i, email := range []string{"a@example.com", "b@example.com", "c@example.com"} {
		w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = email }), "application/json", "")
		require.Equal(t, http.StatusOK, w.Code, "send %d", i)
	}

	w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = "d@example.com" }), "application/json", "")
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "rate_limited", decodeError(t, w).Error)
	assert.Len(t, saver.Calls(), 3)
}

func TestServeHTTP_SendLimitPerEmailAcrossIPs(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{}
	h := newHandler(t, saver, defaultLimits())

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
	saver := &fakeSaver{}
	h := newHandler(t, saver, l)

	require.Equal(t, http.StatusOK, post(h, validBody(t), "application/json", "198.51.100.1:1").Code)

	w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = "other@example.com" }), "application/json", "198.51.100.2:1")
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "daily_limit", decodeError(t, w).Error)
}

func TestServeHTTP_RejectedSendRefundsOtherBuckets(t *testing.T) {
	t.Parallel()

	l := defaultLimits()
	l.email = 1
	saver := &fakeSaver{}
	h := newHandler(t, saver, l)

	require.Equal(t, http.StatusOK, post(h, validBody(t), "application/json", "").Code)
	require.Equal(t, http.StatusTooManyRequests, post(h, validBody(t), "application/json", "").Code)
	require.Equal(t, http.StatusTooManyRequests, post(h, validBody(t), "application/json", "").Code)

	for i, email := range []string{"x@example.com", "y@example.com"} {
		w := post(h, bodyFor(t, func(r *booking.Request) { r.Email = email }), "application/json", "")
		assert.Equal(t, http.StatusOK, w.Code, "ip send %d must still be available", i)
	}
}

func TestServeHTTP_StorageFailureIs503(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{err: errors.New("every store is down")}
	w := post(newHandler(t, saver, defaultLimits()), validBody(t), "application/json", "")

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "storage_unavailable", decodeError(t, w).Error)
	assert.Empty(t, saver.Calls())
}

func TestServeHTTP_FirstTimeOfferIsFlagged(t *testing.T) {
	t.Parallel()

	saver := &fakeSaver{}
	body := bodyFor(t, func(r *booking.Request) { r.PackageID = "first_time" })
	w := post(newHandler(t, saver, defaultLimits()), body, "application/json", "")

	require.Equal(t, http.StatusOK, w.Code)
	saved := saver.Calls()[0]
	assert.True(t, saved.FirstTimeOffer)
	assert.Equal(t, 119, saved.Price)
	assert.Nil(t, saved.Age)
}

func TestWriteJSON_EncodeFailure(t *testing.T) {
	t.Parallel()

	w := httptest.NewRecorder()
	writeJSON(w, http.StatusOK, func() {})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal"}`, w.Body.String())
}
