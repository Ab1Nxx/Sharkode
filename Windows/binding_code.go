package main

import (
	"bytes"
	qr "github.com/skip2/go-qrcode"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
)

// Match the Mac code card's finder rings, black dots and quiet zone.
func bindingCode(link string) ([]byte, error) {
	code, err := qr.New(link, qr.High)
	if err != nil {
		return nil, err
	}
	code.DisableBorder = true
	matrix := code.Bitmap()
	const pitch = 12
	n := len(matrix)
	side := (n + 10) * pitch
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	ink, paper := color.RGBA{9, 9, 9, 255}, color.RGBA{255, 255, 255, 255}
	rounded := func(x, y, w, h, r float64, fill color.RGBA) {
		for py := int(math.Floor(y * pitch)); py < int(math.Ceil((y+h)*pitch)); py++ {
			for px := int(math.Floor(x * pitch)); px < int(math.Ceil((x+w)*pitch)); px++ {
				u, v := (float64(px)+0.5)/pitch-x, (float64(py)+0.5)/pitch-y
				dx := math.Max(0, math.Max(r-u, u-w+r))
				dy := math.Max(0, math.Max(r-v, v-h+r))
				if dx*dx+dy*dy <= r*r {
					out.SetRGBA(px+5*pitch, py+5*pitch, fill)
				}
			}
		}
	}
	finder := func(x, y int) bool { return (y < 7 && (x < 7 || x >= n-7)) || (y >= n-7 && x < 7) }
	for y, row := range matrix {
		for x, dark := range row {
			if dark && !finder(x, y) {
				rounded(float64(x), float64(y), 1, 1, .5, ink)
			}
		}
	}
	for _, corner := range [][2]int{{0, 0}, {n - 7, 0}, {0, n - 7}} {
		x, y := float64(corner[0]), float64(corner[1])
		rounded(x, y, 7, 7, 1.55, ink)
		rounded(x+1, y+1, 5, 5, 0.96, paper)
		rounded(x+2, y+2, 3, 3, 1.45, ink)
	}
	center := float64(n) / 2
	rounded(center-4.5, center-4.5, 9, 9, 2, paper)
	logo, err := png.Decode(bytes.NewReader(brandMark))
	if err != nil {
		return nil, err
	}
	size := 8 * pitch
	stamp := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			stamp.Set(x, y, logo.At(x*logo.Bounds().Dx()/size, y*logo.Bounds().Dy()/size))
		}
	}
	draw.Draw(out, stamp.Bounds().Add(image.Pt((side-size)/2, (side-size)/2)), stamp, image.Point{}, draw.Over)
	var buffer bytes.Buffer
	err = png.Encode(&buffer, out)
	return buffer.Bytes(), err
}
