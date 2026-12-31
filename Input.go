/*
File Name:  Input.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

What the user does with the dial and the touchscreen, decoded from the events of the input devices.
*/

package main

import "encoding/binary"

// input is one input of the user.
type input int

const (
	inputTurnRight input = iota // The dial was turned one step clockwise.
	inputTurnLeft               // The dial was turned one step counterclockwise.
	inputPress                  // The dial was pressed.
	inputTouch                  // The screen was touched.
)

// An input device reports events of this size (struct input_event of a 64 bit kernel): 16 bytes time, then type, code and value.
const inputEventSize = 24

const (
	eventKey      = 1 // EV_KEY
	eventRelative = 2 // EV_REL

	codeRelativeX = 0   // REL_X: a step of the dial. The value is positive for clockwise.
	codeKeyEnter  = 28  // KEY_ENTER: the button of the dial. The value is 1 when it is pressed, 0 when released and 2 while held.
	codeTouch     = 330 // BTN_TOUCH: a finger on the touchscreen. The value is 1 when it touches and 0 when it lifts.
)

// decodeInput returns the inputs in the data read from an input device.
func decodeInput(data []byte) (inputs []input) {
	for ; len(data) >= inputEventSize; data = data[inputEventSize:] {
		kind, code := binary.LittleEndian.Uint16(data[16:]), binary.LittleEndian.Uint16(data[18:])
		value := int32(binary.LittleEndian.Uint32(data[20:]))

		switch {
		case kind == eventRelative && code == codeRelativeX && value > 0:
			inputs = append(inputs, inputTurnRight)
		case kind == eventRelative && code == codeRelativeX && value < 0:
			inputs = append(inputs, inputTurnLeft)
		case kind == eventKey && code == codeKeyEnter && value == 1:
			inputs = append(inputs, inputPress)
		case kind == eventKey && code == codeTouch && value == 1:
			inputs = append(inputs, inputTouch)
		}
	}

	return inputs
}
