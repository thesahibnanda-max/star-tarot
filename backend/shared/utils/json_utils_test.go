package utils

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type address struct {
	City string `json:"city" yaml:"city"`
	Zip  string `json:"zip,omitempty" yaml:"zip,omitempty"`
}

type user struct {
	ID       int64    `json:"id" yaml:"id"`
	Name     string   `json:"name" yaml:"name"`
	Email    *string  `json:"email" yaml:"email"`
	Tags     []string `json:"tags" yaml:"tags"`
	Address  address  `json:"address" yaml:"address"`
	Active   bool     `json:"active" yaml:"active"`
	Score    float64  `json:"score" yaml:"score"`
	internal string
	Ignored  string    `json:"-" yaml:"-"`
	Created  time.Time `json:"created" yaml:"created"`
}

type upperString string

func (u upperString) MarshalJSON() ([]byte, error) {
	return []byte(`"custom:` + string(u) + `"`), nil
}

func (u *upperString) UnmarshalJSON(b []byte) error {
	*u = upperString("decoded:" + string(b))
	return nil
}

type jsonPanicky struct{}

func (jsonPanicky) MarshalJSON() ([]byte, error) {
	panic("marshal exploded")
}

func (*jsonPanicky) UnmarshalJSON([]byte) error {
	panic(errors.New("unmarshal exploded"))
}

type jsonPanickyHolder struct {
	Name  string      `json:"name" yaml:"name"`
	Inner jsonPanicky `json:"inner" yaml:"inner"`
}

func TestObjectToStringJSON_PanickingMarshalerReturnsError(t *testing.T) {
	t.Parallel()

	var got string
	var err error
	require.NotPanics(t, func() { got, err = ObjectToStringJSON(jsonPanickyHolder{Name: "x"}) })
	require.ErrorContains(t, err, "panic in ObjectToStringJSON")
	assert.Contains(t, err.Error(), "marshal exploded")
	assert.Empty(t, got)
}

func TestStringToObjectJSON_PanickingUnmarshalerReturnsZeroAndError(t *testing.T) {
	t.Parallel()

	var got jsonPanickyHolder
	var err error
	require.NotPanics(t, func() { got, err = StringToObjectJSON[jsonPanickyHolder](`{"name":"filled-before-panic","inner":1}`) })
	require.ErrorContains(t, err, "panic in StringToObjectJSON")
	assert.Contains(t, err.Error(), "unmarshal exploded")
	assert.Equal(t, jsonPanickyHolder{}, got)
}

func TestStringToObjectJSON_Struct(t *testing.T) {
	t.Parallel()

	input := `{
		"id": 42,
		"name": "Sahib",
		"email": "a@b.c",
		"tags": ["tarot", "stars"],
		"address": {"city": "Delhi", "zip": "110001"},
		"active": true,
		"score": 9.5,
		"internal": "should be ignored",
		"Ignored": "should be ignored",
		"unknown_field": {"deep": [1, 2, 3]},
		"created": "2026-12-04T10:30:00Z"
	}`

	got, err := StringToObjectJSON[user](input)
	require.NoError(t, err)
	require.NotNil(t, got.Email)
	assert.Equal(t, "a@b.c", lo.FromPtr(got.Email))

	assert.Equal(t, user{
		ID:      42,
		Name:    "Sahib",
		Email:   lo.ToPtr("a@b.c"),
		Tags:    []string{"tarot", "stars"},
		Address: address{City: "Delhi", Zip: "110001"},
		Active:  true,
		Score:   9.5,
		Created: time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC),
	}, got)
}

func TestStringToObjectJSON_PointerTarget(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectJSON[*user](`{"id": 7, "name": "x"}`)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, int64(7), got.ID)
	assert.Equal(t, "x", got.Name)

	gotNil, err := StringToObjectJSON[*user](`null`)
	require.NoError(t, err)
	assert.Nil(t, gotNil, "null should decode to a nil pointer")
}

func TestStringToObjectJSON_NullFieldLeavesZeroValue(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectJSON[user](`{"email": null, "tags": null}`)
	require.NoError(t, err)
	assert.Nil(t, got.Email)
	assert.Empty(t, lo.FromPtr(got.Email), "FromPtr of nil yields the zero value")
	assert.Nil(t, got.Tags)
}

func TestStringToObjectJSON_Primitives(t *testing.T) {
	t.Parallel()

	t.Run("int", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[int](`123`)
		require.NoError(t, err)
		assert.Equal(t, 123, got)
	})
	t.Run("negative int64", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[int64](`-9223372036854775808`)
		require.NoError(t, err)
		assert.Equal(t, int64(math.MinInt64), got)
	})
	t.Run("float64", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[float64](`3.14159`)
		require.NoError(t, err)
		assert.InDelta(t, 3.14159, got, 1e-12)
	})
	t.Run("bool", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[bool](`true`)
		require.NoError(t, err)
		assert.True(t, got)
	})
	t.Run("string with escapes and unicode", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[string](`"line1\nline2 \"q\" ✨ ✨"`)
		require.NoError(t, err)
		assert.Equal(t, "line1\nline2 \"q\" ✨ ✨", got)
	})
	t.Run("empty json string", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[string](`""`)
		require.NoError(t, err)
		assert.Empty(t, got)
	})
	t.Run("surrounding whitespace", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[int]("  \n\t 5 \n")
		require.NoError(t, err)
		assert.Equal(t, 5, got)
	})
}

func TestStringToObjectJSON_Collections(t *testing.T) {
	t.Parallel()

	t.Run("slice of ints", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[[]int](`[1,2,3]`)
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2, 3}, got)
	})
	t.Run("empty slice is non-nil", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[[]int](`[]`)
		require.NoError(t, err)
		assert.NotNil(t, got, "[] should decode to an empty, non-nil slice")
		assert.Empty(t, got)
	})
	t.Run("map of string to int", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[map[string]int](`{"a":1,"b":2}`)
		require.NoError(t, err)
		assert.Equal(t, map[string]int{"a": 1, "b": 2}, got)
	})
	t.Run("slice of structs", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectJSON[[]address](`[{"city":"A"},{"city":"B","zip":"1"}]`)
		require.NoError(t, err)
		assert.Equal(t, []address{{City: "A"}, {City: "B", Zip: "1"}}, got)
	})
}

func TestStringToObjectJSON_Any(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectJSON[any](`{"n": 1, "s": "x", "l": [true, null]}`)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"n": float64(1),
		"s": "x",
		"l": []any{true, nil},
	}, got)
}

func TestStringToObjectJSON_CustomUnmarshaler(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectJSON[upperString](`"hi"`)
	require.NoError(t, err)
	assert.Equal(t, upperString(`decoded:"hi"`), got)
}

func TestStringToObjectJSON_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func() error
	}{
		{"empty input", func() error { _, err := StringToObjectJSON[user](""); return err }},
		{"whitespace only", func() error { _, err := StringToObjectJSON[user]("   "); return err }},
		{"malformed object", func() error { _, err := StringToObjectJSON[user](`{"id": 1,`); return err }},
		{"trailing garbage", func() error { _, err := StringToObjectJSON[int](`1 2`); return err }},
		{"single quotes", func() error { _, err := StringToObjectJSON[string](`'x'`); return err }},
		{"string into int", func() error { _, err := StringToObjectJSON[int](`"abc"`); return err }},
		{"object into slice", func() error { _, err := StringToObjectJSON[[]int](`{"a":1}`); return err }},
		{"wrong field type", func() error { _, err := StringToObjectJSON[user](`{"id": "not-a-number"}`); return err }},
		{"int8 overflow", func() error { _, err := StringToObjectJSON[int8](`300`); return err }},
		{"negative into uint", func() error { _, err := StringToObjectJSON[uint](`-1`); return err }},
		{"float into int", func() error { _, err := StringToObjectJSON[int](`1.5`); return err }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Error(t, tc.run())
		})
	}
}

func TestObjectToStringJSON_Struct(t *testing.T) {
	t.Parallel()

	in := user{
		ID:       1,
		Name:     "Sahib",
		Email:    nil,
		Tags:     []string{"a"},
		Address:  address{City: "Delhi"},
		Active:   true,
		Score:    0.5,
		internal: "hidden",
		Ignored:  "hidden",
		Created:  time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}

	got, err := ObjectToStringJSON(in)
	require.NoError(t, err)
	assert.Equal(t,
		`{"id":1,"name":"Sahib","email":null,"tags":["a"],"address":{"city":"Delhi"},"active":true,"score":0.5,"created":"2026-01-02T03:04:05Z"}`,
		got)
}

func TestObjectToStringJSON_Values(t *testing.T) {
	t.Parallel()

	var nilUser *user
	var nilSlice []int
	var nilMap map[string]int

	tests := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{"int", func() (string, error) { return ObjectToStringJSON(42) }, `42`},
		{"negative float", func() (string, error) { return ObjectToStringJSON(-1.25) }, `-1.25`},
		{"bool", func() (string, error) { return ObjectToStringJSON(false) }, `false`},
		{"string escaping", func() (string, error) { return ObjectToStringJSON("a\"b\\c\n") }, `"a\"b\\c\n"`},
		{"html not escaped", func() (string, error) { return ObjectToStringJSON("<a href='x'>&</a>") }, `"<a href='x'>&</a>"`},
		{"unicode kept", func() (string, error) { return ObjectToStringJSON("tarot ✨") }, `"tarot ✨"`},
		{"nil pointer", func() (string, error) { return ObjectToStringJSON(nilUser) }, `null`},
		{"nil slice", func() (string, error) { return ObjectToStringJSON(nilSlice) }, `null`},
		{"empty slice", func() (string, error) { return ObjectToStringJSON([]int{}) }, `[]`},
		{"nil map", func() (string, error) { return ObjectToStringJSON(nilMap) }, `null`},
		{"empty map", func() (string, error) { return ObjectToStringJSON(map[string]int{}) }, `{}`},
		{"single key map", func() (string, error) { return ObjectToStringJSON(map[string]int{"k": 1}) }, `{"k":1}`},
		{"nil any", func() (string, error) { return ObjectToStringJSON[any](nil) }, `null`},
		{"byte slice is base64", func() (string, error) { return ObjectToStringJSON([]byte("hi")) }, `"aGk="`},
		{"custom marshaler", func() (string, error) { return ObjectToStringJSON(upperString("x")) }, `"custom:x"`},
		{"pointer to struct", func() (string, error) { return ObjectToStringJSON(&address{City: "C"}) }, `{"city":"C"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := tc.run()
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestObjectToStringJSON_MultiKeyMap(t *testing.T) {
	t.Parallel()

	got, err := ObjectToStringJSON(map[string]any{"b": 2, "a": []int{1}, "c": nil})
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":[1],"b":2,"c":null}`, got)
}

func TestObjectToStringJSON_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func() error
	}{
		{"channel", func() error { _, err := ObjectToStringJSON(make(chan int)); return err }},
		{"func", func() error { _, err := ObjectToStringJSON(func() {}); return err }},
		{"complex", func() error { _, err := ObjectToStringJSON(complex(1, 2)); return err }},
		{"NaN", func() error { _, err := ObjectToStringJSON(math.NaN()); return err }},
		{"+Inf", func() error { _, err := ObjectToStringJSON(math.Inf(1)); return err }},
		{"chan inside struct", func() error {
			_, err := ObjectToStringJSON(struct{ C chan int }{C: make(chan int)})
			return err
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Error(t, tc.run())
		})
	}
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("struct", func(t *testing.T) {
		t.Parallel()
		roundTrip(t, user{
			ID:      99,
			Name:    "Round <Trip> & co",
			Email:   lo.ToPtr("r@t.io"),
			Tags:    []string{"x", "y", "z"},
			Address: address{City: "Pune", Zip: "411001"},
			Active:  true,
			Score:   1e-7,
			Created: time.Date(2026, 12, 4, 0, 0, 0, 123456789, time.UTC),
		})
	})
	t.Run("multi-key map", func(t *testing.T) {
		t.Parallel()
		roundTrip(t, map[string][]int{"a": {1}, "b": {2, 3}, "c": {}, "d": nil})
	})
	t.Run("nested maps and structs", func(t *testing.T) {
		t.Parallel()
		roundTrip(t, map[string]map[string]address{
			"in": {"dl": {City: "Delhi"}, "mh": {City: "Mumbai", Zip: "400001"}},
		})
	})
	t.Run("large int64 keeps precision", func(t *testing.T) {
		t.Parallel()
		roundTrip(t, int64(math.MaxInt64))
	})
}

func roundTrip[T any](t *testing.T, in T) {
	t.Helper()

	s, err := ObjectToStringJSON(in)
	require.NoError(t, err)

	out, err := StringToObjectJSON[T](s)
	require.NoError(t, err, "json: %s", s)

	assert.Equal(t, in, out, "json: %s", s)
}

func BenchmarkStringToObjectJSON(b *testing.B) {
	const input = `{"id":1,"name":"Sahib","email":"a@b.c","tags":["a","b"],"address":{"city":"Delhi","zip":"110001"},"active":true,"score":0.5,"created":"2026-01-02T03:04:05Z"}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := StringToObjectJSON[user](input)
		require.NoError(b, err)
	}
}

func BenchmarkObjectToStringJSON(b *testing.B) {
	in := user{ID: 1, Name: "Sahib", Email: lo.ToPtr("a@b.c"), Tags: []string{"a", "b"}, Address: address{City: "Delhi"}, Active: true, Score: 0.5}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := ObjectToStringJSON(in)
		require.NoError(b, err)
	}
}
