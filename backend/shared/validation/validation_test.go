package validation

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type validationItem struct {
	ID    string `json:"id" yaml:"id" validate:"required,snake_id"`
	Label string `json:"label" yaml:"label" validate:"required,singleline,max=10"`
}

type validationSample struct {
	Name    string           `json:"name" yaml:"name" validate:"required,singleline"`
	Email   string           `json:"email" yaml:"email" validate:"omitempty,email"`
	Site    string           `json:"site" yaml:"site" validate:"omitempty,httpsurl"`
	Phone   string           `json:"phone" yaml:"phone" validate:"omitempty,phone_chars"`
	Count   int              `json:"count" yaml:"count" validate:"gte=1,lte=5"`
	Items   []validationItem `json:"items" yaml:"items" validate:"required,min=1,unique=ID,dive"`
	Ignored string           `json:"-" yaml:"-" validate:"required"`
	NoJSON  string           `validate:"required"`
}

func validSample() validationSample {
	return validationSample{
		Name:    "ok",
		Email:   "a@b.co",
		Site:    "https://example.com/path",
		Count:   3,
		Items:   []validationItem{{ID: "first_item", Label: "One"}},
		Ignored: "x",
		NoJSON:  "x",
	}
}

func TestStruct_Valid(t *testing.T) {
	t.Parallel()

	assert.NoError(t, Struct(validSample()))
}

func TestStruct_FieldCodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		mutate   func(*validationSample)
		wantPath string
		wantCode string
	}{
		{"required", func(s *validationSample) { s.Name = "" }, "name", "required"},
		{"singleline", func(s *validationSample) { s.Name = "a\nb" }, "name", "invalid"},
		{"carriage return", func(s *validationSample) { s.Name = "a\rb" }, "name", "invalid"},
		{"email", func(s *validationSample) { s.Email = "nope" }, "email", "invalid_email"},
		{"http url", func(s *validationSample) { s.Site = "http://example.com" }, "site", "invalid_url"},
		{"url without host", func(s *validationSample) { s.Site = "https://" }, "site", "invalid_url"},
		{"url with credentials", func(s *validationSample) { s.Site = "https://u:p@example.com" }, "site", "invalid_url"},
		{"phone letters", func(s *validationSample) { s.Phone = "call me" }, "phone", "invalid_phone"},
		{"phone too short", func(s *validationSample) { s.Phone = "123" }, "phone", "invalid_phone"},
		{"phone plus in middle", func(s *validationSample) { s.Phone = "98+76543210" }, "phone", "invalid_phone"},
		{"range low", func(s *validationSample) { s.Count = 0 }, "count", "out_of_range"},
		{"range high", func(s *validationSample) { s.Count = 6 }, "count", "out_of_range"},
		{"empty slice", func(s *validationSample) { s.Items = nil }, "items", "required"},
		{"duplicate ids", func(s *validationSample) {
			s.Items = []validationItem{{ID: "a", Label: "x"}, {ID: "a", Label: "y"}}
		}, "items", "duplicate"},
		{"nested snake id", func(s *validationSample) { s.Items[0].ID = "Bad-ID" }, "items[0].id", "invalid"},
		{"nested max", func(s *validationSample) { s.Items[0].Label = "far too long label" }, "items[0].label", "too_long"},
		{"json dash falls back to field name", func(s *validationSample) { s.Ignored = "" }, "Ignored", "required"},
		{"no json tag uses field name", func(s *validationSample) { s.NoJSON = "" }, "NoJSON", "required"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sample := validSample()
			tc.mutate(&sample)

			err := Struct(sample)
			var fieldErrs FieldErrors
			require.True(t, errors.As(err, &fieldErrs), "got %T: %v", err, err)
			assert.Equal(t, tc.wantCode, fieldErrs[tc.wantPath], "all errors: %v", fieldErrs)
		})
	}
}

func TestStruct_ValidPhones(t *testing.T) {
	t.Parallel()

	for _, phone := range []string{"+91 98765 43210", "9876543210", "(022) 2345-6789", "+1-415-555-0100"} {
		sample := validSample()
		sample.Phone = phone
		assert.NoError(t, Struct(sample), phone)
	}
}

func TestStruct_NonStructInput(t *testing.T) {
	t.Parallel()

	err := Struct("not a struct")
	require.Error(t, err)
	var fieldErrs FieldErrors
	assert.False(t, errors.As(err, &fieldErrs))
}

func TestFieldErrors_ErrorIsSortedAndReadable(t *testing.T) {
	t.Parallel()

	err := FieldErrors{"b": "required", "a": "too_long"}
	assert.EqualError(t, err, "validation failed: a: too_long; b: required")
}

func TestVar(t *testing.T) {
	t.Parallel()

	assert.NoError(t, Var("hello", "min=2,max=10"))
	assert.Error(t, Var("h", "min=2,max=10"))
	assert.Error(t, Var("line\nbreak", "singleline"))
}

func TestCode(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "too_short", Code("min"))
	assert.Equal(t, "wrong_count", Code("len"))
	assert.Equal(t, "invalid", Code("something_new"))
}
