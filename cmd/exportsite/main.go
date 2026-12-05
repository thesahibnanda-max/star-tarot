package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
	"github.com/thesahibnanda-max/star-tarot/backend/testimonials/package/images"
)

func main() {
	outDir := flag.String("out", "frontend/web/src/generated", "directory to write site.json, deck.json and testimonial images into")
	flag.Parse()

	if err := run(*outDir); err != nil {
		fmt.Fprintln(os.Stderr, "exportsite:", err)
		os.Exit(1)
	}
}

func run(outDir string) error {
	site, err := content.Load()
	if err != nil {
		return err
	}

	siteJSON, err := utils.ObjectToStringJSON(site)
	if err != nil {
		return fmt.Errorf("encode site.json: %w", err)
	}

	deck, err := content.LoadTarotDeck()
	if err != nil {
		return err
	}

	deckJSON, err := utils.ObjectToStringJSON(deck)
	if err != nil {
		return fmt.Errorf("encode deck.json: %w", err)
	}

	testimonialsDir := filepath.Join(outDir, "testimonials")
	if err := os.RemoveAll(testimonialsDir); err != nil {
		return fmt.Errorf("clean testimonials dir: %w", err)
	}
	if err := os.MkdirAll(testimonialsDir, 0o755); err != nil {
		return fmt.Errorf("create testimonials dir: %w", err)
	}

	if err := os.WriteFile(filepath.Join(outDir, "site.json"), []byte(siteJSON), 0o644); err != nil {
		return fmt.Errorf("write site.json: %w", err)
	}

	if err := os.WriteFile(filepath.Join(outDir, "deck.json"), []byte(deckJSON), 0o644); err != nil {
		return fmt.Errorf("write deck.json: %w", err)
	}

	for _, testimonial := range site.Testimonials {
		data, err := fs.ReadFile(images.FS(), testimonial.File)
		if err != nil {
			return fmt.Errorf("read testimonial %s: %w", testimonial.File, err)
		}
		if err := os.WriteFile(filepath.Join(testimonialsDir, testimonial.File), data, 0o644); err != nil {
			return fmt.Errorf("write testimonial %s: %w", testimonial.File, err)
		}
	}

	return nil
}
