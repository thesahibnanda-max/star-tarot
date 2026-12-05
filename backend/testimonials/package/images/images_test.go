package images

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNames_ListsEmbeddedImagesSorted(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"testimonial-01.png", "testimonial-02.png", "testimonial-03.png"}, Names())
}

func TestExists(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{"embedded file", "testimonial-01.png", true},
		{"missing file", "testimonial-99.png", false},
		{"empty", "", false},
		{"root", ".", false},
		{"parent traversal", "../images.go", false},
		{"absolute path", "/testimonial-01.png", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, Exists(tc.input))
		})
	}
}

func TestFS_ServesImageBytes(t *testing.T) {
	t.Parallel()

	data, err := fs.ReadFile(FS(), "testimonial-01.png")
	require.NoError(t, err)
	assert.Equal(t, []byte("\x89PNG"), data[:4])
}
