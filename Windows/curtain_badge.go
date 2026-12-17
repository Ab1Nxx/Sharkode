package main

import (
	"bytes"
	"image/png"
)

// A black-backed 32-bit DIB for the STATIC control. The wordmark is the
// existing transparent brand image. Keep a screen-sharing glyph below it.
const badgeWidth, badgeHeight = 150, 68

func curtainBadge() ([]uint32, error) {
	logo, err := png.Decode(bytes.NewReader(wordmark))
	if err != nil {
		return nil, err
	}
	pixels := make([]uint32, badgeWidth*badgeHeight)
	bounds := logo.Bounds()
	const height = 29
	for y := 0; y < height; y++ {
		for x := 0; x < badgeWidth; x++ {
			var total, count uint32
			for j := y * bounds.Dy() / height; j < (y+1)*bounds.Dy()/height; j++ {
				for i := x * bounds.Dx() / badgeWidth; i < (x+1)*bounds.Dx()/badgeWidth; i++ {
					_, _, _, alpha := logo.At(i, j).RGBA()
					total += alpha >> 8
					count++
				}
			}
			pixels[y*badgeWidth+x] = total / max(1, count) * 0x010101
		}
	}
	const green = 0x34c759
	// Monitor and outgoing arrow.
	for y := 0; y < 20; y++ {
		for x := 0; x < 26; x++ {
			border := y < 17 && (x < 2 || x >= 24 || y < 2 || y >= 15)
			stand := y >= 18 && x >= 7 && x < 19
			arrow := y >= 4 && y <= 12 && (x == 12 || x == 13 || y <= 8 && (x == 16-y || x == 17-y || x == 8+y || x == 9+y))
			if border || stand || arrow {
				pixels[(y+48)*badgeWidth+x+62] = green
			}
		}
	}
	return pixels, nil
}
