package content

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
)

func TestLoad_RealEmbeddedContentIsValid(t *testing.T) {
	t.Parallel()

	got, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "Star Tarot", got.BrandName)
	assert.Len(t, got.USPs, 6)
	assert.Equal(t, []string{"first_time", "single", "triple", "five"}, packageIDs(got))
	assert.Equal(t, []int{119, 169, 349, 499}, packagePrices(got))
	assert.Equal(t, []int{1, 1, 3, 5}, packageQuestions(got))

	first, ok := got.Package("first_time")
	require.True(t, ok)
	assert.True(t, first.FirstTimeOnly)

	assert.Len(t, got.Testimonials, 3)
	assert.Empty(t, got.Contact.WhatsApp, "whatsapp stays hidden until a business number exists")
}

func TestLoad_IsCached(t *testing.T) {
	t.Parallel()

	first, err := Load()
	require.NoError(t, err)
	second, err := Load()
	require.NoError(t, err)
	assert.Equal(t, first, second)
}

func TestContent_Lookups(t *testing.T) {
	t.Parallel()

	got, err := Load()
	require.NoError(t, err)

	pkg, ok := got.Package("triple")
	require.True(t, ok)
	assert.Equal(t, 3, pkg.Questions)
	_, ok = got.Package("nope")
	assert.False(t, ok)

	readingType, ok := got.ReadingType("love")
	require.True(t, ok)
	assert.Equal(t, "Love life", readingType.Label)
	_, ok = got.ReadingType("nope")
	assert.False(t, ok)

	language, ok := got.Language("hindi")
	require.True(t, ok)
	assert.Equal(t, "Hindi", language.Label)
	_, ok = got.Language("nope")
	assert.False(t, ok)
}

func TestParse_RejectsPlaceholders(t *testing.T) {
	t.Parallel()

	_, err := Parse(setField(rawContent, "reader_name", "${READER}"))
	assert.ErrorContains(t, err, "placeholders are not allowed")
}

func TestParse_RejectsUnknownKeys(t *testing.T) {
	t.Parallel()

	_, err := Parse(rawContent + "\nprices_typo: 1\n")
	assert.ErrorContains(t, err, "field prices_typo not found")
}

func TestParse_RejectsMalformedYAML(t *testing.T) {
	t.Parallel()

	_, err := Parse("brand_name: [")
	assert.ErrorContains(t, err, "content: parse")
}

func TestParse_RejectsMissingTestimonialImage(t *testing.T) {
	t.Parallel()

	_, err := Parse(strings.Replace(rawContent, "file: testimonial-02.png", "file: missing.png", 1))
	assert.EqualError(t, err, "content: testimonial images not found: missing.png")
}

func TestParse_ValidationRules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		mutate   func(string) string
		wantPath string
		wantCode string
	}{
		{"brand required", setFieldFn("brand_name", `""`), "brand_name", "required"},
		{"package id snake case", swap("id: first_time", "id: First-Time"), "packages[0].id", "invalid"},
		{"duplicate package id", swap("id: single", "id: first_time"), "packages", "duplicate"},
		{"too many questions", swap("questions: 5", "questions: 6"), "packages[3].questions", "out_of_range"},
		{"zero price", swap("price: 169", "price: 0"), "packages[1].price", "out_of_range"},
		{"unknown usp icon", swap("icon: voice", "icon: rocket"), "usps[0].icon", "invalid"},
		{"duplicate language", swap("id: punjabi", "id: hindi"), "languages", "duplicate"},
		{"http social link", setFieldFn("instagram", "http://instagram.com/x"), "contact.instagram", "invalid_url"},
		{"bad contact email", setFieldFn("email", "not-an-email"), "contact.email", "invalid_email"},
		{"whatsapp letters", setFieldFn("whatsapp", "call-me"), "contact.whatsapp", "invalid"},
		{"pixel letters", setFieldFn("meta_pixel_id", "abc12345"), "meta_pixel_id", "invalid"},
		{"question max below min", setFieldFn("question_max", "2"), "limits.question_max", "out_of_range"},
		{"missing form disclaimer", setFieldFn("form_disclaimer", `""`), "legal.form_disclaimer", "required"},
		{"site url must be https", setFieldFn("site_url", "http://startarot.in"), "seo.site_url", "invalid_url"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mutated := tc.mutate(rawContent)
			require.NotEqual(t, rawContent, mutated)

			_, err := Parse(mutated)

			var fieldErrs validation.FieldErrors
			require.True(t, errors.As(err, &fieldErrs), "got %v", err)
			assert.Equal(t, tc.wantCode, fieldErrs[tc.wantPath], "all errors: %v", fieldErrs)
		})
	}
}

func TestParse_FilledOptionalFieldsAreAccepted(t *testing.T) {
	t.Parallel()

	raw := rawContent
	for key, value := range map[string]string{
		"reader_name":   "Aanya",
		"instagram":     "https://instagram.com/startarot",
		"email":         "hello@startarot.in",
		"whatsapp":      `"919876543210"`,
		"meta_pixel_id": `"123456789012345"`,
		"site_url":      "https://startarot.in",
	} {
		raw = setField(raw, key, value)
	}

	got, err := Parse(raw)
	require.NoError(t, err)
	assert.Equal(t, "Aanya", got.ReaderName)
	assert.Equal(t, "hello@startarot.in", got.Contact.Email)
	assert.Equal(t, "919876543210", got.Contact.WhatsApp)
	assert.Equal(t, "123456789012345", got.MetaPixelID)
}

func setField(raw, key, value string) string {
	pattern := regexp.MustCompile(`(?m)^(\s*)` + regexp.QuoteMeta(key) + `:.*$`)
	replaced := false
	return pattern.ReplaceAllStringFunc(raw, func(line string) string {
		if replaced {
			return line
		}
		replaced = true
		indent := pattern.FindStringSubmatch(line)[1]
		return indent + key + ": " + value
	})
}

func setFieldFn(key, value string) func(string) string {
	return func(raw string) string { return setField(raw, key, value) }
}

func swap(old, replacement string) func(string) string {
	return func(raw string) string { return strings.Replace(raw, old, replacement, 1) }
}

func packageIDs(c Content) []string {
	return lo.Map(c.Packages, func(p Package, _ int) string { return p.ID })
}

func packagePrices(c Content) []int {
	return lo.Map(c.Packages, func(p Package, _ int) int { return p.Price })
}

func packageQuestions(c Content) []int {
	return lo.Map(c.Packages, func(p Package, _ int) int { return p.Questions })
}
