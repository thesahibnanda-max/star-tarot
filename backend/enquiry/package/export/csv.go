package export

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
)

const (
	csvQuestionColumns = 5
	csvTimeLayout      = "2006-01-02 15:04:05"
	byteOrderMark      = "\uFEFF"
)

var csvHeader = []string{
	"enquiry_id", "received_at", "stored_in", "package", "price", "first_time_offer", "reading_type", "language",
	"question_1", "question_2", "question_3", "question_4", "question_5",
	"name", "age", "email", "phone", "details", "client_ip",
}

func BuildCSV(records []enquiry.Record, location *time.Location) ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteString(byteOrderMark)
	writer := csv.NewWriter(&buffer)
	writer.UseCRLF = true
	header := append([]string(nil), csvHeader...)
	header[1] = "received_at (" + location.String() + ")"
	if err := writer.Write(header); err != nil {
		return nil, err
	}
	for _, record := range records {
		if err := writer.Write(csvRow(record, location)); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func csvRow(record enquiry.Record, location *time.Location) []string {
	e := record.Enquiry
	received := ""
	if !e.ReceivedAt.IsZero() {
		received = e.ReceivedAt.In(location).Format(csvTimeLayout)
	}
	age := ""
	if e.Age != nil {
		age = strconv.Itoa(*e.Age)
	}
	firstTime := "no"
	if e.FirstTimeOffer {
		firstTime = "yes"
	}
	row := []string{e.ID, received, record.Store, e.PackageLabel, strconv.Itoa(e.Price), firstTime, e.ReadingType, e.Language}
	row = append(row, questionCells(e.Questions)...)
	row = append(row, e.Name, age, e.Email, e.Phone, e.Details, e.ClientIP)
	for i := range row {
		row[i] = safeCell(row[i])
	}
	return row
}

func questionCells(questions []string) []string {
	cells := make([]string, csvQuestionColumns)
	for i, question := range questions {
		if i < csvQuestionColumns {
			cells[i] = question
			continue
		}
		cells[csvQuestionColumns-1] += "\n" + question
	}
	return cells
}

func safeCell(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}
