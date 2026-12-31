/*
File Name:  Screen.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

Drawing of a page and its conversion to the format of the panel. The mini screen of the NanoKVM Pro (Desk) is a panel of
172x320 pixels that is mounted sideways: a page is 320x172 pixels and is turned by 90 degrees when it is converted.
*/

package main

import (
	"image"
	"image/color"
	"image/draw"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Size of a page, which is the screen as the user sees it, and of the panel.
const (
	pageWidth   = 320
	pageHeight  = 172
	panelWidth  = pageHeight
	panelHeight = pageWidth
)

// Size of one character of the font at scale 1.
const (
	glyphWidth  = 7
	glyphHeight = 13
)

var (
	colourBackground = color.RGBA{0, 0, 0, 255}
	colourText       = color.RGBA{255, 255, 255, 255}
	colourDim        = color.RGBA{140, 140, 140, 255}
	colourAccent     = color.RGBA{0, 200, 120, 255}
)

// newPage returns an empty page.
func newPage() *image.RGBA {
	page := image.NewRGBA(image.Rect(0, 0, pageWidth, pageHeight))
	draw.Draw(page, page.Bounds(), image.NewUniform(colourBackground), image.Point{}, draw.Src)
	return page
}

// textWidth returns the width of a text in pixels.
func textWidth(text string, scale int) int {
	return utf8.RuneCountInString(text) * glyphWidth * scale
}

// drawText draws a text with its top left corner at x, y. Each pixel of the font becomes a square of scale x scale pixels.
func drawText(page *image.RGBA, x, y, scale int, colour color.RGBA, text string) {
	mask := image.NewAlpha(image.Rect(0, 0, textWidth(text, 1), glyphHeight))
	drawer := font.Drawer{Dst: mask, Src: image.Opaque, Face: basicfont.Face7x13, Dot: fixed.P(0, basicfont.Face7x13.Ascent)}
	drawer.DrawString(text)

	square := image.NewUniform(colour)
	for maskY := 0; maskY < mask.Rect.Dy(); maskY++ {
		for maskX := 0; maskX < mask.Rect.Dx(); maskX++ {
			if mask.AlphaAt(maskX, maskY).A != 0 {
				target := image.Rect(x+maskX*scale, y+maskY*scale, x+(maskX+1)*scale, y+(maskY+1)*scale)
				draw.Draw(page, target, square, image.Point{}, draw.Src)
			}
		}
	}
}

// toPanel converts a page to the bytes of the framebuffer. The page is turned by 90 degrees counterclockwise: the pixel x, y of
// the page is the pixel y, 319-x of the panel. A pixel has 16 bit (5 bit red, 6 bit green, 5 bit blue), least significant byte
// first. lineLength is the count of bytes of one line of the panel.
func toPanel(page *image.RGBA, lineLength int) []byte {
	data := make([]byte, lineLength*panelHeight)

	for y := 0; y < pageHeight; y++ {
		for x := 0; x < pageWidth; x++ {
			pixel := page.RGBAAt(x, y)
			value := uint16(pixel.R>>3)<<11 | uint16(pixel.G>>2)<<5 | uint16(pixel.B>>3)
			offset := (pageWidth-1-x)*lineLength + y*2
			data[offset], data[offset+1] = byte(value), byte(value>>8)
		}
	}

	return data
}
