package audit

import (
	"bytes"
	"image/png"
)

// ink measures how much of a screenshot is something other than its most
// common colour. A page of text has plenty and a blank cover has none, whatever
// colour the cover is.
func ink(shot []byte) (float64, error) {
	img, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		return 0, err
	}
	b := img.Bounds()
	counts := map[[3]uint8]int{}
	total := 0
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			r, g, bl, _ := img.At(x, y).RGBA()
			counts[[3]uint8{uint8(r >> 12), uint8(g >> 12), uint8(bl >> 12)}]++
			total++
		}
	}
	if total == 0 {
		return 0, nil
	}
	most := 0
	for _, n := range counts {
		most = max(most, n)
	}
	return 1 - float64(most)/float64(total), nil
}
