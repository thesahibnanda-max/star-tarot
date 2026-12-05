package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

func TestRun_WritesSiteJSONAndImages(t *testing.T) {
	t.Parallel()

	outDir := t.TempDir()
	stale := filepath.Join(outDir, "testimonials", "old.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(stale), 0o755))
	require.NoError(t, os.WriteFile(stale, []byte("old"), 0o644))

	require.NoError(t, run(outDir))

	raw, err := os.ReadFile(filepath.Join(outDir, "site.json"))
	require.NoError(t, err)
	exported, err := utils.StringToObjectJSON[content.Content](string(raw))
	require.NoError(t, err)
	want, err := content.Load()
	require.NoError(t, err)
	assert.Equal(t, want, exported)

	rawDeck, err := os.ReadFile(filepath.Join(outDir, "deck.json"))
	require.NoError(t, err)
	exportedDeck, err := utils.StringToObjectJSON[[]content.TarotCard](string(rawDeck))
	require.NoError(t, err)
	wantDeck, err := content.LoadTarotDeck()
	require.NoError(t, err)
	assert.Equal(t, wantDeck, exportedDeck)

	for _, testimonial := range want.Testimonials {
		data, err := os.ReadFile(filepath.Join(outDir, "testimonials", testimonial.File))
		require.NoError(t, err, testimonial.File)
		assert.Equal(t, []byte("\x89PNG"), data[:4])
	}

	assert.NoFileExists(t, stale, "stale images must be removed")
}

func TestRun_FailsWhenOutDirIsAFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "not-a-dir")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))

	assert.Error(t, run(file))
}
