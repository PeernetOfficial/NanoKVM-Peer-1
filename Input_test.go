/*
File Name:  Input_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"encoding/binary"
	"slices"
	"testing"
)

// rawEvent returns the bytes of one event as an input device reports it.
func rawEvent(kind, code uint16, value int32) []byte {
	data := make([]byte, 24)
	binary.LittleEndian.PutUint64(data[0:], 1798711200) // time, seconds
	binary.LittleEndian.PutUint64(data[8:], 654321)     // time, microseconds
	binary.LittleEndian.PutUint16(data[16:], kind)
	binary.LittleEndian.PutUint16(data[18:], code)
	binary.LittleEndian.PutUint32(data[20:], uint32(value))
	return data
}

func TestDecodeInput(t *testing.T) {
	const sync, key, relative, absolute = 0, 1, 2, 3 // types of events

	tests := []struct {
		name   string
		data   [][]byte
		inputs []input
	}{
		{"dial clockwise", [][]byte{rawEvent(relative, 0, 1), rawEvent(sync, 0, 0)}, []input{inputTurnRight}},
		{"dial counterclockwise", [][]byte{rawEvent(relative, 0, -1), rawEvent(sync, 0, 0)}, []input{inputTurnLeft}},
		{"dial, value 0", [][]byte{rawEvent(relative, 0, 0)}, nil},
		{"another relative axis", [][]byte{rawEvent(relative, 1, 1), rawEvent(relative, 8, -1)}, nil},
		{"press", [][]byte{rawEvent(key, 28, 1), rawEvent(sync, 0, 0)}, []input{inputPress}},
		{"release", [][]byte{rawEvent(key, 28, 0), rawEvent(sync, 0, 0)}, nil},
		{"button held", [][]byte{rawEvent(key, 28, 2), rawEvent(sync, 0, 0), rawEvent(key, 28, 2), rawEvent(sync, 0, 0)}, nil},
		{"another key", [][]byte{rawEvent(key, 30, 1), rawEvent(key, 1, 1)}, nil},
		{"finger lifts", [][]byte{rawEvent(absolute, 57, -1), rawEvent(key, 330, 0), rawEvent(sync, 0, 0)}, nil},
		{"finger moves", [][]byte{rawEvent(absolute, 53, 116), rawEvent(absolute, 54, 140), rawEvent(sync, 0, 0)}, nil},
		{"other types of events with the numbers of the dial, the button and the touch", [][]byte{rawEvent(absolute, 0, 1), rawEvent(absolute, 0, -1), rawEvent(absolute, 28, 1), rawEvent(absolute, 330, 1), rawEvent(relative, 28, 1), rawEvent(relative, 330, 1), rawEvent(key, 0, 1), rawEvent(key, 0, -1)}, nil},
		{"sync with a value", [][]byte{rawEvent(sync, 0, 1), rawEvent(sync, 28, 1)}, nil},
		{"nothing", nil, nil},
		{"half an event", [][]byte{rawEvent(relative, 0, 1)[:12]}, nil},
		{"one event and half an event", [][]byte{rawEvent(key, 28, 1), rawEvent(relative, 0, 1)[:23]}, []input{inputPress}},

		// What the touchscreen of the device reported for one touch.
		{"touch", [][]byte{rawEvent(key, 330, 1), rawEvent(absolute, 57, 0), rawEvent(absolute, 53, 115), rawEvent(absolute, 54, 141), rawEvent(absolute, 48, 1), rawEvent(absolute, 50, 1), rawEvent(absolute, 58, 10), rawEvent(sync, 0, 0)}, []input{inputTouch}},

		{"several inputs in one read", [][]byte{rawEvent(relative, 0, 1), rawEvent(sync, 0, 0), rawEvent(relative, 0, 1), rawEvent(sync, 0, 0), rawEvent(relative, 0, -1), rawEvent(sync, 0, 0), rawEvent(key, 28, 1), rawEvent(sync, 0, 0), rawEvent(key, 330, 1)}, []input{inputTurnRight, inputTurnRight, inputTurnLeft, inputPress, inputTouch}},
	}

	for _, test := range tests {
		if inputs := decodeInput(slices.Concat(test.data...)); !slices.Equal(inputs, test.inputs) {
			t.Errorf("%s: inputs %v, expected %v", test.name, inputs, test.inputs)
		}
	}
}
