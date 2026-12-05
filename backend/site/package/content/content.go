package content

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"github.com/thesahibnanda-max/star-tarot/backend/testimonials/package/images"
)

//go:embed content.yaml
var rawContent string

var loadContent = sync.OnceValues(func() (Content, error) {
	return Parse(rawContent)
})

type Content struct {
	BrandName        string        `json:"brand_name" yaml:"brand_name" validate:"required,singleline,max=60"`
	ReaderName       string        `json:"reader_name" yaml:"reader_name" validate:"singleline,max=60"`
	Tagline          string        `json:"tagline" yaml:"tagline" validate:"required,singleline,max=120"`
	Promise          string        `json:"promise" yaml:"promise" validate:"required,max=300"`
	HeroBadge        string        `json:"hero_badge" yaml:"hero_badge" validate:"singleline,max=40"`
	ReplyTimePromise string        `json:"reply_time_promise" yaml:"reply_time_promise" validate:"required,singleline,max=60"`
	CurrencySymbol   string        `json:"currency_symbol" yaml:"currency_symbol" validate:"required,singleline,max=5"`
	SEO              SEO           `json:"seo" yaml:"seo"`
	USPs             []USP         `json:"usps" yaml:"usps" validate:"required,min=1,max=8,dive"`
	Steps            []Step        `json:"steps" yaml:"steps" validate:"required,min=1,max=6,dive"`
	Packages         []Package     `json:"packages" yaml:"packages" validate:"required,min=1,max=8,unique=ID,dive"`
	ReadingTypes     []Option      `json:"reading_types" yaml:"reading_types" validate:"required,min=1,unique=ID,dive"`
	Languages        []Option      `json:"languages" yaml:"languages" validate:"required,min=1,unique=ID,dive"`
	Decks            []Deck        `json:"decks" yaml:"decks" validate:"required,min=1,dive"`
	Testimonials     []Testimonial `json:"testimonials" yaml:"testimonials" validate:"required,min=1,unique=File,dive"`
	Contact          Contact       `json:"contact" yaml:"contact"`
	MetaPixelID      string        `json:"meta_pixel_id" yaml:"meta_pixel_id" validate:"omitempty,numeric,min=5,max=20"`
	Legal            Legal         `json:"legal" yaml:"legal"`
	Limits           Limits        `json:"limits" yaml:"limits"`
}

type SEO struct {
	Title       string `json:"title" yaml:"title" validate:"required,singleline,max=90"`
	Description string `json:"description" yaml:"description" validate:"required,singleline,max=200"`
	SiteURL     string `json:"site_url" yaml:"site_url" validate:"omitempty,httpsurl"`
	OGImage     string `json:"og_image" yaml:"og_image" validate:"omitempty,httpsurl"`
}

type USP struct {
	Icon  string `json:"icon" yaml:"icon" validate:"required,oneof=voice cards target lock star moon heart listen"`
	Title string `json:"title" yaml:"title" validate:"required,singleline,max=60"`
	Text  string `json:"text" yaml:"text" validate:"required,max=300"`
}

type Step struct {
	Title string `json:"title" yaml:"title" validate:"required,singleline,max=60"`
	Text  string `json:"text" yaml:"text" validate:"required,max=300"`
}

type Package struct {
	ID            string `json:"id" yaml:"id" validate:"required,snake_id"`
	Label         string `json:"label" yaml:"label" validate:"required,singleline,max=40"`
	Questions     int    `json:"questions" yaml:"questions" validate:"gte=1,lte=5"`
	Price         int    `json:"price" yaml:"price" validate:"gte=1"`
	FirstTimeOnly bool   `json:"first_time_only" yaml:"first_time_only"`
	Badge         string `json:"badge" yaml:"badge" validate:"singleline,max=24"`
	Highlight     bool   `json:"highlight" yaml:"highlight"`
}

type Option struct {
	ID    string `json:"id" yaml:"id" validate:"required,snake_id"`
	Label string `json:"label" yaml:"label" validate:"required,singleline,max=40"`
}

type Deck struct {
	Name string `json:"name" yaml:"name" validate:"required,singleline,max=60"`
	Text string `json:"text" yaml:"text" validate:"required,max=200"`
}

type Testimonial struct {
	File string `json:"file" yaml:"file" validate:"required,singleline"`
	Alt  string `json:"alt" yaml:"alt" validate:"required,max=400"`
}

type Contact struct {
	Email     string `json:"email" yaml:"email" validate:"omitempty,email,max=254"`
	LinkedIn  string `json:"linkedin" yaml:"linkedin" validate:"omitempty,httpsurl"`
	Instagram string `json:"instagram" yaml:"instagram" validate:"omitempty,httpsurl"`
	Reddit    string `json:"reddit" yaml:"reddit" validate:"omitempty,httpsurl"`
	WhatsApp  string `json:"whatsapp" yaml:"whatsapp" validate:"omitempty,numeric,min=10,max=15"`
}

type Section struct {
	Heading string `json:"heading" yaml:"heading" validate:"required,singleline,max=80"`
	Body    string `json:"body" yaml:"body" validate:"required,max=2000"`
}

type Legal struct {
	Privacy        []Section `json:"privacy" yaml:"privacy" validate:"required,min=1,dive"`
	Disclaimer     []Section `json:"disclaimer" yaml:"disclaimer" validate:"required,min=1,dive"`
	FormDisclaimer string    `json:"form_disclaimer" yaml:"form_disclaimer" validate:"required,singleline,max=200"`
}

type Limits struct {
	QuestionMin int `json:"question_min" yaml:"question_min" validate:"gte=1,lte=100"`
	QuestionMax int `json:"question_max" yaml:"question_max" validate:"gtefield=QuestionMin,lte=2000"`
	DetailsMax  int `json:"details_max" yaml:"details_max" validate:"gte=1,lte=5000"`
	NameMax     int `json:"name_max" yaml:"name_max" validate:"gte=1,lte=200"`
	MinFillMs   int `json:"min_fill_ms" yaml:"min_fill_ms" validate:"gte=0,lte=60000"`
}

func Load() (Content, error) {
	return loadContent()
}

func Parse(raw string) (Content, error) {
	if strings.Contains(raw, "${") {
		return Content{}, errors.New("content: ${...} placeholders are not allowed in public content")
	}

	parsed, err := utils.StringToObjectYAMLStrict[Content](raw)
	if err != nil {
		return Content{}, fmt.Errorf("content: parse: %w", err)
	}

	if err := validation.Struct(parsed); err != nil {
		return Content{}, fmt.Errorf("content: %w", err)
	}

	missing := lo.FilterMap(parsed.Testimonials, func(testimonial Testimonial, _ int) (string, bool) {
		return testimonial.File, !images.Exists(testimonial.File)
	})
	if len(missing) > 0 {
		return Content{}, fmt.Errorf("content: testimonial images not found: %s", strings.Join(missing, ", "))
	}

	return parsed, nil
}

func (c Content) Package(id string) (Package, bool) {
	return lo.Find(c.Packages, func(p Package) bool { return p.ID == id })
}

func (c Content) ReadingType(id string) (Option, bool) {
	return lo.Find(c.ReadingTypes, func(o Option) bool { return o.ID == id })
}

func (c Content) Language(id string) (Option, bool) {
	return lo.Find(c.Languages, func(o Option) bool { return o.ID == id })
}
