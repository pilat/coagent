package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
)

func TestReadFromAgent_InterruptedReadsStayQuiet(t *testing.T) {
	for _, kind := range []string{"closing", "cancelled", "no answer"} {
		t.Run(kind, func(t *testing.T) {
			h := operatorReadHarness(t, harnessOptions{})
			root := h.createRoot(nil)
			core, logs := observer.New(zap.WarnLevel)
			ctx, cancel := context.WithCancel(logger.ToContext(t.Context(), zap.New(core)))
			defer cancel()
			if kind == "closing" {
				h.mgr.life.close()
			}
			if kind == "cancelled" {
				cancel()
			}
			_, err := readFromAgent(ctx, h.mgr, root, func(context.Context, int64) (string, error) {
				return "", agentserver.ErrNoAnswer
			})
			require.ErrorIs(t, err, controllerapi.ErrUnavailable)
			assert.Empty(t, logs.All())
		})
	}
}
