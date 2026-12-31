//go:build linux

/*
File Name:  Terminal Linux.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"os"
	"os/signal"
	"syscall"
	"unsafe"
)

// echoOff stops the terminal from showing what is typed. It returns the function that lets the terminal show it again, and
// whether the file is a terminal at all. If the program is interrupted in between, the terminal shows what is typed again.
func echoOff(file *os.File) (echoOn func(), terminal bool) {
	var state syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&state))); errno != 0 {
		return nil, false
	}

	silent := state
	silent.Lflag &^= syscall.ECHO
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&silent))); errno != 0 {
		return nil, false
	}

	restore := func() {
		syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCSETS, uintptr(unsafe.Pointer(&state)))
	}

	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		if _, interrupt := <-interrupted; interrupt {
			restore()
			os.Exit(1)
		}
	}()

	return func() {
		signal.Stop(interrupted)
		close(interrupted)
		restore()
	}, true
}
