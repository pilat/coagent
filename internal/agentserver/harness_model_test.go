package agentserver

import (
	"database/sql"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
)

type grantReference struct {
	command string
}

type grantModelDriver struct {
	t             *testing.T
	db            *sql.DB
	store         *sessionstore.Store
	project       int64
	server        *Server
	transport     connect.Transport
	configuration *protocolConfiguration
	root          int64
	client        *agentclient.Client
	commands      []string
}

func TestHarnessModel_AGrantAuthorizesOneChangeOfItsRun(t *testing.T) {
	store, db, project, _ := protocolDatabase(t)
	// Generated traces check run authority rather than disk-flush durability.
	db.SetMaxOpenConns(1)
	_, err := db.ExecContext(t.Context(), "PRAGMA synchronous=OFF")
	require.NoError(t, err)

	configuration := &protocolConfiguration{read: "current document"}
	budgets := &protocolLedgers{}
	driver := grantModelDriver{
		t:             t,
		db:            db,
		store:         store,
		project:       project,
		server:        New(store, nil, nil, nil, nil, nil, nil, nil, budgets, configuration, nil, nil),
		configuration: configuration,
	}
	driver.transport = socketTransport(t, driver.server)

	for name, trace := range namedGrantTraces() {
		t.Run(name, func(t *testing.T) {
			driver.t = t
			driver.trace(trace)
		})
	}

	driver.t = t

	for length := range 4 {
		driver.walk(nil, length)
	}
}

func namedGrantTraces() map[string][]string {
	return map[string][]string{
		"spent":                   {"config", "edit", "edit"},
		"unused":                  {"budget", "close"},
		"later input":             {"config", "text", "edit"},
		"restart":                 {"budget", "restart", "change budget"},
		"failed change":           {"config", "failed edit", "edit"},
		"model switch":            {"config", "switch", "edit"},
		"replacement":             {"config", "budget", "close"},
		"nonhuman":                {"schedule", "read", "sent", "edit"},
		"failed then spent":       {"config", "failed edit", "edit", "edit"},
		"changed then closed":     {"config", "edit", "close", "read"},
		"replaced call refused":   {"config", "budget", "edit", "change budget"},
		"restart before change":   {"text", "config", "restart", "edit"},
		"human after closed turn": {"config", "close", "budget", "change budget", "close"},
	}
}

func (d *grantModelDriver) walk(prefix []string, left int) {
	if left == 0 {
		d.trace(prefix)

		return
	}

	for _, command := range []string{
		"config",
		"budget",
		"text",
		"schedule",
		"sent",
		"read",
		"edit",
		"failed edit",
		"change budget",
		"close",
		"restart",
		"switch",
	} {
		d.walk(append(prefix, command), left-1)
	}
}

func (d *grantModelDriver) trace(commands []string) {
	d.t.Helper()
	d.commands = commands
	d.root = sessionstoretest.BareRoot(d.t, d.db, d.project, "m", "", nil)
	d.server.OpenRun(d.root, grantModelChoice("m"))

	token := openTestTree(d.t, d.server, d.root)
	d.server.Activate(d.root, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: d.root}}, true, true)
	d.client = agentclient.New(d.transport, token)
	model := grantReference{}
	expired := 0

	for _, command := range commands {
		expired += d.apply(&model, command)
		d.compare(model, expired)
	}

	endRun(d.server, d.root)
	d.server.End(token, ErrAgentEnded)
}

func (d *grantModelDriver) apply(model *grantReference, command string) int {
	d.t.Helper()
	before := model.command

	if d.accept(command) {
		if command == "config" || command == "budget" {
			model.command = "/" + command
		}

		return 0
	}

	switch command {
	case "read":
		_, err := d.client.ReadConfig(d.t.Context(), d.root)
		d.allowed(err, before == "/config", "/config")
	case "edit", "failed edit":
		d.edit(model, command)
	case "change budget":
		d.changeBudget(model)
	case "close":
		_, err := d.client.Commit(d.t.Context(), sessionwire.Commit{
			SessionID: d.root,
			ClosesRun: true,
		})
		require.NoError(d.t, err, d.commands)

		model.command = ""

		if before != "" {
			return 1
		}
	case "restart":
		endRun(d.server, d.root)
		d.server.OpenRun(d.root, grantModelChoice("m"))
		d.server.Activate(d.root, sessionwire.Opening{Record: &sessionwire.SessionRecord{ID: d.root}}, true, true)
		model.command = ""
	case "switch":
		d.server.SwitchModel(d.root, grantModelChoice("next"))

		_, err := d.client.Model(d.root).Chat(d.t.Context(), llmwire.Request{Model: "next"})
		require.NoError(d.t, err, d.commands)
	}

	return 0
}

func (d *grantModelDriver) edit(model *grantReference, command string) {
	d.t.Helper()
	d.configuration.edit = sessionwire.ConfigEdit{}

	if command == "failed edit" {
		d.configuration.edit.Refusal = "invalid complete document"
	}

	allowed := model.command == "/config"
	result, err := d.client.EditConfig(d.t.Context(), d.root, "complete document")
	d.allowed(err, allowed, "/config")

	if !allowed {
		return
	}

	if command == "failed edit" {
		require.Equal(d.t, d.configuration.edit.Refusal, result.Refusal)

		return
	}

	model.command = ""
}

func (d *grantModelDriver) changeBudget(model *grantReference) {
	d.t.Helper()
	allowed := model.command == "/budget"
	_, err := d.client.ClearBudget(d.t.Context(), d.root)
	d.allowed(err, allowed, "/budget")

	if allowed {
		model.command = ""
	}
}

func (d *grantModelDriver) compare(model grantReference, expired int) {
	d.t.Helper()
	result, err := d.client.Commit(d.t.Context(), sessionwire.Commit{SessionID: d.root})
	require.NoError(d.t, err, d.commands)
	require.Equal(d.t, model.command, result.OpenCommand, d.commands)

	for procedure, required := range grantedCalls {
		err := d.server.requireGrant(d.root, procedure)
		d.allowed(err, model.command == required, required)
	}

	var notices int
	require.NoError(d.t, d.db.QueryRowContext(
		d.t.Context(),
		"SELECT count(*) FROM session_outbox WHERE session_id = ? AND content LIKE '% was not changed'",
		d.root,
	).Scan(&notices))
	require.Equal(d.t, expired, notices, d.commands)
}

func (d *grantModelDriver) accept(command string) bool {
	d.t.Helper()
	source := sessionwire.InputSourceUser
	content := "/" + command
	attributes := map[string]any{}

	switch command {
	case "schedule":
		source = sessionwire.InputSourceSchedule
		content = "/config"
	case "sent":
		source = sessionwire.InputSourceAgent
		content = "/config"
		attributes[sessionwire.InputAttributeSenderApp] = "model-test"
	case "text":
		content = "ordinary message"
	case "config", "budget":
	default:
		return false
	}

	queued, err := d.store.Enqueue(d.t.Context(), sessionstore.Input{
		SessionID:  d.root,
		Source:     source,
		Content:    content,
		Attributes: attributes,
	})
	require.NoError(d.t, err)
	_, err = d.client.Commit(d.t.Context(), sessionwire.Commit{
		SessionID: d.root,
		Accept: []sessionwire.Accept{{
			InputID: queued.Input.ID,
			State:   sessionwire.InputStateAccepted,
			Content: content,
			LinkRef: -1,
		}},
	})
	require.NoError(d.t, err)

	return true
}

func (d *grantModelDriver) allowed(err error, allowed bool, command string) {
	d.t.Helper()

	if allowed {
		require.NoError(d.t, err, strings.Join(d.commands, " → "))

		return
	}

	require.ErrorContains(d.t, err, sessionwire.CommandTurnRefusalText(command), strings.Join(d.commands, " → "))
}

func grantModelChoice(model string) ModelChoice {
	return ModelChoice{
		Model:  model,
		Client: &protocolModel{response: &llmwire.Response{}},
	}
}
