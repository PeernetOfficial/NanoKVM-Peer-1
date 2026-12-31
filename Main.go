/*
File Name:  Main.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

Peer-1 drives the mini screen of a NanoKVM Pro (Desk): it shows the text "Peernet" at start and then the state of the Peernet
client that runs on the same device, on pages the dial switches between.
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

func main() {
	apiAddress := flag.String("api", "127.0.0.1:112", "IP:Port of the API of the Peernet client on this device")
	pngFolder := flag.String("png", "", "Write the pages as PNG files into this folder and exit")
	flag.Parse()

	var err error
	if *pngFolder != "" {
		err = writePages(*pngFolder)
	} else {
		err = run(*apiAddress)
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
