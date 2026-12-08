package telegram

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

func (r *delayedTelegramRecorder) recordUpload(request *http.Request, method string) (*http.Response, error) {
	reader, err := request.MultipartReader()
	if err != nil {
		return nil, fmt.Errorf("decode upload: %w", err)
	}

	call := delayedTelegramCall{Method: method}

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("read upload part: %w", err)
		}

		content, err := io.ReadAll(part)
		if err != nil {
			return nil, fmt.Errorf("read upload content: %w", err)
		}

		switch part.FormName() {
		case "chat_id":
			call.ChatID, err = strconv.ParseInt(string(content), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("read upload chat: %w", err)
			}
		case "caption":
			call.Text = string(content)
		case "parse_mode":
			call.ParseMode = string(content)
		case "document", "photo":
			if method != "sendDocument" && part.FormName() == "document" ||
				method != "sendPhoto" && part.FormName() == "photo" {
				return nil, fmt.Errorf("wrong file field %s for %s", part.FormName(), method)
			}

			call.FileName, call.Content = part.FileName(), content
		default:
			return nil, fmt.Errorf("unexpected upload field %s", part.FormName())
		}
	}

	r.mu.Lock()
	r.calls = append(r.calls, call)
	response := `{"ok":true,"result":{"message_id":123}}`
	if len(r.uploadResponses) > 0 {
		response, r.uploadResponses = r.uploadResponses[0], r.uploadResponses[1:]
	}

	r.mu.Unlock()

	return harnessResponse(request, response), nil
}
