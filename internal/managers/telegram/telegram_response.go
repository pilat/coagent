package telegram

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type tgAPIResponse struct {
	OK          bool                  `json:"ok"`
	Result      json.RawMessage       `json:"result"`
	Description string                `json:"description"`
	ErrorCode   int                   `json:"error_code"`
	Parameters  *tgResponseParameters `json:"parameters"`
}

type tgResponseParameters struct {
	RetryAfter int `json:"retry_after"`
}

type tgAPIError struct {
	Method      string
	Description string
	ErrorCode   int
	RetryAfter  int // seconds; from a 429's parameters.retry_after, 0 when absent
}

func (e *tgAPIError) Error() string {
	if e.Description == "" {
		return fmt.Sprintf("telegram %s failed (code %d)", e.Method, e.ErrorCode)
	}

	return fmt.Sprintf("telegram %s failed (code %d): %s", e.Method, e.ErrorCode, e.Description)
}

func readTelegramResponse(resp *http.Response, method string, out any) error {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read telegram response: %w", err)
	}

	var parsed tgAPIResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		if isRetryableHTTPStatus(resp.StatusCode) {
			return &tgAPIError{
				Method:      method,
				Description: httpStatusDescription(resp),
				ErrorCode:   resp.StatusCode,
			}
		}

		return fmt.Errorf("parse telegram response: %w", err)
	}

	if isRetryableHTTPStatus(resp.StatusCode) {
		apiErr := &tgAPIError{
			Method:      method,
			Description: parsed.Description,
			ErrorCode:   resp.StatusCode,
		}
		if apiErr.Description == "" {
			apiErr.Description = httpStatusDescription(resp)
		}

		if parsed.Parameters != nil {
			apiErr.RetryAfter = parsed.Parameters.RetryAfter
		}

		return apiErr
	}

	if !parsed.OK {
		apiErr := &tgAPIError{Method: method, Description: parsed.Description, ErrorCode: parsed.ErrorCode}
		if parsed.Parameters != nil {
			apiErr.RetryAfter = parsed.Parameters.RetryAfter
		}

		return apiErr
	}

	if out == nil {
		return nil
	}

	if len(parsed.Result) == 0 || string(parsed.Result) == "null" {
		return nil
	}

	if err := json.Unmarshal(parsed.Result, out); err != nil {
		return fmt.Errorf("parse telegram result: %w", err)
	}

	return nil
}

func isRetryableHTTPStatus(status int) bool {
	return status == http.StatusTooManyRequests ||
		(status >= http.StatusInternalServerError && status < 600)
}

func httpStatusDescription(resp *http.Response) string {
	if resp.Status != "" {
		return resp.Status
	}

	return fmt.Sprintf("HTTP status %d", resp.StatusCode)
}
