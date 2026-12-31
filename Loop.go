/*
File Name:  Loop.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

What the screen shows over time: the logo at start, then the status of the client. Without input the screen sleeps.
*/

package main

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"time"
)

const (
	logoTime       = 3 * time.Second  // The logo stays for this time.
	statusInterval = 2 * time.Second  // The status is requested from the client at this interval.
	sleepTime      = 60 * time.Second // The screen sleeps after this time without input.
)

// screen is the screen of the device.
type screen interface {
	show(page *image.RGBA) error // Puts a page on the screen.
	backlight(on bool) error     // Switches the backlight.
}

// device is what the loop works with.
type device struct {
	screen screen
	status func() (peerStatus, error) // Requests the status from the client.
	input  <-chan struct{}            // Gets a value when the user turns or presses the dial or touches the screen.
	failed <-chan error               // Gets the error of an input device that can no longer be read.
	stop   <-chan os.Signal           // Gets a value when the program is to end.
	output io.Writer                  // What the program prints.
}

// loop shows the logo and then the status of the client, until the program is stopped. After sleepTime without input the screen
// sleeps: it is dark and the status is not requested. The next input wakes it.
func (device *device) loop() error {
	if err := device.screen.show(pageLogo()); err != nil {
		return err
	}
	if err := device.screen.backlight(true); err != nil {
		return err
	}

	// While the screen is awake, the timer is set to the next request of the status or to sleepAt, whichever is first.
	timer := time.NewTimer(logoTime)
	sleepAt := time.Now().Add(sleepTime)
	asleep := false
	reported := ""

	for {
		select {
		case <-device.stop:
			// The screen is left dark, so that it does not show a state that is no longer updated.
			return device.dark()

		case err := <-device.failed:
			return errors.Join(err, device.dark())

		case <-device.input:
			sleepAt = time.Now().Add(sleepTime)

			if asleep {
				asleep = false
				if err := device.screen.backlight(true); err != nil {
					return err
				}
				timer.Reset(0)
			}

		case <-timer.C:
			if !time.Now().Before(sleepAt) {
				asleep = true
				if err := device.dark(); err != nil {
					return err
				}
				continue
			}

			status, err := device.status()

			// The reason for a missing answer is printed when it changes.
			if reason := errorText(err); reason != reported {
				if reported = reason; reason == "" {
					fmt.Fprintln(device.output, "The client answers.")
				} else {
					fmt.Fprintln(device.output, "No answer from the client:", reason)
				}
			}

			if err := device.screen.show(pageStatus(status, err)); err != nil {
				return err
			}
			timer.Reset(min(statusInterval, time.Until(sleepAt)))
		}
	}
}

// dark shows an empty page and switches the backlight off.
func (device *device) dark() error {
	return errors.Join(device.screen.show(newPage()), device.screen.backlight(false))
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
