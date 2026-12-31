/*
File Name:  Console.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The console of the Peernet client on the web page. The client offers its console as a websocket of its API. The connection of
a user who is logged in is passed on to it.
*/

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

// An open console is closed within this time after its login ends.
const consoleCheckInterval = 5 * time.Second

// newConsoleProxy returns the proxy that passes a request on to the console of the client. api is the IP:Port of the API of
// the client and key its API key, empty for none.
func newConsoleProxy(api, key string, output io.Writer) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(&url.URL{Scheme: "http", Host: api})
			request.Out.URL.RawQuery = ""

			// The cookie of the login is for this server only.
			request.Out.Header.Del("Cookie")

			// The API key is the one of this program, whatever the browser sent.
			request.Out.Header.Del(apiKeyHeader)
			if key != "" {
				request.Out.Header.Set(apiKeyHeader, key)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			fmt.Fprintf(output, "No connection to the console of the client: %v\n", err)
			http.Error(w, "The Peernet client does not answer.", http.StatusBadGateway)
		},
	}
}

// console passes the connection of a user who is logged in on to the console of the client. The connection is closed when the
// login ends.
func (server *webServer) console(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || !server.sessionValid(cookie.Value) {
		http.Error(w, "The console needs a login.", http.StatusUnauthorized)
		return
	}

	// The proxy closes the connection when the context of the request is cancelled.
	running, cancel := context.WithCancel(r.Context())
	defer cancel()

	go func() {
		ticker := time.NewTicker(server.consoleCheck)
		defer ticker.Stop()

		for {
			select {
			case <-running.Done():
				return
			case <-ticker.C:
				if !server.sessionValid(cookie.Value) {
					cancel()
					return
				}
			}
		}
	}()

	server.consoleProxy.ServeHTTP(w, r.WithContext(running))
}
