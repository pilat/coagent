//go:build !linux

package coagenthome

import (
	"errors"
	"os"
)

func openWithoutLinks(string) (*os.File, error) {
	return nil, errors.New("reading global sources needs Linux")
}

func openWithoutLinksAt(int, string) (*os.File, error) {
	return nil, errors.New("reading global sources needs Linux")
}
