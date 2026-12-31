//go:build !linux

/*
File Name:  Terminal Other.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import "os"

// echoOff is for the terminal of the device. On other systems the password is read as one line of the input.
func echoOff(file *os.File) (echoOn func(), terminal bool) {
	return nil, false
}
