// Package qrcode draws the QR code of a short link as PNG or SVG. It needs no
// database: a code depends only on Penny's address and the slug.
package qrcode

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"slices"
	"strings"

	"github.com/boombuler/barcode/qr"
)

// Margin is the empty border around a code, in modules, that readers need.
const Margin = 4

// Sizes are the widths of the PNG files, in pixels.
var Sizes = []int{256, 512, 1024}

// Content is the text in the code of a link. Nothing else about the link goes
// into it, so editing the link never changes a printed code. The mark lets
// scans be counted apart from other visits.
func Content(base *url.URL, slug string) string {
	return base.String() + "/" + strings.ToLower(slug) + "?src=qr"
}

// Code is a square grid of modules.
type Code struct {
	size  int
	black []bool
}

// New encodes text at error correction level M. The encoder chooses the mask
// that is easiest to read.
func New(text string) (*Code, error) {
	b, err := qr.Encode(text, qr.M, qr.Auto)
	if err != nil {
		return nil, err
	}
	n := b.Bounds().Dx()
	c := &Code{size: n, black: make([]bool, n*n)}
	for y := range n {
		for x := range n {
			if r, _, _, _ := b.At(x, y).RGBA(); r == 0 {
				c.black[y*n+x] = true
			}
		}
	}
	return c, nil
}

// Size is the number of modules on each side, without the margin.
func (c *Code) Size() int { return c.size }

// Black reports whether the module at x, y is black.
func (c *Code) Black(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.size && y < c.size && c.black[y*c.size+x]
}

// PNG draws the code on exactly size by size pixels, one of Sizes. Every
// module gets the same whole number of pixels, so edges stay sharp.
func (c *Code) PNG(size int) ([]byte, error) {
	if !slices.Contains(Sizes, size) {
		return nil, fmt.Errorf("unsupported size %d", size)
	}
	scale := size / (c.size + 2*Margin)
	if scale < 1 {
		return nil, errors.New("the address is too long for this size")
	}
	offset := (size - c.size*scale) / 2
	img := image.NewPaletted(image.Rect(0, 0, size, size), color.Palette{color.White, color.Black})
	for y := range c.size {
		for x := range c.size {
			if !c.Black(x, y) {
				continue
			}
			for dy := range scale {
				row := img.Pix[(offset+y*scale+dy)*img.Stride:]
				for dx := range scale {
					row[offset+x*scale+dx] = 1
				}
			}
		}
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// SVG draws the code with one unit per module. It scales to any print size.
func (c *Code) SVG() []byte {
	total := c.size + 2*Margin
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges">`,
		total, total, total*8, total*8)
	b.WriteString(`<rect width="100%" height="100%" fill="#fff"/><path fill="#000" d="`)
	for y := range c.size {
		for x := 0; x < c.size; {
			if !c.Black(x, y) {
				x++
				continue
			}
			start := x
			for x < c.size && c.Black(x, y) {
				x++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", start+Margin, y+Margin, x-start, x-start)
		}
	}
	b.WriteString(`"/></svg>`)
	return b.Bytes()
}
