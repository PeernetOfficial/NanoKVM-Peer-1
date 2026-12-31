/*
File Name:  Password_test.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestHashPassword checks the stored line against known results of PBKDF2 with HMAC-SHA256.
func TestHashPassword(t *testing.T) {
	tests := []struct {
		iterations int
		stored     string
	}{
		{1, "pbkdf2-sha256:1:73616c74:120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"},
		{2, "pbkdf2-sha256:2:73616c74:ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43"},
		{4096, "pbkdf2-sha256:4096:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"},
	}

	for _, test := range tests {
		stored, err := hashPassword("password", []byte("salt"), test.iterations)
		if err != nil || stored != test.stored {
			t.Errorf("%d iterations: stored line %q and error %v, expected %q", test.iterations, stored, err, test.stored)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	const stored = "pbkdf2-sha256:4096:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"

	tests := []struct {
		name     string
		stored   string
		password string
		correct  bool
	}{
		{"the password", stored, "password", true},
		{"another password", stored, "Password", false},
		{"the password with a space", stored, "password ", false},
		{"no password", stored, "", false},
		{"another count of iterations than stored", "pbkdf2-sha256:4095:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"another salt than stored", "pbkdf2-sha256:4096:73616c75:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"a key that is shorter", "pbkdf2-sha256:4096:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa9813", "password", false},
		{"a key that is longer", "pbkdf2-sha256:4096:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a5a", "password", false},
		{"a key that differs in its last byte", "pbkdf2-sha256:4096:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134b", "password", false},

		{"nothing stored", "", "", false},
		{"three parts", "pbkdf2-sha256:4096:73616c74", "password", false},
		{"five parts", stored + ":00", "password", false},
		{"another scheme", "pbkdf2-sha1:4096:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"no iterations", "pbkdf2-sha256:0:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"no iterations and the key of 1 iteration", "pbkdf2-sha256:0:73616c74:120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b", "password", false},
		{"more iterations than a number holds", "pbkdf2-sha256:99999999999999999999:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"the salt followed by what is no hex", "pbkdf2-sha256:4096:73616c74zz:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"the key followed by what is no hex", "pbkdf2-sha256:4096:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134azz", "password", false},
		{"negative iterations", "pbkdf2-sha256:-1:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"iterations that are no number", "pbkdf2-sha256:many:73616c74:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"a salt that is no hex", "pbkdf2-sha256:4096:salt:c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a", "password", false},
		{"a key that is no hex", "pbkdf2-sha256:4096:73616c74:key", "password", false},
		{"an empty key", "pbkdf2-sha256:4096:73616c74:", "password", false},
		{"an empty key and no password", "pbkdf2-sha256:4096:73616c74:", "", false},
	}

	for _, test := range tests {
		if correct := checkPassword(test.stored, test.password); correct != test.correct {
			t.Errorf("%s: %v, expected %v", test.name, correct, test.correct)
		}
	}
}

func TestStorePassword(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "data")

	// Nothing is stored in a folder that does not exist, or is empty.
	if stored, err := readStoredPassword(folder); stored != "" || err != nil {
		t.Fatalf("stored line %q and error %v, expected neither", stored, err)
	}

	if err := storePassword(folder, "correct horse"); err != nil {
		t.Fatal(err)
	}

	first, err := readStoredPassword(folder)
	if err != nil {
		t.Fatal(err)
	}

	// The stored line has the scheme, the count of iterations, a salt of 16 bytes and a key of 32 bytes.
	parts := strings.Split(first, ":")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" || parts[1] != "600000" || len(parts[2]) != 32 || len(parts[3]) != 64 {
		t.Fatalf("stored line %q", first)
	}
	if strings.Contains(first, "correct horse") {
		t.Errorf("the stored line %q holds the password", first)
	}
	if !checkPassword(first, "correct horse") || checkPassword(first, "correct horse ") {
		t.Errorf("the stored line %q does not check the password", first)
	}

	// The folder holds the one file, which ends with a line break.
	data, _ := os.ReadFile(filepath.Join(folder, "password"))
	if string(data) != first+"\n" {
		t.Errorf("file %q, expected the stored line and a line break", data)
	}
	if entries, _ := os.ReadDir(folder); len(entries) != 1 {
		t.Errorf("%d files in the folder, expected 1", len(entries))
	}

	// The file and the folder are for their owner only. Windows has no such modes.
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(filepath.Join(folder, "password")); info.Mode().Perm() != 0600 {
			t.Errorf("mode %v of the file, expected 0600", info.Mode().Perm())
		}
		if info, _ := os.Stat(folder); info.Mode().Perm() != 0700 {
			t.Errorf("mode %v of the folder, expected 0700", info.Mode().Perm())
		}
	}

	// A password stored again replaces the first one, with another salt.
	if err := storePassword(folder, "battery staple"); err != nil {
		t.Fatal(err)
	}

	second, _ := readStoredPassword(folder)
	if !checkPassword(second, "battery staple") || checkPassword(second, "correct horse") {
		t.Errorf("the stored line %q does not check the second password", second)
	}
	if strings.Split(second, ":")[2] == parts[2] {
		t.Errorf("the second password has the salt of the first one")
	}

	// The same password stored again has another salt and another key.
	if err := storePassword(folder, "battery staple"); err != nil {
		t.Fatal(err)
	}
	if third, _ := readStoredPassword(folder); third == second || !checkPassword(third, "battery staple") {
		t.Errorf("stored line %q after %q", third, second)
	}
}

// TestSetPassword checks the password read from an input that is no terminal, as one line.
func TestSetPassword(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		password string // the password that is set, empty for none
		err      string // part of the expected error
	}{
		{"a line", "secret\n", "secret", ""},
		{"a line without its end", "secret", "secret", ""},
		{"a line that ends as on Windows", "secret\r\n", "secret", ""},
		{"spaces are part of the password", "  two words \n", "  two words ", ""},
		{"only the first line", "first\nsecond\n", "first", ""},
		{"an empty line", "\n", "", "the password is empty"},
		{"nothing", "", "", "read the password"},
	}

	for _, test := range tests {
		folder := t.TempDir()

		inputFile := filepath.Join(t.TempDir(), "input")
		if err := os.WriteFile(inputFile, []byte(test.input), 0600); err != nil {
			t.Fatal(err)
		}
		input, err := os.Open(inputFile)
		if err != nil {
			t.Fatal(err)
		}

		var output bytes.Buffer
		err = setPassword(folder, input, &output)
		input.Close()

		stored, _ := readStoredPassword(folder)

		if test.password == "" {
			if err == nil || !strings.Contains(err.Error(), test.err) || stored != "" || output.Len() != 0 {
				t.Errorf("%s: error %v, stored line %q and output %q, expected an error with %q", test.name, err, stored, output.String(), test.err)
			}
			continue
		}

		if err != nil || !checkPassword(stored, test.password) || checkPassword(stored, strings.TrimSpace(test.password)+"x") {
			t.Errorf("%s: error %v and stored line %q, expected the password %q", test.name, err, stored, test.password)
		}
		if output.String() != "The password is set.\n" {
			t.Errorf("%s: output %q", test.name, output.String())
		}
	}
}
