package agentclient

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (c *Client) HasBackgroundWakeSource(ctx context.Context, sessionID int64) (bool, error) {
	response, err := c.sessions.HasBackgroundWakeSource(
		ctx,
		&agentv1.HasBackgroundWakeSourceRequest{SessionId: sessionID},
	)
	if err != nil {
		return false, restoreError(err)
	}

	return response.GetHasSource(), nil
}

func (c *Client) HasOutstandingResponseRecovery(ctx context.Context, sessionID int64) (bool, error) {
	response, err := c.sessions.HasOutstandingResponseRecovery(
		ctx,
		&agentv1.HasOutstandingResponseRecoveryRequest{SessionId: sessionID},
	)
	if err != nil {
		return false, restoreError(err)
	}

	return response.GetOutstanding(), nil
}

func (c *Client) GetChildSessionStats(ctx context.Context, sessionID int64) (int, int, error) {
	response, err := c.sessions.GetChildSessionStats(ctx, &agentv1.GetChildSessionStatsRequest{SessionId: sessionID})
	if err != nil {
		return 0, 0, restoreError(err)
	}

	return int(response.GetCount()), int(response.GetIterations()), nil
}

func (c *Client) GetSessionTreeUsage(ctx context.Context, sessionID int64) (int, int, float64, error) {
	response, err := c.sessions.GetSessionTreeUsage(ctx, &agentv1.GetSessionTreeUsageRequest{SessionId: sessionID})
	if err != nil {
		return 0, 0, 0, restoreError(err)
	}

	return int(response.GetPromptTokens()), int(response.GetCompletionTokens()), response.GetCostUsd(), nil
}

func (c *Client) LookupRead(
	ctx context.Context,
	sessionID int64,
	path string,
) (sessionwire.FileReadRecord, bool, error) {
	response, err := c.sessions.LookupRead(ctx, &agentv1.LookupReadRequest{
		SessionId: sessionID,
		Path:      readLedgerPath(path),
	})
	if err != nil {
		return sessionwire.FileReadRecord{}, false, restoreError(err)
	}

	record, err := decode[sessionwire.FileReadRecord](response.GetRecord())

	return record, response.GetFound(), err
}

func (c *Client) RecordRead(
	ctx context.Context,
	sessionID int64,
	path string,
	record sessionwire.FileReadRecord,
) error {
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode file read: %w", err)
	}

	_, err = c.sessions.RecordRead(ctx, &agentv1.RecordReadRequest{
		SessionId: sessionID,
		Path:      readLedgerPath(path),
		Record:    data,
	})

	return restoreError(err)
}

// Quoting preserves invalid bytes outside the canonical absolute-path key space.
func readLedgerPath(path string) string {
	if utf8.ValidString(path) {
		return path
	}

	return strconv.Quote(path)
}
