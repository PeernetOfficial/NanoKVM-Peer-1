//go:build !linux

/*
File Name:  Device Other.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import "errors"

// run needs the screen of the device.
func run(apiAddress string) error {
	return errors.New("the screen of the device needs Linux; the parameter -png writes the pages as PNG files on any system")
}
