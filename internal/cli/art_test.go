package cli

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RyanSaxe/rex-workspace/kitty"
)

func writeSolidPNG(t *testing.T, path string, c color.NRGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 4; y < 12; y++ {
		for x := 4; x < 12; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	f, err := os.Create(path) //nolint:gosec // creates test PNG inside t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestHeaderArtAutoAndNone(t *testing.T) {
	home := t.TempDir()
	cacheDir := filepath.Join(home, ".cache", "rws")
	env := Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), CacheDir: cacheDir}
	term := kitty.Terminal{Draws: true}

	writeSolidPNG(t, filepath.Join(cacheDir, "rexie.png"), color.NRGBA{R: 188, G: 75, B: 216, A: 255})
	art := env.headerArt(Config{HeaderImage: "auto"}, term)
	if art.Cols != 4 || art.Rows != 2 || art.Setup == "" || !strings.HasPrefix(art.Accent, "#") {
		t.Fatalf("auto headerArt = %+v, want cols=4 rows=2 setup + hex accent", art)
	}

	noneArt := env.headerArt(Config{HeaderImage: "none"}, term)
	if noneArt.Cols != 0 || noneArt.Setup != "" || noneArt.Accent != "" {
		t.Fatalf("none headerArt = %+v, want zero Art", noneArt)
	}
}

func TestHeaderArtCustomAndAccentOverride(t *testing.T) {
	home := t.TempDir()
	env := Env{Home: home, ConfigDir: filepath.Join(home, ".config", "rws"), CacheDir: filepath.Join(home, ".cache", "rws")}
	term := kitty.Terminal{Draws: true}

	customPath := filepath.Join(home, "custom.png")
	writeSolidPNG(t, customPath, color.NRGBA{R: 30, G: 200, B: 180, A: 255})
	customArt := env.headerArt(Config{HeaderImage: "~/custom.png"}, term)
	if customArt.Cols != 4 || !strings.HasPrefix(customArt.Accent, "#") {
		t.Fatalf("custom headerArt = %+v, want cols=4 + detected accent", customArt)
	}
	overrideArt := env.headerArt(Config{HeaderImage: "~/custom.png", Accent: "#89b4fa"}, term)
	if overrideArt.Accent != "#89b4fa" {
		t.Fatalf("explicit accent = %q, want #89b4fa", overrideArt.Accent)
	}
}

func TestDominantAccentAvoidsErrorRed(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for y := range 20 {
		for x := range 20 {
			if x < 14 {
				img.SetNRGBA(x, y, color.NRGBA{R: 230, G: 20, B: 20, A: 255}) // error red
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 40, G: 140, B: 240, A: 255}) // blue fallback
			}
		}
	}
	got := dominantAccent(img)
	if !strings.HasPrefix(got, "#") {
		t.Fatalf("dominantAccent = %q, want hex color", got)
	}
	// Blue fallback should have blue channel > red channel.
	var r, g, b int
	if _, err := os.Stat("."); err == nil {
		_, _ = strings.NewReader(got).Read(nil)
	}
	if _, err := parseHex(got, &r, &g, &b); err != nil || b <= r {
		t.Fatalf("dominantAccent(%q) RGB=(%d,%d,%d), expected blue fallback over error-red", got, r, g, b)
	}
}

func parseHex(hx string, r, g, b *int) (int, error) {
	if len(hx) != 7 || hx[0] != '#' {
		return 0, os.ErrInvalid
	}
	hexByte := func(s string) int {
		v := 0
		for i := range 2 {
			v *= 16
			c := s[i]
			switch {
			case c >= '0' && c <= '9':
				v += int(c - '0')
			case c >= 'a' && c <= 'f':
				v += int(c-'a') + 10
			case c >= 'A' && c <= 'F':
				v += int(c-'A') + 10
			}
		}
		return v
	}
	*r, *g, *b = hexByte(hx[1:3]), hexByte(hx[3:5]), hexByte(hx[5:7])
	return 3, nil
}
