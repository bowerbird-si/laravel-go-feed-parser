//go:build !linux

// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import "os"

// openCacheFileSafe opens name strictly within dir using os.OpenRoot (Go 1.24+),
// which rejects symlinks escaping dir atomically; callers also verify
// info.Mode().IsRegular() on the opened file descriptor.
func openCacheFileSafe(dir, name string) (*os.File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(name)
}
