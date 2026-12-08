package telegram

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"

	coagentv1 "github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/humanize"
	"github.com/pilat/coagent/internal/logger"
)

// File transfers need a deadline independent of polling.
const attachmentTransferTimeout = 10 * time.Minute

type tgAttachment struct {
	fileID   string
	name     string
	mimeType string
	kind     string
}

func (m *Manager) handleAttachment(
	ctx context.Context,
	msg *telegramMessage,
	att *tgAttachment,
	sessionID int64,
) {
	log := logger.Ctx(ctx).Named("telegram.attachments")

	_ = m.sendTyping(ctx)

	path, size, err := m.uploadAttachment(ctx, sessionID, att)
	if err != nil {
		name := att.nameText("")
		log.Error("attachment_save_failed", zap.String("name", name), zap.Error(err))
		m.reply(ctx, "", "❌ Failed to save "+name+": "+err.Error())

		return
	}

	m.reply(ctx, "", fmt.Sprintf("📎 %s (%s) → %s", filepath.Base(path), humanize.FormatSize(size), path))
	m.handleSessionMessage(ctx, sessionID, "", msg.Caption, path)
}

func (m *Manager) uploadAttachment(ctx context.Context, sessionID int64, att *tgAttachment) (string, int64, error) {
	tgPath, err := m.getTelegramFilePath(ctx, att.fileID)
	if err != nil {
		return "", 0, fmt.Errorf("resolve file id: %w", err)
	}

	content, err := m.downloadAttachment(ctx, tgPath)
	if err != nil {
		return "", 0, fmt.Errorf("download attachment: %w", err)
	}

	saved, err := m.api.sessions.UploadFile(ctx, &coagentv1.UploadFileRequest{
		SessionId: sessionID, Name: att.nameText(tgPath), Content: content,
	})
	if err != nil {
		// The daemon's text is the refusal shown to the caller.
		return "", 0, fmt.Errorf("%w", err)
	}

	return saved.GetPath(), int64(len(content)), nil
}

func (a *tgAttachment) nameText(tgPath string) string {
	switch {
	case a.name != "":
		return a.name
	case a.kind == "photo":
		return "photo.jpg"
	case a.kind == "video":
		return "video.mp4"
	case a.kind == "audio" && a.mimeType != "":
		_, sub, _ := strings.Cut(a.mimeType, "/")
		sub, _, _ = strings.Cut(sub, ";")

		return "audio." + sub
	default:
		return "document" + filepath.Ext(tgPath)
	}
}

func attachmentOf(msg *telegramMessage) *tgAttachment {
	switch {
	case msg.Document != nil:
		d := msg.Document

		return &tgAttachment{
			fileID:   d.FileID,
			name:     d.FileName,
			mimeType: d.MimeType,
			kind:     "document",
		}
	case len(msg.Photo) > 0:
		// Albums arrive as N independent messages; pick the largest resolution.
		largest := msg.Photo[0]
		for _, p := range msg.Photo[1:] {
			if p.Width*p.Height > largest.Width*largest.Height {
				largest = p
			}
		}

		return &tgAttachment{fileID: largest.FileID, kind: "photo"}
	case msg.Video != nil:
		v := msg.Video

		return &tgAttachment{
			fileID:   v.FileID,
			name:     v.FileName,
			mimeType: v.MimeType,
			kind:     "video",
		}
	case msg.Audio != nil:
		a := msg.Audio

		return &tgAttachment{
			fileID:   a.FileID,
			name:     a.FileName,
			mimeType: a.MimeType,
			kind:     "audio",
		}
	default:
		return nil
	}
}

// The Bot API serves files up to 20 MB, bounding the bytes held in memory.
func (m *Manager) downloadAttachment(ctx context.Context, tgFilePath string) ([]byte, error) {
	url := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", m.cfg.BotToken, tgFilePath)

	dctx, cancel := context.WithTimeout(ctx, attachmentTransferTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(dctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build download request: %w", sanitizeTransportError(err))
	}

	resp, err := m.downloadClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download telegram file: %w", sanitizeTransportError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download failed with status %d", resp.StatusCode)
	}

	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read downloaded file: %w", err)
	}

	return content, nil
}
