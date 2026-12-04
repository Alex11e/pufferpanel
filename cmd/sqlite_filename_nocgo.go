//go:build !cgo

package main

import "errors"

func sqliteDatabaseFilename(_ string) (string, error) {
	return "", errors.New("SQLite requires a build with CGO enabled")
}
