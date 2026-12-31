/*
File Name:  Web_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"crypto/tls"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// testWeb is a web server over a data folder of its own, and a client for it.
type testWeb struct {
	t      *testing.T
	folder string
	web    *webServer
	server *httptest.Server
	client *http.Client // Follows no redirect and keeps no cookie.
	output bytes.Buffer // What the web server printed.
}

// newTestWeb starts a web server. The password is stored in its data folder, if it is not empty.
func newTestWeb(t *testing.T, password string) *testWeb {
	test := &testWeb{t: t, folder: t.TempDir()}
	if password != "" {
		test.storePassword(password, "salt")
	}

	test.web = newWebServer(test.folder, "127.0.0.1:0", "", &test.output)
	test.server = httptest.NewTLSServer(test.web.handler())
	t.Cleanup(test.server.Close)

	test.client = test.server.Client()
	test.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return test
}

// storePassword stores a password with 1 iteration, as the tests check many passwords.
func (test *testWeb) storePassword(password, salt string) {
	test.t.Helper()
	stored, err := hashPassword(password, []byte(salt), 1)
	if err != nil {
		test.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(test.folder, "password"), []byte(stored+"\n"), 0600); err != nil {
		test.t.Fatal(err)
	}
}

// request sends a request and returns the answer and its body. form is sent as the form of a POST request. header are pairs of
// a name and a value.
func (test *testWeb) request(method, path string, cookie *http.Cookie, form url.Values, header ...string) (*http.Response, string) {
	test.t.Helper()

	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}

	request, err := http.NewRequest(method, test.server.URL+path, body)
	if err != nil {
		test.t.Fatal(err)
	}
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	for n := 0; n+1 < len(header); n += 2 {
		request.Header.Set(header[n], header[n+1])
	}

	response, err := test.client.Do(request)
	if err != nil {
		test.t.Fatal(err)
	}
	defer response.Body.Close()

	data, err := io.ReadAll(response.Body)
	if err != nil {
		test.t.Fatal(err)
	}
	return response, string(data)
}

// sessionCookieOf returns the session cookie an answer sets, nil if it sets none.
func sessionCookieOf(response *http.Response) *http.Cookie {
	for _, cookie := range response.Cookies() {
		if cookie.Name == "session" {
			return cookie
		}
	}
	return nil
}

// login logs in with a password and returns the answer, its body and the session cookie it sets.
func (test *testWeb) login(password string) (*http.Response, string, *http.Cookie) {
	test.t.Helper()
	response, body := test.request("POST", "/login", nil, url.Values{"password": {password}})
	return response, body, sessionCookieOf(response)
}

// The two pages are told apart by their forms.
func isLoginPage(body string) bool {
	return strings.Contains(body, `name="password"`) && strings.Contains(body, `action="/login"`) && !strings.Contains(body, "/logout")
}

func isMainPage(body string) bool {
	return strings.Contains(body, `action="/logout"`) && !strings.Contains(body, `name="password"`)
}

// expectPage checks that the page a cookie gets is the main page (loggedIn) or the login page.
func (test *testWeb) expectPage(step string, cookie *http.Cookie, loggedIn bool) {
	test.t.Helper()
	response, body := test.request("GET", "/", cookie, nil)

	if response.StatusCode != http.StatusOK || isMainPage(body) != loggedIn || isLoginPage(body) == loggedIn {
		test.t.Errorf("%s: status %d, main page %v, login page %v; expected logged in %v", step, response.StatusCode, isMainPage(body), isLoginPage(body), loggedIn)
	}
}

func TestWebLogin(t *testing.T) {
	test := newTestWeb(t, "secret")
	test.expectPage("no cookie", nil, false)

	// A wrong password gives the login page with a message, and no cookie.
	for _, wrong := range []string{"Secret", "secret ", "", "secre", strings.Repeat("s", 5000)} {
		response, body, cookie := test.login(wrong)
		if response.StatusCode != http.StatusUnauthorized || !isLoginPage(body) || !strings.Contains(body, "The password is wrong.") || cookie != nil {
			t.Errorf("wrong password of %d characters: status %d, login page %v, cookie %v", len(wrong), response.StatusCode, isLoginPage(body), cookie)
		}
	}

	// A form of more than 4096 bytes is not read, whatever it holds.
	response, _ := test.request("POST", "/login", nil, url.Values{"password": {"secret"}, "more": {strings.Repeat("m", 5000)}})
	if response.StatusCode != http.StatusUnauthorized || sessionCookieOf(response) != nil {
		t.Errorf("form of more than 4096 bytes: status %d, cookie %v", response.StatusCode, sessionCookieOf(response))
	}
	if len(test.web.sessions) != 0 {
		t.Errorf("%d logins after wrong passwords", len(test.web.sessions))
	}

	// The password gives a cookie and leads to the main page.
	response, _, cookie := test.login("secret")
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/" || cookie == nil {
		t.Fatalf("login: status %d, location %q, cookie %v", response.StatusCode, response.Header.Get("Location"), cookie)
	}

	// The cookie has a random value of 32 bytes, is for HTTPS and the same site only, is not readable by scripts and lasts 24 hours.
	if value, err := hex.DecodeString(cookie.Value); err != nil || len(value) != 32 {
		t.Errorf("cookie value %q, expected 32 bytes as hex", cookie.Value)
	}
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 24*60*60 || cookie.Path != "/" {
		t.Errorf("cookie %v", cookie)
	}

	test.expectPage("logged in", cookie, true)

	// Another login has another cookie, and both are valid.
	_, _, second := test.login("secret")
	if second == nil || second.Value == cookie.Value {
		t.Fatalf("second login: cookie %v", second)
	}
	test.expectPage("first login beside the second", cookie, true)
	test.expectPage("second login", second, true)

	// Cookies that no login gave are not valid.
	for _, value := range []string{"", "0", strings.Repeat("0", 64), cookie.Value[:63], cookie.Value + "0", strings.ToUpper(cookie.Value)} {
		if value == cookie.Value {
			continue // a value without letters is the same in upper case
		}
		test.expectPage("cookie "+value, &http.Cookie{Name: "session", Value: value}, false)
	}
	test.expectPage("the value under another name", &http.Cookie{Name: "login", Value: cookie.Value}, false)

	// A logout ends the one login and clears the cookie.
	response, _ = test.request("POST", "/logout", cookie, nil)
	cleared := sessionCookieOf(response)
	if response.StatusCode != http.StatusSeeOther || response.Header.Get("Location") != "/" || cleared == nil || cleared.Value != "" || cleared.MaxAge >= 0 {
		t.Errorf("logout: status %d, location %q, cookie %v", response.StatusCode, response.Header.Get("Location"), cleared)
	}
	test.expectPage("after the logout", cookie, false)
	test.expectPage("second login after the logout of the first", second, true)

	// A logout without a login changes nothing.
	if response, _ := test.request("POST", "/logout", nil, nil); response.StatusCode != http.StatusSeeOther {
		t.Errorf("logout without login: status %d", response.StatusCode)
	}
	test.expectPage("second login after a logout without login", second, true)

	if output := test.output.String(); output != "" {
		t.Errorf("output %q, expected none", output)
	}
}

// TestWebSessionTime checks that a login lasts 24 hours, and that logins that are over are removed with the next login.
func TestWebSessionTime(t *testing.T) {
	test := newTestWeb(t, "secret")
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	test.web.now = func() time.Time { return now }

	_, _, first := test.login("secret")
	now = now.Add(time.Hour)
	_, _, second := test.login("secret")
	if first == nil || second == nil {
		t.Fatal("no cookie")
	}

	now = now.Add(23*time.Hour - time.Second)
	test.expectPage("first login a second before 24 hours", first, true)

	now = now.Add(time.Second)
	test.expectPage("first login after 24 hours", first, false)
	test.expectPage("second login after 23 hours", second, true)

	if len(test.web.sessions) != 2 {
		t.Errorf("%d logins kept, expected 2", len(test.web.sessions))
	}

	// The next login removes the one that is over.
	_, _, third := test.login("secret")
	if _, kept := test.web.sessions[first.Value]; kept || len(test.web.sessions) != 2 {
		t.Errorf("%d logins kept and the first one kept %v, expected the second and the third", len(test.web.sessions), kept)
	}
	test.expectPage("second login after the third", second, true)
	test.expectPage("third login", third, true)

	now = now.Add(time.Hour)
	test.expectPage("second login after 24 hours", second, false)
	test.expectPage("third login after 1 hour", third, true)
}

// TestWebPasswordChange checks that a change of the password ends the logins.
func TestWebPasswordChange(t *testing.T) {
	test := newTestWeb(t, "secret")
	_, _, cookie := test.login("secret")
	test.expectPage("logged in", cookie, true)

	test.storePassword("another", "salt")
	test.expectPage("after the change", cookie, false)

	if response, _, cookie := test.login("secret"); response.StatusCode != http.StatusUnauthorized || cookie != nil {
		t.Errorf("old password: status %d, cookie %v", response.StatusCode, cookie)
	}

	_, _, cookie = test.login("another")
	test.expectPage("logged in with the new password", cookie, true)

	// The same password set again ends the logins as well.
	test.storePassword("another", "another salt")
	test.expectPage("after the password was set again", cookie, false)

	// A login does not come back when the stored line is the one it was made with.
	test.storePassword("another", "salt")
	test.expectPage("the stored line of the login again", cookie, true)

	// Without a stored password no login is valid.
	os.Remove(filepath.Join(test.folder, "password"))
	test.expectNoLogin("password removed", cookie, http.StatusOK, "No password is set.")
}

// expectNoLogin checks that the page has a message and no form, that a cookie does not get the main page and that no password
// logs in.
func (test *testWeb) expectNoLogin(step string, cookie *http.Cookie, status int, message string) {
	test.t.Helper()
	logins := len(test.web.sessions)

	response, body := test.request("GET", "/", cookie, nil)
	if response.StatusCode != status || !strings.Contains(body, message) || strings.Contains(body, "<form") || strings.Contains(body, "<input") {
		test.t.Errorf("%s: status %d and page %q, expected status %d, the message %q and no form", step, response.StatusCode, body, status, message)
	}

	for _, password := range []string{"", "secret", "pbkdf2-sha256"} {
		response, body, cookie := test.login(password)
		if response.StatusCode < 400 || cookie != nil || !strings.Contains(body, message) || strings.Contains(body, "<form") {
			test.t.Errorf("%s, login with %q: status %d, cookie %v, page %q", step, password, response.StatusCode, cookie, body)
		}
	}

	if len(test.web.sessions) != logins {
		test.t.Errorf("%s: %d logins, %d before", step, len(test.web.sessions), logins)
	}
}

// TestWebNoPassword checks that nobody can log in when no password is set or the stored one cannot be used.
func TestWebNoPassword(t *testing.T) {
	// No password is set. The password is not checked at all.
	test := newTestWeb(t, "")
	checks := 0
	test.web.check = func(stored, password string) bool { checks++; return true }

	test.expectNoLogin("no password file", nil, http.StatusOK, "No password is set.")
	test.expectNoLogin("no password file, made-up cookie", &http.Cookie{Name: "session", Value: strings.Repeat("0", 64)}, http.StatusOK, "No password is set.")
	test.expectNoLogin("no password file, empty cookie", &http.Cookie{Name: "session", Value: ""}, http.StatusOK, "No password is set.")

	// An empty file is no password.
	for _, content := range []string{"", "\n", " \r\n"} {
		os.WriteFile(filepath.Join(test.folder, "password"), []byte(content), 0600)
		test.expectNoLogin("password file "+strings.TrimSpace(content), nil, http.StatusOK, "No password is set.")
	}

	if checks != 0 || test.output.Len() != 0 {
		t.Errorf("%d checks of a password and output %q, expected neither", checks, test.output.String())
	}

	// A file that is no stored line of the program: the page has the form, and no password logs in.
	test = newTestWeb(t, "")
	for _, content := range []string{"secret", "pbkdf2-sha256:1:73616c74:", "pbkdf2-sha256:1:73616c74:00", "plain:secret"} {
		os.WriteFile(filepath.Join(test.folder, "password"), []byte(content+"\n"), 0600)
		for _, password := range []string{"", "secret", content} {
			if response, _, cookie := test.login(password); response.StatusCode != http.StatusUnauthorized || cookie != nil {
				t.Errorf("stored %q, password %q: status %d, cookie %v", content, password, response.StatusCode, cookie)
			}
		}
	}

	// The stored password cannot be read: the reason is in the output of the program and not on the page.
	test = newTestWeb(t, "")
	if err := os.Mkdir(filepath.Join(test.folder, "password"), 0700); err != nil {
		t.Fatal(err)
	}

	test.expectNoLogin("password that cannot be read", nil, http.StatusInternalServerError, "The stored password cannot be read.")

	if output := test.output.String(); !strings.HasPrefix(output, "The stored password cannot be read: ") || !strings.Contains(output, test.folder) {
		t.Errorf("output %q, expected the reason", output)
	}
	if _, body := test.request("GET", "/", nil, nil); strings.Contains(body, test.folder) || strings.Contains(body, filepath.Base(test.folder)) {
		t.Errorf("the page %q has the folder of the device", body)
	}
}

// TestWebOneCheck checks that one password is checked at a time.
func TestWebOneCheck(t *testing.T) {
	test := newTestWeb(t, "secret")

	var running, most, count atomic.Int32
	test.web.check = func(stored, password string) bool {
		if now := running.Add(1); now > most.Load() {
			most.Store(now)
		}
		time.Sleep(20 * time.Millisecond)
		running.Add(-1)
		count.Add(1)
		return false
	}

	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			response, err := test.client.PostForm(test.server.URL+"/login", url.Values{"password": {"guess"}})
			if err != nil || response.StatusCode != http.StatusUnauthorized {
				t.Errorf("login: answer %v, error %v", response, err)
			}
			if err == nil {
				response.Body.Close()
			}
		})
	}
	wait.Wait()

	if count.Load() != 8 || most.Load() != 1 {
		t.Errorf("%d checks, %d at the same time; expected 8 checks, one at a time", count.Load(), most.Load())
	}
}

// TestWebRequests checks the headers of the answers, the files that are served and the requests that are refused.
func TestWebRequests(t *testing.T) {
	test := newTestWeb(t, "secret")
	_, _, cookie := test.login("secret")
	origin := test.server.URL // https://127.0.0.1:port

	tests := []struct {
		name   string
		method string
		path   string
		cookie *http.Cookie
		header []string
		status int
		body   string // part of the expected body
	}{
		{"login page", "GET", "/", nil, nil, http.StatusOK, "<h1>Peernet</h1>"},
		{"main page", "GET", "/", cookie, nil, http.StatusOK, "Log out"},
		{"style", "GET", "/style.css", nil, nil, http.StatusOK, "font:"},
		{"style, logged in", "GET", "/style.css", cookie, nil, http.StatusOK, "font:"},
		{"script", "GET", "/console.js", nil, nil, http.StatusOK, "new WebSocket("},

		// The files of the pages are not served as they are.
		{"file of the main page", "GET", "/main.html", cookie, nil, http.StatusNotFound, ""},
		{"file of the login page", "GET", "/login.html", cookie, nil, http.StatusNotFound, ""},
		{"folder of the files", "GET", "/web/", cookie, nil, http.StatusNotFound, ""},
		{"source file", "GET", "/Main.go", cookie, nil, http.StatusNotFound, ""},
		{"path outside the files", "GET", "/../Main.go", cookie, nil, http.StatusTemporaryRedirect, "/Main.go"},
		{"path outside the files below the style", "GET", "/style.css/../../Main.go", cookie, nil, http.StatusTemporaryRedirect, "/Main.go"},
		{"another path", "GET", "/status", cookie, nil, http.StatusNotFound, ""},
		{"the stored password", "GET", "/password", cookie, nil, http.StatusNotFound, ""},

		{"login by GET", "GET", "/login", nil, nil, http.StatusMethodNotAllowed, ""},
		{"logout by GET", "GET", "/logout", cookie, nil, http.StatusMethodNotAllowed, ""},
		{"main page by POST", "POST", "/", cookie, nil, http.StatusMethodNotAllowed, ""},

		// Requests with the origin of the page itself are served, those of another origin are refused.
		{"own origin", "GET", "/", cookie, []string{"Origin", origin}, http.StatusOK, "Log out"},
		{"another origin", "GET", "/", cookie, []string{"Origin", "https://other.example"}, http.StatusForbidden, "another origin"},
		{"own origin over HTTP", "GET", "/", cookie, []string{"Origin", "http://" + strings.TrimPrefix(origin, "https://")}, http.StatusForbidden, "another origin"},
		{"own host with another port", "GET", "/", cookie, []string{"Origin", origin + "0"}, http.StatusForbidden, "another origin"},
		{"origin null", "GET", "/", cookie, []string{"Origin", "null"}, http.StatusForbidden, "another origin"},
		{"logout with the origin null", "POST", "/logout", cookie, []string{"Origin", "null"}, http.StatusForbidden, "another origin"},
		{"logout from another origin", "POST", "/logout", cookie, []string{"Origin", "https://other.example"}, http.StatusForbidden, "another origin"},
		{"logout from the own origin", "POST", "/logout", nil, []string{"Origin", origin}, http.StatusSeeOther, ""},
	}

	for _, entry := range tests {
		response, body := test.request(entry.method, entry.path, entry.cookie, nil, entry.header...)

		if response.StatusCode != entry.status || !strings.Contains(body, entry.body) {
			t.Errorf("%s: status %d and body %q, expected status %d and %q", entry.name, response.StatusCode, body, entry.status, entry.body)
		}
		if entry.status != http.StatusOK && (strings.Contains(body, "Log out") || strings.Contains(body, "package main")) {
			t.Errorf("%s: body %q", entry.name, body)
		}

		// Every answer has the headers.
		header := response.Header
		if policy := header.Get("Content-Security-Policy"); policy != "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'" {
			t.Errorf("%s: content security policy %q", entry.name, policy)
		}
		if header.Get("X-Content-Type-Options") != "nosniff" || header.Get("Cache-Control") != "no-store" || header.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("%s: headers %v", entry.name, header)
		}
	}

	// The logout from another origin did not end the login.
	test.expectPage("after the refused logout", cookie, true)

	// A login from another origin is refused before the password is checked.
	test.web.check = func(stored, password string) bool { t.Error("the password was checked"); return true }
	response, _ := test.request("POST", "/login", nil, url.Values{"password": {"secret"}}, "Origin", "https://other.example")
	if response.StatusCode != http.StatusForbidden || sessionCookieOf(response) != nil {
		t.Errorf("login from another origin: status %d, cookie %v", response.StatusCode, sessionCookieOf(response))
	}

	// The types of the files.
	for path, contentType := range map[string]string{"/": "text/html; charset=utf-8", "/style.css": "text/css; charset=utf-8", "/console.js": "text/javascript; charset=utf-8"} {
		if response, _ := test.request("GET", path, nil, nil); response.Header.Get("Content-Type") != contentType {
			t.Errorf("%s: content type %q, expected %q", path, response.Header.Get("Content-Type"), contentType)
		}
	}
}

// TestStartWeb checks the server as the program starts it: over HTTPS only, with the certificate of the data folder.
func TestStartWeb(t *testing.T) {
	folder := t.TempDir()

	// An address that is free: the one of a listener that is closed again.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()

	failed := make(chan error, 1)
	if err := startWeb(settings{web: address, data: folder, api: "127.0.0.1:0"}, failed); err != nil {
		t.Fatal(err)
	}

	certificate, err := loadCertificate(folder)
	if err != nil {
		t.Fatal(err)
	}

	// The server answers over TLS with the certificate of the folder.
	var served []byte
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, VerifyConnection: func(state tls.ConnectionState) error {
		served = state.PeerCertificates[0].Raw
		return nil
	}}}}

	response, err := client.Get("https://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()

	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "No password is set.") || !bytes.Equal(served, certificate.Certificate[0]) {
		t.Errorf("status %d, body %q, certificate of the folder %v", response.StatusCode, body, bytes.Equal(served, certificate.Certificate[0]))
	}

	// TLS 1.1 is refused.
	old := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11}}}
	if response, err := old.Get("https://" + address + "/"); err == nil {
		response.Body.Close()
		t.Error("a connection with TLS 1.1 was accepted")
	}

	// A request without TLS gets no page.
	if response, err := http.Get("http://" + address + "/"); err == nil {
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusBadRequest || strings.Contains(string(body), "Peernet") {
			t.Errorf("without TLS: status %d, body %q", response.StatusCode, body)
		}
	}

	// A second server on the address fails at start.
	if err := startWeb(settings{web: address, data: folder}, make(chan error, 1)); err == nil {
		t.Error("a second server on the same address started")
	}

	// A folder with files that are no certificate fails at start, and the address stays free.
	listener, _ = net.Listen("tcp", "127.0.0.1:0")
	free := listener.Addr().String()
	listener.Close()

	broken := t.TempDir()
	os.WriteFile(filepath.Join(broken, "certificate.pem"), []byte("no certificate"), 0644)
	os.WriteFile(filepath.Join(broken, "certificate key.pem"), []byte("no key"), 0600)
	if err := startWeb(settings{web: free, data: broken}, make(chan error, 1)); err == nil {
		t.Error("a server without a certificate started")
	}
	if listener, err := net.Listen("tcp", free); err != nil {
		t.Errorf("the address is taken after the failed start: %v", err)
	} else {
		listener.Close()
	}

	select {
	case err := <-failed:
		t.Errorf("the server ended: %v", err)
	default:
	}
}
