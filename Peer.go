/*
File Name:  Peer.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The Peernet client on this device and what its API answers.
*/

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// peerStatus is the answer of the API to /status.
type peerStatus struct {
	Connected bool `json:"isconnected"`   // Whether the client is connected to Peernet.
	Peers     int  `json:"countpeerlist"` // Count of peers in the peer list.
}

// peerInfo is one peer of the answer of the API to /status/peers.
type peerInfo struct {
	Root bool `json:"isroot"` // Whether the peer is a root peer.
}

// blockchainHeader is the answer of the API to /blockchain/header: the blockchain of the client.
type blockchainHeader struct {
	PeerID  string `json:"peerid"`  // Peer ID of the client, hex encoded.
	Version uint64 `json:"version"` // Version of the blockchain.
	Height  uint64 `json:"height"`  // Height of the blockchain.
}

// client is the Peernet client on this device.
type client interface {
	status() (peerStatus, error)
	peers() ([]peerInfo, error) // The peers of the peer list.
	blockchain() (blockchainHeader, error)
}

// apiClient requests from the API of the client.
type apiClient struct {
	http    *http.Client
	address string // IP:Port the API listens on.
}

func (api *apiClient) status() (status peerStatus, err error) {
	if err := api.get("/status", &status); err != nil {
		return peerStatus{}, err
	}
	return status, nil
}

func (api *apiClient) peers() (peers []peerInfo, err error) {
	if err := api.get("/status/peers", &peers); err != nil {
		return nil, err
	}
	return peers, nil
}

func (api *apiClient) blockchain() (header blockchainHeader, err error) {
	if err := api.get("/blockchain/header", &header); err != nil {
		return blockchainHeader{}, err
	}
	return header, nil
}

// get requests a path from the API and decodes the JSON of the answer into result.
func (api *apiClient) get(path string, result any) error {
	response, err := api.http.Get("http://" + api.address + path)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the API answered %s with %s", path, response.Status)
	}

	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		return fmt.Errorf("the API answered %s with invalid JSON: %w", path, err)
	}

	return nil
}
