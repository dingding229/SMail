//go:build !linux

package main

import "errors"

func readHidden(func() (string, error)) (string, error) {
	return "", errors.New("当前平台请使用 --password-stdin")
}
