//go:build !windows

package main

import "errors"

func systemProxy() (string, error) {
	return "", errors.New("Windows 手动代理仅在 Windows 可用")
}
