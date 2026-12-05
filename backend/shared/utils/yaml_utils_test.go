package utils

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type yamlServer struct {
	Host string `json:"host" yaml:"host"`
	Port int    `json:"port,omitempty" yaml:"port,omitempty"`
}

type yamlConfig struct {
	Name      string         `json:"name" yaml:"name"`
	Version   int            `json:"version" yaml:"version"`
	Debug     bool           `json:"debug" yaml:"debug"`
	Ratio     float64        `json:"ratio" yaml:"ratio"`
	Owner     *string        `json:"owner" yaml:"owner"`
	Tags      []string       `json:"tags" yaml:"tags"`
	Server    yamlServer     `json:"server" yaml:"server"`
	Limits    map[string]int `json:"limits" yaml:"limits"`
	Timeout   time.Duration  `json:"timeout" yaml:"timeout"`
	Secret    string         `json:"-" yaml:"-"`
	NoTag     string
	unexposed string
}

type yamlLevel string

func (l yamlLevel) MarshalYAML() (any, error) {
	return "level:" + string(l), nil
}

func (l *yamlLevel) UnmarshalYAML(value *yaml.Node) error {
	*l = yamlLevel("decoded:" + value.Value)
	return nil
}

type yamlPanicky struct{}

func (yamlPanicky) MarshalYAML() (any, error) {
	panic("marshal exploded")
}

func (*yamlPanicky) UnmarshalYAML(*yaml.Node) error {
	panic(errors.New("unmarshal exploded"))
}

type yamlPanickyHolder struct {
	Name  string      `json:"name" yaml:"name"`
	Inner yamlPanicky `json:"inner" yaml:"inner"`
}

func TestStringToObjectYAML_Struct(t *testing.T) {
	t.Parallel()

	input := `
name: star-tarot
version: 3
debug: true
ratio: 0.75
owner: sahib
tags:
  - tarot
  - stars
server:
  host: localhost
  port: 8080
limits:
  rps: 100
  burst: 20
timeout: 1500ms
secret: must-be-ignored
notag: lowercased-key
unexposed: must-be-ignored
unknown:
  deep: [1, 2, 3]
`

	got, err := StringToObjectYAML[yamlConfig](input)
	require.NoError(t, err)
	require.NotNil(t, got.Owner)
	assert.Equal(t, "sahib", lo.FromPtr(got.Owner))

	assert.Equal(t, yamlConfig{
		Name:    "star-tarot",
		Version: 3,
		Debug:   true,
		Ratio:   0.75,
		Owner:   lo.ToPtr("sahib"),
		Tags:    []string{"tarot", "stars"},
		Server:  yamlServer{Host: "localhost", Port: 8080},
		Limits:  map[string]int{"rps": 100, "burst": 20},
		Timeout: 1500 * time.Millisecond,
		NoTag:   "lowercased-key",
	}, got)
}

func TestStringToObjectYAML_FlowStyle(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectYAML[yamlConfig](`{name: flow, tags: [a, b], server: {host: h, port: 1}}`)
	require.NoError(t, err)
	assert.Equal(t, "flow", got.Name)
	assert.Equal(t, []string{"a", "b"}, got.Tags)
	assert.Equal(t, yamlServer{Host: "h", Port: 1}, got.Server)
}

func TestStringToObjectYAML_PointerTarget(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectYAML[*yamlServer]("host: h\nport: 9")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, yamlServer{Host: "h", Port: 9}, *got)

	for _, nullLiteral := range []string{"null", "~"} {
		gotNil, err := StringToObjectYAML[*yamlServer](nullLiteral)
		require.NoError(t, err, nullLiteral)
		assert.Nil(t, gotNil, nullLiteral)
	}
}

func TestStringToObjectYAML_NullFieldLeavesZeroValue(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectYAML[yamlConfig]("owner: null\ntags: ~\n")
	require.NoError(t, err)
	assert.Nil(t, got.Owner)
	assert.Empty(t, lo.FromPtr(got.Owner))
	assert.Nil(t, got.Tags)
}

func TestStringToObjectYAML_EmptyInputGivesZeroValue(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"", "   \n\n", "# only a yaml comment\n"} {
		got, err := StringToObjectYAML[yamlConfig](input)
		require.NoError(t, err, "%q", input)
		assert.Equal(t, yamlConfig{}, got, "%q", input)
	}
}

func TestStringToObjectYAML_Primitives(t *testing.T) {
	t.Parallel()

	t.Run("int", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[int]("123")
		require.NoError(t, err)
		assert.Equal(t, 123, got)
	})
	t.Run("min int64", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[int64]("-9223372036854775808")
		require.NoError(t, err)
		assert.Equal(t, int64(math.MinInt64), got)
	})
	t.Run("hex int", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[int]("0x1F")
		require.NoError(t, err)
		assert.Equal(t, 31, got)
	})
	t.Run("float", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[float64]("3.14159")
		require.NoError(t, err)
		assert.InDelta(t, 3.14159, got, 1e-12)
	})
	t.Run("infinity", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[float64](".inf")
		require.NoError(t, err)
		assert.True(t, math.IsInf(got, 1))
	})
	t.Run("bool", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[bool]("false")
		require.NoError(t, err)
		assert.False(t, got)
	})
	t.Run("plain string", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[string]("hello world")
		require.NoError(t, err)
		assert.Equal(t, "hello world", got)
	})
	t.Run("quoted number stays string", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[string](`"123"`)
		require.NoError(t, err)
		assert.Equal(t, "123", got)
	})
	t.Run("double quoted escapes and unicode", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[string](`"line1\nline2 \u2728 ✨"`)
		require.NoError(t, err)
		assert.Equal(t, "line1\nline2 ✨ ✨", got)
	})
	t.Run("literal block keeps newlines", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[string]("|\n  line1\n  line2\n")
		require.NoError(t, err)
		assert.Equal(t, "line1\nline2\n", got)
	})
	t.Run("folded block joins lines", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[string](">-\n  line1\n  line2\n")
		require.NoError(t, err)
		assert.Equal(t, "line1 line2", got)
	})
	t.Run("duration", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[time.Duration]("2h30m")
		require.NoError(t, err)
		assert.Equal(t, 150*time.Minute, got)
	})
	t.Run("time", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[time.Time]("2026-12-04T10:30:00Z")
		require.NoError(t, err)
		assert.True(t, time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC).Equal(got))
	})
}

func TestStringToObjectYAML_Collections(t *testing.T) {
	t.Parallel()

	t.Run("block sequence", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[[]int]("- 1\n- 2\n- 3\n")
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2, 3}, got)
	})
	t.Run("empty flow sequence", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[[]int]("[]")
		require.NoError(t, err)
		assert.Empty(t, got)
	})
	t.Run("map of string to int", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[map[string]int]("a: 1\nb: 2\n")
		require.NoError(t, err)
		assert.Equal(t, map[string]int{"a": 1, "b": 2}, got)
	})
	t.Run("sequence of structs", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAML[[]yamlServer]("- host: a\n- host: b\n  port: 2\n")
		require.NoError(t, err)
		assert.Equal(t, []yamlServer{{Host: "a"}, {Host: "b", Port: 2}}, got)
	})
}

func TestStringToObjectYAML_AnchorsAndMerge(t *testing.T) {
	t.Parallel()

	input := `
base: &base
  host: shared
  port: 80
primary:
  <<: *base
  port: 443
copy: *base
`
	got, err := StringToObjectYAML[map[string]yamlServer](input)
	require.NoError(t, err)
	assert.Equal(t, map[string]yamlServer{
		"base":    {Host: "shared", Port: 80},
		"primary": {Host: "shared", Port: 443},
		"copy":    {Host: "shared", Port: 80},
	}, got)
}

func TestStringToObjectYAML_Any(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectYAML[any]("s: x\nf: 2.5\nb: true\nn: null\nl: [a, b]\nm: {k: v}\n")
	require.NoError(t, err)

	m, ok := got.(map[string]any)
	require.True(t, ok, "top-level mapping should decode to map[string]any, got %T", got)
	assert.Equal(t, "x", m["s"])
	assert.Equal(t, 2.5, m["f"])
	assert.Equal(t, true, m["b"])
	assert.Nil(t, m["n"])
	assert.Equal(t, []any{"a", "b"}, m["l"])
	assert.Equal(t, map[string]any{"k": "v"}, m["m"])
}

func TestStringToObjectYAML_CustomUnmarshaler(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectYAML[yamlLevel]("warn")
	require.NoError(t, err)
	assert.Equal(t, yamlLevel("decoded:warn"), got)
}

func TestStringToObjectYAML_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func() error
	}{
		{"unclosed flow sequence", func() error { _, err := StringToObjectYAML[map[string]int]("a: ["); return err }},
		{"tab indentation", func() error { _, err := StringToObjectYAML[map[string]int]("a:\n\tb: 2"); return err }},
		{"duplicate key", func() error { _, err := StringToObjectYAML[map[string]int]("a: 1\na: 2"); return err }},
		{"unknown alias", func() error { _, err := StringToObjectYAML[map[string]int]("a: *missing"); return err }},
		{"string into int", func() error { _, err := StringToObjectYAML[int]("abc"); return err }},
		{"sequence into map", func() error { _, err := StringToObjectYAML[map[string]int]("[1, 2]"); return err }},
		{"mapping into string", func() error { _, err := StringToObjectYAML[string]("a: b"); return err }},
		{"mapping into slice", func() error { _, err := StringToObjectYAML[[]int]("a: 1"); return err }},
		{"wrong field type", func() error { _, err := StringToObjectYAML[yamlConfig]("version: not-a-number"); return err }},
		{"int8 overflow", func() error { _, err := StringToObjectYAML[int8]("300"); return err }},
		{"negative into uint", func() error { _, err := StringToObjectYAML[uint]("-1"); return err }},
		{"bad duration", func() error { _, err := StringToObjectYAML[time.Duration]("soon"); return err }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Error(t, tc.run())
		})
	}
}

func TestObjectToStringYAML_Struct(t *testing.T) {
	t.Parallel()

	in := yamlConfig{
		Name:      "star-tarot",
		Version:   3,
		Debug:     true,
		Ratio:     0.75,
		Owner:     nil,
		Tags:      []string{"tarot", "stars"},
		Server:    yamlServer{Host: "localhost"},
		Limits:    map[string]int{"rps": 100, "burst": 20},
		Timeout:   1500 * time.Millisecond,
		Secret:    "hidden",
		NoTag:     "x",
		unexposed: "hidden",
	}

	got, err := ObjectToStringYAML(in)
	require.NoError(t, err)
	assert.Equal(t, `name: star-tarot
version: 3
debug: true
ratio: 0.75
owner: null
tags:
    - tarot
    - stars
server:
    host: localhost
limits:
    burst: 20
    rps: 100
timeout: 1.5s
notag: x
`, got)
}

func TestObjectToStringYAML_Values(t *testing.T) {
	t.Parallel()

	var nilServer *yamlServer

	tests := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{"int", func() (string, error) { return ObjectToStringYAML(42) }, "42\n"},
		{"negative float", func() (string, error) { return ObjectToStringYAML(-1.25) }, "-1.25\n"},
		{"bool", func() (string, error) { return ObjectToStringYAML(false) }, "false\n"},
		{"plain string", func() (string, error) { return ObjectToStringYAML("hello") }, "hello\n"},
		{"numeric string is quoted", func() (string, error) { return ObjectToStringYAML("123") }, "\"123\"\n"},
		{"bool-like string is quoted", func() (string, error) { return ObjectToStringYAML("true") }, "\"true\"\n"},
		{"empty string is quoted", func() (string, error) { return ObjectToStringYAML("") }, "\"\"\n"},
		{"nil pointer", func() (string, error) { return ObjectToStringYAML(nilServer) }, "null\n"},
		{"nil any", func() (string, error) { return ObjectToStringYAML[any](nil) }, "null\n"},
		{"empty slice", func() (string, error) { return ObjectToStringYAML([]int{}) }, "[]\n"},
		{"empty map", func() (string, error) { return ObjectToStringYAML(map[string]int{}) }, "{}\n"},
		{"map keys are sorted", func() (string, error) {
			return ObjectToStringYAML(map[string]int{"c": 3, "a": 1, "b": 2})
		}, "a: 1\nb: 2\nc: 3\n"},
		{"sequence", func() (string, error) { return ObjectToStringYAML([]string{"a", "b"}) }, "- a\n- b\n"},
		{"yaml 1.1 bool-like string is quoted", func() (string, error) { return ObjectToStringYAML("yes") }, "\"yes\"\n"},
		{"multi-line string uses literal block", func() (string, error) { return ObjectToStringYAML("a\nb") }, "|-\n    a\n    b\n"},
		{"nil slice", func() (string, error) { return ObjectToStringYAML([]int(nil)) }, "[]\n"},
		{"pointer to struct", func() (string, error) { return ObjectToStringYAML(&yamlServer{Host: "h", Port: 1}) }, "host: h\nport: 1\n"},
		{"omitempty drops zero field", func() (string, error) { return ObjectToStringYAML(yamlServer{Host: "h"}) }, "host: h\n"},
		{"custom marshaler", func() (string, error) { return ObjectToStringYAML(yamlLevel("warn")) }, "level:warn\n"},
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

func TestObjectToStringYAML_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func() (string, error)
	}{
		{"channel", func() (string, error) { return ObjectToStringYAML(make(chan int)) }},
		{"func", func() (string, error) { return ObjectToStringYAML(func() {}) }},
		{"channel inside struct", func() (string, error) {
			return ObjectToStringYAML(struct{ C chan int }{C: make(chan int)})
		}},
		{"func inside map", func() (string, error) {
			return ObjectToStringYAML(map[string]any{"f": func() {}})
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got string
			var err error
			require.NotPanics(t, func() { got, err = tc.run() })
			require.ErrorContains(t, err, "panic in ObjectToStringYAML")
			assert.Contains(t, err.Error(), "cannot marshal type")
			assert.Empty(t, got)
		})
	}
}

func TestObjectToStringYAML_PanickingMarshalerReturnsError(t *testing.T) {
	t.Parallel()

	var got string
	var err error
	require.NotPanics(t, func() { got, err = ObjectToStringYAML(yamlPanickyHolder{Name: "x"}) })
	require.ErrorContains(t, err, "panic in ObjectToStringYAML")
	assert.Contains(t, err.Error(), "marshal exploded")
	assert.Empty(t, got)
}

func TestStringToObjectYAML_PanickingUnmarshalerReturnsZeroAndError(t *testing.T) {
	t.Parallel()

	var got yamlPanickyHolder
	var err error
	require.NotPanics(t, func() { got, err = StringToObjectYAML[yamlPanickyHolder]("name: filled-before-panic\ninner: x\n") })
	require.ErrorContains(t, err, "panic in StringToObjectYAML")
	assert.Contains(t, err.Error(), "unmarshal exploded")
	assert.Equal(t, yamlPanickyHolder{}, got)
}

func TestStringToObjectYAML_FloatIntoIntTruncates(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectYAML[int]("1.9")
	require.NoError(t, err)
	assert.Equal(t, 1, got)
}

func TestStringToObjectYAML_OnlyFirstDocumentIsRead(t *testing.T) {
	t.Parallel()

	got, err := StringToObjectYAML[yamlServer]("host: first\n---\nhost: second\n")
	require.NoError(t, err)
	assert.Equal(t, yamlServer{Host: "first"}, got)
}

func TestRoundTripYAML(t *testing.T) {
	t.Parallel()

	t.Run("struct", func(t *testing.T) {
		t.Parallel()
		roundTripYAML(t, yamlConfig{
			Name:    "multi\nline: value # not a comment",
			Version: -7,
			Debug:   true,
			Ratio:   1e-7,
			Owner:   lo.ToPtr("yes"),
			Tags:    []string{"", "null", "123", "- dash"},
			Server:  yamlServer{Host: "::1", Port: 65535},
			Limits:  map[string]int{"a": 1, "b": 2},
			Timeout: 90 * time.Second,
			NoTag:   "x",
		})
	})
	t.Run("nested maps", func(t *testing.T) {
		t.Parallel()
		roundTripYAML(t, map[string]map[string]yamlServer{
			"in": {"dl": {Host: "delhi"}, "mh": {Host: "mumbai", Port: 1}},
		})
	})
	t.Run("max int64 keeps precision", func(t *testing.T) {
		t.Parallel()
		roundTripYAML(t, int64(math.MaxInt64))
	})
	t.Run("json output parses as yaml", func(t *testing.T) {
		t.Parallel()
		in := yamlServer{Host: "h", Port: 5}
		jsonStr, err := ObjectToStringJSON(map[string]any{"host": in.Host, "port": in.Port})
		require.NoError(t, err)
		out, err := StringToObjectYAML[yamlServer](jsonStr)
		require.NoError(t, err)
		assert.Equal(t, in, out)
	})
}

func roundTripYAML[T any](t *testing.T, in T) {
	t.Helper()

	s, err := ObjectToStringYAML(in)
	require.NoError(t, err)

	out, err := StringToObjectYAML[T](s)
	require.NoError(t, err, "yaml:\n%s", s)

	assert.Equal(t, in, out, "yaml:\n%s", s)
}

func BenchmarkStringToObjectYAML(b *testing.B) {
	const input = "name: star-tarot\nversion: 3\ndebug: true\nratio: 0.75\nowner: sahib\ntags:\n- a\n- b\nserver:\n  host: localhost\n  port: 8080\nlimits:\n  rps: 100\ntimeout: 1s\n"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := StringToObjectYAML[yamlConfig](input)
		require.NoError(b, err)
	}
}

func BenchmarkObjectToStringYAML(b *testing.B) {
	in := yamlConfig{Name: "star-tarot", Version: 3, Owner: lo.ToPtr("sahib"), Tags: []string{"a", "b"}, Server: yamlServer{Host: "localhost", Port: 8080}, Limits: map[string]int{"rps": 100}, Timeout: time.Second}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := ObjectToStringYAML(in)
		require.NoError(b, err)
	}
}

func TestStringToObjectYAMLStrict(t *testing.T) {
	t.Parallel()

	t.Run("known fields decode", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAMLStrict[yamlServer]("host: h\nport: 2\n")
		require.NoError(t, err)
		assert.Equal(t, yamlServer{Host: "h", Port: 2}, got)
	})
	t.Run("unknown field is an error", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAMLStrict[yamlServer]("host: h\nprot: 2\n")
		require.ErrorContains(t, err, "field prot not found")
		assert.Equal(t, yamlServer{Host: "h"}, got)
	})
	t.Run("empty input gives zero value", func(t *testing.T) {
		t.Parallel()
		got, err := StringToObjectYAMLStrict[yamlServer]("")
		require.NoError(t, err)
		assert.Equal(t, yamlServer{}, got)
	})
	t.Run("malformed input", func(t *testing.T) {
		t.Parallel()
		_, err := StringToObjectYAMLStrict[yamlServer]("host: [")
		assert.Error(t, err)
	})
	t.Run("panic becomes error", func(t *testing.T) {
		t.Parallel()
		var err error
		require.NotPanics(t, func() { _, err = StringToObjectYAMLStrict[yamlPanickyHolder]("inner: x\n") })
		assert.ErrorContains(t, err, "panic in StringToObjectYAMLStrict")
	})
}
