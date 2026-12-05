package booking

import (
	"errors"
	"fmt"
	"strings"

	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

type Request struct {
	PackageID   string   `json:"package_id" yaml:"package_id" validate:"required,max=40"`
	ReadingType string   `json:"reading_type" yaml:"reading_type" validate:"required,max=40"`
	Language    string   `json:"language" yaml:"language" validate:"required,max=40"`
	Questions   []string `json:"questions" yaml:"questions" validate:"required,min=1,max=5"`
	Name        string   `json:"name" yaml:"name" validate:"singleline"`
	Age         *int     `json:"age" yaml:"age" validate:"omitempty,gte=1,lte=120"`
	Details     string   `json:"details" yaml:"details"`
	Email       string   `json:"email" yaml:"email" validate:"required,singleline,max=254,email"`
	Phone       string   `json:"phone" yaml:"phone" validate:"omitempty,singleline,phone_chars"`
	Website     string   `json:"website" yaml:"website"`
	ElapsedMs   int64    `json:"elapsed_ms" yaml:"elapsed_ms"`
}

type Booking struct {
	Request     Request         `json:"request" yaml:"request"`
	Package     content.Package `json:"package" yaml:"package"`
	ReadingType content.Option  `json:"reading_type" yaml:"reading_type"`
	Language    content.Option  `json:"language" yaml:"language"`
}

func Normalize(request Request) Request {
	request.PackageID = strings.TrimSpace(request.PackageID)
	request.ReadingType = strings.TrimSpace(request.ReadingType)
	request.Language = strings.TrimSpace(request.Language)
	request.Questions = lo.Map(request.Questions, func(question string, _ int) string {
		return strings.TrimSpace(question)
	})
	request.Name = strings.TrimSpace(request.Name)
	request.Details = strings.TrimSpace(request.Details)
	request.Email = strings.ToLower(strings.TrimSpace(request.Email))
	request.Phone = strings.TrimSpace(request.Phone)
	return request
}

func IsLikelyBot(request Request, limits content.Limits) bool {
	return request.Website != "" || request.ElapsedMs < int64(limits.MinFillMs)
}

func Validate(request Request, site content.Content) (Booking, validation.FieldErrors) {
	request = Normalize(request)
	fieldErrs := validation.FieldErrors{}

	if err := validation.Struct(request); err != nil {
		var structErrs validation.FieldErrors
		if !errors.As(err, &structErrs) {
			fieldErrs["request"] = "invalid"
			return Booking{}, fieldErrs
		}
		for field, code := range structErrs {
			fieldErrs[field] = code
		}
	}

	if len(request.Questions) == 0 {
		fieldErrs["questions"] = "required"
	}

	pkg, packageFound := site.Package(request.PackageID)
	if !packageFound && fieldErrs["package_id"] == "" {
		fieldErrs["package_id"] = "invalid"
	}
	readingType, readingTypeFound := site.ReadingType(request.ReadingType)
	if !readingTypeFound && fieldErrs["reading_type"] == "" {
		fieldErrs["reading_type"] = "invalid"
	}
	language, languageFound := site.Language(request.Language)
	if !languageFound && fieldErrs["language"] == "" {
		fieldErrs["language"] = "invalid"
	}

	if packageFound && len(request.Questions) != pkg.Questions && fieldErrs["questions"] == "" {
		fieldErrs["questions"] = "wrong_count"
	}

	questionRule := fmt.Sprintf("min=%d,max=%d", site.Limits.QuestionMin, site.Limits.QuestionMax)
	for i, question := range request.Questions {
		if question == "" {
			fieldErrs[fmt.Sprintf("questions[%d]", i)] = "required"
			continue
		}
		if err := validation.Var(question, questionRule); err != nil {
			fieldErrs[fmt.Sprintf("questions[%d]", i)] = lengthCode(question, site.Limits.QuestionMin)
		}
	}

	if err := validation.Var(request.Name, fmt.Sprintf("max=%d", site.Limits.NameMax)); err != nil {
		fieldErrs["name"] = "too_long"
	}
	if err := validation.Var(request.Details, fmt.Sprintf("max=%d", site.Limits.DetailsMax)); err != nil {
		fieldErrs["details"] = "too_long"
	}

	if len(fieldErrs) > 0 {
		return Booking{}, fieldErrs
	}

	return Booking{Request: request, Package: pkg, ReadingType: readingType, Language: language}, nil
}

func lengthCode(value string, minimum int) string {
	if len([]rune(value)) < minimum {
		return "too_short"
	}
	return "too_long"
}
