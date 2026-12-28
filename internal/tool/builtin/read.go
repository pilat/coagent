package builtin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/tool"
)

const (
	defaultReadLimit = 2000
	maxLineLength    = 2000
	maxBytes         = 50 * 1024
	readDescription  = `Reads a file within the session's filesystem permissions.

Usage:
- The file_path parameter can be absolute or relative to the working directory
- By default, it reads up to 2000 lines starting from the beginning of the file
- You can optionally specify a line offset and limit for pagination (especially handy for long files)
- Any lines longer than 2000 characters will be truncated
- Each line is returned as "lineNum| content" (e.g., "42| some code here")
- Image files (jpeg, png, gif, webp, up to 3.75 MB) are returned as viewable image attachments; text-only tools cannot see them otherwise
- Other binary files cannot be read

Read the ranges needed for the current question. Group independent reads in one response; choose follow-up reads after inspecting the results.`
)

var (
	_ tool.Tool           = (*readTool)(nil)
	_ tool.HookNamed      = (*readTool)(nil)
	_ tool.PromptDeclarer = (*readTool)(nil)
)

type readParams struct {
	FilePath string `json:"file_path"`
	Offset   int    `json:"offset,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

type readTool struct {
	workDir string
	tracker FileReadTracker
}

func (t *readTool) ID() string          { return "read" }
func (t *readTool) ParallelSafe() bool  { return true }
func (t *readTool) Description() string { return readDescription }

func (t *readTool) HookName() tool.HookName { return tool.HookName{Name: "Read"} }

func (t *readTool) PromptDeclaration() tool.PromptDeclaration {
	return tool.PromptDeclaration{Group: tool.PromptGroupFiles, Order: 1, Description: "view file"}
}

func (t *readTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"file_path": {
				"type": "string",
				"description": "The path to the file to read"
			},
			"offset": {
				"type": "integer",
				"description": "The line number to start reading from (0-based)"
			},
			"limit": {
				"type": "integer",
				"description": "The number of lines to read (defaults to 2000)"
			}
		},
		"required": ["file_path"]
	}`)
}

func (t *readTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	log := logger.Ctx(ctx).Named("tool.read")

	p, err := t.parseReadParams(params, log)
	if err != nil {
		return nil, err
	}

	filePath := resolvePath(t.workDir, p.FilePath)
	canonicalPath := canonicalExistingPath(filePath)

	unlock := lockFileRead(canonicalPath)
	defer unlock()

	file, info, err := safefile.OpenRegular(filePath)
	if err != nil {
		return nil, fmt.Errorf("open read path: %w", err)
	}
	defer func() { _ = file.Close() }()

	if mime := sniffImageMIME(file); mime != "" {
		result, err := t.readImage(ctx, filePath, file, info, mime)
		if err != nil {
			return nil, err
		}

		if err := t.recordRead(ctx, p.FilePath); err != nil {
			return nil, err
		}

		return result, nil
	}

	if isBinaryReader(file, canonicalPath) {
		return nil, fmt.Errorf("cannot read binary file: %s", filePath)
	}

	if _, err := file.Seek(0, 0); err != nil {
		return nil, fmt.Errorf("rewind file: %w", err)
	}

	offset, limit := normalizeReadBounds(p.Offset, p.Limit)

	lines, total, truncated, err := scanReader(file, offset, limit)
	if err != nil {
		return nil, err
	}

	if err := t.recordRead(ctx, p.FilePath); err != nil {
		return nil, err
	}

	log.Debug("complete", zap.String("filePath", filePath), zap.Int("linesRead", len(lines)))

	return &tool.Result{
		Title:  relativeTitle(t.workDir, filePath),
		Output: formatReadOutput(lines, offset, total, truncated),
		Metadata: map[string]any{
			"lines":          len(lines),
			metaKeyTotal:     total,
			metaKeyTruncated: total > offset+len(lines) || truncated,
		},
	}, nil
}

func newReadTool(workDir string, tracker FileReadTracker) *readTool {
	return &readTool{workDir: workDir, tracker: tracker}
}

// recordRead runs under the caller's read lock.
func (t *readTool) recordRead(ctx context.Context, name string) error {
	if t.tracker == nil {
		return nil
	}

	path, record, err := recordFingerprint(t.workDir, name)
	if err != nil {
		return err
	}

	if err := t.tracker.RecordRead(ctx, path, record); err != nil {
		return fmt.Errorf("record read file: %w", err)
	}

	return nil
}

func (t *readTool) parseReadParams(params json.RawMessage, log *zap.Logger) (readParams, error) {
	var p readParams
	if err := json.Unmarshal(params, &p); err != nil {
		log.Warn("invalid_parameters", zap.Error(err))
		return p, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.FilePath == "" {
		log.Warn("empty_filepath")
		return p, errors.New("file_path is required")
	}

	log.Debug("executing", zap.String("filePath", p.FilePath), zap.Int("offset", p.Offset), zap.Int("limit", p.Limit))

	return p, nil
}

func normalizeReadBounds(offset, limit int) (int, int) {
	if offset < 0 {
		offset = 0
	}

	if limit <= 0 {
		limit = defaultReadLimit
	}

	return offset, limit
}

func relativeTitle(workDir, filePath string) string {
	if workDir == "" {
		return filePath
	}

	if rel, err := filepath.Rel(workDir, filePath); err == nil {
		return rel
	}

	return filePath
}

func scanReader(file *os.File, offset, limit int) ([]string, int, bool, error) {
	var bytesRead int
	var lines []string
	var totalLines int
	var truncatedByBytes bool

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		totalLines++

		if lineNum < offset {
			lineNum++
			continue
		}

		if len(lines) >= limit {
			lineNum++
			continue
		}

		line := scanner.Text()
		if len(line) > maxLineLength {
			line = line[:maxLineLength] + "..."
		}

		lineBytes := len(line) + 1 // +1 for newline
		if bytesRead+lineBytes > maxBytes {
			truncatedByBytes = true
			break
		}

		lines = append(lines, line)
		bytesRead += lineBytes
		lineNum++
	}

	if err := scanner.Err(); err != nil {
		return nil, 0, false, fmt.Errorf("error reading file: %w", err)
	}

	if truncatedByBytes {
		for scanner.Scan() {
			totalLines++
		}
	}

	return lines, totalLines, truncatedByBytes, nil
}

func formatReadOutput(lines []string, offset, totalLines int, truncatedByBytes bool) string {
	var output strings.Builder
	output.WriteString("<file>\n")

	for i, line := range lines {
		lineNumber := offset + i + 1
		fmt.Fprintf(&output, "%d| %s\n", lineNumber, line)
	}

	lastReadLine := offset + len(lines)
	hasMoreLines := totalLines > lastReadLine

	switch {
	case truncatedByBytes:
		fmt.Fprintf(&output, "\n(Output truncated at %d bytes. Use 'offset' parameter to read beyond line %d)",
			maxBytes, lastReadLine)
	case hasMoreLines:
		fmt.Fprintf(&output, "\n(File has more lines. Use 'offset' parameter to read beyond line %d)", lastReadLine)
	default:
		fmt.Fprintf(&output, "\n(End of file - total %d lines)", totalLines)
	}

	output.WriteString("\n</file>")

	return output.String()
}

// isBinaryFile checks if a file is binary by examining its contents.
func isBinaryFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}

	defer func() { _ = file.Close() }()

	return isBinaryReader(file, path)
}

func isBinaryReader(file *os.File, path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	binaryExts := map[string]bool{
		".zip": true, ".tar": true, ".gz": true, ".exe": true,
		".dll": true, ".so": true, ".class": true, ".jar": true,
		".war": true, ".7z": true, ".doc": true, ".docx": true,
		".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
		".odt": true, ".ods": true, ".odp": true, ".bin": true,
		".dat": true, ".obj": true, ".o": true, ".a": true,
		".lib": true, ".wasm": true, ".pyc": true, ".pyo": true,
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
		".bmp": true, ".ico": true, ".webp": true, ".mp3": true,
		".mp4": true, ".avi": true, ".mov": true, ".wav": true,
		".pdf": true,
	}

	if binaryExts[ext] {
		return true
	}

	// Check first 4KB for null bytes or high ratio of non-printable chars
	buf := make([]byte, 4096)

	n, err := file.Read(buf)
	if err != nil || n == 0 {
		return false
	}

	buf = buf[:n]

	nonPrintable := 0

	for _, b := range buf {
		if b == 0 {
			return true
		}

		if b < 9 || (b > 13 && b < 32) {
			nonPrintable++
		}
	}

	return float64(nonPrintable)/float64(n) > 0.3
}
