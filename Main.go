/*
File Name:  Main.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

Peer-1 drives the mini screen of a NanoKVM Pro (Desk): it shows the text "Peernet" at start and then the state of the Peernet
client that runs on the same device, on pages the dial switches between. It also serves the web page of the device.
*/

package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

// settings are the parameters the program runs with.
type settings struct {
	api  string // IP:Port of the API of the Peernet client on this device.
	web  string // IP:Port the web page is served on. Empty for no web page.
	data string // Folder for the stored password and the certificate of the web page, and for the API key of the client.

	apiKey string // API key of the client, read from the data folder at start. Empty for none.
}

func main() {
	var settings settings
	flag.StringVar(&settings.api, "api", "127.0.0.1:112", "IP:Port of the API of the Peernet client on this device")
	flag.StringVar(&settings.web, "web", "", "IP:Port to serve the web page on, for example :8443. Without it no web page is served")
	flag.StringVar(&settings.data, "data", "/opt/peer1", "Folder for the stored password and the certificate of the web page, and for the API key of the client")
	password := flag.Bool("password", false, "Set the password of the web page and exit")
	pngFolder := flag.String("png", "", "Write the pages of the screen as PNG files into this folder and exit")
	flag.Parse()

	var err error
	switch {
	case *pngFolder != "":
		err = writePages(*pngFolder)
	case *password:
		err = setPassword(settings.data, os.Stdin, os.Stdout)
	default:
		if settings.apiKey, err = readAPIKey(settings.data); err == nil {
			err = run(settings)
		}
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// sampleClient is a client that answers with sample values, or with an error.
type sampleClient struct {
	err error
}

func (sample sampleClient) status() (peerStatus, error) {
	return peerStatus{Connected: true, Peers: 17}, sample.err
}

func (sample sampleClient) peers() ([]peerInfo, error) {
	return append(make([]peerInfo, 15), peerInfo{Root: true}, peerInfo{Root: true}), sample.err
}

func (sample sampleClient) blockchain() (blockchainHeader, error) {
	return blockchainHeader{PeerID: "61463c0256792aa1cbe991474bef66921c0f652da997e6dd8cd3f7d8c5257450", Version: 1, Height: 42}, sample.err
}

// writePages writes each page as a PNG file, to look at the pages without the device.
func writePages(folder string) error {
	images := map[string]*image.RGBA{"logo.png": pageLogo()}

	for number := range pages {
		images[fmt.Sprintf("page %d.png", number+1)], _ = drawPage(number, sampleClient{})
		images[fmt.Sprintf("page %d no answer.png", number+1)], _ = drawPage(number, sampleClient{err: errors.New("no answer")})
	}

	for name, page := range images {
		file, err := os.Create(filepath.Join(folder, name))
		if err != nil {
			return err
		}
		if err := errors.Join(png.Encode(file, page), file.Close()); err != nil {
			return err
		}
	}

	return nil
}
