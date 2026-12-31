/*
File Name:  Console_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// testClientAPI stands in for the API of the client. On a request to upgrade the connection it switches the protocol, greets
// and then answers each line it reads with the same line. It answers any other request with status 400.
type testClientAPI struct {
	server *httptest.Server
	key    string // The API key a request needs. Empty for none.
	mutex  sync.Mutex
	seen   []*http.Request // The requests that arrived.
	closed chan struct{}   // Gets a value when an upgraded connection has ended.
}

func newTestClientAPI(t *testing.T) *testClientAPI {
	api := &testClientAPI{closed: make(chan struct{}, 16)}

	api.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mutex.Lock()
		api.seen = append(api.seen, r)
		api.mutex.Unlock()

		if api.key != "" && r.Header.Get("X-Api-Key") != api.key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		if r.Header.Get("Upgrade") == "" {
			http.Error(w, "no upgrade", http.StatusBadRequest)
			return
		}

		connection, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer connection.Close()

		buffer.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: " + r.Header.Get("Upgrade") + "\r\n\r\nconsole of the test client\n")
		buffer.Flush()

		for {
			line, err := buffer.ReadString('\n')
			if err != nil {
				api.closed <- struct{}{}
				return
			}
			buffer.WriteString("answer to " + line)
			buffer.Flush()
		}
	}))
	t.Cleanup(api.server.Close)

	return api
}

// requests returns the requests that arrived at the API, and forgets them.
func (api *testClientAPI) requests() []*http.Request {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	seen := api.seen
	api.seen = nil
	return seen
}

// newTestConsole starts a web server with the password "secret" in front of a test API, with a short time between the checks of
// the login of an open console.
func newTestConsole(t *testing.T) (*testWeb, *testClientAPI) {
	api := newTestClientAPI(t)

	test := newTestWeb(t, "secret")
	test.web.consoleProxy = newConsoleProxy(api.server.Listener.Addr().String(), "", &test.output)
	test.web.consoleCheck = 10 * time.Millisecond
	return test, api
}

// testConsole is an open connection to the console.
type testConsole struct {
	connection net.Conn
	reader     *bufio.Reader
}

// openConsole requests the console the way a browser opens a websocket. It returns the answer and, if the protocol was switched,
// the open connection. header are pairs of a name and a value.
func (test *testWeb) openConsole(path string, cookie *http.Cookie, header ...string) (*http.Response, *testConsole) {
	test.t.Helper()
	return openConsoleAt(test.t, test.server.Listener.Addr().String(), path, cookie, header...)
}

// openConsoleAt requests the console of the server at a host, see openConsole.
func openConsoleAt(t *testing.T, host, path string, cookie *http.Cookie, header ...string) (*http.Response, *testConsole) {
	t.Helper()

	connection, err := tls.Dial("tcp", host, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })

	request := "GET " + path + " HTTP/1.1\r\nHost: " + host + "\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"
	if cookie != nil {
		request += "Cookie: " + cookie.Name + "=" + cookie.Value + "\r\n"
	}
	for n := 0; n+1 < len(header); n += 2 {
		request += header[n] + ": " + header[n+1] + "\r\n"
	}
	if _, err := io.WriteString(connection, request+"\r\n"); err != nil {
		t.Fatal(err)
	}

	connection.SetReadDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReader(connection)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusSwitchingProtocols {
		response.Body.Close()
		connection.Close()
		return response, nil
	}
	return response, &testConsole{connection: connection, reader: reader}
}

// exchange sends a line and returns the line that comes back, or the error.
func (console *testConsole) exchange(line string) (string, error) {
	console.connection.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(console.connection, line+"\n"); err != nil {
		return "", err
	}
	return console.reader.ReadString('\n')
}

// expectOpen checks that a line passes to the client and its answer back.
func (console *testConsole) expectOpen(t *testing.T, step string) {
	t.Helper()
	if answer, err := console.exchange(step); answer != "answer to "+step+"\n" || err != nil {
		t.Errorf("%s: answer %q and error %v, expected the open console", step, answer, err)
	}
}

// expectClosed checks that the connection ends within 5 seconds, on the side of the browser and on the side of the client.
func (console *testConsole) expectClosed(t *testing.T, step string, api *testClientAPI) {
	t.Helper()

	console.connection.SetReadDeadline(time.Now().Add(5 * time.Second))
	if data, err := io.ReadAll(console.reader); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("%s: the console is still open after 5 seconds, read %q", step, data)
	}

	select {
	case <-api.closed:
	case <-time.After(5 * time.Second):
		t.Errorf("%s: the connection to the client is still open after 5 seconds", step)
	}
}

// TestConsole checks that the console of a user who is logged in is passed on to the client, and what the client gets to see.
func TestConsole(t *testing.T) {
	test, api := newTestConsole(t)
	_, _, cookie := test.login("secret")
	origin := test.server.URL

	response, console := test.openConsole("/console?key=value", cookie, "Origin", origin, "X-Forwarded-For", "192.0.2.1")
	if console == nil {
		t.Fatalf("status %d, expected the open console", response.StatusCode)
	}
	if response.Header.Get("Upgrade") != "websocket" || !strings.EqualFold(response.Header.Get("Connection"), "upgrade") {
		t.Errorf("headers of the answer %v", response.Header)
	}

	// What the client sends first arrives, and lines pass in both directions.
	if greeting, err := console.reader.ReadString('\n'); greeting != "console of the test client\n" || err != nil {
		t.Errorf("greeting %q and error %v", greeting, err)
	}
	console.expectOpen(t, "status")
	console.expectOpen(t, "a second line")

	// The client got one request for its console, to upgrade the connection, without the cookie of the login and without the
	// query of the request.
	seen := api.requests()
	if len(seen) != 1 {
		t.Fatalf("%d requests to the client, expected 1", len(seen))
	}
	request := seen[0]
	if request.Method != "GET" || request.URL.Path != "/console" || request.URL.RawQuery != "" || request.Host != api.server.Listener.Addr().String() {
		t.Errorf("request to the client: %s %s to %s", request.Method, request.URL, request.Host)
	}
	if request.Header.Get("Upgrade") != "websocket" || request.Header.Get("Sec-WebSocket-Key") != "dGhlIHNhbXBsZSBub25jZQ==" || request.Header.Get("Sec-WebSocket-Version") != "13" {
		t.Errorf("headers of the upgrade at the client: %v", request.Header)
	}
	if len(request.Header.Values("Cookie")) != 0 || request.Header.Get("X-Forwarded-For") != "" || strings.Contains(fmt.Sprint(request.Header), cookie.Value) {
		t.Errorf("headers at the client: %v", request.Header)
	}

	// The console stays open over many checks of the login.
	time.Sleep(200 * time.Millisecond)
	console.expectOpen(t, "after 20 checks")

	// A second console of the same login is a connection of its own.
	_, second := test.openConsole("/console", cookie, "Origin", origin)
	if second == nil {
		t.Fatal("no second console")
	}
	second.reader.ReadString('\n')
	second.expectOpen(t, "second console")
	console.expectOpen(t, "first console beside the second")

	// The browser closes one: its connection to the client ends, the other one stays open.
	second.connection.Close()
	select {
	case <-api.closed:
	case <-time.After(5 * time.Second):
		t.Error("the connection to the client is still open 5 seconds after the browser closed the console")
	}
	console.expectOpen(t, "first console after the second was closed")

	if output := test.output.String(); output != "" {
		t.Errorf("output %q, expected none", output)
	}

	// The server as the program creates it checks the login of an open console every 5 seconds.
	if check := newWebServer(test.folder, "127.0.0.1:0", "", io.Discard).consoleCheck; check != 5*time.Second {
		t.Errorf("time between the checks %v, expected 5 seconds", check)
	}
}

// TestConsoleKey checks that a client with an API key gets the key of this program with the console, and never a key that the
// browser sent.
func TestConsoleKey(t *testing.T) {
	const key, other = "5e0c1ca2-1d0c-4a6e-9d53-2f0f3c1f0a11", "00000000-0000-0000-0000-000000000001"

	// What a browser can send as a key: nothing, a header, a header in another case, and the parameter the API takes a key from.
	type attempt struct {
		path   string
		header []string
	}
	attempts := func(key string) []attempt {
		return []attempt{{"/console", nil}, {"/console", []string{"X-Api-Key", key}}, {"/console", []string{"x-api-key", key}}, {"/console?k=" + key, nil}}
	}

	tests := []struct {
		name     string
		key      string    // the key of the program
		attempts []attempt // what the browser sends
		open     bool      // whether the console opens
	}{
		{"the program has the key", key, attempts(other), true},
		{"the program has the key and the browser sends it as well", key, attempts(key), true},
		{"the program has no key", "", attempts(key), false},
		{"the program has another key", other, attempts(key), false},
	}

	for _, entry := range tests {
		test, api := newTestConsole(t)
		api.key = key
		// The proxy as the server of the program creates it.
		test.web.consoleProxy = newWebServer(test.folder, api.server.Listener.Addr().String(), entry.key, &test.output).consoleProxy
		_, _, cookie := test.login("secret")

		for _, attempt := range entry.attempts {
			response, console := test.openConsole(attempt.path, cookie, attempt.header...)

			if entry.open {
				if console == nil {
					t.Fatalf("%s, %v: status %d, expected the open console", entry.name, attempt, response.StatusCode)
				}
				console.reader.ReadString('\n')
				console.expectOpen(t, entry.name)
			} else if console != nil || response.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s, %v: status %d, expected 401", entry.name, attempt, response.StatusCode)
			}

			// The client got the key of the program and nothing of what the browser sent. The browser gets no key.
			var expected []string
			if entry.key != "" {
				expected = []string{entry.key}
			}

			seen := api.requests()
			if len(seen) != 1 {
				t.Fatalf("%s, %v: %d requests to the client, expected 1", entry.name, attempt, len(seen))
			}
			if !slices.Equal(seen[0].Header.Values("X-Api-Key"), expected) || seen[0].URL.RawQuery != "" {
				t.Errorf("%s, %v: the client got the keys %q and the query %q, expected the keys %q", entry.name, attempt, seen[0].Header.Values("X-Api-Key"), seen[0].URL.RawQuery, expected)
			}
			if answer := fmt.Sprint(response.Header); strings.Contains(answer, key) || strings.Contains(answer, other) {
				t.Errorf("%s, %v: the answer to the browser has a key: %s", entry.name, attempt, answer)
			}
		}
	}
}

// TestStartWebConsole checks that the server as the program starts it passes the console on to the API of the settings, with
// their key.
func TestStartWebConsole(t *testing.T) {
	const key = "5e0c1ca2-1d0c-4a6e-9d53-2f0f3c1f0a11"
	api := newTestClientAPI(t)
	api.key = key

	folder := t.TempDir()
	stored, err := hashPassword("secret", []byte("salt"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "password"), []byte(stored+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// An address that is free: the one of a listener that is closed again.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()

	if err := startWeb(settings{web: address, data: folder, api: api.server.Listener.Addr().String(), apiKey: key}, make(chan error, 1)); err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.PostForm("https://"+address+"/login", url.Values{"password": {"secret"}})
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	cookie := sessionCookieOf(response)
	if cookie == nil {
		t.Fatalf("login: status %d and no cookie", response.StatusCode)
	}

	response, console := openConsoleAt(t, address, "/console", cookie)
	if console == nil {
		t.Fatalf("status %d, expected the open console", response.StatusCode)
	}
	console.reader.ReadString('\n')
	console.expectOpen(t, "console of the started server")

	if seen := api.requests(); len(seen) != 1 || !slices.Equal(seen[0].Header.Values("X-Api-Key"), []string{key}) {
		t.Errorf("%d requests to the client, expected 1 with the key", len(seen))
	}
}

// TestConsoleRefused checks who does not get the console. The client gets no request from any of them.
func TestConsoleRefused(t *testing.T) {
	test, api := newTestConsole(t)
	_, _, cookie := test.login("secret")
	_, _, loggedOut := test.login("secret")
	test.request("POST", "/logout", loggedOut, nil)
	origin := test.server.URL

	tests := []struct {
		name   string
		cookie *http.Cookie
		origin string
		status int
	}{
		{"no cookie", nil, origin, http.StatusUnauthorized},
		{"made-up cookie", &http.Cookie{Name: "session", Value: strings.Repeat("0", 64)}, origin, http.StatusUnauthorized},
		{"empty cookie", &http.Cookie{Name: "session", Value: ""}, origin, http.StatusUnauthorized},
		{"cookie of a login that was logged out", loggedOut, origin, http.StatusUnauthorized},
		{"the value under another name", &http.Cookie{Name: "login", Value: cookie.Value}, origin, http.StatusUnauthorized},
		{"page of another origin", cookie, "https://other.example", http.StatusForbidden},
		{"page of the own host over HTTP", cookie, "http://" + strings.TrimPrefix(origin, "https://"), http.StatusForbidden},
	}

	for _, entry := range tests {
		response, console := test.openConsole("/console", entry.cookie, "Origin", entry.origin)
		if console != nil || response.StatusCode != entry.status {
			t.Errorf("%s: status %d, expected %d", entry.name, response.StatusCode, entry.status)
		}
	}

	// Other methods than GET.
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if response, _ := test.request(method, "/console", cookie, nil); response.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s: status %d", method, response.StatusCode)
		}
	}

	if seen := api.requests(); len(seen) != 0 {
		t.Errorf("%d requests to the client, expected none", len(seen))
	}

	// With the login the console opens, also without the header of the origin, which only a browser sends.
	if response, console := test.openConsole("/console", cookie); console == nil {
		t.Errorf("with login: status %d", response.StatusCode)
	}

	// A request for the console that is no upgrade gets the answer of the client.
	if response, body := test.request("GET", "/console", cookie, nil); response.StatusCode != http.StatusBadRequest || body != "no upgrade\n" {
		t.Errorf("no upgrade: status %d and body %q, expected the answer of the client", response.StatusCode, body)
	}
}

// TestConsoleLoginEnds checks that an open console is closed when its login ends, and only then.
func TestConsoleLoginEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(test *testWeb, cookie *http.Cookie, now *time.Time) // ends the login
	}{
		{"logout", func(test *testWeb, cookie *http.Cookie, now *time.Time) { test.request("POST", "/logout", cookie, nil) }},
		{"24 hours", func(test *testWeb, cookie *http.Cookie, now *time.Time) { *now = now.Add(24 * time.Hour) }},
		{"password changed", func(test *testWeb, cookie *http.Cookie, now *time.Time) { test.storePassword("another", "salt") }},
		{"password removed", func(test *testWeb, cookie *http.Cookie, now *time.Time) {
			os.Remove(filepath.Join(test.folder, "password"))
		}},
	}

	for _, entry := range tests {
		test, api := newTestConsole(t)

		var nowMutex sync.Mutex
		now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
		test.web.now = func() time.Time {
			nowMutex.Lock()
			defer nowMutex.Unlock()
			return now
		}

		_, _, cookie := test.login("secret")
		_, _, other := test.login("secret")
		_, console := test.openConsole("/console", cookie)
		_, otherConsole := test.openConsole("/console", other)
		if console == nil || otherConsole == nil {
			t.Fatalf("%s: no console", entry.name)
		}
		console.reader.ReadString('\n')
		otherConsole.reader.ReadString('\n')

		// A second before the 24 hours are over both are open.
		nowMutex.Lock()
		now = now.Add(24*time.Hour - time.Second)
		nowMutex.Unlock()
		time.Sleep(100 * time.Millisecond)
		console.expectOpen(t, entry.name+", before")
		otherConsole.expectOpen(t, entry.name+", other login before")

		if entry.name == "logout" {
			// The logout of one login leaves the console of the other login open.
			entry.end(test, cookie, &now)
			console.expectClosed(t, entry.name, api)
			time.Sleep(100 * time.Millisecond)
			otherConsole.expectOpen(t, entry.name+", other login after")
			continue
		}

		nowMutex.Lock()
		entry.end(test, cookie, &now)
		nowMutex.Unlock()

		console.expectClosed(t, entry.name, api)
		otherConsole.expectClosed(t, entry.name+", other login", api)

		if response, console := test.openConsole("/console", cookie); console != nil || response.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: status %d for a new console", entry.name, response.StatusCode)
		}
	}
}

// TestConsoleNoClient checks the answer and the output when the client does not answer.
func TestConsoleNoClient(t *testing.T) {
	test, api := newTestConsole(t)
	_, _, cookie := test.login("secret")
	api.server.Close()

	response, console := test.openConsole("/console", cookie, "Origin", test.server.URL)
	if console != nil || response.StatusCode != http.StatusBadGateway {
		t.Errorf("status %d, expected 502", response.StatusCode)
	}

	if output := test.output.String(); !strings.HasPrefix(output, "No connection to the console of the client: ") || strings.Count(output, "\n") != 1 {
		t.Errorf("output %q", output)
	}

	// The page itself is served without the client.
	test.expectPage("without the client", cookie, true)
}
