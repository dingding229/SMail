//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

func readHidden(read func() (string, error)) (string, error) {
	fd := int(os.Stdin.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", errors.New("需要交互终端，或使用 --password-stdin")
	}
	mode := *old
	mode.Lflag &^= unix.ECHO
	if err = unix.IoctlSetTermios(fd, unix.TCSETS, &mode); err != nil {
		return "", errors.New("无法关闭终端回显")
	}
	defer unix.IoctlSetTermios(fd, unix.TCSETS, old)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-done:
		case <-sig:
			_ = unix.IoctlSetTermios(fd, unix.TCSETS, old)
			_ = os.Stdin.Close()
		}
	}()
	fmt.Fprint(os.Stderr, "请输入新密码（不会回显）：")
	defer fmt.Fprintln(os.Stderr)
	return read()
}
