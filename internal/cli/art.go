// Header art loading, local Rex.app Rexie extraction, opaque cropping, and
// dominant-hue accent color detection for rws popups.
package cli

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/RyanSaxe/rex-workspace/kitty"
	"github.com/RyanSaxe/rex-workspace/popup"
)

const headerArtImageID = kitty.ID(0x525753)

func (e Env) headerArt(c Config, term kitty.Terminal) popup.Art {
	art := popup.Art{Accent: c.Accent}
	imgPath := e.resolveHeaderImage(c)
	if imgPath == "" {
		return art
	}
	img, err := decodePNGFile(imgPath)
	if err != nil {
		return art
	}
	if art.Accent == "" {
		art.Accent = dominantAccent(img)
	}
	if !term.Draws {
		return art
	}
	return buildKittyArt(img, art.Accent, term)
}

func (e Env) resolveHeaderImage(c Config) string {
	val := strings.TrimSpace(c.HeaderImage)
	if strings.EqualFold(val, "none") {
		return ""
	}
	if val != "" && !strings.EqualFold(val, "auto") {
		return expandHome(e.Home, val)
	}
	return e.defaultRexiePath()
}

func (e Env) defaultRexiePath() string {
	cacheDir := cmp.Or(e.CacheDir, filepath.Join(e.Home, ".cache", "rws"))
	cached := filepath.Join(cacheDir, "rexie.png")
	if info, err := os.Stat(cached); err == nil && info.Size() > 0 {
		return cached
	}
	if runtime.GOOS != "darwin" {
		return ""
	}
	appPath := findRexApp(e.Home)
	if appPath == "" {
		return ""
	}
	if err := extractRexieFromApp(appPath, cached); err != nil {
		return ""
	}
	return cached
}

func findRexApp(home string) string {
	candidates := []string{
		"/Applications/Rex.app",
		filepath.Join(home, "Applications", "Rex.app"),
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return ""
}

const extractRexieJXA = `
ObjC.import("AppKit");
function run(argv) {
  const bundle = $.NSBundle.bundleWithPath(argv[0]);
  if (bundle.isNil()) { return "missing"; }
  const img = bundle.imageForResource("Rexie");
  if (img.isNil()) { return "missing"; }
  const tiff = img.TIFFRepresentation;
  const rep = $.NSBitmapImageRep.imageRepWithData(tiff);
  const png = rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({}));
  png.writeToFileAtomically(argv[1], true);
  return "ok";
}
`

func extractRexieFromApp(appPath, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	defer func() { _ = os.Remove(tmp) }()
	out, err := exec.Command("osascript", "-l", "JavaScript", "-e", extractRexieJXA, appPath, tmp).Output() //nolint:gosec // extracts Rexie asset from installed Rex.app using built-in osascript
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		return fmt.Errorf("extracting Rexie from %s: %w", appPath, err)
	}
	img, err := decodePNGFile(tmp)
	if err != nil {
		return err
	}
	cropped := cropOpaque(img)
	scaled := downscaleMax(cropped, 256)
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return err
	}
	return os.WriteFile(dst, buf.Bytes(), 0o600)
}

func decodePNGFile(path string) (image.Image, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // reads cached or user-configured header PNG
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(raw))
}

func buildKittyArt(img image.Image, accent string, term kitty.Terminal) popup.Art {
	cropped := cropOpaque(img)
	b := cropped.Bounds()
	if b.Empty() {
		return popup.Art{Accent: accent}
	}
	rows := 2
	cols := max(1, int(math.Round(float64(2*rows*b.Dx())/float64(b.Dy()))))
	var buf bytes.Buffer
	if err := png.Encode(&buf, cropped); err != nil {
		return popup.Art{Accent: accent}
	}
	return popup.Art{
		Setup:  term.Image(buf.Bytes(), headerArtImageID, cols, rows),
		Cells:  kitty.Placeholders(headerArtImageID, cols, rows),
		Cols:   cols,
		Rows:   rows,
		Accent: accent,
	}
}

func cropOpaque(img image.Image) image.Image {
	box := opaqueBounds(img)
	if box.Empty() {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	draw.Draw(dst, dst.Bounds(), img, box.Min, draw.Src)
	return dst
}

func opaqueBounds(img image.Image) image.Rectangle {
	b, box := img.Bounds(), image.Rectangle{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a >= 0x8000 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

func downscaleMax(img image.Image, maxSide int) image.Image {
	b := img.Bounds()
	longest := max(b.Dx(), b.Dy())
	if longest <= maxSide {
		return img
	}
	scale := float64(maxSide) / float64(longest)
	w := max(1, int(math.Round(float64(b.Dx())*scale)))
	h := max(1, int(math.Round(float64(b.Dy())*scale)))
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := b.Min.Y + y*b.Dy()/h
		for x := range w {
			sx := b.Min.X + x*b.Dx()/w
			dst.Set(x, y, img.At(sx, sy))
		}
	}
	return dst
}

// ----- dominant-hue accent detection ---------------------------------------

type hsvColor struct{ h, s, v float64 }

const hueBucketCount = 24

// ansiThemeHues maps non-red ANSI theme slots (green, yellow, blue, magenta,
// cyan) to reference RGB tones so dominantAccent snaps any header_image's
// OKLab hue to the user's own active terminal theme color (light or dark).
var ansiThemeHues = []struct {
	code string
	rgb  [3]float64
}{
	{"2", [3]float64{0.65, 0.89, 0.63}}, // green
	{"3", [3]float64{0.98, 0.89, 0.69}}, // yellow
	{"4", [3]float64{0.54, 0.71, 0.98}}, // blue
	{"5", [3]float64{0.80, 0.65, 0.97}}, // magenta / violet
	{"6", [3]float64{0.58, 0.89, 0.84}}, // cyan / teal
}

func dominantAccent(img image.Image) string {
	vivid, pale := sampleTintedPixels(img)
	if len(vivid) == 0 && len(pale) == 0 {
		return ""
	}
	primary, fallback := pickHuePair(vivid, pale)
	chosen := primary
	if isErrorRed(chosen) && !isErrorRed(fallback) {
		chosen = fallback
	}
	r, g, bl := hsvToRGB(chosen.h, min(max(chosen.s, 0.55), 0.85), 0.85)
	return nearestANSIThemeColor([3]float64{r, g, bl})
}

func nearestANSIThemeColor(rgb [3]float64) string {
	h := okLabHue(rgb)
	best, bestGap := "4", 361.0
	for _, a := range ansiThemeHues {
		d := math.Abs(okLabHue(a.rgb) - h)
		if d = min(d, 360-d); d < bestGap {
			best, bestGap = a.code, d
		}
	}
	return best
}

func okLabHue(rgb [3]float64) float64 {
	var lin [3]float64
	for i, c := range rgb {
		if c <= 0.04045 {
			lin[i] = c / 12.92
		} else {
			lin[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	r, g, b := lin[0], lin[1], lin[2]
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	A := 1.9779984951*l - 2.4285922050*m + 0.4505937099*s
	B := 0.0259040371*l + 0.7827717662*m - 0.8086757660*s
	return math.Mod(math.Atan2(B, A)*180/math.Pi+360, 360)
}

func sampleTintedPixels(img image.Image) (vivid, pale []hsvColor) {
	b := img.Bounds()
	step := max(1, max(b.Dx(), b.Dy())/96)
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			p, ok := pixelHSV(img.At(x, y))
			if !ok || p.v < 0.2 || p.v > 0.98 {
				continue
			}
			if p.s >= 0.25 {
				vivid = append(vivid, p)
			} else if p.s >= 0.10 {
				pale = append(pale, p)
			}
		}
	}
	return vivid, pale
}

func pixelHSV(col color.Color) (hsvColor, bool) {
	c := color.NRGBAModel.Convert(col).(color.NRGBA)
	if c.A < 128 {
		return hsvColor{}, false
	}
	return rgbToHSV(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255), true
}

func pickHuePair(vivid, pale []hsvColor) (hsvColor, hsvColor) {
	lead := vivid
	if len(lead) == 0 {
		lead = pale
	}
	w := hueWeights(lead)
	primary := strongestBucket(w)
	mainHue := clusterMean(lead, primary)
	threshold := w[primary] * 0.02
	for _, gap := range []int{3, 2} {
		if other := bestDistinctBucket(w, primary, gap, threshold); other >= 0 {
			return mainHue, clusterMean(lead, other)
		}
	}
	return mainHue, mainHue
}

func hueWeights(px []hsvColor) []float64 {
	w := make([]float64, hueBucketCount)
	for _, p := range px {
		w[int(p.h*hueBucketCount)%hueBucketCount] += p.s * p.v
	}
	return w
}

func strongestBucket(w []float64) int {
	best := 0
	for i := range w {
		if w[i] > w[best] {
			best = i
		}
	}
	return best
}

func bestDistinctBucket(w []float64, primary, gap int, threshold float64) int {
	best := -1
	for i := range w {
		d := max(i-primary, primary-i)
		if min(d, hueBucketCount-d) >= gap && w[i] > threshold && (best < 0 || w[i] > w[best]) {
			best = i
		}
	}
	return best
}

func clusterMean(px []hsvColor, b int) hsvColor {
	var members []hsvColor
	for _, p := range px {
		bi := int(p.h*hueBucketCount) % hueBucketCount
		d := max(bi-b, b-bi)
		if min(d, hueBucketCount-d) <= 1 {
			members = append(members, p)
		}
	}
	slices.SortFunc(members, func(a, c hsvColor) int { return cmp.Compare(c.s*c.v, a.s*a.v) })
	top := members[:max(1, len(members)/4)]
	center := (float64(b) + 0.5) / hueBucketCount
	var h, s, v float64
	for _, p := range top {
		h += math.Mod(p.h-center+1.5, 1) - 0.5
		s += p.s
		v += p.v
	}
	n := float64(len(top))
	return hsvColor{math.Mod(h/n+center+1, 1), s / n, v / n}
}

func isErrorRed(c hsvColor) bool {
	return min(c.h, 1-c.h) <= 12.0/360 && c.s >= 0.45
}

func rgbToHSV(r, g, b float64) hsvColor {
	hi, lo := max(r, g, b), min(r, g, b)
	d := hi - lo
	if hi == 0 {
		return hsvColor{}
	}
	var h float64
	switch {
	case d == 0:
	case hi == r:
		h = math.Mod((g-b)/d, 6)
	case hi == g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return hsvColor{math.Mod(h/6+1, 1), d / hi, hi}
}

func hsvToRGB(h, s, v float64) (r, g, b float64) {
	i := math.Floor(h * 6)
	f := h*6 - i
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	switch int(i) % 6 {
	case 0:
		return v, t, p
	case 1:
		return q, v, p
	case 2:
		return p, v, t
	case 3:
		return p, q, v
	case 4:
		return t, p, v
	}
	return v, p, q
}
