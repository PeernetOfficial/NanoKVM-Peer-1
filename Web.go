/*
File Name:  Web.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The web page of the device. It is served over HTTPS and asks for the password, and then shows the console of the Peernet
client. A login lasts for sessionTime, or until the program ends or the password is changed.
*/

package main

import (
	"crypto/rand"
	"crypto/tls"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"sync"
	"time"
)

const (
	sessionCookie = "session"
	sessionTime   = 24 * time.Hour // A login lasts for this time.
)

// The files of the web page.
//
//go:embed web
var webFiles embed.FS

var (
	templateLogin = template.Must(template.ParseFS(webFiles, "web/login.html"))
	templateMain  = template.Must(template.ParseFS(webFiles, "web/main.html"))
)

// session is one login.
type session struct {
	expires time.Time
	stored  string // The stored line of the password the login was made with.
}

// webServer serves the web page.
type webServer struct {
	folder string           // The data folder, with the stored password.
	output io.Writer        // What the program prints.
	now    func() time.Time // The current time.

	sessions      map[string]session // The logins by the value of their cookie.
	sessionsMutex sync.Mutex

	check      func(stored, password string) bool // Tells whether a password is the one of the stored line.
	checkMutex sync.Mutex                         // Held while a password is checked, so that one check runs at a time.

	consoleProxy *httputil.ReverseProxy // Passes a request on to the console of the client.
	consoleCheck time.Duration          // An open console is closed within this time after its login ends.
}

// newWebServer returns the server of the web page. folder is the data folder, api the IP:Port of the API of the client and
// apiKey its API key, empty for none.
func newWebServer(folder, api, apiKey string, output io.Writer) *webServer {
	return &webServer{folder: folder, output: output, now: time.Now, sessions: make(map[string]session), check: checkPassword, consoleProxy: newConsoleProxy(api, apiKey, output), consoleCheck: consoleCheckInterval}
}

// startWeb serves the web page on the address of the settings, with the certificate of the data folder. An error of the running
// server goes to failed.
func startWeb(settings settings, failed chan<- error) error {
	certificate, err := loadCertificate(settings.data)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", settings.web)
	if err != nil {
		return err
	}

	server := &http.Server{
		Handler:           newWebServer(settings.data, settings.api, settings.apiKey, os.Stdout).handler(),
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() { failed <- server.ServeTLS(listener, "", "") }()
	return nil
}

// handler returns the handler of all requests.
func (server *webServer) handler() http.Handler {
	files, _ := fs.Sub(webFiles, "web")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", server.pageMain)
	mux.HandleFunc("POST /login", server.login)
	mux.HandleFunc("POST /logout", server.logout)
	mux.HandleFunc("GET /console", server.console)
	mux.Handle("GET /style.css", http.FileServerFS(files))
	mux.Handle("GET /console.js", http.FileServerFS(files))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The page loads its own files and connects to its own server only, is shown in no frame of another page and is not kept
		// by the browser.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")

		// The referrer goes to the own origin only. The policy is not "no-referrer": with it a browser sends the origin "null"
		// with the forms of the page, which is refused below.
		w.Header().Set("Referrer-Policy", "same-origin")

		// A request that a page of another origin has the browser send is refused.
		if origin := r.Header.Get("Origin"); origin != "" && origin != "https://"+r.Host {
			http.Error(w, "The request comes from another origin.", http.StatusForbidden)
			return
		}

		mux.ServeHTTP(w, r)
	})
}

// loggedIn tells whether the request comes with the cookie of a login that is valid.
func (server *webServer) loggedIn(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookie)
	return err == nil && server.sessionValid(cookie.Value)
}

// sessionValid tells whether the value of a cookie is the one of a login that is valid.
func (server *webServer) sessionValid(value string) bool {
	server.sessionsMutex.Lock()
	session, found := server.sessions[value]
	server.sessionsMutex.Unlock()

	if !found || !server.now().Before(session.expires) {
		return false
	}

	// A login ends when the password is changed.
	stored, err := readStoredPassword(server.folder)
	return err == nil && stored == session.stored
}

// pageMain is the page with the console for a user who is logged in, and the login page for anyone else.
func (server *webServer) pageMain(w http.ResponseWriter, r *http.Request) {
	if server.loggedIn(r) {
		templateMain.Execute(w, nil)
		return
	}

	server.pageLogin(w, http.StatusOK, "")
}

// loginPage is what the login page shows.
type loginPage struct {
	Message string // A message above the form.
	NoLogin bool   // No password is set. The page has no form.
}

// pageLogin writes the login page.
func (server *webServer) pageLogin(w http.ResponseWriter, status int, message string) {
	page := loginPage{Message: message}

	if stored, err := readStoredPassword(server.folder); err != nil {
		fmt.Fprintf(server.output, "The stored password cannot be read: %v\n", err)
		status, page = http.StatusInternalServerError, loginPage{Message: "The stored password cannot be read. The output of the program on the device has the reason.", NoLogin: true}
	} else if stored == "" {
		page = loginPage{Message: "No password is set. It is set on the device with the parameter -password of the program.", NoLogin: true}
	}

	w.WriteHeader(status)
	templateLogin.Execute(w, page)
}

// login checks the password of the login form and starts a login.
func (server *webServer) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	password := r.PostFormValue("password")

	stored, err := readStoredPassword(server.folder)
	if err != nil || stored == "" {
		server.pageLogin(w, http.StatusUnauthorized, "")
		return
	}

	server.checkMutex.Lock()
	correct := server.check(stored, password)
	server.checkMutex.Unlock()

	if !correct {
		server.pageLogin(w, http.StatusUnauthorized, "The password is wrong.")
		return
	}

	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	value := hex.EncodeToString(random)

	server.sessionsMutex.Lock()
	for old, session := range server.sessions {
		if !server.now().Before(session.expires) {
			delete(server.sessions, old)
		}
	}
	server.sessions[value] = session{expires: server.now().Add(sessionTime), stored: stored}
	server.sessionsMutex.Unlock()

	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", MaxAge: int(sessionTime / time.Second), Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// logout ends the login of the request.
func (server *webServer) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		server.sessionsMutex.Lock()
		delete(server.sessions, cookie.Value)
		server.sessionsMutex.Unlock()
	}

	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
