package main

import (
	"fmt"
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func TestFlexokiMatchesWebPalette(t *testing.T) {
	css, err := os.ReadFile("../../frontend/src/lib/style.css")
	if err != nil {
		t.Fatal(err)
	}
	family := flexokiFamily()
	for selector, theme := range map[string]fluidui.Theme{":root": family.Light, ":root.dark": family.Dark} {
		t.Run(selector, func(t *testing.T) {
			if err := theme.Validate(); err != nil {
				t.Fatal(err)
			}
			if theme.Dark != (selector == ":root.dark") {
				t.Fatal("wrong appearance")
			}
			_, rest, ok := strings.Cut(string(css), selector+" {")
			if !ok {
				t.Fatal("missing CSS selector")
			}
			block, _, _ := strings.Cut(rest, "}")
			for token, c := range map[string]color.NRGBA{
				"bg": theme.Background, "surface": theme.Card, "surface-2": theme.Muted,
				"ink": theme.Foreground, "ink-2": theme.MutedForeground,
				"line": theme.Border, "line-strong": theme.Input,
				"accent": theme.Primary, "accent-ink": theme.PrimaryForeground, "accent-soft": theme.Accent,
				"bad": theme.Destructive, "good": theme.Chart[1],
				"band-1": theme.Chart[2], "band-4": theme.Chart[3],
			} {
				declaration := fmt.Sprintf("--%s: #%02x%02x%02x;", token, c.R, c.G, c.B)
				if c.A != 255 || !strings.Contains(block, declaration) {
					t.Errorf("%s is not in style.css; run go generate in tools/course-editor", declaration)
				}
			}
		})
	}
}
