//go:build linux

/*
File Name:  Input Linux.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The input devices of the NanoKVM Pro (Desk): the dial, its button and the touchscreen.
*/

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The input devices by the names the kernel registers them with: the dial, its button and the touchscreen.
// The numbers of the event files can change between boots.
var inputNames = []string{"rotary@0", "gpio_keys", "hyn_ts"}

// findInput returns the event file of the input device with the given name.
func findInput(name string) (string, error) {
	files, err := filepath.Glob("/sys/class/input/event*/device/name")
	if err != nil {
		return "", err
	}

	for _, file := range files {
		if data, err := os.ReadFile(file); err == nil && strings.TrimSpace(string(data)) == name {
			return "/dev/input/" + filepath.Base(filepath.Dir(filepath.Dir(file))), nil
		}
	}

	return "", fmt.Errorf("input device '%s' not found", name)
}

// openInputs opens the input devices. inputs gets each input of the user. failed gets the error of an input device that can no
// longer be read.
func openInputs() (inputs <-chan input, failed <-chan error, err error) {
	events, failures := make(chan input, 16), make(chan error, len(inputNames))

	for _, name := range inputNames {
		path, err := findInput(name)
		if err != nil {
			return nil, nil, err
		}

		file, err := os.Open(path)
		if err != nil {
			return nil, nil, fmt.Errorf("open the input device '%s': %w", name, err)
		}

		go func() {
			buffer := make([]byte, 64*inputEventSize)
			for {
				n, err := file.Read(buffer)
				if err != nil {
					failures <- fmt.Errorf("read the input device '%s': %w", name, err)
					return
				}

				for _, event := range decodeInput(buffer[:n]) {
					events <- event
				}
			}
		}()
	}

	return events, failures, nil
}
