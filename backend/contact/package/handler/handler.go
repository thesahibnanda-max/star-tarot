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
	"github.com/thesahibnanda-max/star-tarot/backend/shared/clientip"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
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

	globalKey   = "all"
	sendTimeout = 45 * time.Second
)

type Config struct {
	OwnerEmail     string `json:"owner_email" yaml:"owner_email" validate:"required,email"`
	BodyLimitBytes int64  `json:"body_limit_bytes" yaml:"body_limit_bytes" validate:"gte=1024,lte=1048576"`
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
	sender  mailer.Sender
	logger  *slog.Logger
	now     func() time.Time
}

func New(config Config, site content.Content, limiter *ratelimit.Limiter, sender mailer.Sender, logger *slog.Logger) (*Handler, error) {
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
		sender:  sender,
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
		writeJSON(w, http.StatusOK, SuccessResponse{Status: "sent"})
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

	owner, confirmation, err := booking.BuildEmails(validBooking, h.site, booking.EmailMeta{
		OwnerEmail: h.config.OwnerEmail,
		ClientIP:   ip,
		ReceivedAt: h.now(),
	})
	if err != nil {
		h.logger.Error("contact: build emails", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: "mail_unavailable"})
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), sendTimeout)
	defer cancel()

	sendErrs := h.sender.Send(ctx, owner, confirmation)
	if sendErrs[0] != nil {
		h.logger.Error("contact: owner email failed", "error", sendErrs[0], "ip", ip)
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: "mail_unavailable"})
		return
	}
	if sendErrs[1] != nil {
		h.logger.Warn("contact: confirmation email failed", "error", sendErrs[1])
	}

	h.logger.Info("contact: booking sent", "package", validBooking.Package.ID, "first_time", validBooking.Package.FirstTimeOnly, "ip", ip)
	writeJSON(w, http.StatusOK, SuccessResponse{Status: "sent"})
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
