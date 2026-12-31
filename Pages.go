/*
File Name:  Pages.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The pages of the screen: the logo and the pages the dial switches between.
*/

package main

import (
	"fmt"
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

// page is one of the pages the dial switches between.
type page struct {
	title string
	rows  func(client client) ([]row, error) // Requests what the page shows from the client.
}

// The pages in the order the dial switches between them. A page has up to 4 rows of up to 21 characters.
var pages = []page{
	{"Status", rowsStatus},
	{"Peers", rowsPeers},
	{"This peer", rowsBlockchain},
}

// rowsStatus tells whether the client is connected and how many peers its peer list has.
func rowsStatus(client client) ([]row, error) {
	status, err := client.status()
	if err != nil {
		return nil, err
	}

	connected := "no"
	if status.Connected {
		connected = "yes"
	}

	return []row{{"Connected", connected}, {"Peers", strconv.Itoa(status.Peers)}}, nil
}

// rowsPeers counts the root peers and the other peers of the peer list.
func rowsPeers(client client) ([]row, error) {
	peers, err := client.peers()
	if err != nil {
		return nil, err
	}

	root := 0
	for _, peer := range peers {
		if peer.Root {
			root++
		}
	}

	return []row{{"Root peers", strconv.Itoa(root)}, {"Other peers", strconv.Itoa(len(peers) - root)}}, nil
}

// rowsBlockchain shows the Peer ID of the client and the version and height of its blockchain.
func rowsBlockchain(client client) ([]row, error) {
	header, err := client.blockchain()
	if err != nil {
		return nil, err
	}

	return []row{
		{label: "ID " + textShortID(header.PeerID)},
		{label: "Blockchain"},
		{"Version", strconv.FormatUint(header.Version, 10)},
		{"Height", strconv.FormatUint(header.Height, 10)},
	}, nil
}

// textShortID returns the first 8 and the last 8 characters of a Peer ID.
func textShortID(peerID string) string {
	if len(peerID) <= 18 {
		return peerID
	}
	return peerID[:8] + ".." + peerID[len(peerID)-8:]
}

// drawPage requests what the page with the given number shows from the client and draws the page. Without an answer the page
// says so, and the error of the request is returned with it.
func drawPage(number int, client client) (*image.RGBA, error) {
	const scale, left, top = 2, 8, 6
	const lineHeight = glyphHeight*scale + 6
	const valueColumn = 12 // The values start at this character of the line.

	rows, err := pages[number].rows(client)
	if err != nil {
		rows = []row{{label: "No answer from peer"}}
	}

	// The title, and at the right which page of how many it is.
	position := fmt.Sprintf("%d/%d", number+1, len(pages))

	page := newPage()
	drawText(page, left, top, scale, colourAccent, pages[number].title)
	drawText(page, pageWidth-left-textWidth(position, scale), top, scale, colourDim, position)

	for n, row := range rows {
		y := top + lineHeight + 4 + n*lineHeight
		drawText(page, left, y, scale, colourText, row.label)
		drawText(page, left+valueColumn*glyphWidth*scale, y, scale, colourText, row.value)
	}

	return page, err
}
