//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	getStdHandle   = kernel32.NewProc("GetStdHandle")
	setConsoleMode = kernel32.NewProc("SetConsoleMode")
	getConsoleMode = kernel32.NewProc("GetConsoleMode")
)

const enableEcho = 0x8

// readSecretLine reads one line from the terminal with echo disabled.
// When stdin is redirected there is no console mode to change and the
// caller simply reads the next line.
func readSecretLine(prompt string) (string, error) {
	if prompt != "" {
		fmt.Fprint(os.Stderr, prompt)
	}
	handle, _, _ := getStdHandle.Call(^uintptr(9))
	var mode uint32
	if handle != 0 {
		r, _, _ := getConsoleMode.Call(handle, uintptr(unsafe.Pointer(&mode)))
		if r != 0 {
			if r, _, _ := setConsoleMode.Call(handle, uintptr(mode&^enableEcho)); r != 0 {
				defer setConsoleMode.Call(handle, uintptr(mode))
			}
		}
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	secret := strings.TrimRight(line, "\r\n")
	if secret == "" {
		return "", errors.New("empty passphrase")
	}
	return secret, nil
}
