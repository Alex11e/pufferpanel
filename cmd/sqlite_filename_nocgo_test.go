//go:build !cgo

package main

import (
	"strings"
	"testing"
)

func TestSQLiteFilenameRequiresCGO(t *testing.T) {
	_, err := sqliteDatabaseFilename("test.db")
	if err == nil || !strings.Contains(err.Error(), "CGO") {
		t.Fatalf("expected a CGO error, got %v", err)
	}
}
