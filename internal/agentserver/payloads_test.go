package agentserver

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestPayloadsSurviveTheWire(t *testing.T) {
	for _, overHTTP := range []bool{false, true} {
		name := "inprocess"
		if overHTTP {
			name = "http"
		}

		t.Run(name, func(t *testing.T) {
			for _, filled := range []bool{false, true} {
				t.Run(map[bool]string{false: "zero", true: "filled"}[filled], func(t *testing.T) {
					roundTripPayloads(t, overHTTP, filled)
				})
			}
		})
	}
}

func TestCommitPayloadsKeepEveryField(t *testing.T) {
	t.Parallel()
	for _, filled := range []bool{false, true} {
		t.Run(map[bool]string{false: "zero", true: "filled"}[filled], func(t *testing.T) {
			t.Parallel()
			for _, payload := range []any{&sessionwire.Commit{}, &sessionwire.CommitResult{}} {
				shape := reflect.TypeOf(payload)
				requirePayloadJSONTags(t, shape)
				if filled {
					fillPayload(t, reflect.ValueOf(payload).Elem())
				}

				encoded, err := json.Marshal(payload)
				require.NoError(t, err)
				decoded := reflect.New(shape.Elem()).Interface()
				require.NoError(t, json.Unmarshal(encoded, decoded))
				assert.Equal(t, payload, decoded)
			}
		})
	}
}

func roundTripPayloads(t *testing.T, overHTTP, filled bool) {
	t.Helper()
	var commit sessionwire.Commit
	var result sessionwire.CommitResult
	var input sessionwire.InboxInput
	var message transcript.Message
	var state sessionwire.CompletionCheckState
	var read sessionwire.FileReadRecord
	var notification sessionevent.Notification
	var request llmwire.Request
	var response llmwire.Response
	var process sessionwire.Process
	var end sessionwire.ProcessEnd
	for _, payload := range []any{&commit, &result, &input, &message, &state, &read, &notification, &request, &response} {
		requirePayloadJSONTags(t, reflect.TypeOf(payload))
	}
	for _, payload := range []any{&commit, &result, &input, &message, &state, &read, &notification, &request, &response, &process, &end} {
		if filled {
			fillPayload(t, reflect.ValueOf(payload).Elem())
		}
	}

	end.State = sessionwire.ProcessStateCompleted
	commit.SessionID = 1
	commit.ToolOutputs = nil
	commit.ClosesRun = false
	commit.Accept = []sessionwire.Accept{{
		InputID: 7,
		State:   sessionwire.InputStateAccepted,
		Content: "human text",
		LinkRef: -1,
	}}
	if len(commit.Messages) == 0 {
		commit.Messages = []*transcript.Message{{Role: llmwire.RoleAssistant, Content: "answer"}}
	}

	commit.Outputs = []sessionwire.Output{{
		Type:       sessionwire.OutputMessage,
		Content:    "answer",
		MessageRef: 0,
		Phase:      sessionwire.OutputPhaseFinal,
	}}
	commit.Unfired.Outputs = nil
	result.OpenCommand = ""
	notification.Type = sessionevent.NotifyMessage
	wantCommit := commit
	wantCommit.RootID = 1
	wantCommit.Mode = sessionwire.CommitLoop
	store := &protocolStore{
		result: &result,
		inputs: []*sessionwire.InboxInput{{
			ID:         7,
			SessionID:  1,
			Source:     sessionwire.InputSourceUser,
			State:      sessionwire.InputStatePending,
			RawContent: "human text",
		}},
		messages: []*transcript.Message{&message},
		state:    &state,
		read:     read,
	}
	notifications := make(chan sessionevent.Notification, 1)
	process.Command = ""
	processes := &protocolProcesses{process: process}
	server := New(store, eventFunc(func(id int64, event sessionevent.Notification) {
		assert.Equal(t, int64(1), id)
		notifications <- event
	}), processes, nil, nil, nil, nil, nil, nil, nil, nil)
	model := &protocolModel{response: &response}
	server.OpenRun(1, ModelChoice{Model: request.Model, Effort: request.Effort, Client: model})
	client := agentclient.New(protocolTransport(t, server, overHTTP), server.Open(1))
	gotProcess, err := client.GetProcess(t.Context(), process.SessionID, process.ID)
	require.NoError(t, err)
	assert.Equal(t, process, gotProcess)
	gotProcess, err = client.FinalizeProcess(t.Context(), process.SessionID, process.ID, end)
	require.NoError(t, err)
	assert.Equal(t, process, gotProcess)
	assert.Equal(t, end, processes.end)
	gotResponse, err := client.Model(1).Chat(t.Context(), request)
	require.NoError(t, err)
	model.request.Model, model.request.Effort = request.Model, request.Effort
	assert.Equal(t, request, model.request)
	assert.Equal(t, &response, gotResponse)
	data, err := json.Marshal(request)
	require.NoError(t, err)
	for _, slot := range request.ImageSlots() {
		if len(slot.Data) > 0 {
			assert.NotContains(t, string(data), string(slot.Data))
			assert.NotContains(t, string(data), base64.StdEncoding.EncodeToString(slot.Data))
		}
	}
	gotResult, err := client.Commit(t.Context(), commit)
	require.NoError(t, err)
	assert.Equal(t, wantCommit, store.recordedCommit())
	assert.Equal(t, &result, gotResult)
	store.inputs = []*sessionwire.InboxInput{&input}
	gotInputs, err := client.ListPending(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, store.inputs, gotInputs)
	gotMessages, err := client.LoadActiveMessages(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, store.messages, gotMessages)
	gotState, err := client.LoadCompletionCheckState(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, &state, gotState)
	gotRead, found, err := client.LookupRead(t.Context(), 1, "file")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, read, gotRead)
	store.resetRead()
	require.NoError(t, client.RecordRead(t.Context(), 1, "file", read))
	assert.Equal(t, read, store.recordedRead())
	client.Events(1).Emit(notification)
	select {
	case got := <-notifications:
		assert.Equal(t, notification, got)
	default:
		t.Fatal("Emit returned without the notification reaching the server")
	}
}

func fillPayload(t *testing.T, value reflect.Value) {
	t.Helper()
	if value.Type() == reflect.TypeFor[sessionwire.OutputType]() {
		value.SetString(string(sessionwire.OutputMessage))
		return
	}

	if value.Type() == reflect.TypeFor[sessionwire.SessionStatus]() {
		value.SetString(string(sessionwire.SessionStatusActive))
		return
	}

	if value.Type() == reflect.TypeFor[json.RawMessage]() {
		value.SetBytes([]byte(`{"sample":1}`))
		return
	}
	if value.Type() == reflect.TypeFor[[]byte]() {
		value.SetBytes([]byte("sample bytes"))
		return
	}

	if value.Type() == reflect.TypeFor[time.Time]() {
		value.Set(reflect.ValueOf(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
		return
	}

	kind := value.Kind()
	if kind == reflect.Struct {
		fillStruct(t, value)
		return
	}

	if kind == reflect.Pointer {
		value.Set(reflect.New(value.Type().Elem()))
		fillPayload(t, value.Elem())
		return
	}

	if kind == reflect.Slice {
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		fillPayload(t, value.Index(0))
		return
	}

	if kind == reflect.String {
		value.SetString("sample")
		return
	}

	if kind == reflect.Bool {
		value.SetBool(true)
		return
	}

	if kind == reflect.Int || kind == reflect.Int8 || kind == reflect.Int16 ||
		kind == reflect.Int32 || kind == reflect.Int64 {
		value.SetInt(1)
		return
	}

	if kind == reflect.Float32 || kind == reflect.Float64 {
		value.SetFloat(1.25)
		return
	}

	if kind == reflect.Map {
		value.Set(reflect.MakeMap(value.Type()))
		key := reflect.New(value.Type().Key()).Elem()
		item := reflect.New(value.Type().Elem()).Elem()
		fillPayload(t, key)
		fillPayload(t, item)
		value.SetMapIndex(key, item)
		return
	}

	if kind == reflect.Interface {
		value.Set(reflect.ValueOf(float64(1)))
		return
	}

	t.Fatalf("unsupported payload kind %s of %s", value.Kind(), value.Type())
}

func fillStruct(t *testing.T, value reflect.Value) {
	t.Helper()
	for i := range value.NumField() {
		field := value.Type().Field(i)
		require.True(t, field.IsExported(), "unsupported private field %s.%s", value.Type(), field.Name)
		if field.Tag.Get("json") == "-" {
			value.Field(i).SetBytes([]byte("image pixels outside JSON"))
			continue
		}
		fillPayload(t, value.Field(i))
	}
}

func requirePayloadJSONTags(t *testing.T, shape reflect.Type) {
	t.Helper()
	if shape == reflect.TypeFor[time.Time]() {
		return
	}
	if shape.Kind() == reflect.Pointer || shape.Kind() == reflect.Slice || shape.Kind() == reflect.Array {
		requirePayloadJSONTags(t, shape.Elem())
		return
	}
	if shape.Kind() == reflect.Map {
		requirePayloadJSONTags(t, shape.Key())
		requirePayloadJSONTags(t, shape.Elem())
		return
	}
	if shape.Kind() != reflect.Struct {
		return
	}
	for field := range shape.Fields() {
		tag, present := field.Tag.Lookup("json")
		require.True(t, present, "missing JSON tag: %s.%s", shape, field.Name)
		if tag == "-" {
			require.Equal(t, reflect.TypeFor[llmwire.ImageRef](), shape)
			require.Equal(t, "Data", field.Name)
			continue
		}
		requirePayloadJSONTags(t, field.Type)
	}
}
