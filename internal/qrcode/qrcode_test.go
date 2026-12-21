package qrcode

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	zxqr "github.com/makiuchi-d/gozxing/qrcode"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestContent(t *testing.T) {
	got := Content(mustURL(t, "https://links.example.com"), "summer-sale")
	if want := "https://links.example.com/summer-sale?src=qr"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// longHost has four labels of 46 characters, about 200 characters in all.
var longHost = strings.Repeat(strings.Repeat("h", 46)+".", 4) + "example.com"

func TestCodesReadBack(t *testing.T) {
	for _, base := range []string{"https://l.example.com", "https://" + longHost, "http://localhost:8080"} {
		for _, slug := range []string{"abc", strings.Repeat("w-9_k", 10)} {
			text := Content(mustURL(t, base), slug)
			code, err := New(text)
			if err != nil {
				t.Fatalf("%s: %v", text, err)
			}
			for _, size := range Sizes {
				name := fmt.Sprintf("%d characters at %d px", len(text), size)
				data, err := code.PNG(size)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				img, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				checkImage(t, name, img, code, size)
				if got, level := decode(t, img); got != text || level != "M" {
					t.Errorf("%s: read %q at level %s", name, got, level)
				}
			}
		}
	}
}

func checkImage(t *testing.T, name string, img image.Image, code *Code, size int) {
	t.Helper()
	if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
		t.Errorf("%s: %v", name, b)
	}
	if p, ok := img.(*image.Paletted); !ok || len(p.Palette) != 2 {
		t.Errorf("%s: not a two-colour image", name)
	}
	// The first black pixel on the top row of the code marks its corner.
	scale := size / (code.Size() + 2*Margin)
	first := -1
	for x := 0; x < size && first < 0; x++ {
		for y := 0; y < size && first < 0; y++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r == 0 {
				first = x
			}
		}
	}
	if scale < 2 || first < Margin*scale {
		t.Errorf("%s: %d pixels per module, code starts at %d", name, scale, first)
	}
}

func decode(t *testing.T, img image.Image) (text, level string) {
	t.Helper()
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	result, err := zxqr.NewQRCodeReader().Decode(bitmap, nil)
	if err != nil {
		return "", err.Error()
	}
	return result.GetText(), fmt.Sprint(result.GetResultMetadata()[gozxing.ResultMetadataType_ERROR_CORRECTION_LEVEL])
}

func TestOtherSizesAreRefused(t *testing.T) {
	code, err := New("https://l.example.com/abc?src=qr")
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{0, 100, 300, 2048} {
		if _, err := code.PNG(size); err == nil {
			t.Errorf("size %d was accepted", size)
		}
	}
}

var run = regexp.MustCompile(`M(\d+) (\d+)h(\d+)`)

func TestSVGHasTheSameModules(t *testing.T) {
	code, err := New(Content(mustURL(t, "https://links.example.com"), "summer-sale"))
	if err != nil {
		t.Fatal(err)
	}
	svg := string(code.SVG())
	total := code.Size() + 2*Margin
	for _, want := range []string{
		fmt.Sprintf(`viewBox="0 0 %d %d"`, total, total),
		`<rect width="100%" height="100%" fill="#fff"/>`, `fill="#000"`, `shape-rendering="crispEdges"`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG lacks %s", want)
		}
	}
	black := make(map[[2]int]bool)
	for _, m := range run.FindAllStringSubmatch(svg, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		n, _ := strconv.Atoi(m[3])
		for i := range n {
			black[[2]int{x + i - Margin, y - Margin}] = true
		}
	}
	for y := range code.Size() {
		for x := range code.Size() {
			if black[[2]int{x, y}] != code.Black(x, y) {
				t.Fatalf("module %d,%d differs", x, y)
			}
		}
	}
	if len(black) == 0 {
		t.Fatal("no black modules")
	}
}
