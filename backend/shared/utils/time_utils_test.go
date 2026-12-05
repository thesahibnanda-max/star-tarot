package utils

import (
	"errors"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const istOffsetSeconds = 5*60*60 + 30*60

func ist(year int, month time.Month, day, hour, minute, second, nanosecond int) time.Time {
	return time.Date(year, month, day, hour, minute, second, nanosecond, _timeISTLocation)
}

func assertIST(t *testing.T, got time.Time) {
	t.Helper()
	assert.Equal(t, "Asia/Kolkata", got.Location().String())
	_, offset := got.Zone()
	assert.Equal(t, istOffsetSeconds, offset)
}

func TestTimeISTLocation_IsLoaded(t *testing.T) {
	t.Parallel()

	require.NotNil(t, _timeISTLocation)
	assert.Equal(t, "Asia/Kolkata", _timeISTLocation.String())
}

func TestTimeNow(t *testing.T) {
	t.Parallel()

	before := time.Now()
	got := TimeNow()
	after := time.Now()

	assertIST(t, got)
	assert.False(t, got.Before(before.Truncate(time.Second)))
	assert.False(t, got.After(after.Add(time.Second)))
	assert.WithinDuration(t, time.Now(), got, 2*time.Second)
}

func TestParseTime_SupportedFormats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  time.Time
	}{
		{"rfc3339 utc", "2026-12-04T10:30:00Z", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"rfc3339 ist offset", "2026-12-04T10:30:00+05:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"rfc3339 negative offset", "2026-12-04T10:30:00-04:00", ist(2026, 12, 4, 20, 0, 0, 0)},
		{"rfc3339 nano", "2026-12-04T10:30:00.123456789Z", ist(2026, 12, 4, 16, 0, 0, 123456789)},
		{"iso basic offset", "2026-12-04T10:30:00+0530", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"iso local seconds", "2026-12-04T10:30:15", ist(2026, 12, 4, 10, 30, 15, 0)},
		{"iso local millis", "2026-12-04T10:30:15.250", ist(2026, 12, 4, 10, 30, 15, 250000000)},
		{"iso minutes with zone", "2026-12-04T10:30Z", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"iso local minutes", "2026-12-04T10:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"datetime with zone", "2026-12-04 10:30:00Z", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"datetime with spaced zone", "2026-12-04 10:30:00 +05:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"datetime with numeric offset", "2026-12-04 10:30:00 +0000", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"go time.String output", "2026-12-04 10:30:00 +0000 UTC", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"datetime", "2026-12-04 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"datetime fractional", "2026-12-04 10:30:00.5", ist(2026, 12, 4, 10, 30, 0, 500000000)},
		{"datetime minutes", "2026-12-04 10:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"date only", "2026-12-04", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"compact iso", "20261204T103000Z", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"compact datetime", "20261204103000", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"compact date", "20261204", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"slash ymd datetime", "2026/12/04 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"slash ymd minutes", "2026/12/04 10:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"slash ymd", "2026/12/04", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"dot ymd", "2026.12.04", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"dash dmy datetime", "04-12-2026 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"dash dmy minutes", "04-12-2026 10:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"dash dmy", "04-12-2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"dash dmy unpadded", "4-12-2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"slash dmy datetime", "04/12/2026 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"slash dmy minutes", "04/12/2026 10:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"slash dmy 12h", "4/12/2026 3:30 PM", ist(2026, 12, 4, 15, 30, 0, 0)},
		{"slash dmy", "04/12/2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"slash dmy unpadded", "4/1/2026", ist(2026, 1, 4, 0, 0, 0, 0)},
		{"dot dmy", "04.12.2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"day short month datetime", "4 Dec 2026 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"day short month minutes", "04 Dec 2026 10:30", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"day short month", "4 Dec 2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"day long month datetime", "4 December 2026 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"day long month", "4 December 2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"short month day datetime", "Dec 4, 2026 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"short month day 12h", "Dec 4, 2026 9:05 AM", ist(2026, 12, 4, 9, 5, 0, 0)},
		{"short month day", "Dec 4, 2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"long month day datetime", "December 4, 2026 10:30:00", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"long month day 12h", "December 4, 2026 3:30 PM", ist(2026, 12, 4, 15, 30, 0, 0)},
		{"long month day", "December 4, 2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"short weekday date", "Fri, 4 Dec 2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"long weekday day first", "Friday, 4 December 2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"long weekday month first", "Friday, December 4, 2026", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"rfc1123z", "Fri, 04 Dec 2026 10:30:00 +0000", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"rfc1123 gmt", "Fri, 04 Dec 2026 10:30:00 GMT", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"rfc1123 ist abbreviation", "Fri, 04 Dec 2026 10:30:00 IST", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"rfc1123 unpadded day", "Fri, 4 Dec 2026 10:30:00 +0530", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"rfc850", "Friday, 04-Dec-26 10:30:00 UTC", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"rfc822z", "04 Dec 26 10:30 +0000", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"rfc822", "04 Dec 26 10:30 UTC", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"ruby date", "Fri Dec 04 10:30:00 +0000 2026", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"unix date", "Fri Dec  4 10:30:00 UTC 2026", ist(2026, 12, 4, 16, 0, 0, 0)},
		{"ansic", "Fri Dec  4 10:30:00 2026", ist(2026, 12, 4, 10, 30, 0, 0)},
		{"surrounding whitespace", " \t2026-12-04\n ", ist(2026, 12, 4, 0, 0, 0, 0)},
		{"leap day", "2028-02-29", ist(2028, 2, 29, 0, 0, 0, 0)},
		{"end of year", "2026-12-31 23:59:59", ist(2026, 12, 31, 23, 59, 59, 0)},
		{"midnight utc crosses into next ist day", "2026-12-31T20:00:00Z", ist(2027, 1, 1, 1, 30, 0, 0)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseTime(tc.input)
			require.NoError(t, err)
			assert.True(t, tc.want.Equal(got), "got %s, want %s", got, tc.want)
			assert.Equal(t, tc.want, got)
			assertIST(t, got)
		})
	}
}

func TestParseTime_DayFirstForNumericDates(t *testing.T) {
	t.Parallel()

	got, err := ParseTime("03/04/2026")
	require.NoError(t, err)
	assert.Equal(t, ist(2026, 4, 3, 0, 0, 0, 0), got)

	_, err = ParseTime("12/31/2026")
	assert.Error(t, err, "month-first dates are not supported")
}

func TestParseTime_EveryLayoutIsReachable(t *testing.T) {
	t.Parallel()

	reference := ist(2026, 12, 4, 15, 4, 5, 0)

	for _, layout := range _timeLayouts {
		t.Run(layout, func(t *testing.T) {
			t.Parallel()

			formatted := reference.Format(layout)
			want, err := time.ParseInLocation(layout, formatted, _timeISTLocation)
			require.NoError(t, err, "layout must parse its own output: %q", formatted)

			got, err := ParseTime(formatted)
			require.NoError(t, err, "input %q", formatted)
			assert.True(t, want.Equal(got), "input %q: an earlier layout gave %s, want %s", formatted, got, want)
			assertIST(t, got)
		})
	}
}

func TestParseTime_LayoutsAreUnique(t *testing.T) {
	t.Parallel()

	assert.Len(t, lo.Uniq(_timeLayouts), len(_timeLayouts), "duplicates: %v", lo.FindDuplicates(_timeLayouts))
}

func TestParseTime_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"whitespace only", "   "},
		{"text", "not a date"},
		{"time only", "10:30:00"},
		{"kitchen", "3:04PM"},
		{"stamp", "Dec  4 10:30:00"},
		{"stamp milli", "Dec  4 10:30:00.123"},
		{"unix seconds", "1733300000"},
		{"month 13", "2026-13-01"},
		{"day 32", "2026-01-32"},
		{"february 30", "2026-02-30"},
		{"non leap february 29", "2027-02-29"},
		{"day first february 31", "31/02/2026"},
		{"hour 25", "2026-12-04 25:00:00"},
		{"minute 60", "2026-12-04 10:60"},
		{"trailing garbage", "2026-12-04T10:30:00Z extra"},
		{"two digit year iso", "26-12-04"},
		{"bad offset", "2026-12-04T10:30:00+5:30"},
		{"unknown month name", "4 Foo 2026"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseTime(tc.input)
			require.Error(t, err)
			assert.True(t, got.IsZero())

			var parseErr *time.ParseError
			require.True(t, errors.As(err, &parseErr), "want *time.ParseError, got %T", err)
			assert.Equal(t, tc.input, parseErr.Value)
			assert.Equal(t, "unknown", parseErr.Layout)
		})
	}
}

func TestParseTime_ErrorMessage(t *testing.T) {
	t.Parallel()

	_, err := ParseTime("nope")
	require.Error(t, err)
	assert.EqualError(t, err, `parsing time "nope": unable to parse time`)
}

func BenchmarkParseTime(b *testing.B) {
	cases := map[string]string{
		"first layout": "2026-12-04T10:30:00Z",
		"last layout":  "Fri Dec  4 10:30:00 2026",
		"no match":     "not a date",
	}
	for name, input := range cases {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_, _ = ParseTime(input)
			}
		})
	}
}

func BenchmarkTimeNow(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = TimeNow()
	}
}
