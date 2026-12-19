package managercontrol

import (
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	clientTextRunes          = 4000
	clientToolResultRunes    = 400
	clientResultPreviewRunes = 200
)

func (c *controller) subagentText(role, text string) (string, bool) {
	width := clientTextRunes
	if role == controllerapi.MessageRoleTool {
		width = clientToolResultRunes
	}

	return c.app.backend.ClientText(text, width)
}

// sessionInputInfo names the sender from host-stamped source and attributes,
// and masks every text that is not the human's.
func (c *controller) sessionInputInfo(row sessionstore.SessionInput) controllerapi.SessionInputInfo {
	text := row.Content
	senderName := row.SenderName

	if row.Source != sessionwire.InputSourceUser {
		text = c.app.backend.MaskClientText(text)
		senderName = c.app.backend.MaskClientText(senderName)
	}

	info := controllerapi.SessionInputInfo{
		ID:         row.ID,
		SessionID:  row.SessionID,
		Text:       text,
		ReceivedAt: row.ReceivedAt,
		State:      string(row.State),
		SenderName: senderName,
	}
	for _, file := range row.Files {
		info.Files = append(info.Files, controllerapi.FileInfo{Path: file.Path, Size: file.Size})
	}

	switch {
	case row.SenderApp != "":
		info.Sender = controllerapi.InputSenderApp
		info.SenderID = row.SenderApp
	case row.SenderSessionID > 0:
		info.Sender = controllerapi.InputSenderSession
		info.SenderSessionID = row.SenderSessionID
	case row.Source == sessionwire.InputSourceSchedule:
		info.Sender = controllerapi.InputSenderSchedule
	case row.Source == sessionwire.InputSourceUser:
		info.Sender = controllerapi.InputSenderHuman
		info.SenderID = deliveryAuthor(row.DeliveryKey)
	default:
		info.Sender = controllerapi.InputSenderSession
	}

	return info
}
