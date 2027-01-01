/*
File Name:  Loop.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

What the screen shows over time: the logo at start, then the page the user has turned the dial to. Without input the screen
sleeps.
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
	logoTime      = 3 * time.Second  // The logo stays for this time.
	pageInterval  = 2 * time.Second  // What the page shows is requested from the client at this interval.
	sleepTime     = 60 * time.Second // The screen sleeps after this time without input.
	sleepInterval = 2 * time.Second  // While the screen sleeps, it is made dark again at this interval.
)

// screen is the screen of the device.
type screen interface {
	show(page *image.RGBA) error // Puts a page on the screen.
	backlight(on bool) error     // Switches the backlight.
}

// device is what the loop works with.
type device struct {
	screen screen
	client client
	inputs <-chan input     // Gets each input of the user.
	failed <-chan error     // Gets the error of an input device that can no longer be read.
	stop   <-chan os.Signal // Gets a value when the program is to end.
	output io.Writer        // What the program prints.
}

// loop shows the logo and then the first page, until the program is stopped. Turning the dial clockwise shows the next page,
// counterclockwise the previous one; after the last page the first one follows. After sleepTime without input the screen sleeps:
// it is dark and nothing is requested from the client. The next input wakes it and does nothing else. While the screen sleeps,
// it is made dark again at sleepInterval, as the stock system of the device switches the backlight on whenever it starts.
func (device *device) loop() error {
	if err := device.screen.show(pageLogo()); err != nil {
		return err
	}
	if err := device.screen.backlight(true); err != nil {
		return err
	}

	// While the screen is awake, the timer is set to the next drawing of the page or to sleepAt, whichever is first. While it
	// sleeps, the timer is set to the next time it is made dark again.
	timer := time.NewTimer(logoTime)
	sleepAt := time.Now().Add(sleepTime)
	asleep := false
	number := 0 // of the page that is shown
	reported := ""

	for {
		select {
		case <-device.stop:
			// The screen is left dark, so that it does not show a state that is no longer updated.
			return device.dark()

		case err := <-device.failed:
			return errors.Join(err, device.dark())

		case event := <-device.inputs:
			sleepAt = time.Now().Add(sleepTime)

			switch {
			case asleep:
				asleep = false
				if err := device.screen.backlight(true); err != nil {
					return err
				}
			case event == inputTurnRight:
				number = (number + 1) % len(pages)
			case event == inputTurnLeft:
				number = (number + len(pages) - 1) % len(pages)
			default:
				continue
			}

			// The page is drawn at once.
			timer.Reset(0)

		case <-timer.C:
			if !time.Now().Before(sleepAt) {
				asleep = true
				if err := device.dark(); err != nil {
					return err
				}
				timer.Reset(sleepInterval)
				continue
			}

			page, err := drawPage(number, device.client)

			// The reason for a missing answer is printed when it changes.
			if reason := errorText(err); reason != reported {
				if reported = reason; reason == "" {
					fmt.Fprintln(device.output, "The client answers.")
				} else {
					fmt.Fprintln(device.output, "No answer from the client:", reason)
				}
			}

			if err := device.screen.show(page); err != nil {
				return err
			}
			timer.Reset(min(pageInterval, time.Until(sleepAt)))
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
