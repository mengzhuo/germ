//go:build !windows

package main

func processMemory() (workingSet, peakWorkingSet uint64, ok bool) { return 0, 0, false }
