package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/tool"
)

var _ tool.Tool = (*configReadTool)(nil)

type configReadTool struct {
	read      func(ctx context.Context, sessionID int64) (string, error)
	sessionID int64
}

// NewConfigRead shares config_edit's session grant without declaring another /config route.
func NewConfigRead(sessionID int64, configuration Configuration) tool.Tool {
	t := &configReadTool{sessionID: sessionID}
	if configuration != nil {
		t.read = configuration.ReadConfig
	}

	return t
}

func (t *configReadTool) ID() string { return tool.IDConfigRead }

func (t *configReadTool) ParallelSafe() bool { return true }

func (t *configReadTool) Description() string {
	return "Read the current complete configuration document verbatim before config_edit. " +
		"Requires the current user's /config turn, sharing config_edit's authority." +
		" A secret value shows as a placeholder such as <secret:0123456789ab>; copy it unchanged and the value stays."
}

func (t *configReadTool) Parameters() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
}

func (t *configReadTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var empty struct{}
	if err := json.Unmarshal(params, &empty); err != nil {
		return nil, fmt.Errorf("parse config read parameters: %w", err)
	}

	if !tool.ActivationGranted(ctx, t.sessionID, tool.IDConfigEdit, tool.ConfigCommand) {
		//nolint:staticcheck // The shared activation refusal is the authority contract.
		return nil, errors.New(noConfigActivationMessage)
	}

	if t.read == nil {
		return nil, errors.New("this daemon cannot read its configuration")
	}

	document, err := t.read(ctx, t.sessionID)
	if err != nil {
		return nil, err
	}

	return &tool.Result{Output: document}, nil
}
