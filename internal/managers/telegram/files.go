package telegram

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/managerdelivery"
)

const maxPhotoBytes = 10_000_000

func (t *outputTransport) SendFile(
	ctx context.Context,
	sessionID int64,
	row managerdelivery.ChatRow,
	caption string,
) managerdelivery.SendResult {
	content, err := t.manager.outputFile(ctx, sessionID, row)
	if err != nil {
		result := classifyDeliveryError(err)

		if ctx.Err() == nil && connect.CodeOf(err) != connect.CodeUnavailable {
			result.Class = managerdelivery.SendRowPermanent
		}

		return result
	}

	uploadCtx, cancel := context.WithTimeout(ctx, attachmentTransferTimeout)
	defer cancel()

	name := filepath.Base(row.File.Path)

	if photoFile(content) {
		err = t.manager.uploadFile(uploadCtx, "sendPhoto", "photo", name, caption, content)
		if err == nil || !isBadRequest(err) {
			return fileSendResult(ctx, uploadCtx, err)
		}
	}

	err = t.manager.uploadFile(uploadCtx, "sendDocument", "document", name, caption, content)

	return fileSendResult(ctx, uploadCtx, err)
}

func (m *Manager) outputFile(ctx context.Context, sessionID int64, row managerdelivery.ChatRow) ([]byte, error) {
	content := make([]byte, 0, row.File.Size)

	for {
		part, err := m.api.outputs.GetOutputFile(ctx, &coagentv1.GetOutputFileRequest{
			SessionId: sessionID,
			OutputId:  row.ID,
			Offset:    int64(len(content)),
			MaxBytes:  controllerapi.MaxOutputFileBytes,
		})
		if err != nil {
			return nil, asRefusal(err)
		}

		content = append(content, part.GetContent()...)
		if part.GetOmittedBytes() == 0 {
			return content, nil
		}

		if len(part.GetContent()) == 0 {
			return nil, errors.New("sent file read returned no bytes while bytes remain")
		}
	}
}

func (m *Manager) uploadFile(ctx context.Context, method, field, name, caption string, content []byte) error {
	body, contentType, err := fileUploadBody(m.effectiveChatID(), field, name, caption, content)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.methodURL(method), body)
	if err != nil {
		return fmt.Errorf("build telegram upload: %w", sanitizeTransportError(err))
	}

	req.Header.Set("Content-Type", contentType)

	resp, err := m.fileClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload telegram file: %w", sanitizeTransportError(err))
	}
	defer resp.Body.Close()

	return readTelegramResponse(resp, method, nil)
}

func fileUploadBody(chatID int64, field, name, caption string, content []byte) (*bytes.Buffer, string, error) {
	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	if err := writer.WriteField(tgKeyChatID, strconv.FormatInt(chatID, 10)); err != nil {
		return nil, "", fmt.Errorf("write telegram upload chat: %w", err)
	}

	if err := writer.WriteField(tgKeyCaption, textToTelegramHTML(caption)); err != nil {
		return nil, "", fmt.Errorf("write telegram upload caption: %w", err)
	}

	if err := writer.WriteField(tgKeyParseMode, tgParseModeHTML); err != nil {
		return nil, "", fmt.Errorf("write telegram upload parse mode: %w", err)
	}

	part, err := writer.CreateFormFile(field, name)
	if err != nil {
		return nil, "", fmt.Errorf("create telegram upload: %w", err)
	}

	if _, err := part.Write(content); err != nil {
		return nil, "", fmt.Errorf("write telegram upload: %w", err)
	}

	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("close telegram upload: %w", err)
	}

	return &body, writer.FormDataContentType(), nil
}

func isBadRequest(err error) bool {
	apiErr, ok := errors.AsType[*tgAPIError](err)

	return ok && apiErr.ErrorCode == http.StatusBadRequest
}

func photoFile(content []byte) bool {
	if len(content) > maxPhotoBytes {
		return false
	}

	switch llmwire.ImageMIME(content) {
	case llmwire.MimeImageJpeg, llmwire.MimeImagePng, llmwire.MimeImageWebp:
		return true
	default:
		return false
	}
}

func fileSendResult(ctx, uploadCtx context.Context, err error) managerdelivery.SendResult {
	if err == nil {
		return managerdelivery.SendResult{}
	}

	if errors.Is(uploadCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return managerdelivery.SendResult{
			Class: managerdelivery.SendRowPermanent,
			Reason: fmt.Sprintf(
				"Telegram did not take the file within %.0f minutes",
				attachmentTransferTimeout.Minutes(),
			),
		}
	}

	return classifyDeliveryError(err)
}
