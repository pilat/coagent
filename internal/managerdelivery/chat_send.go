package managerdelivery

import (
	"context"
	"fmt"
)

func (w *chatLoop) deliverRow(ctx context.Context, focus int64, row ChatRow) SendResult {
	if row.Type == "session_opened" || row.Type == "session_replaced" {
		return SendResult{}
	}

	result := w.sendRow(ctx, focus, row)
	if result.Class != SendRowPermanent {
		return result
	}

	probe := w.send(ctx, fmt.Sprintf("⚠ output #%d not delivered: %s", row.ID, result.Reason))
	if probe.Class == SendRowPermanent {
		probe.Class = SendChatFailure
	}

	return probe
}

func (w *chatLoop) send(ctx context.Context, text string) SendResult {
	return guardSend(func() SendResult { return w.transport.Send(ctx, text) })
}

func (w *chatLoop) sendRow(ctx context.Context, focus int64, row ChatRow) SendResult {
	if row.File == nil {
		return w.send(ctx, chatRowText(focus, row))
	}

	header := chatRowHeader(focus, row)

	return guardSend(func() SendResult { return w.transport.SendFile(ctx, focus, row, header) })
}

func guardSend(send func() SendResult) SendResult {
	var result SendResult

	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				result = SendResult{Class: SendTransient, Reason: fmt.Sprintf("send panicked: %v", recovered)}
			}
		}()

		result = send()
	}()

	return result
}
