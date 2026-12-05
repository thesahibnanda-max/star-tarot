package validation

import (
	"errors"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/samber/lo"
)

var (
	snakeIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	phonePattern   = regexp.MustCompile(`^\+?[0-9(][0-9 ()-]{5,19}$`)
	validate       = newValidator()
)

var tagCodes = map[string]string{
	"required":         "required",
	"required_without": "required",
	"min":              "too_short",
	"max":              "too_long",
	"len":              "wrong_count",
	"gte":              "out_of_range",
	"lte":              "out_of_range",
	"gtefield":         "out_of_range",
	"email":            "invalid_email",
	"singleline":       "invalid",
	"snake_id":         "invalid",
	"phone_chars":      "invalid_phone",
	"httpsurl":         "invalid_url",
	"numeric":          "invalid",
	"oneof":            "invalid",
	"unique":           "duplicate",
}

type FieldErrors map[string]string

func (f FieldErrors) Error() string {
	keys := lo.Keys(f)
	sort.Strings(keys)
	parts := lo.Map(keys, func(key string, _ int) string {
		return key + ": " + f[key]
	})
	return "validation failed: " + strings.Join(parts, "; ")
}

func Struct(value any) error {
	err := validate.Struct(value)
	if err == nil {
		return nil
	}

	var validationErrs validator.ValidationErrors
	if !errors.As(err, &validationErrs) {
		return err
	}

	fieldErrs := FieldErrors{}
	for _, fieldErr := range validationErrs {
		fieldErrs[fieldPath(fieldErr.Namespace())] = Code(fieldErr.Tag())
	}
	return fieldErrs
}

func Var(value any, tag string) error {
	return validate.Var(value, tag)
}

func Code(tag string) string {
	if code, ok := tagCodes[tag]; ok {
		return code
	}
	return "invalid"
}

func fieldPath(namespace string) string {
	_, path, found := strings.Cut(namespace, ".")
	if !found {
		return namespace
	}
	return path
}

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())

	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		if name == "" {
			return field.Name
		}
		return name
	})

	lo.Must0(v.RegisterValidation("singleline", func(fl validator.FieldLevel) bool {
		return !strings.ContainsAny(fl.Field().String(), "\r\n")
	}))

	lo.Must0(v.RegisterValidation("snake_id", func(fl validator.FieldLevel) bool {
		return snakeIDPattern.MatchString(fl.Field().String())
	}))

	lo.Must0(v.RegisterValidation("phone_chars", func(fl validator.FieldLevel) bool {
		return phonePattern.MatchString(fl.Field().String())
	}))

	lo.Must0(v.RegisterValidation("httpsurl", func(fl validator.FieldLevel) bool {
		parsed, err := url.Parse(fl.Field().String())
		return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil
	}))

	return v
}
