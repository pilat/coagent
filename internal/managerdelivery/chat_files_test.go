package managerdelivery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatLoop_FileRowUsesTheFileTransport(t *testing.T) {
	t.Parallel()

	for _, class := range []SendClass{SendOK, SendTransient, SendRowPermanent, SendChatFailure} {
		for _, entry := range []bool{false, true} {
			t.Run(string(rune('0'+class))+map[bool]string{false: "/tail", true: "/entry"}[entry], func(t *testing.T) {
				t.Parallel()

				fake := newChatFake()
				fake.entered = !entry
				fake.rows[7] = []ChatRow{{
					ID: 1, Type: "message", Content: "file notice",
					File: &ChatFile{Path: "/copy/report.txt", Size: 6},
				}}
				if entry {
					fake.results = append(fake.results, SendResult{})
				}

				fake.results = append(fake.results, SendResult{Class: class, Reason: "refused"})
				w := NewChat(fake, fake).(*chatLoop)
				w.pass(t.Context())
				require.Len(t, fake.files, 1)
				assert.Equal(t, fake.rows[7][0].File, fake.files[0].File)
				assert.Contains(t, fake.sent, "**#7 project - 7**")
				assert.NotContains(t, fake.sent, "file notice")
				if class == SendOK || class == SendRowPermanent {
					assert.EqualValues(t, 1, fake.cursor)
				} else {
					assert.Zero(t, fake.cursor)
				}

				if class == SendRowPermanent {
					assert.Contains(t, fake.sent, "⚠ output #1 not delivered: refused")
				}
			})
		}
	}
}

func TestChatLoop_FilePanicRemainsTransient(t *testing.T) {
	t.Parallel()

	fake := newChatFake()
	fake.rows[7] = []ChatRow{{ID: 1, Type: "message", File: &ChatFile{Path: "/copy/file"}}}
	w := NewChat(fake, chatSendFunc(func(context.Context, string) SendResult { panic("upload failed") })).(*chatLoop)
	assert.Positive(t, w.pass(t.Context()))
	assert.Zero(t, fake.cursor)
}
