package booking

import (
	"strings"
	"testing"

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
