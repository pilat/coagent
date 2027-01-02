package managercontrol

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestCreateSession_RejectsCallerSuppliedReservedAttributes(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	for _, control := range []controllerapi.Controller{f.factory.ForManager("owner"), f.control(t, nil)} {
		for attribute, values := range map[string][]any{
			controllerapi.SessionAttributeSpawnedByApp: {"bot", float64(12), nil},
			controllerapi.SessionAttributeSpawnedBy:    {int64(12), float64(12), "12", nil},
			controllerapi.SessionAttributeOrchestrator: {true},
		} {
			for _, value := range values {
				_, err := control.CreateSession(t.Context(), controllerapi.SessionCreateData{
					WorkDir: f.p, Attributes: map[string]any{attribute: value},
				})
				require.EqualError(t, err, attribute+" attribute is reserved")
			}
		}
	}
	assert.Empty(t, f.backend.calls)
}

func TestCreateSession_RejectsCallerSuppliedContextOverhead(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	for _, control := range []controllerapi.Controller{f.factory.ForManager("owner"), f.control(t, nil)} {
		_, err := control.CreateSession(t.Context(), controllerapi.SessionCreateData{
			WorkDir:    f.p,
			Attributes: map[string]any{sessionwire.ContextOverheadAttribute: map[string]any{"system": 1}},
		})
		require.EqualError(t, err, "context_overhead attribute is reserved")
	}
	assert.Empty(t, f.backend.calls)
}

func TestAppRefusesHumanSettingsAndChat(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	id := f.root(t, f.p, nil)
	app := f.control(t, nil)
	calls := []struct {
		name, want, operation string
		call                  func() error
	}{
		{
			name:      "ListProviderModels",
			want:      "an app cannot ask a provider",
			operation: "list provider models",
			call: func() error {
				_, err := app.ListProviderModels(t.Context(), controllerapi.ProviderInfo{})
				return err
			},
		},
		{name: "SetSessionModel", want: "an app cannot change a session's model", call: func() error {
			return app.SetSessionModel(t.Context(), controllerapi.SessionSetModelData{SessionID: id, Model: "other"})
		}},
		{name: "SetSessionTitle", want: "an app cannot rename a session", call: func() error {
			return app.SetSessionTitle(t.Context(), "chat", id, "new title")
		}},
		{name: "CreateProject", want: "an app cannot create projects", call: func() error {
			_, err := app.CreateProject(t.Context(), controllerapi.ProjectCreateData{Name: "new"})
			return err
		}},
		{name: "OpenProjectChat", want: "an app cannot open a project's chat", call: func() error {
			_, err := app.OpenProjectChat(t.Context(), f.p)
			return err
		}},
		{name: "ListBoxes", want: "an app cannot list boxes", call: func() error {
			_, err := app.ListBoxes(t.Context())
			return err
		}},
		{name: "ListSecrets", want: "an app cannot list secrets", call: func() error {
			_, err := app.ListSecrets(t.Context())
			return err
		}},
		{name: "CreateBox", want: "an app cannot create boxes", operation: "create box", call: func() error {
			return app.CreateBox(t.Context(), f.p, "", false)
		}},
		{name: "StopBox", want: "an app cannot stop boxes", operation: "stop box", call: func() error {
			return app.StopBox(t.Context(), f.p, "")
		}},
		{name: "RemoveBox", want: "an app cannot remove boxes", operation: "remove box", call: func() error {
			return app.RemoveBox(t.Context(), f.p, "", true)
		}},
		{
			name:      "Configuration",
			want:      "an app cannot read the configuration",
			operation: "read configuration",
			call: func() error {
				_, err := app.Configuration(t.Context())
				return err
			},
		},
		{
			name:      "ChangeConfiguration",
			want:      "an app cannot change the configuration",
			operation: "change configuration",
			call: func() error {
				_, err := app.ChangeConfiguration(t.Context(), "revision", controllerapi.ConfigurationChange{})
				return err
			},
		},
		{
			name:      "ApplyConfiguration",
			want:      "an app cannot restart the daemon",
			operation: "apply configuration",
			call: func() error {
				return app.ApplyConfiguration(t.Context(), "revision")
			},
		},
		{
			name:      "DiscardConfiguration",
			want:      "an app cannot change the configuration",
			operation: "discard configuration",
			call: func() error {
				_, err := app.DiscardConfiguration(t.Context(), "revision")
				return err
			},
		},
		{name: "BindChat", call: func() error { return app.BindChat(t.Context(), "chat") }},
		{name: "ChatFocus", call: func() error {
			_, err := app.ChatFocus(t.Context(), "chat")
			return err
		}},
		{name: "ChatCursor", call: func() error {
			_, _, _, err := app.ChatCursor(t.Context(), "chat")
			return err
		}},
		{name: "EnterChat", call: func() error {
			_, err := app.EnterChat(t.Context(), "chat", id, 0)
			return err
		}},
		{name: "AdvanceChat", call: func() error {
			_, err := app.AdvanceChat(t.Context(), "chat", id, 1)
			return err
		}},
		{name: "SetChatFocus", call: func() error { return app.SetChatFocus(t.Context(), "chat", id) }},
		{name: "ResetChatFocus", call: func() error {
			_, err := app.ResetChatFocus(t.Context(), "chat", id)
			return err
		}},
	}
	for _, test := range calls {
		t.Run(test.name, func(t *testing.T) {
			want := test.want
			if want == "" {
				want = "an app keeps no chat; follow a root with TailOutput"
			}

			err := test.call()
			if test.operation != "" {
				var denied controllerapi.OperatorRefusalError
				require.ErrorAs(t, err, &denied)
				assert.Equal(t, want, denied.Error())
				want = test.operation + ": " + want
			}

			require.EqualError(t, err, want)
		})
	}
	assert.Empty(t, f.backend.calls)
	record, err := f.store.GetSession(t.Context(), id)
	require.NoError(t, err)
	assert.NotContains(t, record.Attributes, controllerapi.SessionAttributeTitle)
	assert.NotContains(t, record.Attributes, controllerapi.SessionAttributeOrchestrator)
	var count int
	require.NoError(
		t,
		f.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM chat_focus WHERE manager_id = 'bot'").Scan(&count),
	)
	assert.Zero(t, count)
}

func TestOperatorStopAndKillAreHumanCommands(t *testing.T) {
	t.Parallel()
	f := newAppFixture(t)
	id := f.root(t, f.p, nil)
	control := f.factory.ForManager("operator")
	stopped, err := control.StopSession(t.Context(), controllerapi.SessionStopData{SessionID: id})
	require.NoError(t, err)
	assert.Equal(t, id+1, stopped)
	killed, err := control.KillSession(t.Context(), controllerapi.SessionKillData{SessionID: id})
	require.NoError(t, err)
	assert.Equal(t, id+1, killed)
	assert.Equal(t, []appBackendCall{
		{verb: "human", id: id, text: "/stop"}, {verb: "human", id: id, text: "/kill"},
	}, f.backend.calls)
}

func TestAppControllerHandlesEveryCapabilityMethod(t *testing.T) {
	appOverridden := []string{
		"CreateSession", "SendSessionMessage", "StopSession", "KillSession", "TurnOver", "ListSessions",
		"SetSessionModel", "CreateProject", "SpawnFavorites", "ListSkills", "ListRecentProjects",
		"BindChat", "ChatFocus", "ChatCursor", "ChatEntry", "EnterChat", "AdvanceChat", "SetChatFocus",
		"SetSessionTitle", "CheckLiveRoot", "ResetChatFocus", "ChatOutputs", "ChatSessions",
		"SessionKilled", "Successor", "ChatOutputsBefore", "Subagents", "SubagentMessages", "SessionStatus",
		"SessionInputs", "BackgroundProcesses", "BackgroundProcessOutput", "ToolCall", "UploadFile", "OutputFile",
		"ListBoxes", "ListSecrets", "CreateBox", "StopBox", "RemoveBox", "Configuration", "ChangeConfiguration",
		"ApplyConfiguration", "DiscardConfiguration", "ListProviderModels",
		"ListPipelines", "SavePipeline", "RemovePipeline", "StartRun", "ListRuns", "Run",
		"StopRun", "RunAgain", "BlockOutput", "OpenProjectChat",
	}
	appPassThrough := []string{"Subscribe", "Unsubscribe", "ListModels"}
	var actual []string
	for _, capability := range []reflect.Type{
		reflect.TypeFor[controllerapi.Controller](), reflect.TypeFor[controllerapi.ChatFocusController](),
		reflect.TypeFor[controllerapi.LineageController](),
	} {
		for method := range capability.Methods() {
			actual = append(actual, method.Name)
		}
	}
	assert.ElementsMatch(t, append(appOverridden, appPassThrough...), actual)
	app := reflect.TypeFor[appController]()
	for field := range app.Fields() {
		assert.False(t, field.Anonymous, "app capabilities must be explicit: %s", field.Name)
	}
}
