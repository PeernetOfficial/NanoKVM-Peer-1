//go:build !linux

/*
File Name:  Device Other.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"errors"
	"fmt"
)

// run serves the web page, if it has an address. The screen needs the device.
func run(settings settings) error {
	if settings.web == "" {
		return errors.New("the screen of the device needs Linux; on other systems the parameter -web serves the web page and -png writes the pages of the screen as PNG files")
	}

	failed := make(chan error, 1)
	if err := startWeb(settings.web, settings.data, failed); err != nil {
		return fmt.Errorf("serve the web page on '%s': %w", settings.web, err)
	}

	return <-failed
}
