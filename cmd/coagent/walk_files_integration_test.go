//go:build integration && linux

package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/v1"
)

func (w *walkState) schedule(t *testing.T) {
	t.Helper()
	f := w.fixture
	w.c = f.root(t, "")
	c := w.c
	f.send(t, c, "e2e:schedule")
	f.await(t, c, "schedule-set")
	f.idle(t, c)
	require.Contains(t, walkToolResult(t, f, c, "walk-schedule"), "Schedule created:")
}

func (w *walkState) skill(t *testing.T) {
	t.Helper()
	f := w.fixture
	w.a = f.root(t, "")
	a := w.a
	f.send(t, a, "/skill walk e2e:skill")
	f.await(t, a, "skill-confirmed")
	f.idle(t, a)
	require.Contains(t, walkToolResult(t, f, a, "walk-skill"), "skill reference text")
}

func (w *walkState) upload(t *testing.T) {
	t.Helper()
	f := w.fixture
	a := w.a
	upload, err := f.sessions.UploadFile(t.Context(), &coagentv1.UploadFileRequest{
		SessionId: a, Name: "uploaded.txt", Content: []byte("uploaded text\n"),
	})
	require.NoError(t, err)
	_, err = f.sessions.SendInput(t.Context(), &coagentv1.SendInputRequest{
		SessionId: a, Text: "e2e:upload", IdempotencyKey: "walk-upload", FilePaths: []string{upload.GetPath()},
	})
	require.NoError(t, err)
	f.await(t, a, "upload-confirmed")
	f.idle(t, a)
	require.Contains(t, walkToolResult(t, f, a, "walk-upload"), "uploaded text")
}

func (w *walkState) sentFile(t *testing.T) {
	t.Helper()
	f := w.fixture
	a := w.a
	f.send(t, a, "e2e:sent")
	f.await(t, a, "sent-confirmed")
	f.idle(t, a)
	require.Contains(t, walkToolResult(t, f, a, "walk-make-file"), "file-created")
	walkToolResult(t, f, a, "walk-send-file")
	var sent int64
	for _, row := range f.rows[a] {
		if row.GetFile() != nil {
			sent = row.GetId()
		}
	}
	require.Positive(t, sent)
	response, err := f.outputs.GetOutputFile(t.Context(), &coagentv1.GetOutputFileRequest{
		SessionId: a, OutputId: sent, MaxBytes: 1024,
	})
	require.NoError(t, err)
	require.Equal(t, "project payload\n", string(response.GetContent()))
	require.Zero(t, response.GetOmittedBytes())
}

func (w *walkState) installPackage(t *testing.T) {
	t.Helper()
	f := w.fixture
	a := w.a
	f.send(t, a, "e2e:package")
	f.await(t, a, "package-confirmed")
	f.idle(t, a)
	require.Contains(t, walkToolResult(t, f, a, "walk-package"), "walk-installed-ok")
}

func (w *walkState) sharedPackage(t *testing.T) {
	t.Helper()
	f := w.fixture
	w.b = f.root(t, "")
	b := w.b
	f.send(t, b, "e2e:shared-package")
	f.await(t, b, "shared-package-confirmed")
	f.idle(t, b)
	require.Contains(t, walkToolResult(t, f, b, "walk-shared-package"), "walk-installed-ok")
}
