//go:build integration && linux && amd64

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

var errNoPath = errors.New("the call names no path")

// These layouts match the kernel's seccomp_notif and seccomp_notif_resp.
type notification struct {
	ID    uint64
	Pid   uint32
	Flags uint32
	Nr    int32
	Arch  uint32
	IP    uint64
	Args  [6]uint64
}

type verdict struct {
	ID    uint64
	Val   int64
	Error int32
	Flags uint32
}

type blindfold struct {
	listener      int
	server        int
	projects      []string
	names         []string
	valid         func(uint64) bool
	done          chan struct{}
	stop          chan struct{}
	mu            sync.Mutex
	known         map[processIdentity]side
	refused       []string
	agentUse      int
	agentProjects map[string]int
	creation      [][]string
	creationPaths []string
}

func (b *blindfold) run() {
	defer close(b.done)
	for {
		select {
		case <-b.stop:
			return
		default:
		}
		ready := []unix.PollFd{{Fd: int32(b.listener), Events: unix.POLLIN}}
		if _, err := unix.Poll(ready, 100); errors.Is(err, unix.EINTR) {
			continue
		}
		if ready[0].Revents == 0 {
			continue
		}
		if ready[0].Revents&unix.POLLIN == 0 {
			return
		}
		var request notification
		if !blindIoctl(b.listener, unix.SECCOMP_IOCTL_NOTIF_RECV, &request) {
			continue
		}
		answer := verdict{ID: request.ID, Flags: unix.SECCOMP_USER_NOTIF_FLAG_CONTINUE}
		if !b.allows(request) {
			answer.Flags = 0
			answer.Error = -int32(unix.ENOENT)
		}
		blindIoctl(b.listener, unix.SECCOMP_IOCTL_NOTIF_SEND, &answer)
	}
}

func (b *blindfold) allows(request notification) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	call := pathCalls[request.Nr]
	who := b.attribute(int(request.Pid))
	for _, at := range call.paths {
		locations, err := readPath(request, at)
		if errors.Is(err, errNoPath) {
			continue
		}
		if who == sideAgent {
			b.countAgentUse(locations)
			continue
		}
		if err != nil {
			return b.refuse(request, who, call, err.Error())
		}
		if who == sideUnknown {
			return b.refuse(request, who, call, locations[len(locations)-1])
		}
		if location := b.forbidden(who, call, request, locations); location != "" {
			return b.refuse(request, who, call, location)
		}
	}
	return true
}

func (b *blindfold) countAgentUse(locations []string) {
	for _, location := range b.used(locations) {
		b.agentUse++
		b.agentProjects[b.projectOf(location)]++
	}
}

// forbidden returns the last location the side may not use, or nothing.
func (b *blindfold) forbidden(who side, call pathCall, request notification, locations []string) string {
	end := locations[len(locations)-1]
	for _, location := range b.used(locations) {
		if !b.mayName(who, location) || location == end && !mayCall(who, call, request) {
			return location
		}
	}
	return ""
}

// used lists the locations inside a project, the last first; passing the project's own folder is no use of it.
func (b *blindfold) used(locations []string) []string {
	var used []string
	for index, location := range slices.Backward(locations) {
		project := b.projectOf(location)
		passing := index < len(locations)-1
		if project == "" || passing && location == project {
			continue
		}
		used = append(used, location)
	}
	return used
}

func (b *blindfold) refuse(request notification, who side, call pathCall, what string) bool {
	// A killed caller can no longer receive this refusal, so it is not a finding.
	valid := b.valid
	if valid == nil {
		valid = func(id uint64) bool { return blindIoctl(b.listener, unix.SECCOMP_IOCTL_NOTIF_ID_VALID, &id) }
	}
	if valid(request.ID) {
		b.refused = append(b.refused, fmt.Sprintf("%s: %s %s", who, call.name, what))
	}
	return false
}

func (b *blindfold) projectOf(path string) string {
	for _, project := range b.projects {
		if path == project || strings.HasPrefix(path, project+"/") {
			return project
		}
	}
	return ""
}

func (b *blindfold) mayName(who side, location string) bool {
	if who == sideCreation {
		return slices.ContainsFunc(b.creationPaths, func(allowed string) bool {
			return location == allowed || strings.HasPrefix(location, allowed+"/")
		})
	}
	if who != sideServer && who != sideBoxCheck {
		return false
	}
	return slices.Contains(b.projects, location) || slices.Contains(b.names, location)
}

func mayCall(who side, call pathCall, request notification) bool {
	if who == sideCreation {
		return true
	}
	if who == sideBoxCheck {
		return call.name == "look up" || call.name == "enter"
	}
	if who != sideServer {
		return false
	}
	return call.name == "look up" || call.name == "create directory" ||
		call.name == "open" && openFlags(request)&unix.O_PATH != 0
}

func blindIoctl[T any](listener int, request uintptr, value *T) bool {
	for {
		//nolint:gosec // The kernel fills or reads the seccomp structure through its address.
		_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(listener), request, uintptr(unsafe.Pointer(value)))
		if errno != unix.EINTR {
			return errno == 0
		}
	}
}
