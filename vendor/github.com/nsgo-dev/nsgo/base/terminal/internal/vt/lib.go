// Package vt adapts govt's pure-Go terminal emulator to NSGo's terminal API.
//
// Nothing here is safe for concurrent use: callers serialize calls on a
// Terminal and on objects derived from it.
package vt

import "github.com/mengzhuo/govt"

// Supported reports whether the pure-Go emulator is available.
const Supported = true

// Version is the emulator version govt reports over XTVERSION. It follows the
// library's own constant, which can lag the module tag: the v0.5.0 module
// still reports "0.4.1". Callers show the version programs see.
const Version = govt.Version

// Load retains the existing initialization boundary. There is no shared
// library to open; path is accepted for source compatibility.
func Load(path string) error { return nil }

// Loaded reports that the pure-Go emulator is linked into the process.
func Loaded() bool { return true }
