package netguard

import (
	"errors"
	"net"
	"time"

	"go.uber.org/zap"
)

const acceptRetry = 100 * time.Millisecond

// ServeConns handles each accepted connection on its own goroutine until listener closes.
func ServeConns(listener net.Listener, log *zap.Logger, handle func(conn net.Conn) error) {
	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}

		if err != nil {
			log.Warn("accept", zap.Error(err))
			time.Sleep(acceptRetry)

			continue
		}

		go func() {
			defer func() {
				if value := recover(); value != nil {
					_ = conn.Close()

					log.Error("connection_panic", zap.Any("panic", value), zap.Stack("stack"))
				}
			}()

			if err := handle(conn); err != nil {
				log.Debug("connection_refused", zap.Error(err))
			}
		}()
	}
}
