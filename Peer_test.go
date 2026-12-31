/*
File Name:  Peer_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchStatus(t *testing.T) {
	tests := []struct {
		name   string
		code   int
		body   string
		status peerStatus
		err    string // part of the expected error, empty for none
	}{
		{"connected", http.StatusOK, `{"status":0,"isconnected":true,"countpeerlist":17,"countnetwork":40}`, peerStatus{Connected: true, Peers: 17}, ""},
		{"not connected", http.StatusOK, `{"status":0,"isconnected":false,"countpeerlist":1,"countnetwork":40}`, peerStatus{Connected: false, Peers: 1}, ""},
		{"error of the API", http.StatusInternalServerError, `{"status":0,"isconnected":true,"countpeerlist":17,"countnetwork":40}`, peerStatus{}, "500"},
		{"no JSON", http.StatusOK, `<html>`, peerStatus{}, "invalid JSON"},
		{"JSON of another type", http.StatusOK, `{"isconnected":true,"countpeerlist":"many"}`, peerStatus{}, "invalid JSON"},
	}

	for _, test := range tests {
		var path string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path = r.Method + " " + r.URL.Path
			w.WriteHeader(test.code)
			w.Write([]byte(test.body))
		}))

		status, err := fetchStatus(server.Client(), strings.TrimPrefix(server.URL, "http://"))
		server.Close()

		if path != "GET /status" {
			t.Errorf("%s: request %q, expected GET /status", test.name, path)
		}
		if status != test.status {
			t.Errorf("%s: status %+v, expected %+v", test.name, status, test.status)
		}
		if test.err == "" && err != nil {
			t.Errorf("%s: error %v", test.name, err)
		} else if test.err != "" && (err == nil || !strings.Contains(err.Error(), test.err)) {
			t.Errorf("%s: error %v, expected one with %q", test.name, err, test.err)
		}
	}
}

// TestFetchStatusNoServer checks the request to an address nothing listens on.
func TestFetchStatusNoServer(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := strings.TrimPrefix(server.URL, "http://")
	server.Close()

	status, err := fetchStatus(&http.Client{Timeout: 2 * time.Second}, address)
	if err == nil || status != (peerStatus{}) {
		t.Errorf("status %+v and error %v, expected an error", status, err)
	}
}
