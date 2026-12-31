// The console of the Peernet client: what the client prints is added to the output, and each line that is entered is sent to
// the client.
"use strict";

const output = document.getElementById("output");
const command = document.getElementById("command");
const line = document.getElementById("line");

// The output keeps this many characters. Older text is removed.
const outputSize = 500000;
let outputLength = 0;

// print adds text to the output. The output follows the new text if it showed its end before.
function print(text) {
	const atEnd = output.scrollHeight - output.scrollTop - output.clientHeight < 4;

	output.append(text);
	outputLength += text.length;

	while (outputLength > outputSize && output.firstChild !== output.lastChild) {
		outputLength -= output.firstChild.length;
		output.firstChild.remove();
	}

	if (atEnd) {
		output.scrollTop = output.scrollHeight;
	}
}

const socket = new WebSocket("wss://" + location.host + "/console");
let opened = false;

socket.addEventListener("open", () => {
	opened = true;
	line.disabled = false;
	line.focus();
});

socket.addEventListener("message", (event) => {
	print(event.data);
});

socket.addEventListener("close", () => {
	line.disabled = true;
	print(opened ? "\nThe connection to the console is closed. Reload the page to connect again.\n" : "No connection to the console. Reload the page to try again.\n");
});

command.addEventListener("submit", (event) => {
	event.preventDefault();
	if (socket.readyState !== WebSocket.OPEN) {
		return;
	}

	print("> " + line.value + "\n");
	socket.send(line.value);
	line.value = "";

	// The output shows the answer to a line that was entered.
	output.scrollTop = output.scrollHeight;
});
