/*
File Name:  Pages_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"errors"
	"image"
	"slices"
	"testing"
)

func TestStatusRows(t *testing.T) {
	tests := []struct {
		name   string
		status peerStatus
		err    error
		rows   []row
	}{
		{"connected", peerStatus{Connected: true, Peers: 17}, nil, []row{{"Connected", "yes"}, {"Peers", "17"}}},
		{"not connected", peerStatus{Connected: false, Peers: 1}, nil, []row{{"Connected", "no"}, {"Peers", "1"}}},
		{"no peers", peerStatus{}, nil, []row{{"Connected", "no"}, {"Peers", "0"}}},
		{"no answer", peerStatus{Connected: true, Peers: 17}, errors.New("connection refused"), []row{{"No answer from peer", ""}}},
	}

	for _, test := range tests {
		if rows := statusRows(test.status, test.err); !slices.Equal(rows, test.rows) {
			t.Errorf("%s: rows %q, expected %q", test.name, rows, test.rows)
		}
	}
}

// TestPages checks that each page fits on the screen with a margin and that pages with different content differ.
func TestPages(t *testing.T) {
	pages := map[string]*image.RGBA{
		"logo":             pageLogo(),
		"status":           pageStatus(peerStatus{Connected: true, Peers: 17}, nil),
		"status 5 digits":  pageStatus(peerStatus{Connected: true, Peers: 99999}, nil),
		"status no answer": pageStatus(peerStatus{}, errors.New("no answer")),
	}

	margin := image.Rect(4, 4, pageWidth-4, pageHeight-4)
	for name, page := range pages {
		if bounds, count := pixelsSet(page); count == 0 || !bounds.In(margin) {
			t.Errorf("%s: %d pixels in %v, expected inside %v", name, count, bounds, margin)
		}
	}

	for _, pair := range [][2]string{{"logo", "status"}, {"status", "status 5 digits"}, {"status", "status no answer"}} {
		if slices.Equal(pages[pair[0]].Pix, pages[pair[1]].Pix) {
			t.Errorf("the pages %q and %q are the same", pair[0], pair[1])
		}
	}

	// The page without an answer says so in a line under the title, which ends at line 32.
	if bounds, _ := pixelsSet(pages["status no answer"]); bounds.Max.Y <= 32 {
		t.Errorf("status no answer: pixels in %v, expected a line under the title", bounds)
	}

	// The logo is in the middle of the page.
	bounds, _ := pixelsSet(pageLogo())
	if left, right := bounds.Min.X, pageWidth-bounds.Max.X; left-right > 1 || right-left > 1 {
		t.Errorf("logo: %d pixels free on the left, %d on the right", left, right)
	}
	if top, bottom := bounds.Min.Y, pageHeight-bounds.Max.Y; top-bottom > 1 || bottom-top > 1 {
		t.Errorf("logo: %d pixels free at the top, %d at the bottom", top, bottom)
	}
}
