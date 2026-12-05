package booking

import (
	"strings"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

func loadSite(t *testing.T) content.Content {
	t.Helper()
	site, err := content.Load()
	require.NoError(t, err)
	return site
}

func validRequest() Request {
	return Request{
		PackageID:   "triple",
		ReadingType: "career",
		Language:    "hindi",
		Questions:   []string{"Will I get the new job?", "Should I move cities?", "Is my manager supportive?"},
		Name:        "Riya",
		Age:         lo.ToPtr(27),
		Details:     "Interview next week.",
		Email:       "riya@example.com",
		Phone:       "+91 98765 43210",
		ElapsedMs:   15000,
	}
}

func TestValidate_ValidRequest(t *testing.T) {
	t.Parallel()

	got, errs := Validate(validRequest(), loadSite(t))
	require.Empty(t, errs)
	assert.Equal(t, "triple", got.Package.ID)
	assert.Equal(t, 349, got.Package.Price)
	assert.Equal(t, "Career", got.ReadingType.Label)
	assert.Equal(t, "Hindi", got.Language.Label)
}

func TestValidate_OnlyRequiredFields(t *testing.T) {
	t.Parallel()

	request := Request{
		PackageID:   "first_time",
		ReadingType: "love",
		Language:    "mix",
		Questions:   []string{"Does he still think about me?"},
		Email:       "a@b.co",
		ElapsedMs:   9000,
	}
	got, errs := Validate(request, loadSite(t))
	require.Empty(t, errs)
	assert.True(t, got.Package.FirstTimeOnly)
}

func TestValidate_Normalizes(t *testing.T) {
	t.Parallel()

	request := validRequest()
	request.Email = "  Riya@Example.COM "
	request.Name = "  Riya  "
	request.Questions = []string{"  Will I get the new job?  ", "Should I move cities?", "Is my manager supportive?"}
	request.PackageID = " triple "

	got, errs := Validate(request, loadSite(t))
	require.Empty(t, errs)
	assert.Equal(t, "riya@example.com", got.Request.Email)
	assert.Equal(t, "Riya", got.Request.Name)
	assert.Equal(t, "Will I get the new job?", got.Request.Questions[0])
}

func TestValidate_FieldErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*Request)
		want   map[string]string
	}{
		{"missing package", func(r *Request) { r.PackageID = "" }, map[string]string{"package_id": "required"}},
		{"unknown package", func(r *Request) { r.PackageID = "ten" }, map[string]string{"package_id": "invalid"}},
		{"unknown reading type", func(r *Request) { r.ReadingType = "lottery" }, map[string]string{"reading_type": "invalid"}},
		{"missing language", func(r *Request) { r.Language = "" }, map[string]string{"language": "required"}},
		{"unknown language", func(r *Request) { r.Language = "klingon" }, map[string]string{"language": "invalid"}},
		{"too few questions for package", func(r *Request) { r.Questions = r.Questions[:2] }, map[string]string{"questions": "wrong_count"}},
		{"more than five questions", func(r *Request) {
			r.Questions = []string{"q one?", "q two?", "q three", "q four?", "q five?", "q six?"}
		}, map[string]string{"questions": "too_long"}},
		{"no questions", func(r *Request) { r.Questions = nil }, map[string]string{"questions": "required"}},
		{"blank question", func(r *Request) { r.Questions[1] = "   " }, map[string]string{"questions[1]": "required"}},
		{"short question", func(r *Request) { r.Questions[0] = "Hi?" }, map[string]string{"questions[0]": "too_short"}},
		{"long question", func(r *Request) { r.Questions[2] = strings.Repeat("a", 501) }, map[string]string{"questions[2]": "too_long"}},
		{"missing email", func(r *Request) { r.Email = "" }, map[string]string{"email": "required"}},
		{"bad email", func(r *Request) { r.Email = "riya@" }, map[string]string{"email": "invalid_email"}},
		{"email header injection", func(r *Request) { r.Email = "a@b.co\nBcc: victim@x.com" }, map[string]string{"email": "invalid"}},
		{"name with newline", func(r *Request) { r.Name = "Riya\nBcc: x@y.z" }, map[string]string{"name": "invalid"}},
		{"long name", func(r *Request) { r.Name = strings.Repeat("n", 81) }, map[string]string{"name": "too_long"}},
		{"age zero", func(r *Request) { r.Age = lo.ToPtr(0) }, map[string]string{"age": "out_of_range"}},
		{"age too high", func(r *Request) { r.Age = lo.ToPtr(121) }, map[string]string{"age": "out_of_range"}},
		{"phone letters", func(r *Request) { r.Phone = "call me maybe" }, map[string]string{"phone": "invalid_phone"}},
		{"long details", func(r *Request) { r.Details = strings.Repeat("d", 1501) }, map[string]string{"details": "too_long"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			request := validRequest()
			request.Questions = append([]string(nil), request.Questions...)
			tc.mutate(&request)

			got, errs := Validate(request, loadSite(t))
			assert.Equal(t, Booking{}, got)
			for field, code := range tc.want {
				assert.Equal(t, code, errs[field], "field %s, all errors: %v", field, errs)
			}
		})
	}
}

func TestValidate_UnicodeLengthsCountCharacters(t *testing.T) {
	t.Parallel()

	request := validRequest()
	request.Name = strings.Repeat("र", 80)
	request.Questions[0] = "क्या मुझे नौकरी मिलेगी?"

	_, errs := Validate(request, loadSite(t))
	assert.Empty(t, errs)
}

func TestIsLikelyBot(t *testing.T) {
	t.Parallel()

	limits := loadSite(t).Limits

	human := validRequest()
	assert.False(t, IsLikelyBot(human, limits))

	honeypot := validRequest()
	honeypot.Website = "http://spam.example"
	assert.True(t, IsLikelyBot(honeypot, limits))

	tooFast := validRequest()
	tooFast.ElapsedMs = 400
	assert.True(t, IsLikelyBot(tooFast, limits))
}

func buildTestEmails(t *testing.T, request Request) (Booking, string, string, string, string, string, string) {
	t.Helper()
	site := loadSite(t)
	booking, errs := Validate(request, site)
	require.Empty(t, errs)

	owner, confirmation, err := BuildEmails(booking, site, EmailMeta{
		OwnerEmail: "owner@example.com",
		ClientIP:   "203.0.113.7",
		ReceivedAt: time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	assert.Equal(t, "owner@example.com", owner.To)
	assert.Equal(t, booking.Request.Email, owner.ReplyTo)
	assert.Equal(t, booking.Request.Email, confirmation.To)
	assert.Empty(t, confirmation.ReplyTo)

	return booking, owner.Subject, owner.Text, owner.HTML, confirmation.Subject, confirmation.Text, confirmation.HTML
}

func TestBuildEmails_OwnerEmailHasEverything(t *testing.T) {
	t.Parallel()

	_, subject, text, html, _, _, _ := buildTestEmails(t, validRequest())

	assert.Equal(t, "New booking: 3 questions · Career", subject)
	for _, want := range []string{
		"3 questions (₹349)", "Career", "Hindi",
		"1. Will I get the new job?", "2. Should I move cities?", "3. Is my manager supportive?",
		"riya@example.com", "+91 98765 43210", "Riya", "27", "Interview next week.",
		"203.0.113.7", "Sat, 05 Dec 2026 10:30 UTC",
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "FIRST-TIME OFFER CLAIMED")
	assert.Contains(t, html, "<li style=\"margin-bottom:6px;\">Should I move cities?</li>")
	assert.NotContains(t, html, "FIRST-TIME OFFER CLAIMED")
}

func TestBuildEmails_OptionalFieldsShowDash(t *testing.T) {
	t.Parallel()

	request := validRequest()
	request.Name, request.Phone, request.Details, request.Age = "", "", "", nil

	_, _, text, html, _, _, _ := buildTestEmails(t, request)
	assert.Contains(t, text, "Phone:   -")
	assert.Contains(t, text, "Name:    -")
	assert.Contains(t, text, "Age:     -")
	assert.Contains(t, html, "<strong>Age:</strong> -")
}

func TestBuildEmails_FirstTimeOfferIsFlagged(t *testing.T) {
	t.Parallel()

	request := validRequest()
	request.PackageID = "first_time"
	request.Questions = request.Questions[:1]

	_, subject, text, html, _, confirmationText, _ := buildTestEmails(t, request)
	assert.Equal(t, "[FIRST-TIME OFFER CLAIMED] New booking: First reading · Career", subject)
	assert.True(t, strings.HasPrefix(text, "*** FIRST-TIME OFFER CLAIMED"))
	assert.Contains(t, html, "FIRST-TIME OFFER CLAIMED")
	assert.Contains(t, confirmationText, "First reading (₹99)")
}

func TestBuildEmails_HTMLEscapesVisitorInput(t *testing.T) {
	t.Parallel()

	request := validRequest()
	request.Questions[0] = `<script>alert("x")</script> will it work?`
	request.Details = `<img src=x onerror=alert(1)>`

	_, _, text, html, _, _, _ := buildTestEmails(t, request)
	assert.NotContains(t, html, "<script>")
	assert.NotContains(t, html, "<img src=x")
	assert.Contains(t, html, "&lt;script&gt;")
	assert.Contains(t, text, `<script>alert("x")</script>`, "plain text keeps the raw text")
}

func TestBuildEmails_ConfirmationNeverEchoesVisitorText(t *testing.T) {
	t.Parallel()

	request := validRequest()
	request.Name = "Buy cheap pills at spam.example"
	request.Questions[0] = "Visit spam.example for free money now"
	request.Details = "spam.example spam.example"

	booking, _, _, _, subject, text, html := buildTestEmails(t, request)
	for _, body := range []string{subject, text, html} {
		assert.NotContains(t, body, "spam.example")
		assert.NotContains(t, body, booking.Request.Email)
	}
	assert.Equal(t, "We received your Star Tarot booking ✦", subject)
	assert.Contains(t, text, "3 questions (₹349)")
	assert.Contains(t, text, "within 24 hours")
	assert.Contains(t, text, "voice note in Hindi")
	assert.Contains(t, html, "Your request is in")
}
