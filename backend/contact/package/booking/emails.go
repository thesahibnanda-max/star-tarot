package booking

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"io"
	texttemplate "text/template"
	"time"

	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

const firstTimeSubjectPrefix = "[FIRST-TIME OFFER CLAIMED] "

//go:embed templates/*.tmpl
var templateFS embed.FS

var templateFuncs = map[string]any{
	"inc":   func(i int) int { return i + 1 },
	"deref": func(p *int) int { return *p },
}

var (
	ownerText        = lo.Must(texttemplate.New("owner.txt.tmpl").Funcs(templateFuncs).ParseFS(templateFS, "templates/owner.txt.tmpl"))
	ownerHTML        = lo.Must(htmltemplate.New("owner.html.tmpl").Funcs(templateFuncs).ParseFS(templateFS, "templates/owner.html.tmpl"))
	confirmationText = lo.Must(texttemplate.New("confirmation.txt.tmpl").ParseFS(templateFS, "templates/confirmation.txt.tmpl"))
	confirmationHTML = lo.Must(htmltemplate.New("confirmation.html.tmpl").ParseFS(templateFS, "templates/confirmation.html.tmpl"))
)

type EmailMeta struct {
	OwnerEmail string    `json:"owner_email" yaml:"owner_email"`
	ClientIP   string    `json:"client_ip" yaml:"client_ip"`
	ReceivedAt time.Time `json:"received_at" yaml:"received_at"`
}

type emailData struct {
	BrandName        string
	CurrencySymbol   string
	ReplyTimePromise string
	Booking          Booking
	ClientIP         string
	ReceivedAt       string
}

func BuildEmails(booking Booking, site content.Content, meta EmailMeta) (mailer.Message, mailer.Message, error) {
	data := emailData{
		BrandName:        site.BrandName,
		CurrencySymbol:   site.CurrencySymbol,
		ReplyTimePromise: site.ReplyTimePromise,
		Booking:          booking,
		ClientIP:         meta.ClientIP,
		ReceivedAt:       meta.ReceivedAt.Format("Mon, 02 Jan 2006 15:04 MST"),
	}

	ownerTextBody, err := render(ownerText.Execute, data)
	if err != nil {
		return mailer.Message{}, mailer.Message{}, err
	}
	ownerHTMLBody, err := render(ownerHTML.Execute, data)
	if err != nil {
		return mailer.Message{}, mailer.Message{}, err
	}
	confirmationTextBody, err := render(confirmationText.Execute, data)
	if err != nil {
		return mailer.Message{}, mailer.Message{}, err
	}
	confirmationHTMLBody, err := render(confirmationHTML.Execute, data)
	if err != nil {
		return mailer.Message{}, mailer.Message{}, err
	}

	ownerSubject := "New booking: " + booking.Package.Label + " · " + booking.ReadingType.Label
	if booking.Package.FirstTimeOnly {
		ownerSubject = firstTimeSubjectPrefix + ownerSubject
	}

	owner := mailer.Message{
		To:      meta.OwnerEmail,
		ReplyTo: booking.Request.Email,
		Subject: ownerSubject,
		Text:    ownerTextBody,
		HTML:    ownerHTMLBody,
	}
	confirmation := mailer.Message{
		To:      booking.Request.Email,
		Subject: "We received your " + site.BrandName + " booking ✦",
		Text:    confirmationTextBody,
		HTML:    confirmationHTMLBody,
	}
	return owner, confirmation, nil
}

func render(execute func(w io.Writer, data any) error, data emailData) (string, error) {
	var buf bytes.Buffer
	if err := execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
