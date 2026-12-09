//go:build android && cgo && !debug

package main

import "errors"

var errNoProfiling = errors.New("CPU profiling is only available in debug builds")

// Release builds keep the actions so a consumer gets an error, not
// "unknown method", and carry no profiler.
func handleStartCpuProfile(string) error { return errNoProfiling }

func handleStopCpuProfile() (string, error) { return "", errNoProfiling }
