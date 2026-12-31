/*
File Name:  Certificate_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestLoadCertificate(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "data")
	host, _ := os.Hostname()

	certificate, err := loadCertificate(folder)
	if err != nil {
		t.Fatal(err)
	}

	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}

	// The certificate is for the host name of the device, on its own and with ".local".
	if !slices.Equal(leaf.DNSNames, []string{host, host + ".local"}) || leaf.Subject.CommonName != host {
		t.Errorf("names %q and common name %q, expected the host name %q", leaf.DNSNames, leaf.Subject.CommonName, host)
	}

	// It is valid from the day before, for 10 years.
	if since := time.Since(leaf.NotBefore); since < 24*time.Hour || since > 25*time.Hour {
		t.Errorf("valid since %v, expected 24 hours", since)
	}
	if until := time.Until(leaf.NotAfter); until < 3649*24*time.Hour || until > 3650*24*time.Hour {
		t.Errorf("valid for %v, expected 10 years", until)
	}

	// It is signed with its own key, for a server, and is no certificate authority.
	if err := leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature); err != nil {
		t.Errorf("signature: %v", err)
	}
	if key, isECDSA := leaf.PublicKey.(*ecdsa.PublicKey); !isECDSA || key.Curve.Params().BitSize != 256 {
		t.Errorf("public key %T, expected ECDSA with 256 bit", leaf.PublicKey)
	}
	if leaf.IsCA || !slices.Equal(leaf.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}) || leaf.KeyUsage != x509.KeyUsageDigitalSignature {
		t.Errorf("authority %v, usage %v and %v", leaf.IsCA, leaf.ExtKeyUsage, leaf.KeyUsage)
	}
	if leaf.SerialNumber.BitLen() < 64 {
		t.Errorf("serial number of %d bit, expected a random one", leaf.SerialNumber.BitLen())
	}

	// The folder holds the certificate and its key. The folder and the key are for their owner only; Windows has no such modes.
	if entries, _ := os.ReadDir(folder); len(entries) != 2 {
		t.Errorf("%d files in the folder, expected 2", len(entries))
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(filepath.Join(folder, "certificate key.pem")); info.Mode().Perm() != 0600 {
			t.Errorf("mode %v of the key, expected 0600", info.Mode().Perm())
		}
		if info, _ := os.Stat(folder); info.Mode().Perm() != 0700 {
			t.Errorf("mode %v of the folder, expected 0700", info.Mode().Perm())
		}
	}

	// A server with the certificate is accepted by a client that trusts it, under the host name.
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "served") }))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}}
	server.StartTLS()
	defer server.Close()

	trusted := x509.NewCertPool()
	trusted.AddCert(leaf)

	for name, accepted := range map[string]bool{host: true, host + ".local": true, "other.example": false} {
		client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: trusted, ServerName: name}}}
		response, err := client.Get(server.URL)
		if err == nil {
			response.Body.Close()
		}
		if (err == nil) != accepted {
			t.Errorf("name %q: error %v, expected accepted %v", name, err, accepted)
		}
	}

	// The certificate is created once: loaded again it is the same.
	again, err := loadCertificate(folder)
	if err != nil || !slices.Equal(again.Certificate[0], certificate.Certificate[0]) {
		t.Errorf("loaded again: error %v, expected the same certificate", err)
	}

	// Another folder gets another certificate.
	other, err := loadCertificate(t.TempDir())
	if err != nil || slices.Equal(other.Certificate[0], certificate.Certificate[0]) {
		t.Errorf("another folder: error %v, expected another certificate", err)
	}
}

// TestLoadCertificateIncomplete checks that a folder with one of the two files is an error, and that the file is left as it is.
func TestLoadCertificateIncomplete(t *testing.T) {
	for _, missing := range []string{"certificate.pem", "certificate key.pem"} {
		folder := t.TempDir()
		if _, err := loadCertificate(folder); err != nil {
			t.Fatal(err)
		}

		if err := os.Remove(filepath.Join(folder, missing)); err != nil {
			t.Fatal(err)
		}
		entries, _ := os.ReadDir(folder)
		kept, _ := os.ReadFile(filepath.Join(folder, entries[0].Name()))

		if _, err := loadCertificate(folder); err == nil {
			t.Errorf("without %q: no error", missing)
		}

		entries, _ = os.ReadDir(folder)
		if after, _ := os.ReadFile(filepath.Join(folder, entries[0].Name())); len(entries) != 1 || !slices.Equal(after, kept) {
			t.Errorf("without %q: %d files in the folder, expected the other file as it was", missing, len(entries))
		}
	}

	// A file that is no certificate is an error as well.
	folder := t.TempDir()
	os.WriteFile(filepath.Join(folder, "certificate.pem"), []byte("no certificate"), 0644)
	os.WriteFile(filepath.Join(folder, "certificate key.pem"), []byte("no key"), 0600)
	if _, err := loadCertificate(folder); err == nil {
		t.Error("files that are no certificate: no error")
	}
}
