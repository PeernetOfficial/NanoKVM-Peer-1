/*
File Name:  Peer_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// The three requests, each as a function that returns the answer as any value.
var testRequests = map[string]func(api *apiClient) (any, error){
	"/status":            func(api *apiClient) (any, error) { return api.status() },
	"/status/peers":      func(api *apiClient) (any, error) { return api.peers() },
	"/blockchain/header": func(api *apiClient) (any, error) { return api.blockchain() },
}

func TestAPIClient(t *testing.T) {
	const peerID = "61463c0256792aa1cbe991474bef66921c0f652da997e6dd8cd3f7d8c5257450"
	const peer = `{"peerid":"YUY8AlZ5KqHL6ZFHS+9mkhwPZS2pl+bdjNP32MUldFA=","geoip":"","useragent":"Peernet Cmd/Alpha 12","blockchainheight":3,"blockchainversion":1,`

	tests := []struct {
		name   string
		path   string
		code   int
		body   string
		answer any    // expected answer
		err    string // part of the expected error, empty for none
	}{
		{"connected", "/status", http.StatusOK, `{"status":0,"isconnected":true,"countpeerlist":17,"countnetwork":40}`, peerStatus{Connected: true, Peers: 17}, ""},
		{"not connected", "/status", http.StatusOK, `{"status":0,"isconnected":false,"countpeerlist":1,"countnetwork":40}`, peerStatus{Connected: false, Peers: 1}, ""},
		{"status, error of the API", "/status", http.StatusInternalServerError, `{"status":0,"isconnected":true,"countpeerlist":17,"countnetwork":40}`, peerStatus{}, "/status with 500"},
		{"status, no JSON", "/status", http.StatusOK, `<html>`, peerStatus{}, "/status with invalid JSON"},
		{"status, JSON of another type", "/status", http.StatusOK, `{"isconnected":true,"countpeerlist":"many"}`, peerStatus{}, "invalid JSON"},

		{"peers", "/status/peers", http.StatusOK, `[` + peer + `"isroot":true},` + peer + `"isroot":false},` + peer + `"isroot":true}]`, []peerInfo{{Root: true}, {Root: false}, {Root: true}}, ""},
		{"no peers", "/status/peers", http.StatusOK, `null`, []peerInfo(nil), ""},
		{"peers, error of the API", "/status/peers", http.StatusUnauthorized, `[` + peer + `"isroot":true}]`, []peerInfo(nil), "/status/peers with 401"},
		{"peers, JSON of another type", "/status/peers", http.StatusOK, `[` + peer + `"isroot":true},{"isroot":"yes"}]`, []peerInfo(nil), "/status/peers with invalid JSON"},

		{"blockchain", "/blockchain/header", http.StatusOK, `{"peerid":"` + peerID + `","version":1,"height":42}`, blockchainHeader{PeerID: peerID, Version: 1, Height: 42}, ""},
		{"blockchain, largest numbers", "/blockchain/header", http.StatusOK, `{"peerid":"` + peerID + `","version":18446744073709551615,"height":18446744073709551615}`, blockchainHeader{PeerID: peerID, Version: 1<<64 - 1, Height: 1<<64 - 1}, ""},
		{"blockchain, error of the API", "/blockchain/header", http.StatusNotFound, `{"peerid":"` + peerID + `","version":1,"height":42}`, blockchainHeader{}, "/blockchain/header with 404"},
		{"blockchain, JSON of another type", "/blockchain/header", http.StatusOK, `{"peerid":"` + peerID + `","version":1,"height":-1}`, blockchainHeader{}, "/blockchain/header with invalid JSON"},
	}

	for _, test := range tests {
		var request string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			request = r.Method + " " + r.URL.Path
			w.WriteHeader(test.code)
			w.Write([]byte(test.body))
		}))

		answer, err := testRequests[test.path](&apiClient{http: server.Client(), address: strings.TrimPrefix(server.URL, "http://")})
		server.Close()

		if request != "GET "+test.path {
			t.Errorf("%s: request %q, expected GET %s", test.name, request, test.path)
		}
		if !reflect.DeepEqual(answer, test.answer) {
			t.Errorf("%s: answer %+v, expected %+v", test.name, answer, test.answer)
		}
		if test.err == "" && err != nil {
			t.Errorf("%s: error %v", test.name, err)
		} else if test.err != "" && (err == nil || !strings.Contains(err.Error(), test.err)) {
			t.Errorf("%s: error %v, expected one with %q", test.name, err, test.err)
		}
	}
}

// TestAPIClientKey checks that each request has the API key, if the client has one.
func TestAPIClientKey(t *testing.T) {
	const key = "5e0c1ca2-1d0c-4a6e-9d53-2f0f3c1f0a11"

	var keys []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = r.Header.Values("X-Api-Key")
		w.Write([]byte("null"))
	}))
	defer server.Close()

	for path, request := range testRequests {
		for _, test := range []struct {
			key  string
			keys []string // the keys the API gets
		}{{key, []string{key}}, {"", nil}} {
			keys = []string{"no request"}
			if _, err := request(&apiClient{http: server.Client(), address: strings.TrimPrefix(server.URL, "http://"), key: test.key}); err != nil {
				t.Errorf("%s with the key %q: %v", path, test.key, err)
			}
			if !slices.Equal(keys, test.keys) {
				t.Errorf("%s with the key %q: the API got the keys %q, expected %q", path, test.key, keys, test.keys)
			}
		}
	}
}

func TestReadAPIKey(t *testing.T) {
	const key = "5e0c1ca2-1d0c-4a6e-9d53-2f0f3c1f0a11"
	folder := t.TempDir()

	// A folder without the file, and a folder that does not exist, have no key.
	for _, without := range []string{folder, filepath.Join(folder, "missing")} {
		if read, err := readAPIKey(without); read != "" || err != nil {
			t.Errorf("no file: key %q and error %v, expected neither", read, err)
		}
	}

	for _, content := range []string{key, key + "\n", key + "\r\n", "  " + key + " \n\n"} {
		if err := os.WriteFile(filepath.Join(folder, "api key"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if read, err := readAPIKey(folder); read != key || err != nil {
			t.Errorf("file %q: key %q and error %v, expected the key", content, read, err)
		}
	}

	// An empty file is no key.
	os.WriteFile(filepath.Join(folder, "api key"), []byte("\n"), 0600)
	if read, err := readAPIKey(folder); read != "" || err != nil {
		t.Errorf("empty file: key %q and error %v, expected neither", read, err)
	}

	// A file that cannot be read is an error.
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, "api key"), 0700); err != nil {
		t.Fatal(err)
	}
	if read, err := readAPIKey(other); read != "" || err == nil {
		t.Errorf("file that cannot be read: key %q and error %v, expected an error", read, err)
	}
}

// TestAPIClientNoServer checks the requests to an address nothing listens on.
func TestAPIClientNoServer(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := strings.TrimPrefix(server.URL, "http://")
	server.Close()

	api := &apiClient{http: &http.Client{Timeout: 2 * time.Second}, address: address}

	for path, request := range testRequests {
		if answer, err := request(api); err == nil || !reflect.ValueOf(answer).IsZero() {
			t.Errorf("%s: answer %+v and error %v, expected an error", path, answer, err)
		}
	}
}
