/*
File Name:  Peer.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The state of the Peernet client on this device, read from its API.
*/

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// peerStatus is the answer of the API of the client to /status.
type peerStatus struct {
	Connected bool `json:"isconnected"`   // Whether the client is connected to Peernet.
	Peers     int  `json:"countpeerlist"` // Count of peers in the peer list.
}

// fetchStatus requests the status from the API of the client. address is the IP:Port the API listens on.
func fetchStatus(client *http.Client, address string) (status peerStatus, err error) {
	response, err := client.Get("http://" + address + "/status")
	if err != nil {
		return status, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return status, fmt.Errorf("the API answered /status with %s", response.Status)
	}

	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		return peerStatus{}, fmt.Errorf("the API answered /status with invalid JSON: %w", err)
	}

	return status, nil
}
