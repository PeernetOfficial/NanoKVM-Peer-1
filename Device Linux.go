//go:build linux

/*
File Name:  Device Linux.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The screen of the device: the framebuffer of the panel and its backlight.
*/

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"unsafe"
)

const (
	framebufferPath = "/dev/fb0"
	backlightPath   = "/sys/class/backlight/backlight/bl_power"
	backlightOn     = "0"
	backlightOff    = "1"

	ioctlScreenVariable = 0x4600 // FBIOGET_VSCREENINFO
	ioctlScreenFixed    = 0x4602 // FBIOGET_FSCREENINFO
)

// The logo stays for logoTime. After it the status is requested from the client every statusInterval.
const (
	logoTime       = 3 * time.Second
	statusInterval = 2 * time.Second
)

// framebuffer is the open framebuffer of the panel.
type framebuffer struct {
	fd         int
	lineLength int    // Count of bytes of one line.
	shown      []byte // What the panel shows.
}

// openFramebuffer opens the framebuffer and checks that it is the panel the pages are drawn for.
func openFramebuffer(path string) (*framebuffer, error) {
	fd, err := syscall.Open(path, syscall.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}

	var variable [160]byte // struct fb_var_screeninfo
	var fixed [80]byte     // struct fb_fix_screeninfo
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ioctlScreenVariable, uintptr(unsafe.Pointer(&variable))); errno != 0 {
		syscall.Close(fd)
		return nil, fmt.Errorf("read the variable screen information of %s: %w", path, errno)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ioctlScreenFixed, uintptr(unsafe.Pointer(&fixed))); errno != 0 {
		syscall.Close(fd)
		return nil, fmt.Errorf("read the fixed screen information of %s: %w", path, errno)
	}

	width, height := binary.LittleEndian.Uint32(variable[0:]), binary.LittleEndian.Uint32(variable[4:])
	bitsPerPixel := binary.LittleEndian.Uint32(variable[24:])
	red, green, blue := binary.LittleEndian.Uint32(variable[32:]), binary.LittleEndian.Uint32(variable[44:]), binary.LittleEndian.Uint32(variable[56:])
	lineLength := int(binary.LittleEndian.Uint32(fixed[48:]))

	if width != panelWidth || height != panelHeight || bitsPerPixel != 16 || red != 11 || green != 5 || blue != 0 || lineLength < panelWidth*2 {
		syscall.Close(fd)
		return nil, fmt.Errorf("%s is %dx%d with %d bit per pixel (red, green, blue at bit %d, %d, %d) and %d bytes per line; the pages are drawn for a panel of %dx%d with 16 bit per pixel (red, green, blue at bit 11, 5, 0)", path, width, height, bitsPerPixel, red, green, blue, lineLength, panelWidth, panelHeight)
	}

	return &framebuffer{fd: fd, lineLength: lineLength}, nil
}

// show puts a page on the panel. A page equal to what the panel shows is not written again.
func (screen *framebuffer) show(page *image.RGBA) error {
	data := toPanel(page, screen.lineLength)
	if bytes.Equal(data, screen.shown) {
		return nil
	}

	for written := 0; written < len(data); {
		n, err := syscall.Pwrite(screen.fd, data[written:], int64(written))
		if err != nil {
			return fmt.Errorf("write to the framebuffer: %w", err)
		}
		written += n
	}

	screen.shown = data
	return nil
}

func setBacklight(value string) error {
	if err := os.WriteFile(backlightPath, []byte(value), 0644); err != nil {
		return fmt.Errorf("switch the backlight: %w", err)
	}
	return nil
}

// run shows the logo and then the status of the client, until the program is stopped. apiAddress is the IP:Port of the API of the client.
func run(apiAddress string) error {
	screen, err := openFramebuffer(framebufferPath)
	if err != nil {
		return err
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	if err := screen.show(pageLogo()); err != nil {
		return err
	}
	if err := setBacklight(backlightOn); err != nil {
		return err
	}

	client := &http.Client{Timeout: statusInterval}
	timer := time.NewTimer(logoTime)
	reported := ""

	for {
		select {
		case <-signals:
			// The screen is left dark, so that it does not show a state that is no longer updated.
			return errors.Join(screen.show(newPage()), setBacklight(backlightOff))

		case <-timer.C:
			status, err := fetchStatus(client, apiAddress)

			// The reason for a missing answer is printed when it changes.
			if reason := errorText(err); reason != reported {
				if reported = reason; reason == "" {
					fmt.Println("The client answers.")
				} else {
					fmt.Println("No answer from the client:", reason)
				}
			}

			if err := screen.show(pageStatus(status, err)); err != nil {
				return err
			}
			timer.Reset(statusInterval)
		}
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
