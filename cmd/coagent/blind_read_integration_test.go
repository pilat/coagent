//go:build integration && linux && amd64

package main

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestBlindfold_ReadsArgumentsAcrossPages(t *testing.T) {
	path := "/a/path/beside/a/page/boundary"
	fullPath := "/" + strings.Repeat("s", unix.SizeofSockaddrUnix-3)
	family := []byte{unix.AF_UNIX, 0}
	for _, test := range []struct {
		name     string
		call     int32
		argument []byte
		want     string
	}{
		{name: "ordinary path", call: unix.SYS_OPEN, argument: []byte(path + "\x00"), want: path},
		{name: "socket address", call: unix.SYS_CONNECT, argument: append(family, path+"\x00"...), want: path},
		{name: "socket address without NUL", call: unix.SYS_BIND, argument: append(family, fullPath...), want: fullPath},
	} {
		t.Run(test.name, func(t *testing.T) {
			page := os.Getpagesize()
			for start := page - len(test.argument) - 1; start <= page; start++ {
				requireBlindArgument(t, blindPages(t, 2), start, test.call, test.argument, test.want)
				if start+len(test.argument) <= page {
					requireBlindArgument(t, blindPages(t, 1), start, test.call, test.argument, test.want)
				}
			}
		})
	}
}

func requireBlindArgument(t *testing.T, memory []byte, start int, call int32, argument []byte, want string) {
	t.Helper()
	copy(memory[start:], argument)
	address := uint64(reflect.ValueOf(memory).Pointer()) + uint64(start)
	request := notification{
		Pid:  uint32(os.Getpid()),
		Nr:   call,
		Args: [6]uint64{address},
	}
	if call != unix.SYS_OPEN {
		request.Args = [6]uint64{0, address, uint64(len(argument))}
	}
	got, err := readName(request, pathCalls[call].paths[0])
	require.NoError(t, err, "at %d of %d mapped bytes", start, len(memory))
	require.Equal(t, want, got, "at %d of %d mapped bytes", start, len(memory))
}

// blindPages returns the mapped pages in front of an unmapped one, filled so that no NUL ends an argument by chance.
func blindPages(t *testing.T, mapped int) []byte {
	t.Helper()
	size := mapped * os.Getpagesize()
	memory, err := unix.Mmap(
		-1,
		0,
		size+os.Getpagesize(),
		unix.PROT_READ|unix.PROT_WRITE,
		unix.MAP_PRIVATE|unix.MAP_ANON,
	)
	require.NoError(t, err)
	address := reflect.ValueOf(memory).Pointer()
	unmapBlindPages(t, address+uintptr(size), os.Getpagesize())
	t.Cleanup(func() { unmapBlindPages(t, address, size) })
	copy(memory, bytes.Repeat([]byte("x"), size))
	return memory[:size]
}

// The runtime may reuse the hole at once, so unix.Munmap, which takes only the whole mapping, would unmap its memory.
func unmapBlindPages(t *testing.T, address uintptr, size int) {
	t.Helper()
	_, _, errno := unix.Syscall(unix.SYS_MUNMAP, address, uintptr(size), 0)
	require.Zero(t, errno)
}
