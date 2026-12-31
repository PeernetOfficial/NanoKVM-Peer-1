/*
File Name:  Screen_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"image"
	"image/color"
	"testing"
)

// TestToPanel checks where a pixel of the page lands in the framebuffer and which 16 bit value it gets.
func TestToPanel(t *testing.T) {
	const lineLength = 344 // 172 pixels of 2 bytes, as the framebuffer of the device reports it

	tests := []struct {
		x, y   int        // pixel of the page
		colour color.RGBA // its colour
		offset int        // offset of the pixel in the framebuffer
		low    byte       // expected bytes
		high   byte
	}{
		{0, 0, color.RGBA{255, 0, 0, 255}, 319 * lineLength, 0x00, 0xf8},                // top left of the page is bottom left of the panel; red
		{319, 0, color.RGBA{0, 255, 0, 255}, 0, 0xe0, 0x07},                             // top right is top left of the panel; green
		{0, 171, color.RGBA{0, 0, 255, 255}, 319*lineLength + 171*2, 0x1f, 0x00},        // bottom left is bottom right of the panel; blue
		{319, 171, color.RGBA{255, 255, 255, 255}, 171 * 2, 0xff, 0xff},                 // bottom right is top right of the panel; white
		{100, 50, color.RGBA{0x12, 0x34, 0x56, 255}, 219*lineLength + 50*2, 0xaa, 0x11}, // 0x12>>3 = 2, 0x34>>2 = 13, 0x56>>3 = 10: 2<<11 | 13<<5 | 10 = 0x11aa
	}

	page := newPage()
	for _, test := range tests {
		page.SetRGBA(test.x, test.y, test.colour)
	}

	data := toPanel(page, lineLength)

	if len(data) != lineLength*320 {
		t.Fatalf("framebuffer has %d bytes, expected %d", len(data), lineLength*320)
	}

	set := map[int]bool{}
	for _, test := range tests {
		if data[test.offset] != test.low || data[test.offset+1] != test.high {
			t.Errorf("pixel %d, %d: bytes %02x %02x at offset %d, expected %02x %02x", test.x, test.y, data[test.offset], data[test.offset+1], test.offset, test.low, test.high)
		}
		set[test.offset], set[test.offset+1] = true, true
	}

	// Every other byte is the background.
	for offset, value := range data {
		if !set[offset] && value != 0 {
			t.Fatalf("byte %02x at offset %d, expected the background", value, offset)
		}
	}
}

// TestToPanelLineLength checks a framebuffer whose lines are longer than the pixels of the panel.
func TestToPanelLineLength(t *testing.T) {
	const lineLength = 352

	page := newPage()
	page.SetRGBA(318, 3, color.RGBA{255, 255, 255, 255})

	data := toPanel(page, lineLength)

	if len(data) != lineLength*320 {
		t.Fatalf("framebuffer has %d bytes, expected %d", len(data), lineLength*320)
	}
	if offset := 1*lineLength + 3*2; data[offset] != 0xff || data[offset+1] != 0xff {
		t.Errorf("bytes %02x %02x at offset %d, expected ff ff", data[offset], data[offset+1], offset)
	}
}

// pixelsSet returns the rectangle around all pixels of the page that are not the background, and their count.
func pixelsSet(page *image.RGBA) (bounds image.Rectangle, count int) {
	for y := 0; y < pageHeight; y++ {
		for x := 0; x < pageWidth; x++ {
			if page.RGBAAt(x, y) != colourBackground {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
				count++
			}
		}
	}
	return bounds, count
}

// TestDrawText checks the place, the scale and the colour of a drawn text.
func TestDrawText(t *testing.T) {
	// The letter H of the font has two vertical lines of 9 pixels and a horizontal line of 4 pixels between them: 22 pixels.
	// In its cell of 7x13 pixels it takes the columns 0 to 5 and the lines 2 to 10. Column 6 is the space to the next character.
	tests := []struct {
		scale  int
		bounds image.Rectangle
		count  int
	}{
		{1, image.Rect(40, 30+2, 40+6, 30+11), 22},
		{2, image.Rect(40, 30+4, 40+12, 30+22), 22 * 4},
		{3, image.Rect(40, 30+6, 40+18, 30+33), 22 * 9},
	}

	for _, test := range tests {
		page := newPage()
		drawText(page, 40, 30, test.scale, colourAccent, "H")

		bounds, count := pixelsSet(page)
		if bounds != test.bounds || count != test.count {
			t.Errorf("scale %d: %d pixels in %v, expected %d pixels in %v", test.scale, count, bounds, test.count, test.bounds)
		}
		if got := page.RGBAAt(test.bounds.Min.X, test.bounds.Min.Y); got != colourAccent {
			t.Errorf("scale %d: colour %v, expected %v", test.scale, got, colourAccent)
		}
	}

	// The second character starts one cell to the right.
	page := newPage()
	drawText(page, 40, 30, 2, colourText, " H")
	if bounds, _ := pixelsSet(page); bounds != image.Rect(40+14, 30+4, 40+14+12, 30+22) {
		t.Errorf("second character in %v, expected %v", bounds, image.Rect(40+14, 30+4, 40+14+12, 30+22))
	}

	// A text that reaches over the edge of the page is cut off there.
	page = newPage()
	drawText(page, pageWidth-8, pageHeight-10, 2, colourText, "HH")
	if bounds, count := pixelsSet(page); count == 0 || !bounds.In(page.Bounds()) {
		t.Errorf("text at the edge: %d pixels in %v", count, bounds)
	}
}

func TestTextWidth(t *testing.T) {
	if width := textWidth("Peernet", 5); width != 245 {
		t.Errorf("width %d, expected 245", width)
	}
	if width := textWidth("", 2); width != 0 {
		t.Errorf("width %d of the empty text, expected 0", width)
	}
}
