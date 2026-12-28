package netguard

import (
	"io"
	"sync"
)

// Stream is a connection whose sending direction can close independently.
type Stream interface {
	io.ReadWriteCloser
	CloseWrite() error
}

// Join streams both directions until both finish or either fails, then closes both connections.
func Join(a, b Stream) {
	defer closeBoth(a, b)

	var directions sync.WaitGroup

	directions.Go(func() { carry(a, b) })
	directions.Go(func() { carry(b, a) })
	directions.Wait()
}

func carry(to, from Stream) {
	if _, err := io.Copy(to, from); err != nil {
		closeBoth(to, from)
		return
	}

	if err := to.CloseWrite(); err != nil {
		closeBoth(to, from)
	}
}

func closeBoth(a, b Stream) {
	_ = a.Close()
	_ = b.Close()
}
