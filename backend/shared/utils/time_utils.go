package utils

import (
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/samber/lo"
)

var (
	_timeISTLocation = lo.Must(time.LoadLocation("Asia/Kolkata"))
	_timeLayouts     = []string{
		time.RFC3339,
		time.RFC3339Nano,
		time.DateOnly + "T" + time.TimeOnly + "Z0700",
		time.DateOnly + "T" + time.TimeOnly,
		time.DateOnly + "T15:04Z07:00",
		time.DateOnly + "T15:04",
		time.DateTime + "Z07:00",
		time.DateTime + " Z07:00",
		time.DateTime + " -0700",
		time.DateTime + " -0700 MST",
		time.DateTime,
		time.DateOnly + " 15:04",
		time.DateOnly,
		"20060102T150405Z0700",
		"20060102150405",
		"20060102",
		"2006/01/02 " + time.TimeOnly,
		"2006/01/02 15:04",
		"2006/01/02",
		"2006.01.02",
		"2-1-2006 " + time.TimeOnly,
		"2-1-2006 15:04",
		"2-1-2006",
		"2/1/2006 " + time.TimeOnly,
		"2/1/2006 15:04",
		"2/1/2006 3:04 PM",
		"2/1/2006",
		"2.1.2006",
		"2 Jan 2006 " + time.TimeOnly,
		"2 Jan 2006 15:04",
		"2 Jan 2006",
		"2 January 2006 " + time.TimeOnly,
		"2 January 2006",
		"Jan 2, 2006 " + time.TimeOnly,
		"Jan 2, 2006 3:04 PM",
		"Jan 2, 2006",
		"January 2, 2006 " + time.TimeOnly,
		"January 2, 2006 3:04 PM",
		"January 2, 2006",
		"Mon, 2 Jan 2006",
		"Monday, 2 January 2006",
		"Monday, January 2, 2006",
		time.RFC1123Z,
		time.RFC1123,
		"Mon, 2 Jan 2006 " + time.TimeOnly + " -0700",
		"Mon, 2 Jan 2006 " + time.TimeOnly + " MST",
		time.RFC850,
		time.RFC822Z,
		time.RFC822,
		time.RubyDate,
		time.UnixDate,
		time.ANSIC,
	}
)

func TimeNow() time.Time {
	return time.Now().In(_timeISTLocation)
}

func ParseTime(value string) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	for _, layout := range _timeLayouts {
		if t, err := time.ParseInLocation(layout, trimmed, _timeISTLocation); err == nil {
			return t.In(_timeISTLocation), nil
		}
	}
	return time.Time{}, &time.ParseError{
		Layout:  "unknown",
		Value:   value,
		Message: ": unable to parse time",
	}
}
