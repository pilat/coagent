package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/localapi"
	"github.com/pilat/coagent/internal/logger"
)

// startBoxSocket binds one of the sockets that every box sees, before any agent starts.
func startBoxSocket(ctx context.Context, name string, serve func(net.Listener) error) error {
	path, err := coagenthome.Join(coagenthome.RuntimeDirName, name)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", name, err)
	}

	listener, err := localapi.ListenUnix(ctx, path)
	if err != nil {
		return fmt.Errorf("bind %s: %w", name, err)
	}

	log := logger.Ctx(ctx).Named("main.agent").With(zap.String("socket", name))

	go func() {
		defer func() {
			if value := recover(); value != nil {
				log.Error("box_socket_panic", zap.Any("panic", value), zap.Stack("stack"))
			}
		}()

		if err := serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("serve_boxes", zap.Error(err))
		}
	}()

	return nil
}
