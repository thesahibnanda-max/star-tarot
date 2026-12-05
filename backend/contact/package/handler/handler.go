package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend/contact/package/booking"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/clientip"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

const (
	GroupAttempts = "contact_ip_attempts"
	GroupIPSends  = "contact_ip_sends"
	GroupEmail    = "contact_email"
	GroupGlobal   = "contact_global"

	globalKey      = "all"
	statusReceived = "received"
)

type Config struct {
	BodyLimitBytes int64         `json:"body_limit_bytes" yaml:"body_limit_bytes" validate:"gte=1024,lte=1048576"`
	SaveTimeout    time.Duration `json:"save_timeout" yaml:"save_timeout" validate:"gte=1000000000,lte=60000000000"`
}

type SuccessResponse struct {
	Status string `json:"status" yaml:"status"`
}

type ErrorResponse struct {
	Error             string            `json:"error" yaml:"error"`
	Fields            map[string]string `json:"fields,omitempty" yaml:"fields,omitempty"`
	RetryAfterSeconds int               `json:"retry_after_seconds,omitempty" yaml:"retry_after_seconds,omitempty"`
}

type Handler struct {
	config  Config
	site    content.Content
	limiter *ratelimit.Limiter
	saver   enquiry.Saver
	logger  *slog.Logger
	now     func() time.Time
}

func New(config Config, site content.Content, limiter *ratelimit.Limiter, saver enquiry.Saver, logger *slog.Logger) (*Handler, error) {
	if err := validation.Struct(config); err != nil {
		return nil, fmt.Errorf("contact: %w", err)
	}
	if err := limiter.Require(GroupAttempts, GroupIPSends, GroupEmail, GroupGlobal); err != nil {
		return nil, fmt.Errorf("contact: %w", err)
	}
	return &Handler{
		config:  config,
		site:    site,
		limiter: limiter,
		saver:   saver,
		logger:  logger,
		now:     utils.TimeNow,
	}, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, ErrorResponse{Error: "unsupported_media_type"})
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.config.BodyLimitBytes))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, ErrorResponse{Error: "body_too_large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "malformed_json"})
		return
	}

	ip := clientip.FromProxy(r)

	if ok, retryAfter := h.limiter.Allow(GroupAttempts, ip); !ok {
		h.writeRateLimited(w, "rate_limited", retryAfter)
		return
	}

	request, err := utils.StringToObjectJSON[booking.Request](string(body))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "malformed_json"})
		return
	}

	if booking.IsLikelyBot(request, h.site.Limits) {
		h.logger.Info("contact: dropped likely bot submission", "ip", ip)
		writeJSON(w, http.StatusOK, SuccessResponse{Status: statusReceived})
		return
	}

	validBooking, fieldErrs := booking.Validate(request, h.site)
	if len(fieldErrs) > 0 {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "invalid_request", Fields: fieldErrs})
		return
	}

	ok, retryAfter, denied := h.limiter.AllowAll(
		ratelimit.Check{Group: GroupIPSends, Key: ip},
		ratelimit.Check{Group: GroupEmail, Key: validBooking.Request.Email},
		ratelimit.Check{Group: GroupGlobal, Key: globalKey},
	)
	if !ok {
		code := "rate_limited"
		if lo.Contains(denied, GroupGlobal) {
			code = "daily_limit"
		}
		h.logger.Warn("contact: send limit reached", "ip", ip, "groups", denied)
		h.writeRateLimited(w, code, retryAfter)
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), h.config.SaveTimeout)
	defer cancel()

	store, err := h.saver.Save(ctx, newEnquiry(validBooking, h.now(), ip))
	if err != nil {
		h.logger.Error("contact: enquiry not saved", "error", err, "ip", ip)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: "storage_unavailable"})
		return
	}

	h.logger.Info("contact: enquiry saved", "store", store, "package", validBooking.Package.ID, "first_time", validBooking.Package.FirstTimeOnly, "ip", ip)
	writeJSON(w, http.StatusOK, SuccessResponse{Status: statusReceived})
}

func newEnquiry(valid booking.Booking, receivedAt time.Time, ip string) enquiry.Enquiry {
	request := valid.Request
	return enquiry.Enquiry{
		ID:             enquiry.NewID(),
		ReceivedAt:     receivedAt.UTC().Truncate(time.Millisecond),
		PackageID:      valid.Package.ID,
		PackageLabel:   valid.Package.Label,
		Price:          valid.Package.Price,
		FirstTimeOffer: valid.Package.FirstTimeOnly,
		ReadingType:    valid.ReadingType.Label,
		Language:       valid.Language.Label,
		Questions:      append([]string(nil), request.Questions...),
		Name:           request.Name,
		Age:            request.Age,
		Email:          request.Email,
		Phone:          request.Phone,
		Details:        request.Details,
		ClientIP:       ip,
	}
}

func (h *Handler) writeRateLimited(w http.ResponseWriter, code string, retryAfter time.Duration) {
	seconds := int(math.Ceil(retryAfter.Seconds()))
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeJSON(w, http.StatusTooManyRequests, ErrorResponse{Error: code, RetryAfterSeconds: seconds})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	payload, err := utils.ObjectToStringJSON(body)
	if err != nil {
		payload = `{"error":"internal"}`
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, payload)
}
