//go:build !integration || !linux || !amd64

package main

func runBlindMode() (bool, int) { return false, 0 }
