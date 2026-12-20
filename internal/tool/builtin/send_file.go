package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/pilat/coagent/internal/humanize"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/tool"
)

const (
	maxSentFileBytes    = 50_000_000
	decimalMegabyte     = 1_000_000
	sendFileDescription = `Sends one file to the user in the chat or app where they follow this session.
Use it when the user asks for a file, or when the result is a file they should open.
The user gets the file as it is now; later changes are not sent. At most 50 MB. One call per file.
The file_path can be absolute or relative to the working directory.`
)

var _ tool.Tool = (*sendFileTool)(nil)

type sendFileTool struct {
	workDir   string
	access    *safefile.Access
	projectID int64
	sessionID int64
	checker   SentFileChecker
}

type sendFileParams struct {
	FilePath string `json:"file_path"`
}

func newSendFileTool(
	workDir string,
	access *safefile.Access,
	projectID int64,
	sessionID int64,
	checker SentFileChecker,
) *sendFileTool {
	return &sendFileTool{
		workDir:   workDir,
		access:    access,
		projectID: projectID,
		sessionID: sessionID,
		checker:   checker,
	}
}

func (t *sendFileTool) ID() string          { return "send_file" }
func (t *sendFileTool) Description() string { return sendFileDescription }
func (t *sendFileTool) ParallelSafe() bool  { return false }

func (t *sendFileTool) PromptDeclaration() tool.PromptDeclaration {
	return tool.PromptDeclaration{Group: tool.PromptGroupFiles, Order: 8, Description: "send a file to the user"}
}

func (t *sendFileTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"file_path": {
				"type": "string",
				"description": "The file to send"
			}
		},
		"required": ["file_path"]
	}`)
}

func (t *sendFileTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	var p sendFileParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.FilePath == "" {
		return nil, errors.New("file_path is required")
	}

	path := resolvePath(t.workDir, p.FilePath)

	lockPath := path
	if t.access != nil {
		resolved, err := t.access.Resolve(path)
		if err != nil {
			return nil, fmt.Errorf("authorize read path: %w", err)
		}

		lockPath = resolved.Canonical
	}

	content, err := t.lockedRead(path, lockPath)
	if err != nil {
		return nil, err
	}

	if err := t.checkContent(ctx, content); err != nil {
		return nil, err
	}

	file, err := sessionfile.SaveSent(t.projectID, t.sessionID, path, content)
	if err != nil {
		return nil, fmt.Errorf("save sent file: %w", err)
	}

	name := filepath.Base(file.Path)
	size := humanize.FormatSize(file.Size)
	text := fmt.Sprintf("📎 %s (%s) → %s", name, size, file.Path)

	return &tool.Result{
		Output: fmt.Sprintf("Sent %s (%s).", name, size),
		SentFiles: []tool.SentFile{{
			Path: file.Path,
			Size: file.Size,
			Text: text,
		}},
	}, nil
}

func (t *sendFileTool) read(path string) ([]byte, error) {
	file, info, err := openRegularFile(path, t.access, t.ID())
	if err != nil {
		return nil, err
	}

	defer file.Close()

	if info.Size() > maxSentFileBytes {
		return nil, sentFileSizeError(path, info.Size())
	}

	content, err := io.ReadAll(io.LimitReader(file, maxSentFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	if len(content) > maxSentFileBytes {
		return nil, sentFileSizeError(path, int64(len(content)))
	}

	if len(content) == 0 {
		return nil, fmt.Errorf("not sent: %s is empty", filepath.Base(path))
	}

	return content, nil
}

func (t *sendFileTool) lockedRead(path, lockPath string) ([]byte, error) {
	unlock := lockFileRead(lockPath)
	defer unlock()

	return t.read(path)
}

func (t *sendFileTool) checkContent(ctx context.Context, content []byte) error {
	if t.checker == nil {
		return errors.New("sent file checker is unavailable")
	}

	found, err := t.checker.SentFileHasSecret(ctx, t.sessionID, content)
	if err != nil {
		return fmt.Errorf("check sent file: %w", err)
	}

	if found {
		return errors.New(
			"not sent: the file contains a credential from coagent's configuration; remove it and send the file again",
		)
	}

	return nil
}

func registerSendFile(registry *tool.Registry, cfg StackConfig, access *safefile.Access) {
	if rootSessionID(cfg) != cfg.SessionID {
		return
	}

	registry.Register(newSendFileTool(cfg.Tree.WorkDir, access, cfg.ProjectID, cfg.SessionID, cfg.SentFiles))
}

func sentFileSizeError(path string, size int64) error {
	return fmt.Errorf(
		"not sent: %s is %.1fMB and send_file takes at most %dMB; make it smaller, or tell the user its path",
		filepath.Base(path),
		float64(size)/decimalMegabyte,
		maxSentFileBytes/decimalMegabyte,
	)
}
