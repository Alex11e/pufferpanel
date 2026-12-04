//go:build cgo

package main

import (
	"fmt"

	"github.com/mattn/go-sqlite3"
)

func sqliteDatabaseFilename(connectionString string) (string, error) {
	conn, err := (&sqlite3.SQLiteDriver{}).Open(connectionString)
	if err != nil {
		return "", err
	}
	sqliteConn, ok := conn.(*sqlite3.SQLiteConn)
	if !ok {
		if err := conn.Close(); err != nil {
			return "", fmt.Errorf("unexpected SQLite connection type %T; close: %w", conn, err)
		}
		return "", fmt.Errorf("unexpected SQLite connection type %T", conn)
	}
	name := sqliteConn.GetFilename("")
	if err := conn.Close(); err != nil {
		return "", err
	}
	return name, nil
}
