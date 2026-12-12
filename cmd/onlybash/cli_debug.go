package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/config"
)

// debugSpec is set by --debug[=filter]; openDebugLog reads it.
var debugSpec string

// openDebugLog starts --debug logging to path, or to a new file under
// ~/.onlybash/debug, and returns the path and a function that ends it.
func openDebugLog(path string) (string, func(), error) {
	if path == "" {
		dir := filepath.Join(config.Home(), "debug")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", nil, err
		}
		path = filepath.Join(dir, time.Now().Format("20060102-150405")+".log")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", nil, err
	}
	client.SetDebug(f, client.DebugFilter(debugSpec))
	return path, func() { client.SetDebug(nil, nil); _ = f.Close() }, nil
}
