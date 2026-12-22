//go:build ignore

// Regenerate from web/ with go run scripts/icons.go. No fonts or network.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

func main() {
	for _, n := range []int{180, 192, 512} {
		img := image.NewRGBA(image.Rect(0, 0, n, n))
		rect := func(x, y, w, h int, c color.RGBA) {
			draw.Draw(img, image.Rect(x*n/64, y*n/64, (x+w)*n/64, (y+h)*n/64), &image.Uniform{c}, image.Point{}, draw.Src)
		}
		paper := color.RGBA{249, 248, 239, 255}
		mint := color.RGBA{147, 225, 203, 255}
		ink := color.RGBA{18, 61, 57, 255}
		rect(0, 0, 64, 64, ink)
		rect(15, 17, 28, 34, mint)
		rect(20, 12, 29, 34, paper)
		rect(25, 20, 18, 3, ink)
		rect(25, 27, 14, 3, ink)
		rect(25, 34, 9, 3, ink)
		file, err := os.Create(fmt.Sprintf("public/healthctl-%d.png", n))
		if err != nil {
			panic(err)
		}
		if err = png.Encode(file, img); err != nil {
			panic(err)
		}
		if err = file.Close(); err != nil {
			panic(err)
		}
	}
}
