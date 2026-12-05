package export

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
)

func ist(t *testing.T) *time.Location {
	t.Helper()
	location, err := time.LoadLocation("Asia/Kolkata")
	require.NoError(t, err)
	return location
}

func readCSV(t *testing.T, data []byte) [][]string {
	t.Helper()
	require.True(t, bytes.HasPrefix(data, []byte(byteOrderMark)), "starts with a UTF-8 BOM so Excel reads Hindi and Bengali")
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte(byteOrderMark)))).ReadAll()
	require.NoError(t, err)
	return rows
}

func TestBuildCSV_HeaderOnlyWhenEmpty(t *testing.T) {
	t.Parallel()

	data, err := BuildCSV(nil, ist(t))
	require.NoError(t, err)
	rows := readCSV(t, data)
	require.Len(t, rows, 1)
	assert.Equal(t, []string{
		"enquiry_id", "received_at (Asia/Kolkata)", "stored_in", "package", "price", "first_time_offer", "reading_type", "language",
		"question_1", "question_2", "question_3", "question_4", "question_5",
		"name", "age", "email", "phone", "details", "client_ip",
	}, rows[0])
	assert.True(t, bytes.HasSuffix(data, []byte("\r\n")))
}

func TestBuildCSV_EveryFieldSurvives(t *testing.T) {
	t.Parallel()

	records := []enquiry.Record{
		{Ref: "m1", Store: "mongo", Enquiry: enquiry.Enquiry{
			ID:             "01JFULL",
			ReceivedAt:     time.Date(2026, 12, 5, 18, 45, 9, 0, time.UTC),
			PackageLabel:   "5 questions",
			Price:          499,
			FirstTimeOffer: false,
			ReadingType:    "Career",
			Language:       "Bengali",
			Questions:      []string{"আমি কি চাকরি পাব?", "Comma, and \"quotes\"", "Two\nlines", "Four", "Five"},
			Name:           "Riya",
			Age:            lo.ToPtr(27),
			Email:          "riya@example.com",
			Phone:          "+91 98765 43210",
			Details:        "=HYPERLINK(\"http://evil\")",
			ClientIP:       "203.0.113.9",
		}},
		{Ref: "r1", Store: "redis", Enquiry: enquiry.Enquiry{
			ID:             "01JMIN",
			ReceivedAt:     time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC),
			PackageLabel:   "First reading",
			Price:          119,
			FirstTimeOffer: true,
			Questions:      []string{"-1 or +1?"},
			Email:          "@weird@example.com",
		}},
	}

	data, err := BuildCSV(records, ist(t))
	require.NoError(t, err)
	rows := readCSV(t, data)
	require.Len(t, rows, 3)

	assert.Equal(t, []string{
		"01JFULL", "2026-12-06 00:15:09", "mongo", "5 questions", "499", "no", "Career", "Bengali",
		"আমি কি চাকরি পাব?", "Comma, and \"quotes\"", "Two\nlines", "Four", "Five",
		"Riya", "27", "riya@example.com", "'+91 98765 43210", "'=HYPERLINK(\"http://evil\")", "203.0.113.9",
	}, rows[1], "IST date rolls over past midnight, formulas are neutralised")
	assert.Equal(t, []string{
		"01JMIN", "2026-12-05 09:30:00", "redis", "First reading", "119", "yes", "", "",
		"'-1 or +1?", "", "", "", "",
		"", "", "'@weird@example.com", "", "", "",
	}, rows[2], "optional fields stay empty")
}

func TestBuildCSV_ExtraQuestionsAreKeptInTheLastColumn(t *testing.T) {
	t.Parallel()

	questions := []string{"1", "2", "3", "4", "5", "6", "7"}
	data, err := BuildCSV([]enquiry.Record{{Enquiry: enquiry.Enquiry{ID: "x", Questions: questions}}}, time.UTC)
	require.NoError(t, err)
	rows := readCSV(t, data)
	assert.Equal(t, "5\n6\n7", rows[1][12])
}

func TestSafeCell(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]string{
		"":       "",
		"hello":  "hello",
		"=1+1":   "'=1+1",
		"+91":    "'+91",
		"-5":     "'-5",
		"@SUM":   "'@SUM",
		"\tTAB":  "'\tTAB",
		"\rCR":   "'\rCR",
		"a=b":    "a=b",
		"नमस्ते": "नमस्ते",
	} {
		assert.Equal(t, want, safeCell(input), input)
	}
	assert.False(t, strings.HasPrefix(safeCell("'already"), "''"))
}
