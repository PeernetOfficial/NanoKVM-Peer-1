/*
File Name:  Pages.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The pages of the screen.
*/

package main

import (
	"image"
	"strconv"
)

// pageLogo is the page shown when the program starts.
func pageLogo() *image.RGBA {
	const text, scale = "Peernet", 5

	// The text is put in the middle of the page by what is visible of it: the last column of a character is the space to the
	// next one, and a capital letter takes the lines 2 to 10 of the 13 lines of the font.
	width, height := textWidth(text, scale)-scale, 9*scale

	page := newPage()
	drawText(page, (pageWidth-width)/2, (pageHeight-height)/2-2*scale, scale, colourText, text)
	return page
}

// row is one line of a page: a label and its value.
type row struct {
	label string
	value string
}

// statusRows returns the rows of the status page. err is the error of the request to the client.
func statusRows(status peerStatus, err error) []row {
	if err != nil {
		return []row{{label: "No answer from peer"}}
	}

	connected := "no"
	if status.Connected {
		connected = "yes"
	}

	return []row{{"Connected", connected}, {"Peers", strconv.Itoa(status.Peers)}}
}

// pageStatus is the page with the state of the Peernet client on this device.
func pageStatus(status peerStatus, err error) *image.RGBA {
	const scale, left, top = 2, 8, 6
	const lineHeight = glyphHeight*scale + 6
	const valueColumn = 12 // The values start at this character of the line.

	page := newPage()
	drawText(page, left, top, scale, colourAccent, "Peernet")

	for n, row := range statusRows(status, err) {
		y := top + (n+2)*lineHeight
		drawText(page, left, y, scale, colourText, row.label)
		drawText(page, left+valueColumn*glyphWidth*scale, y, scale, colourText, row.value)
	}

	return page
}
