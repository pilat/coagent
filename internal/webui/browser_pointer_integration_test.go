//go:build integration

package webui

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// browserPointer moves the browser's own pointer and types over its debugging pipe: a scripted event
// changes neither :hover nor :focus-visible.
type browserPointer struct {
	commands *os.File
	replies  *bufio.Reader
	source   *os.File
	page     string
	last     int
}

// attachPointer must run before the browser starts, which inherits the pipe's far ends.
func attachPointer(t *testing.T, browser *exec.Cmd) *browserPointer {
	t.Helper()
	commandsIn, commands, err := os.Pipe()
	require.NoError(t, err)
	replies, repliesOut, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, end := range []*os.File{commandsIn, commands, replies, repliesOut} {
			_ = end.Close()
		}
	})

	browser.Args = append(browser.Args[:1:1], append([]string{"--remote-debugging-pipe"}, browser.Args[1:]...)...)
	browser.ExtraFiles = []*os.File{commandsIn, repliesOut}

	return &browserPointer{commands: commands, replies: bufio.NewReader(replies), source: replies}
}

func (p *browserPointer) call(method string, params map[string]any, result any) error {
	deadline := time.Now().Add(5 * time.Second)
	if err := p.source.SetReadDeadline(deadline); err != nil {
		return fmt.Errorf("bound %s reply: %w", method, err)
	}
	if err := p.commands.SetWriteDeadline(deadline); err != nil {
		return fmt.Errorf("bound %s command: %w", method, err)
	}
	p.last++
	command, err := json.Marshal(map[string]any{"id": p.last, "method": method, "params": params, "sessionId": p.page})
	if err != nil {
		return fmt.Errorf("encode %s: %w", method, err)
	}
	if p.page == "" {
		command = bytes.Replace(command, []byte(`,"sessionId":""`), nil, 1)
	}
	if _, err := p.commands.Write(append(command, 0)); err != nil {
		return fmt.Errorf("send %s: %w", method, err)
	}

	for time.Now().Before(deadline) {
		message, err := p.replies.ReadBytes(0)
		if err != nil {
			return fmt.Errorf("read the reply to %s: %w", method, err)
		}

		var reply struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(message[:len(message)-1], &reply); err != nil {
			return fmt.Errorf("decode the reply to %s: %w", method, err)
		}
		if reply.ID != p.last {
			continue
		}
		if reply.Error != nil {
			return fmt.Errorf("%s: %s", method, reply.Error)
		}

		return json.Unmarshal(reply.Result, result)
	}

	return fmt.Errorf("%s did not answer within 5s", method)
}

func (p *browserPointer) attachPage() error {
	var targets struct {
		TargetInfos []struct {
			TargetID string
			Type     string `json:"type"`
			URL      string `json:"url"`
		}
	}
	if err := p.call("Target.getTargets", map[string]any{}, &targets); err != nil {
		return err
	}
	for _, target := range targets.TargetInfos {
		if target.Type != "page" || !strings.HasPrefix(target.URL, "http://127.0.0.1") {
			continue
		}

		var attached struct {
			SessionID string
		}
		if err := p.call(
			"Target.attachToTarget",
			map[string]any{"targetId": target.TargetID, "flatten": true},
			&attached,
		); err != nil {
			return err
		}
		p.page = attached.SessionID

		return nil
	}

	return errors.New("the browser has no page to point at")
}

func (p *browserPointer) pressKey(key string) error {
	codes := map[string]int{"Tab": 9, "Enter": 13, "ArrowDown": 40, "Escape": 27, "Delete": 46}
	code, known := codes[key]
	if !known {
		return fmt.Errorf("unsupported probe key %q", key)
	}
	params := map[string]any{"type": "keyDown", "key": key, "code": key, "windowsVirtualKeyCode": code}
	if key == "Enter" {
		params["text"] = "\r"
	}
	if err := p.call("Input.dispatchKeyEvent", params, &struct{}{}); err != nil {
		return err
	}
	params["type"] = "keyUp"
	delete(params, "text")

	return p.call("Input.dispatchKeyEvent", params, &struct{}{})
}

// ServeHTTP moves the pointer or sends the keyboard input requested by the page.
func (p *browserPointer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var point struct {
		X, Y       float64
		Enter      bool
		Click      bool
		ClickCount int
		Key        string
		Text       string
	}
	err := json.NewDecoder(r.Body).Decode(&point)
	if err == nil && p.page == "" {
		err = p.attachPage()
	}
	if point.Enter {
		point.Key = "Enter"
	}
	if err == nil && point.Key != "" {
		err = p.pressKey(point.Key)
	}
	if err == nil && point.Text != "" {
		err = p.call("Input.insertText", map[string]any{"text": point.Text}, &struct{}{})
	}
	if err == nil && point.Key == "" && point.Text == "" {
		err = p.call(
			"Input.dispatchMouseEvent",
			map[string]any{"type": "mouseMoved", "x": point.X, "y": point.Y},
			&struct{}{},
		)
	}
	// A hand moves the mouse a little while it clicks.
	for _, step := range []struct {
		event string
		moved float64
	}{{"mousePressed", 0}, {"mouseMoved", 3}, {"mouseReleased", 3}} {
		if err != nil || !point.Click {
			break
		}
		err = p.call("Input.dispatchMouseEvent", map[string]any{
			"type":       step.event,
			"x":          point.X + step.moved,
			"y":          point.Y,
			"button":     "left",
			"buttons":    1,
			"clickCount": max(1, point.ClickCount),
		}, &struct{}{})
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
