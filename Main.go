/*
File Name:  Main.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

Peer-1 drives the mini screen of a NanoKVM Pro (Desk): it shows the text "Peernet" at start and then the state of the Peernet
client that runs on the same device.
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

// writePages writes each page as a PNG file, to look at the pages without the device.
func writePages(folder string) error {
	pages := map[string]*image.RGBA{
		"logo.png":             pageLogo(),
		"status.png":           pageStatus(peerStatus{Connected: true, Peers: 17}, nil),
		"status no answer.png": pageStatus(peerStatus{}, errors.New("no answer")),
	}

	for name, page := range pages {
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
