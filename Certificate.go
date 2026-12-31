/*
File Name:  Certificate.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The certificate of the web page. It is self-signed and created when the program first needs it.
*/

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

const (
	certificateFile     = "certificate.pem" // Names of the files in the data folder.
	certificateKeyFile  = "certificate key.pem"
	certificateValidity = 10 * 365 * 24 * time.Hour
)

// loadCertificate returns the certificate of the data folder. If the folder has none, it creates one for the host name of
// the device.
func loadCertificate(folder string) (tls.Certificate, error) {
	fileCertificate, fileKey := filepath.Join(folder, certificateFile), filepath.Join(folder, certificateKeyFile)

	_, err1 := os.Stat(fileCertificate)
	_, err2 := os.Stat(fileKey)
	if errors.Is(err1, os.ErrNotExist) && errors.Is(err2, os.ErrNotExist) {
		if err := createCertificate(folder); err != nil {
			return tls.Certificate{}, err
		}
	}

	return tls.LoadX509KeyPair(fileCertificate, fileKey)
}

// createCertificate writes a new key and a self-signed certificate for it into the data folder.
func createCertificate(folder string) error {
	host, err := os.Hostname()
	if err != nil {
		return err
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return err
	}

	// The certificate is valid from the day before, as the clock of a device can be behind the clock of the browser.
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: host},
		DNSNames:              []string{host, host + ".local"},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().Add(certificateValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return err
	}

	keyBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}

	// The key is readable by its owner only.
	if err := os.WriteFile(filepath.Join(folder, certificateKeyFile), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes}), 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, certificateFile), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}), 0644)
}
