/*
File Name:  Loop_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// testScreen is a screen that keeps a log of what is done to it.
type testScreen struct {
	start     time.Time
	known     map[string]*image.RGBA // The pages the tests expect, by a name for the log.
	log       []string               // Each change of the screen, with the time since the start.
	page      string                 // The page the screen shows.
	failShow  error                  // Returned by show if set.
	failLight error                  // Returned by backlight if set.
}

// newTestScreen returns a test screen that knows the logo, the dark page and each page of the dial as it is drawn with the answers
// of newTestClient ("peers") and without an answer ("peers no answer").
func newTestScreen() *testScreen {
	known := map[string]*image.RGBA{"logo": pageLogo(), "dark": newPage()}

	for number, page := range pages {
		name := strings.ToLower(page.title)
		known[name], _ = drawPage(number, newTestClient())
		known[name+" no answer"], _ = drawPage(number, &testClient{err: errors.New("no answer")})
	}

	return &testScreen{start: time.Now(), known: known}
}

func (screen *testScreen) add(text string) {
	screen.log = append(screen.log, fmt.Sprintf("%v %s", time.Since(screen.start), text))
}

// show logs the page if it is another one than the screen shows, as the screen of the device writes a page only then.
func (screen *testScreen) show(page *image.RGBA) error {
	if screen.failShow != nil {
		return screen.failShow
	}

	name := "unknown page"
	for known, compare := range screen.known {
		if slices.Equal(page.Pix, compare.Pix) {
			name = known
		}
	}

	if name != screen.page {
		screen.page = name
		screen.add("show " + name)
	}
	return nil
}

func (screen *testScreen) backlight(on bool) error {
	if screen.failLight != nil {
		return screen.failLight
	}

	if on {
		screen.add("backlight on")
	} else {
		screen.add("backlight off")
	}
	return nil
}

// testDevice is a device with a test screen and a test client, and its running loop.
type testDevice struct {
	screen   *testScreen
	client   *testClient
	inputs   chan input
	failed   chan error
	stop     chan os.Signal
	output   bytes.Buffer
	requests []string   // Each request to the client, with the time since the start.
	result   chan error // Gets what the loop returns.
}

// startLoop starts the loop of a test device. It is called inside a synctest bubble.
func startLoop() *testDevice {
	test := &testDevice{screen: newTestScreen(), client: newTestClient(), inputs: make(chan input, 1), failed: make(chan error, 1), stop: make(chan os.Signal, 1), result: make(chan error, 1)}

	test.client.requested = func(request string) {
		test.requests = append(test.requests, fmt.Sprintf("%v %s", time.Since(test.screen.start), request))
	}

	device := &device{screen: test.screen, client: test.client, inputs: test.inputs, failed: test.failed, stop: test.stop, output: &test.output}
	go func() { test.result <- device.loop() }()

	synctest.Wait()
	return test
}

// at lets the time pass until the given time since the start and waits until the loop has handled what was due.
func (test *testDevice) at(since time.Duration) {
	time.Sleep(time.Until(test.screen.start.Add(since)))
	synctest.Wait()
}

// input lets the time pass until the given time since the start, sends an input and waits until the loop has handled it.
func (test *testDevice) input(since time.Duration, event input) {
	test.at(since)
	test.inputs <- event
	synctest.Wait()
}

// expect compares the log of the screen and the requests to the client with what is expected, and clears both.
func (test *testDevice) expect(t *testing.T, step string, log []string, requests ...[]string) {
	t.Helper()
	if !slices.Equal(test.screen.log, log) {
		t.Errorf("%s: screen\n  %q\nexpected\n  %q", step, test.screen.log, log)
	}
	if expected := slices.Concat(requests...); !slices.Equal(test.requests, expected) {
		t.Errorf("%s: requests to the client\n  %q\nexpected\n  %q", step, test.requests, expected)
	}
	test.screen.log, test.requests = nil, nil
}

// end stops the loop and checks that it returns without an error.
func (test *testDevice) end(t *testing.T) {
	t.Helper()
	test.stop <- syscall.SIGTERM
	synctest.Wait()

	if err := <-test.result; err != nil {
		t.Errorf("loop returned %v", err)
	}
}

// every returns a request at the times from first to last in steps of pageInterval, as the test device logs them.
func every(request string, first, last time.Duration) (requests []string) {
	for at := first; at <= last; at += pageInterval {
		requests = append(requests, fmt.Sprintf("%v %s", at, request))
	}
	return requests
}

// lightOff returns the log of a screen whose backlight is switched off at the times from first to last in steps of sleepInterval.
func lightOff(first, last time.Duration) (log []string) {
	for at := first; at <= last; at += sleepInterval {
		log = append(log, fmt.Sprintf("%v backlight off", at))
	}
	return log
}

// TestLoopSleep checks the logo, the first page, the sleep after 60 seconds without input and the wake by an input.
func TestLoopSleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()
		test.expect(t, "start", []string{"0s show logo", "0s backlight on"})

		test.at(3*time.Second - time.Millisecond)
		test.expect(t, "end of the logo", nil)

		test.at(3 * time.Second)
		test.expect(t, "first page", []string{"3s show status"}, []string{"3s status"})

		test.at(60*time.Second - time.Millisecond)
		test.expect(t, "awake", nil, every("status", 5*time.Second, 59*time.Second))

		test.at(60 * time.Second)
		test.expect(t, "sleep", []string{"1m0s show dark", "1m0s backlight off"})

		// Asleep, the backlight is switched off again every 2 seconds and nothing is requested.
		test.at(101 * time.Second)
		test.expect(t, "asleep", lightOff(62*time.Second, 100*time.Second))

		// A press wakes the screen and the page is drawn at once.
		test.input(101*time.Second, inputPress)
		test.expect(t, "wake", []string{"1m41s backlight on", "1m41s show status"}, []string{"1m41s status"})

		// A press or a touch while the screen is awake changes nothing on the screen. The screen sleeps 60 seconds after it.
		test.input(110*time.Second, inputPress)
		test.expect(t, "press while awake", nil, every("status", 103*time.Second, 109*time.Second))

		test.input(120*time.Second, inputTouch)
		test.expect(t, "touch while awake", nil, every("status", 111*time.Second, 119*time.Second))

		test.at(180*time.Second - time.Millisecond)
		test.expect(t, "awake again", nil, every("status", 121*time.Second, 179*time.Second))

		test.at(180 * time.Second)
		test.expect(t, "sleep again", []string{"3m0s show dark", "3m0s backlight off"})

		// After a wake without a further input, the sleep is due at the moment the page would be drawn again: the screen sleeps
		// and nothing is requested.
		test.input(201*time.Second, inputTouch)
		test.expect(t, "second wake", slices.Concat(lightOff(182*time.Second, 200*time.Second), []string{"3m21s backlight on", "3m21s show status"}), []string{"3m21s status"})

		test.at(261 * time.Second)
		test.expect(t, "third sleep", []string{"4m21s show dark", "4m21s backlight off"}, every("status", 203*time.Second, 259*time.Second))

		// Stopped while asleep, the screen stays dark.
		test.end(t)
		test.expect(t, "stop", []string{"4m21s backlight off"})

		if output := test.output.String(); output != "" {
			t.Errorf("output %q, expected none", output)
		}
	})
}

// TestLoopLogo checks that a press and a touch while the logo is shown leave it, and move the sleep.
func TestLoopLogo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()

		test.input(time.Second, inputPress)
		test.input(2*time.Second, inputTouch)
		test.expect(t, "inputs at the logo", []string{"0s show logo", "0s backlight on"})

		test.at(62*time.Second - time.Millisecond)
		test.expect(t, "awake", []string{"3s show status"}, every("status", 3*time.Second, 61*time.Second))

		test.at(62 * time.Second)
		test.expect(t, "sleep", []string{"1m2s show dark", "1m2s backlight off"})

		test.end(t)
	})
}

// TestLoopDial checks the pages the dial switches between, in both directions and over both ends, and the dial as the input
// that wakes the screen.
func TestLoopDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()
		test.at(9 * time.Second)
		test.expect(t, "first page", []string{"0s show logo", "0s backlight on", "3s show status"}, every("status", 3*time.Second, 9*time.Second))

		// Clockwise: the next page, drawn at once and then at the interval.
		test.input(10*time.Second, inputTurnRight)
		test.expect(t, "second page", []string{"10s show peers"}, []string{"10s peers"})

		test.input(15*time.Second, inputTurnRight)
		test.expect(t, "third page", []string{"15s show this peer"}, every("peers", 12*time.Second, 14*time.Second), []string{"15s blockchain"})

		// After the last page the first one follows.
		test.input(20*time.Second, inputTurnRight)
		test.expect(t, "first page again", []string{"20s show status"}, every("blockchain", 17*time.Second, 19*time.Second), []string{"20s status"})

		// Counterclockwise: the previous page, and before the first page the last one.
		test.input(25*time.Second, inputTurnLeft)
		test.expect(t, "back to the third page", []string{"25s show this peer"}, every("status", 22*time.Second, 24*time.Second), []string{"25s blockchain"})

		test.input(30*time.Second, inputTurnLeft)
		test.expect(t, "back to the second page", []string{"30s show peers"}, every("blockchain", 27*time.Second, 29*time.Second), []string{"30s peers"})

		// The screen sleeps 60 seconds after the last turn.
		test.at(90*time.Second - time.Millisecond)
		test.expect(t, "awake", nil, every("peers", 32*time.Second, 88*time.Second))

		test.at(90 * time.Second)
		test.expect(t, "sleep", []string{"1m30s show dark", "1m30s backlight off"})

		// A turn that wakes the screen does nothing else: the page is the one shown before the sleep.
		test.input(100*time.Second, inputTurnRight)
		test.expect(t, "wake by a turn clockwise", slices.Concat(lightOff(92*time.Second, 100*time.Second), []string{"1m40s backlight on", "1m40s show peers"}), []string{"1m40s peers"})

		test.input(105*time.Second, inputTurnLeft)
		test.expect(t, "back to the first page", []string{"1m45s show status"}, every("peers", 102*time.Second, 104*time.Second), []string{"1m45s status"})

		test.at(165 * time.Second)
		test.expect(t, "sleep again", []string{"2m45s show dark", "2m45s backlight off"}, every("status", 107*time.Second, 163*time.Second))

		test.input(170*time.Second, inputTurnLeft)
		test.expect(t, "wake by a turn counterclockwise", slices.Concat(lightOff(167*time.Second, 169*time.Second), []string{"2m50s backlight on", "2m50s show status"}), []string{"2m50s status"})

		test.end(t)
	})

	// A turn while the logo is shown ends the logo with the next page.
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()

		test.input(time.Second, inputTurnRight)
		test.at(5 * time.Second)
		test.expect(t, "turn at the logo", []string{"0s show logo", "0s backlight on", "1s show peers"}, every("peers", time.Second, 5*time.Second))

		test.end(t)
	})
}

// TestLoopNoAnswer checks the pages and the output when the client does not answer, and when it answers again.
func TestLoopNoAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()
		test.client.err = errors.New("connection refused")

		test.at(9 * time.Second)
		test.expect(t, "no answer", []string{"0s show logo", "0s backlight on", "3s show status no answer"}, every("status", 3*time.Second, 9*time.Second))

		// The other pages say so as well.
		test.input(10*time.Second, inputTurnRight)
		test.expect(t, "second page", []string{"10s show peers no answer"}, []string{"10s peers"})

		test.input(11*time.Second, inputTurnRight)
		test.expect(t, "third page", []string{"11s show this peer no answer"}, []string{"11s blockchain"})

		test.client.err = nil
		test.at(15 * time.Second)
		test.expect(t, "answer", []string{"13s show this peer"}, every("blockchain", 13*time.Second, 15*time.Second))

		test.client.err = errors.New("timeout")
		test.at(17 * time.Second)
		test.client.err = errors.New("connection refused")
		test.at(21 * time.Second)
		test.expect(t, "no answer again", []string{"17s show this peer no answer"}, every("blockchain", 17*time.Second, 21*time.Second))

		// Stopped while awake, the screen is left dark.
		test.end(t)
		test.expect(t, "stop", []string{"21s show dark", "21s backlight off"})

		expected := "No answer from the client: connection refused\nThe client answers.\nNo answer from the client: timeout\nNo answer from the client: connection refused\n"
		if output := test.output.String(); output != expected {
			t.Errorf("output\n%q\nexpected\n%q", output, expected)
		}
	})
}

// TestLoopErrors checks that the loop ends with the error of an input device or of the screen.
func TestLoopErrors(t *testing.T) {
	errTest := errors.New("test error")

	// An input device fails: the screen is left dark.
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()
		test.at(5 * time.Second)
		test.screen.log = nil

		test.failed <- errTest
		synctest.Wait()

		if err := <-test.result; !errors.Is(err, errTest) {
			t.Errorf("loop returned %v, expected the error of the input device", err)
		}
		if log := []string{"5s show dark", "5s backlight off"}; !slices.Equal(test.screen.log, log) {
			t.Errorf("screen %q, expected %q", test.screen.log, log)
		}
	})

	// The screen fails at each point the loop uses it.
	tests := []struct {
		name      string
		at        time.Duration // when the screen starts to fail
		failShow  bool
		failLight bool
		input     bool // an input follows
	}{
		{"logo", 0, true, false, false},
		{"backlight at start", 0, false, true, false},
		{"page", time.Second, true, false, false},
		{"sleep, page", 59 * time.Second, true, false, false},
		{"sleep, backlight", 59*time.Second + time.Millisecond, false, true, false},
		{"asleep, backlight", 61 * time.Second, false, true, false},
		{"wake", 61 * time.Second, false, true, true},
	}

	for _, test := range tests {
		synctest.Test(t, func(t *testing.T) {
			screen := newTestScreen()
			inputs, result := make(chan input, 1), make(chan error, 1)
			device := &device{screen: screen, client: newTestClient(), inputs: inputs, output: &bytes.Buffer{}}

			fail := func() {
				if test.failShow {
					screen.failShow = errTest
				}
				if test.failLight {
					screen.failLight = errTest
				}
			}

			if test.at == 0 {
				fail()
			}
			go func() { result <- device.loop() }()

			if test.at > 0 {
				time.Sleep(test.at)
				synctest.Wait()
				fail()
			}
			if test.input {
				inputs <- inputPress
			}

			time.Sleep(2 * time.Second)
			synctest.Wait()

			select {
			case err := <-result:
				if !errors.Is(err, errTest) {
					t.Errorf("%s: loop returned %v, expected the error of the screen", test.name, err)
				}
			default:
				t.Errorf("%s: the loop did not end", test.name)
			}
		})
	}
}
