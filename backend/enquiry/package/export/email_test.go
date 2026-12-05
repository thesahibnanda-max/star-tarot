package export

import (
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
)

func TestBuildEmail_SummaryForTina(t *testing.T) {
	t.Parallel()

	records := []enquiry.Record{
		{Store: "mongo", Enquiry: enquiry.Enquiry{
			ID: "01JA", ReceivedAt: time.Date(2026, 12, 5, 4, 31, 0, 0, time.UTC),
			PackageLabel: "First reading", Price: 119, FirstTimeOffer: true, ReadingType: "Love life", Language: "Hindi",
			Questions: []string{"Will he come back?"}, Email: "a@example.com",
		}},
		{Store: "redis", Enquiry: enquiry.Enquiry{
			ID: "01JB", ReceivedAt: time.Date(2026, 12, 5, 4, 32, 0, 0, time.UTC),
			PackageLabel: "3 questions", Price: 349, ReadingType: "Career", Language: "English",
			Questions: []string{"<script>alert(1)</script>", "Second?", "Third?"},
			Name:      "Ravi & Co", Age: lo.ToPtr(40), Email: "b@example.com", Phone: "98765 43210", Details: "Born <1990>",
		}},
	}

	message, err := BuildEmail(records, "tina@example.com", Branding{BrandName: "Star Tarot", CurrencySymbol: "₹"}, ist(t), time.Date(2026, 12, 5, 4, 35, 0, 0, time.UTC))
	require.NoError(t, err)

	assert.Equal(t, "tina@example.com", message.To)
	assert.Empty(t, message.ReplyTo)
	assert.Equal(t, "Star Tarot · 2 new enquiries · 5 Dec 2026, 10:05 IST", message.Subject)

	assert.Contains(t, message.Text, "2 new enquiries on Star Tarot (1 claimed the first-time offer).")
	assert.Contains(t, message.Text, "1. First reading (₹119) · FIRST-TIME OFFER")
	assert.Contains(t, message.Text, "Received: 5 Dec 2026, 10:01")
	assert.Contains(t, message.Text, "Question 1: Will he come back?")
	assert.Contains(t, message.Text, "2. 3 questions (₹349)")
	assert.Contains(t, message.Text, "Question 3: Third?")
	assert.Contains(t, message.Text, "Name: Ravi & Co")
	assert.Contains(t, message.Text, "Age: 40")
	assert.Contains(t, message.Text, "Phone: -", "missing phone shows a dash")
	assert.Contains(t, message.Text, "enquiries-2026-12-05-1005.csv")

	assert.Contains(t, message.HTML, "&lt;script&gt;alert(1)&lt;/script&gt;")
	assert.NotContains(t, message.HTML, "<script>")
	assert.Contains(t, message.HTML, "Ravi &amp; Co")
	assert.Contains(t, message.HTML, "Born &lt;1990&gt;")
	assert.Contains(t, message.HTML, `href="mailto:b@example.com"`)

	require.Len(t, message.Attachments, 1)
	assert.Equal(t, "enquiries-2026-12-05-1005.csv", message.Attachments[0].Filename)
	assert.Equal(t, "text/csv", message.Attachments[0].ContentType)
	rows := readCSV(t, message.Attachments[0].Data)
	assert.Len(t, rows, 3)
}

func TestBuildEmail_SingularWording(t *testing.T) {
	t.Parallel()

	message, err := BuildEmail([]enquiry.Record{{Enquiry: enquiry.Enquiry{ID: "01JA", Email: "a@example.com"}}}, "tina@example.com", Branding{BrandName: "Star Tarot", CurrencySymbol: "₹"}, ist(t), time.Date(2026, 12, 5, 4, 35, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, "Star Tarot · 1 new enquiry · 5 Dec 2026, 10:05 IST", message.Subject)
	assert.Contains(t, message.Text, "1 new enquiry on Star Tarot.")
	assert.NotContains(t, message.Text, "first-time offer")
	assert.Contains(t, message.Text, "Received: \n", "an unknown time stays blank rather than year 1")
}
