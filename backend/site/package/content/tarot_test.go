package content

import (
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadTarotDeck_RealDeckIsComplete(t *testing.T) {
	t.Parallel()

	cards, err := LoadTarotDeck()
	require.NoError(t, err)
	require.Len(t, cards, 78)

	assert.Equal(t, "the-fool", cards[0].ID)
	assert.Equal(t, "king-of-pentacles", cards[77].ID)
	assert.Equal(t, map[string]int{"major": 22, "wands": 14, "cups": 14, "swords": 14, "pentacles": 14},
		lo.CountValuesBy(cards, func(card TarotCard) string { return card.Arcana }))

	for _, id := range []string{"wheel-of-fortune", "the-sun", "ace-of-cups"} {
		assert.True(t, lo.ContainsBy(cards, func(card TarotCard) bool { return card.ID == id }), id)
	}

	again, err := LoadTarotDeck()
	require.NoError(t, err)
	assert.Equal(t, cards, again)
}

func TestParseTarotDeck_Rejects(t *testing.T) {
	t.Parallel()

	firstCard := rawTarotDeck[:strings.Index(rawTarotDeck, "- id: the-magician")]

	tests := []struct {
		name    string
		raw     string
		wantErr string
	}{
		{"placeholder", strings.Replace(rawTarotDeck, "name: The Fool", "name: ${CARD}", 1), "placeholders are not allowed"},
		{"unknown key", strings.Replace(rawTarotDeck, "arcana: major", "arcana: major\n  reversed: true", 1), "field reversed not found"},
		{"not yaml list", "cards: 1", "parse"},
		{"missing card", strings.Replace(rawTarotDeck, firstCard, "", 1), "want 22 major cards, got 21"},
		{"duplicate id", strings.Replace(rawTarotDeck, "id: the-magician", "id: the-fool", 1), "cards: duplicate"},
		{"duplicate name", strings.Replace(rawTarotDeck, "name: The Magician", "name: The Fool", 1), "cards: duplicate"},
		{"wrong arcana", strings.Replace(rawTarotDeck, "arcana: major", "arcana: coins", 1), "arcana"},
		{"two keywords", strings.Replace(rawTarotDeck, "keywords: [beginnings, trust, adventure]", "keywords: [beginnings, trust]", 1), "keywords"},
		{"long message", strings.Replace(rawTarotDeck, "message: A fresh start", "message: "+strings.Repeat("a", 221)+" A fresh start", 1), "message"},
		{"id not kebab", strings.Replace(rawTarotDeck, "id: the-fool", "id: The_Fool", 1), "lowercase-kebab-case: The_Fool"},
		{"suit miscounted", strings.Replace(rawTarotDeck, "arcana: wands", "arcana: cups", 1), "want 14 wands cards, got 13"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cards, err := ParseTarotDeck(tc.raw)
			assert.ErrorContains(t, err, tc.wantErr)
			assert.Nil(t, cards)
		})
	}
}

func TestParseTarotDeck_RequiresMessage(t *testing.T) {
	t.Parallel()

	raw := setField(rawTarotDeck, "message", `""`)
	_, err := ParseTarotDeck(raw)
	assert.ErrorContains(t, err, "message")
}
