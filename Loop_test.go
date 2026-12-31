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
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// The status the client of the tests answers with.
var testStatus = peerStatus{Connected: true, Peers: 17}

// testScreen is a screen that keeps a log of what is done to it.
type testScreen struct {
	start     time.Time
	log       []string // Each change of the screen, with the time since the start.
	page      string   // The page the screen shows.
	failShow  error    // Returned by show if set.
	failLight error    // Returned by backlight if set.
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
	for known, compare := range map[string]*image.RGBA{"logo": pageLogo(), "dark": newPage(), "status": pageStatus(testStatus, nil), "no answer": pageStatus(peerStatus{}, errors.New("no answer"))} {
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

// testDevice is a device with a test screen and a client that answers with testStatus, or with the error in answer.
type testDevice struct {
	screen      *testScreen
	input       chan struct{}
	failed      chan error
	stop        chan os.Signal
	output      bytes.Buffer
	answer      error           // The error the client answers with, nil for testStatus.
	statusCalls []time.Duration // The times since the start at which the status was requested.
	result      chan error      // Gets what the loop returns.
}

// startLoop starts the loop of a test device. It is called inside a synctest bubble.
func startLoop() *testDevice {
	test := &testDevice{screen: &testScreen{start: time.Now()}, input: make(chan struct{}, 1), failed: make(chan error, 1), stop: make(chan os.Signal, 1), result: make(chan error, 1)}

	status := func() (peerStatus, error) {
		test.statusCalls = append(test.statusCalls, time.Since(test.screen.start))
		if test.answer != nil {
			return peerStatus{}, test.answer
		}
		return testStatus, nil
	}

	device := &device{screen: test.screen, status: status, input: test.input, failed: test.failed, stop: test.stop, output: &test.output}
	go func() { test.result <- device.loop() }()

	synctest.Wait()
	return test
}

// at lets the time pass until the given time since the start and waits until the loop has handled what was due.
func (test *testDevice) at(since time.Duration) {
	time.Sleep(time.Until(test.screen.start.Add(since)))
	synctest.Wait()
}

// expect compares the log of the screen and the times of the requests to the client with what is expected, and clears both.
func (test *testDevice) expect(t *testing.T, step string, log []string, statusCalls []time.Duration) {
	t.Helper()
	if !slices.Equal(test.screen.log, log) {
		t.Errorf("%s: screen\n  %q\nexpected\n  %q", step, test.screen.log, log)
	}
	if !slices.Equal(test.statusCalls, statusCalls) {
		t.Errorf("%s: requests to the client at %v, expected at %v", step, test.statusCalls, statusCalls)
	}
	test.screen.log, test.statusCalls = nil, nil
}

// every returns the times from first to last in steps of statusInterval.
func every(first, last time.Duration) (times []time.Duration) {
	for at := first; at <= last; at += statusInterval {
		times = append(times, at)
	}
	return times
}

// TestLoopSleep checks the logo, the status, the sleep after 60 seconds without input and the wake by an input.
func TestLoopSleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()
		test.expect(t, "start", []string{"0s show logo", "0s backlight on"}, nil)

		test.at(3*time.Second - time.Millisecond)
		test.expect(t, "end of the logo", nil, nil)

		test.at(3 * time.Second)
		test.expect(t, "first status", []string{"3s show status"}, every(3*time.Second, 3*time.Second))

		test.at(60*time.Second - time.Millisecond)
		test.expect(t, "awake", nil, every(5*time.Second, 59*time.Second))

		test.at(60 * time.Second)
		test.expect(t, "sleep", []string{"1m0s show dark", "1m0s backlight off"}, nil)

		// Asleep, the status is not requested.
		test.at(101 * time.Second)
		test.expect(t, "asleep", nil, nil)

		// An input wakes the screen and the status is requested at once.
		test.input <- struct{}{}
		synctest.Wait()
		test.expect(t, "wake", []string{"1m41s backlight on", "1m41s show status"}, every(101*time.Second, 101*time.Second))

		// An input while the screen is awake changes nothing on the screen. The screen sleeps 60 seconds after it.
		test.at(110 * time.Second)
		test.input <- struct{}{}
		synctest.Wait()
		test.expect(t, "input while awake", nil, every(103*time.Second, 109*time.Second))

		test.at(170*time.Second - time.Millisecond)
		test.expect(t, "awake again", nil, every(111*time.Second, 169*time.Second))

		test.at(170 * time.Second)
		test.expect(t, "sleep again", []string{"2m50s show dark", "2m50s backlight off"}, nil)

		// After a wake without a further input, the sleep is due at the moment of a request of the status: the screen sleeps and
		// the status is not requested.
		test.at(201 * time.Second)
		test.input <- struct{}{}
		synctest.Wait()
		test.expect(t, "second wake", []string{"3m21s backlight on", "3m21s show status"}, every(201*time.Second, 201*time.Second))

		test.at(261 * time.Second)
		test.expect(t, "third sleep", []string{"4m21s show dark", "4m21s backlight off"}, every(203*time.Second, 259*time.Second))

		// Stopped while asleep, the screen stays dark.
		test.stop <- syscall.SIGTERM
		synctest.Wait()
		test.expect(t, "stop", []string{"4m21s backlight off"}, nil)

		if err := <-test.result; err != nil {
			t.Errorf("loop returned %v", err)
		}
		if output := test.output.String(); output != "" {
			t.Errorf("output %q, expected none", output)
		}
	})
}

// TestLoopInput checks that each input while the screen is awake moves the sleep to 60 seconds after it.
func TestLoopInput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()

		// An input while the logo is shown.
		test.at(time.Second)
		test.input <- struct{}{}
		synctest.Wait()
		test.expect(t, "input at the logo", []string{"0s show logo", "0s backlight on"}, nil)

		test.at(50 * time.Second)
		test.input <- struct{}{}
		synctest.Wait()
		test.expect(t, "input at 50 s", []string{"3s show status"}, every(3*time.Second, 49*time.Second))

		test.at(110*time.Second - time.Millisecond)
		test.expect(t, "awake", nil, every(51*time.Second, 109*time.Second))

		test.at(110 * time.Second)
		test.expect(t, "sleep", []string{"1m50s show dark", "1m50s backlight off"}, nil)

		test.stop <- syscall.SIGINT
		synctest.Wait()
		if err := <-test.result; err != nil {
			t.Errorf("loop returned %v", err)
		}
	})
}

// TestLoopNoAnswer checks the page and the output when the client does not answer, and when it answers again.
func TestLoopNoAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		test := startLoop()
		test.answer = errors.New("connection refused")

		test.at(9 * time.Second)
		test.expect(t, "no answer", []string{"0s show logo", "0s backlight on", "3s show no answer"}, every(3*time.Second, 9*time.Second))

		test.answer = nil
		test.at(13 * time.Second)
		test.expect(t, "answer", []string{"11s show status"}, every(11*time.Second, 13*time.Second))

		test.answer = errors.New("timeout")
		test.at(15 * time.Second)
		test.answer = errors.New("connection refused")
		test.at(19 * time.Second)
		test.expect(t, "no answer again", []string{"15s show no answer"}, every(15*time.Second, 19*time.Second))

		// Stopped while awake, the screen is left dark.
		test.stop <- syscall.SIGTERM
		synctest.Wait()
		test.expect(t, "stop", []string{"19s show dark", "19s backlight off"}, nil)

		if err := <-test.result; err != nil {
			t.Errorf("loop returned %v", err)
		}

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
		{"status", time.Second, true, false, false},
		{"sleep, page", 59 * time.Second, true, false, false},
		{"sleep, backlight", 59*time.Second + time.Millisecond, false, true, false},
		{"wake", 61 * time.Second, false, true, true},
	}

	for _, test := range tests {
		synctest.Test(t, func(t *testing.T) {
			screen := &testScreen{start: time.Now()}
			input, result := make(chan struct{}, 1), make(chan error, 1)
			device := &device{screen: screen, status: func() (peerStatus, error) { return testStatus, nil }, input: input, output: &bytes.Buffer{}}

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
				input <- struct{}{}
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
