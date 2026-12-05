package content

import (
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
)

//go:embed deck.yaml
var rawTarotDeck string

var loadTarotDeck = sync.OnceValues(func() ([]TarotCard, error) {
	return ParseTarotDeck(rawTarotDeck)
})

var (
	kebabIDPattern = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	arcanaSizes    = map[string]int{"major": 22, "wands": 14, "cups": 14, "swords": 14, "pentacles": 14}
)

type TarotCard struct {
	ID       string   `json:"id" yaml:"id" validate:"required,max=40"`
	Name     string   `json:"name" yaml:"name" validate:"required,singleline,max=40"`
	Arcana   string   `json:"arcana" yaml:"arcana" validate:"required,oneof=major wands cups swords pentacles"`
	Keywords []string `json:"keywords" yaml:"keywords" validate:"len=3,dive,required,singleline,max=24"`
	Message  string   `json:"message" yaml:"message" validate:"required,singleline,max=220"`
}

type tarotDeck struct {
	Cards []TarotCard `json:"cards" yaml:"cards" validate:"required,unique=ID,unique=Name,dive"`
}

func LoadTarotDeck() ([]TarotCard, error) {
	return loadTarotDeck()
}

func ParseTarotDeck(raw string) ([]TarotCard, error) {
	if strings.Contains(raw, "${") {
		return nil, errors.New("tarot deck: ${...} placeholders are not allowed in public content")
	}

	cards, err := utils.StringToObjectYAMLStrict[[]TarotCard](raw)
	if err != nil {
		return nil, fmt.Errorf("tarot deck: parse: %w", err)
	}

	if err := validation.Struct(tarotDeck{Cards: cards}); err != nil {
		return nil, fmt.Errorf("tarot deck: %w", err)
	}

	badIDs := lo.FilterMap(cards, func(card TarotCard, _ int) (string, bool) {
		return card.ID, !kebabIDPattern.MatchString(card.ID)
	})
	if len(badIDs) > 0 {
		return nil, fmt.Errorf("tarot deck: ids must be lowercase-kebab-case: %s", strings.Join(badIDs, ", "))
	}

	counts := lo.CountValuesBy(cards, func(card TarotCard) string { return card.Arcana })
	for _, arcana := range []string{"major", "wands", "cups", "swords", "pentacles"} {
		if counts[arcana] != arcanaSizes[arcana] {
			return nil, fmt.Errorf("tarot deck: want %d %s cards, got %d", arcanaSizes[arcana], arcana, counts[arcana])
		}
	}

	return cards, nil
}
