/*
File Name:  Password.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The password of the web page: how it is stored, checked and set. The password itself is not stored. What is stored is a key
derived from it with PBKDF2 and a random salt.
*/

package main

import (
	"bufio"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	passwordFile       = "password"      // Name of the file in the data folder.
	passwordScheme     = "pbkdf2-sha256" // PBKDF2 with HMAC-SHA256.
	passwordIterations = 600000          // Count of iterations for a new password.
	passwordSaltSize   = 16              // Bytes of the random salt.
	passwordKeySize    = 32              // Bytes of the derived key.
)

// hashPassword returns the line that is stored for a password: the scheme, the count of iterations, the salt and the key
// derived from the password, separated by colons.
func hashPassword(password string, salt []byte, iterations int) (string, error) {
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, passwordKeySize)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s:%d:%s:%s", passwordScheme, iterations, hex.EncodeToString(salt), hex.EncodeToString(key)), nil
}

// checkPassword tells whether a password is the one of the stored line.
func checkPassword(stored, password string) bool {
	parts := strings.Split(stored, ":")
	if len(parts) != 4 || parts[0] != passwordScheme {
		return false
	}

	iterations, err1 := strconv.Atoi(parts[1])
	salt, err2 := hex.DecodeString(parts[2])
	key, err3 := hex.DecodeString(parts[3])
	if err1 != nil || err2 != nil || err3 != nil || iterations <= 0 {
		return false
	}

	derived, err := pbkdf2.Key(sha256.New, password, salt, iterations, passwordKeySize)
	if err != nil {
		return false
	}

	return subtle.ConstantTimeCompare(derived, key) == 1
}

// readStoredPassword returns the stored line of the data folder. It is empty if no password is set.
func readStoredPassword(folder string) (string, error) {
	data, err := os.ReadFile(filepath.Join(folder, passwordFile))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(data)), nil
}

// storePassword stores a password in the data folder. The file is readable by its owner only.
func storePassword(folder, password string) error {
	salt := make([]byte, passwordSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return err
	}

	stored, err := hashPassword(password, salt, passwordIterations)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}

	// The file is written under another name and renamed, so that the stored password is the old one or the new one.
	name := filepath.Join(folder, passwordFile)
	if err := os.WriteFile(name+".new", []byte(stored+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}

// readNewPassword asks for a new password on the terminal, twice and without showing it. From an input that is no terminal
// it reads one line.
func readNewPassword(input *os.File, output io.Writer) (string, error) {
	reader := bufio.NewReader(input)

	readLine := func(prompt string) (string, error) {
		fmt.Fprint(output, prompt)
		line, err := reader.ReadString('\n')
		if err != nil && (err != io.EOF || line == "") {
			return "", fmt.Errorf("read the password: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	echoOn, terminal := echoOff(input)
	if !terminal {
		return readLine("")
	}
	defer echoOn()

	password, err := readLine("New password: ")
	fmt.Fprintln(output)
	if err != nil {
		return "", err
	}

	repeated, err := readLine("Repeat it: ")
	fmt.Fprintln(output)
	if err != nil {
		return "", err
	}

	if repeated != password {
		return "", errors.New("the two entries differ")
	}
	return password, nil
}

// setPassword asks for a new password and stores it in the data folder.
func setPassword(folder string, input *os.File, output io.Writer) error {
	password, err := readNewPassword(input, output)
	if err != nil {
		return err
	}
	if password == "" {
		return errors.New("the password is empty")
	}

	if err := storePassword(folder, password); err != nil {
		return err
	}

	fmt.Fprintln(output, "The password is set.")
	return nil
}
