package export

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"io"
	"strconv"
	texttemplate "text/template"
	"time"

	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
)

const (
	csvContentType   = "text/csv"
	itemTimeLayout   = "2 Jan 2006, 15:04"
	subjectLayout    = "2 Jan 2006, 15:04"
	filenameLayout   = "2006-01-02-1504"
	filenameTemplate = "enquiries-%s.csv"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

var templateFuncs = map[string]any{"inc": func(i int) int { return i + 1 }}

var (
	summaryText = lo.Must(texttemplate.New("summary.txt.tmpl").Funcs(templateFuncs).ParseFS(templateFS, "templates/summary.txt.tmpl"))
	summaryHTML = lo.Must(htmltemplate.New("summary.html.tmpl").Funcs(templateFuncs).ParseFS(templateFS, "templates/summary.html.tmpl"))
)

type Branding struct {
	BrandName      string `json:"brand_name" yaml:"brand_name"`
	CurrencySymbol string `json:"currency_symbol" yaml:"currency_symbol"`
}

type summaryItem struct {
	Number      int
	ID          string
	ReceivedAt  string
	Package     string
	Price       int
	FirstTime   bool
	ReadingType string
	Language    string
	Questions   []string
	Name        string
	Age         string
	Email       string
	Phone       string
	Details     string
}

type summaryData struct {
	BrandName      string
	CurrencySymbol string
	Count          int
	FirstTimeCount int
	Filename       string
	Items          []summaryItem
}

func BuildEmail(records []enquiry.Record, to string, branding Branding, location *time.Location, now time.Time) (mailer.Message, error) {
	local := now.In(location)
	filename := fmt.Sprintf(filenameTemplate, local.Format(filenameLayout))

	attachment, err := BuildCSV(records, location)
	if err != nil {
		return mailer.Message{}, fmt.Errorf("export: csv: %w", err)
	}

	data := summaryData{
		BrandName:      branding.BrandName,
		CurrencySymbol: branding.CurrencySymbol,
		Count:          len(records),
		Filename:       filename,
		Items:          make([]summaryItem, 0, len(records)),
	}
	for i, record := range records {
		e := record.Enquiry
		if e.FirstTimeOffer {
			data.FirstTimeCount++
		}
		item := summaryItem{
			Number:      i + 1,
			ID:          e.ID,
			Package:     e.PackageLabel,
			Price:       e.Price,
			FirstTime:   e.FirstTimeOffer,
			ReadingType: e.ReadingType,
			Language:    e.Language,
			Questions:   e.Questions,
			Name:        e.Name,
			Email:       e.Email,
			Phone:       e.Phone,
			Details:     e.Details,
		}
		if !e.ReceivedAt.IsZero() {
			item.ReceivedAt = e.ReceivedAt.In(location).Format(itemTimeLayout)
		}
		if e.Age != nil {
			item.Age = strconv.Itoa(*e.Age)
		}
		data.Items = append(data.Items, item)
	}

	text, err := render(summaryText.Execute, data)
	if err != nil {
		return mailer.Message{}, fmt.Errorf("export: text: %w", err)
	}
	html, err := render(summaryHTML.Execute, data)
	if err != nil {
		return mailer.Message{}, fmt.Errorf("export: html: %w", err)
	}

	noun := "enquiries"
	if len(records) == 1 {
		noun = "enquiry"
	}
	return mailer.Message{
		To:      to,
		Subject: fmt.Sprintf("%s · %d new %s · %s", branding.BrandName, len(records), noun, local.Format(subjectLayout)+" "+zoneLabel(local)),
		Text:    text,
		HTML:    html,
		Attachments: []mailer.Attachment{{
			Filename:    filename,
			ContentType: csvContentType,
			Data:        attachment,
		}},
	}, nil
}

func zoneLabel(t time.Time) string {
	name, _ := t.Zone()
	return name
}

func render(execute func(io.Writer, any) error, data any) (string, error) {
	var buffer bytes.Buffer
	if err := execute(&buffer, data); err != nil {
		return "", err
	}
	return buffer.String(), nil
}
