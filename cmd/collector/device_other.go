//go:build !windows && !darwin

package main

import "context"

// Unsupported systems can preview usage only.
func localDeviceDigest(_ context.Context) string { return "" }
