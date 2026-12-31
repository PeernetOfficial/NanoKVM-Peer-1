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

// openInputs opens the input devices. input gets a value when the user turns or presses the dial or touches the screen.
// failed gets the error of an input device that can no longer be read.
func openInputs() (input <-chan struct{}, failed <-chan error, err error) {
	inputs, failures := make(chan struct{}, 1), make(chan error, len(inputNames))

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
			buffer := make([]byte, 4096)
			for {
				if _, err := file.Read(buffer); err != nil {
					failures <- fmt.Errorf("read the input device '%s': %w", name, err)
					return
				}

				// A value that is not taken yet stands for this input as well.
				select {
				case inputs <- struct{}{}:
				default:
				}
			}
		}()
	}

	return inputs, failures, nil
}
