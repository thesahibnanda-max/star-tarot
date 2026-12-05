package utils

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type envYAMLSMTP struct {
	Host     string        `json:"host" yaml:"host"`
	Port     int           `json:"port" yaml:"port"`
	Username string        `json:"username" yaml:"username"`
	Password string        `json:"password" yaml:"password"`
	Timeout  time.Duration `json:"timeout" yaml:"timeout"`
}

type envYAMLConfig struct {
	Name    string            `json:"name" yaml:"name"`
	SMTP    envYAMLSMTP       `json:"smtp" yaml:"smtp"`
	Hosts   []string          `json:"hosts" yaml:"hosts"`
	Labels  map[string]string `json:"labels" yaml:"labels"`
	Enabled bool              `json:"enabled" yaml:"enabled"`
	Quoted  string            `json:"quoted" yaml:"quoted"`
}

func TestReadParametrisedYAML_ExpandsEverywhere(t *testing.T) {
	t.Setenv("ENVYAML_USER", "owner@gmail.com")
	t.Setenv("ENVYAML_PASS", `p#ss: "word" {x}`)
	t.Setenv("ENVYAML_PORT", "587")
	t.Setenv("ENVYAML_HOST_A", "a.example.com")
	t.Setenv("ENVYAML_LABEL", "blue")
	t.Setenv("ENVYAML_ENABLED", "true")
	t.Setenv("ENVYAML_TIMEOUT", "15s")

	input := `
name: static-${ENVYAML_LABEL}-suffix
smtp:
  host: smtp.gmail.com
  port: ${ENVYAML_PORT}
  username: ${ENVYAML_USER}
  password: ${ENVYAML_PASS}
  timeout: ${ENVYAML_TIMEOUT}
hosts:
  - ${ENVYAML_HOST_A}
  - literal.example.com
labels:
  colour: ${ENVYAML_LABEL}
enabled: ${ENVYAML_ENABLED}
quoted: "${ENVYAML_PORT}"
`

	got, err := ReadParametrisedYAML[envYAMLConfig](input)
	require.NoError(t, err)
	assert.Equal(t, envYAMLConfig{
		Name: "static-blue-suffix",
		SMTP: envYAMLSMTP{
			Host:     "smtp.gmail.com",
			Port:     587,
			Username: "owner@gmail.com",
			Password: `p#ss: "word" {x}`,
			Timeout:  15 * time.Second,
		},
		Hosts:   []string{"a.example.com", "literal.example.com"},
		Labels:  map[string]string{"colour": "blue"},
		Enabled: true,
		Quoted:  "587",
	}, got)
}

func TestReadParametrisedYAML_EmptyValueIsAllowed(t *testing.T) {
	t.Setenv("ENVYAML_EMPTY", "")

	got, err := ReadParametrisedYAML[envYAMLConfig]("name: ${ENVYAML_EMPTY}\n")
	require.NoError(t, err)
	assert.Empty(t, got.Name)
}

func TestReadParametrisedYAML_ListsEveryMissingVariableOnce(t *testing.T) {
	input := `
name: ${ENVYAML_MISSING_B}
smtp:
  username: ${ENVYAML_MISSING_A}
  password: ${ENVYAML_MISSING_B}
hosts:
  - ${ENVYAML_MISSING_C}
`

	got, err := ReadParametrisedYAML[envYAMLConfig](input)
	require.EqualError(t, err, "missing environment variables: ENVYAML_MISSING_A, ENVYAML_MISSING_B, ENVYAML_MISSING_C")
	assert.Equal(t, envYAMLConfig{}, got)
}

func TestReadParametrisedYAML_NoPlaceholders(t *testing.T) {
	t.Parallel()

	got, err := ReadParametrisedYAML[envYAMLConfig]("name: plain\nsmtp:\n  port: 25\n")
	require.NoError(t, err)
	assert.Equal(t, "plain", got.Name)
	assert.Equal(t, 25, got.SMTP.Port)
}

func TestReadParametrisedYAML_DollarWithoutBracesIsLiteral(t *testing.T) {
	t.Parallel()

	got, err := ReadParametrisedYAML[envYAMLConfig]("name: price $5 and $HOME and ${not valid}\n")
	require.NoError(t, err)
	assert.Equal(t, "price $5 and $HOME and ${not valid}", got.Name)
}

func TestReadParametrisedYAML_EmptyDocument(t *testing.T) {
	t.Parallel()

	got, err := ReadParametrisedYAML[envYAMLConfig]("")
	require.NoError(t, err)
	assert.Equal(t, envYAMLConfig{}, got)
}

func TestReadParametrisedYAML_Errors(t *testing.T) {
	t.Setenv("ENVYAML_NOT_A_NUMBER", "abc")

	_, err := ReadParametrisedYAML[envYAMLConfig]("name: [unclosed\n")
	assert.Error(t, err)

	_, err = ReadParametrisedYAML[envYAMLConfig]("smtp:\n  port: ${ENVYAML_NOT_A_NUMBER}\n")
	assert.Error(t, err)
}

type envYAMLPanicky struct{}

func (*envYAMLPanicky) UnmarshalYAML(*yaml.Node) error {
	panic("decode exploded")
}

func TestReadParametrisedYAML_PanicReturnsError(t *testing.T) {
	t.Parallel()

	var err error
	require.NotPanics(t, func() {
		_, err = ReadParametrisedYAML[envYAMLPanicky]("a: 1\n")
	})
	assert.ErrorContains(t, err, "panic in ReadParametrisedYAML: decode exploded")
}

func TestReadParametrisedYAMLStrict_ExpandsAndKeepsTypes(t *testing.T) {
	t.Setenv("ENVYAML_STRICT_PORT", "2525")
	t.Setenv("ENVYAML_STRICT_PASSWORD", " tricky: #pass 'word\" ")
	t.Setenv("ENVYAML_STRICT_FLAG", "true")

	input := "smtp:\n  port: ${ENVYAML_STRICT_PORT}\n  password: ${ENVYAML_STRICT_PASSWORD}\n  timeout: 20s\nenabled: ${ENVYAML_STRICT_FLAG}\nquoted: \"${ENVYAML_STRICT_PORT}\"\n"
	got, err := ReadParametrisedYAMLStrict[envYAMLConfig](input)
	require.NoError(t, err)
	assert.Equal(t, 2525, got.SMTP.Port)
	assert.Equal(t, " tricky: #pass 'word\" ", got.SMTP.Password)
	assert.Equal(t, 20*time.Second, got.SMTP.Timeout)
	assert.True(t, got.Enabled)
	assert.Equal(t, "2525", got.Quoted)
}

func TestReadParametrisedYAMLStrict_RejectsUnknownKeys(t *testing.T) {
	t.Parallel()

	_, err := ReadParametrisedYAMLStrict[envYAMLConfig]("name: a\nsmtp:\n  hots: typo\n")
	assert.ErrorContains(t, err, "field hots not found")

	lenient, err := ReadParametrisedYAML[envYAMLConfig]("name: a\nsmtp:\n  hots: typo\n")
	require.NoError(t, err)
	assert.Equal(t, "a", lenient.Name)
}

func TestReadParametrisedYAMLStrict_ErrorsAndEmpty(t *testing.T) {
	t.Parallel()

	got, err := ReadParametrisedYAMLStrict[envYAMLConfig]("")
	require.NoError(t, err)
	assert.Equal(t, envYAMLConfig{}, got)

	_, err = ReadParametrisedYAMLStrict[envYAMLConfig]("name: [unclosed\n")
	assert.Error(t, err)

	_, err = ReadParametrisedYAMLStrict[envYAMLConfig]("name: ${ENVYAML_STRICT_DEFINITELY_UNSET}\n")
	assert.EqualError(t, err, "missing environment variables: ENVYAML_STRICT_DEFINITELY_UNSET")
}

func TestReadParametrisedYAMLStrict_PanicReturnsError(t *testing.T) {
	t.Parallel()

	var err error
	require.NotPanics(t, func() {
		_, err = ReadParametrisedYAMLStrict[envYAMLPanicky]("a: 1\n")
	})
	assert.ErrorContains(t, err, "panic in ReadParametrisedYAMLStrict: decode exploded")
}
