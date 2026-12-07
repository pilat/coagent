package builtin

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/pilat/coagent/internal/tool"
)

var leadingSleep = regexp.MustCompile(`^\s*sleep[ \t]+(\d+)([smh]?)\s*(?:;|&&|\n|$)`)

// WaitGuard refuses timers while this session expects a background completion.
type WaitGuard interface {
	RefuseWait(ctx context.Context) error
}

func startsWithLongWait(command string) bool {
	match := leadingSleep.FindStringSubmatch(command)
	if match == nil {
		return false
	}

	unit := match[2]
	if unit == "" {
		unit = "s"
	}

	duration, err := time.ParseDuration(match[1] + unit)

	return err == nil && duration > tool.InTurnWaitLimit
}

func (t *bashTool) refuseLongWait(ctx context.Context, p bashParams) error {
	if t.waitGuard == nil || p.Background || !startsWithLongWait(p.Command) {
		return nil
	}

	// A shorter deadline ends the call inside the turn.
	if processDeadline(p.Timeout) < tool.InTurnWaitLimit {
		return nil
	}

	if err := t.waitGuard.RefuseWait(ctx); err != nil {
		return fmt.Errorf("this command starts with a long wait: %w", err)
	}

	return nil
}
