/*
File Name:  Pages_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"errors"
	"image"
	"image/color"
	"slices"
	"testing"
)

// testClient is a client that answers with the values it holds, or with an error.
type testClient struct {
	answerStatus     peerStatus
	answerPeers      []peerInfo
	answerBlockchain blockchainHeader
	err              error                // The error of each request, nil for the answers.
	requested        func(request string) // Called with the name of each request, if set.
}

func (client *testClient) request(name string) {
	if client.requested != nil {
		client.requested(name)
	}
}

func (client *testClient) status() (peerStatus, error) {
	client.request("status")
	if client.err != nil {
		return peerStatus{}, client.err
	}
	return client.answerStatus, nil
}

func (client *testClient) peers() ([]peerInfo, error) {
	client.request("peers")
	if client.err != nil {
		return nil, client.err
	}
	return client.answerPeers, nil
}

func (client *testClient) blockchain() (blockchainHeader, error) {
	client.request("blockchain")
	if client.err != nil {
		return blockchainHeader{}, client.err
	}
	return client.answerBlockchain, nil
}

const testPeerID = "61463c0256792aa1cbe991474bef66921c0f652da997e6dd8cd3f7d8c5257450"

// newTestClient returns a client with an answer to each request.
func newTestClient() *testClient {
	return &testClient{
		answerStatus:     peerStatus{Connected: true, Peers: 17},
		answerPeers:      []peerInfo{{Root: false}, {Root: true}, {Root: false}, {Root: false}, {Root: true}},
		answerBlockchain: blockchainHeader{PeerID: testPeerID, Version: 1, Height: 42},
	}
}

func TestRows(t *testing.T) {
	errTest := errors.New("connection refused")

	tests := []struct {
		name   string
		rows   func(client client) ([]row, error)
		client testClient
		result []row
	}{
		{"connected", rowsStatus, testClient{answerStatus: peerStatus{Connected: true, Peers: 17}}, []row{{"Connected", "yes"}, {"Peers", "17"}}},
		{"not connected", rowsStatus, testClient{answerStatus: peerStatus{Connected: false, Peers: 1}}, []row{{"Connected", "no"}, {"Peers", "1"}}},
		{"no peers", rowsStatus, testClient{}, []row{{"Connected", "no"}, {"Peers", "0"}}},
		{"status, no answer", rowsStatus, testClient{answerStatus: peerStatus{Connected: true, Peers: 17}, err: errTest}, nil},

		{"root and other peers", rowsPeers, testClient{answerPeers: []peerInfo{{Root: false}, {Root: true}, {Root: false}, {Root: false}, {Root: true}}}, []row{{"Root peers", "2"}, {"Other peers", "3"}}},
		{"root peers only", rowsPeers, testClient{answerPeers: []peerInfo{{Root: true}, {Root: true}}}, []row{{"Root peers", "2"}, {"Other peers", "0"}}},
		{"other peers only", rowsPeers, testClient{answerPeers: []peerInfo{{Root: false}}}, []row{{"Root peers", "0"}, {"Other peers", "1"}}},
		{"empty peer list", rowsPeers, testClient{}, []row{{"Root peers", "0"}, {"Other peers", "0"}}},
		{"peers, no answer", rowsPeers, testClient{answerPeers: []peerInfo{{Root: true}}, err: errTest}, nil},

		{"blockchain", rowsBlockchain, testClient{answerBlockchain: blockchainHeader{PeerID: testPeerID, Version: 1, Height: 42}}, []row{{"ID 61463c02..c5257450", ""}, {"Blockchain", ""}, {"Version", "1"}, {"Height", "42"}}},
		{"blockchain, largest numbers", rowsBlockchain, testClient{answerBlockchain: blockchainHeader{PeerID: testPeerID, Version: 1<<64 - 1, Height: 1<<64 - 2}}, []row{{"ID 61463c02..c5257450", ""}, {"Blockchain", ""}, {"Version", "18446744073709551615"}, {"Height", "18446744073709551614"}}},
		{"blockchain, no answer", rowsBlockchain, testClient{answerBlockchain: blockchainHeader{PeerID: testPeerID}, err: errTest}, nil},
	}

	for _, test := range tests {
		rows, err := test.rows(&test.client)

		if !slices.Equal(rows, test.result) {
			t.Errorf("%s: rows %q, expected %q", test.name, rows, test.result)
		}
		if err != test.client.err {
			t.Errorf("%s: error %v, expected %v", test.name, err, test.client.err)
		}
	}
}

func TestTextShortID(t *testing.T) {
	tests := []struct{ peerID, short string }{
		{testPeerID, "61463c02..c5257450"},
		{"0123456789abcdef012", "01234567..bcdef012"}, // 19 characters, one more than the short form has
		{"0123456789abcdef01", "0123456789abcdef01"},  // 18 characters
		{"abc", "abc"},
		{"", ""},
	}

	for _, test := range tests {
		if short := textShortID(test.peerID); short != test.short {
			t.Errorf("Peer ID %q: short form %q, expected %q", test.peerID, short, test.short)
		}
	}
}

// pixelsSetIn returns the rectangle around all pixels in a part of the page that are not the background, and their count.
func pixelsSetIn(page *image.RGBA, part image.Rectangle) (bounds image.Rectangle, count int) {
	for y := part.Min.Y; y < part.Max.Y; y++ {
		for x := part.Min.X; x < part.Max.X; x++ {
			if page.RGBAAt(x, y) != colourBackground {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
				count++
			}
		}
	}
	return bounds, count
}

// samePart tells whether two pages are the same in a part of the page.
func samePart(a, b *image.RGBA, part image.Rectangle) bool {
	for y := part.Min.Y; y < part.Max.Y; y++ {
		for x := part.Min.X; x < part.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

// coloursIn returns the colours of the pixels in a part of the page, the background left out.
func coloursIn(page *image.RGBA, part image.Rectangle) (colours []color.RGBA) {
	for y := part.Min.Y; y < part.Max.Y; y++ {
		for x := part.Min.X; x < part.Max.X; x++ {
			if colour := page.RGBAAt(x, y); colour != colourBackground && !slices.Contains(colours, colour) {
				colours = append(colours, colour)
			}
		}
	}
	return colours
}

// TestDrawPage checks the pages the dial switches between: what each requests, that it fits on the screen with a margin, where
// the title, the position and the rows are, and that the pages differ from each other.
func TestDrawPage(t *testing.T) {
	margin := image.Rect(4, 4, pageWidth-4, pageHeight-4)
	requests := []string{"status", "peers", "blockchain"}

	if len(pages) != len(requests) {
		t.Fatalf("%d pages, expected %d", len(pages), len(requests))
	}

	var drawn, answered []*image.RGBA

	for number, request := range requests {
		// With an answer of the client.
		var requested []string
		client := newTestClient()
		client.requested = func(request string) { requested = append(requested, request) }

		page, err := drawPage(number, client)
		drawn, answered = append(drawn, page), append(answered, page)

		if err != nil || !slices.Equal(requested, []string{request}) {
			t.Errorf("page %d: error %v and requests %q, expected the request %q", number+1, err, requested, request)
		}
		if bounds, count := pixelsSet(page); count == 0 || !bounds.In(margin) {
			t.Errorf("page %d: %d pixels in %v, expected inside %v", number+1, count, bounds, margin)
		}

		// The title is at the top left, the position at the top right, the rows below.
		if colours := coloursIn(page, image.Rect(0, 0, pageWidth/2, 34)); !slices.Equal(colours, []color.RGBA{colourAccent}) {
			t.Errorf("page %d: colours %v at the top left, expected the title", number+1, colours)
		}
		if colours := coloursIn(page, image.Rect(pageWidth-60, 0, pageWidth, 34)); !slices.Equal(colours, []color.RGBA{colourDim}) {
			t.Errorf("page %d: colours %v at the top right, expected the position", number+1, colours)
		}
		if colours := coloursIn(page, image.Rect(0, 34, pageWidth, pageHeight)); !slices.Equal(colours, []color.RGBA{colourText}) {
			t.Errorf("page %d: colours %v below the title, expected the rows", number+1, colours)
		}

		// Without an answer: the same title and position, and one line that says so.
		client.err = errors.New("connection refused")
		failed, err := drawPage(number, client)
		drawn = append(drawn, failed)

		if err != client.err {
			t.Errorf("page %d without answer: error %v, expected %v", number+1, err, client.err)
		}
		if !samePart(failed, page, image.Rect(0, 0, pageWidth, 34)) {
			t.Errorf("page %d without answer: title or position differ from the page with an answer", number+1)
		}
		if bounds, count := pixelsSetIn(failed, image.Rect(0, 34, pageWidth, pageHeight)); count == 0 || bounds.Max.Y > 34+40 || !bounds.In(margin) {
			t.Errorf("page %d without answer: %d pixels in %v below the title, expected one line", number+1, count, bounds)
		}
	}

	// A page with the longest rows fits as well.
	client := newTestClient()
	client.answerStatus.Peers = 999999999
	client.answerPeers = make([]peerInfo, 100000)
	client.answerBlockchain.Version, client.answerBlockchain.Height = 999999999, 999999999
	for number := range pages {
		page, _ := drawPage(number, client)
		drawn = append(drawn, page)
		if bounds, _ := pixelsSet(page); !bounds.In(margin) {
			t.Errorf("page %d with long values: pixels in %v, expected inside %v", number+1, bounds, margin)
		}
	}

	for a := range drawn {
		for b := a + 1; b < len(drawn); b++ {
			if slices.Equal(drawn[a].Pix, drawn[b].Pix) {
				t.Errorf("the drawn pages %d and %d are the same", a, b)
			}
		}
	}

	// Each page has its own title and its own position.
	for a := range answered {
		for b := a + 1; b < len(answered); b++ {
			if samePart(answered[a], answered[b], image.Rect(0, 0, pageWidth/2, 34)) {
				t.Errorf("the pages %d and %d have the same title", a+1, b+1)
			}
			if samePart(answered[a], answered[b], image.Rect(pageWidth-60, 0, pageWidth, 34)) {
				t.Errorf("the pages %d and %d have the same position", a+1, b+1)
			}
		}
	}
}

// TestPageLogo checks that the logo is in the middle of the page.
func TestPageLogo(t *testing.T) {
	bounds, count := pixelsSet(pageLogo())

	if count == 0 {
		t.Fatal("the logo is empty")
	}
	if left, right := bounds.Min.X, pageWidth-bounds.Max.X; left-right > 1 || right-left > 1 {
		t.Errorf("%d pixels free on the left, %d on the right", left, right)
	}
	if top, bottom := bounds.Min.Y, pageHeight-bounds.Max.Y; top-bottom > 1 || bottom-top > 1 {
		t.Errorf("%d pixels free at the top, %d at the bottom", top, bottom)
	}
}
