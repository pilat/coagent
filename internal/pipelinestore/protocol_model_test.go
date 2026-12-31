package pipelinestore

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
)

// choose returns a number below n; a seed or fuzzed bytes stand behind it.
type choose func(n int) int

type protocolRow struct {
	id      int64
	block   string
	state   controllerapi.BlockState
	counted pipeline.Counted
	held    []string
}

// protocol drives one run through the real store and knows only what must be true after each command.
type protocol struct {
	*fixture
	pick           choose
	definition     controllerapi.Pipeline
	waysBack       map[controllerapi.Connection]bool
	run            int64
	taken          int
	unlimitedTaken int
	joins          int
	// since is the newest execution before the last run again; limits and the bound count from there.
	since int64
	trace []string
}

func TestRunProtocolModel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.withoutSync()
	began := time.Now()
	fixed := runProtocol(f, protocolChoices(loopAndJoinTrace()))
	require.Equal(t, 2, fixed.taken, "the fixed generated trace must take both ways back")
	require.Equal(t, 1, fixed.joins, "the fixed generated trace must start its join")
	repair := runProtocol(f, protocolChoices(repairProtocolTrace()))
	require.Equal(t, 1, repair.unlimitedTaken, "a bounded repair must take its unlimited way back")
	baseline := fixed.taken + repair.taken
	waysBack, joins, commands := baseline, fixed.joins, len(fixed.trace)+len(repair.trace)
	unlimited := repair.unlimitedTaken
	backConnections := 0
	for seed := range uint64(32) {
		source := rand.New(rand.NewPCG(seed, 1))
		p := runProtocol(f, source.IntN)
		backConnections += len(p.waysBack)
		waysBack += p.taken
		unlimited += p.unlimitedTaken
		joins += p.joins
		commands += len(p.trace)
	}
	require.Greater(t, backConnections, 20, "the random pipelines must have ways back")
	require.Greater(t, waysBack, baseline, "the random traces must take ways back too")
	require.Greater(t, joins, fixed.joins, "the random traces must start joins too")
	t.Logf("%d commands, %d ways back taken (%d unlimited), %d joins started, %s",
		commands, waysBack, unlimited, joins, time.Since(began).Round(time.Millisecond))
}

func FuzzRunProtocol(f *testing.F) {
	shared := newFixture(f)
	shared.withoutSync()
	f.Add(loopAndJoinTrace())
	f.Add(outerLoopRegressionTrace())
	f.Add(repairProtocolTrace())
	f.Add([]byte{0, 3, 3, 3, 1, 0, 3, 1, 0})
	f.Add([]byte{1, 4, 0, 1, 1, 2, 0, 1, 3, 1, 1, 3, 0, 1, 3, 1, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		data = data[:min(len(data), 200)]
		shared.t = t
		p := runProtocol(shared, protocolChoices(data))
		if slices.Equal(data, loopAndJoinTrace()) {
			require.Equal(t, 2, p.taken, "the seed must take both ways back")
			require.Equal(t, 1, p.joins, "the seed must start its join")
		}
		if slices.Equal(data, repairProtocolTrace()) {
			require.Equal(t, 1, p.unlimitedTaken, "the seed must take its unlimited way back")
		}
	})
}

func (p *protocol) fail(format string, args ...any) {
	p.t.Helper()
	document, _ := json.Marshal(p.definition)
	p.t.Fatalf("%s\npipeline: %s\ncommands: %v\nexecutions: %+v",
		fmt.Sprintf(format, args...), document, p.trace, p.rows())
}

func (p *protocol) rows() []protocolRow {
	p.t.Helper()
	rows, err := p.db.QueryContext(p.t.Context(),
		`SELECT id, block, state, counted, held FROM run_blocks WHERE run_id = ? ORDER BY id`, p.run)
	require.NoError(p.t, err)
	defer rows.Close()
	var found []protocolRow
	for rows.Next() {
		var row protocolRow
		var held string
		require.NoError(p.t, rows.Scan(&row.id, &row.block, &row.state, &row.counted, &held))
		require.NoError(p.t, json.Unmarshal([]byte(held), &row.held))
		found = append(found, row)
	}
	require.NoError(p.t, rows.Err())
	return found
}

func (p *protocol) running() []protocolRow {
	return slices.DeleteFunc(p.rows(), func(row protocolRow) bool { return !runsNow(row) })
}

func (p *protocol) snapshot() string {
	return fmt.Sprintf("%+v %d", p.rows(), p.count(`SELECT COUNT(*) FROM sessions`))
}

// drive ends the run, runs blocks again up to twice, and checks every invariant after every command.
func (p *protocol) drive() {
	p.t.Helper()
	again := 0
	for {
		running := p.running()
		if len(running) == 0 {
			if again == 2 || p.pick(2) == 0 {
				return
			}
			again++
			p.runAgain()
			continue
		}
		before := p.rows()
		switch p.pick(12) {
		case 0:
			p.command("stop", before, "", func() error {
				_, err := p.store.StopRun(p.t.Context(), p.run)
				return err
			})
			if len(p.rows()) != len(before) || len(p.running()) != 0 {
				p.fail("a stop must end everything and start nothing")
			}
		case 1:
			p.command("reopen", before, "", func() error {
				p.open()
				p.withoutSync()
				return nil
			})
			if fmt.Sprint(p.rows()) != fmt.Sprint(before) {
				p.fail("a restart of the store changes nothing")
			}
		case 2:
			p.repeatAnEnd(before)
		default:
			p.end(running[p.pick(len(running))], before)
		}
	}
}

func (p *protocol) end(row protocolRow, before []protocolRow) {
	p.t.Helper()
	state := []controllerapi.BlockState{controllerapi.BlockDone, controllerapi.BlockFailed}[p.pick(2)]
	if p.pick(12) == 0 {
		state = controllerapi.BlockStopped
	}
	output := pipeline.Output{State: state, Text: []string{"yes", "no", `{"n": 1}`}[p.pick(3)]}
	p.command(fmt.Sprintf("%s %s %s", row.block, output.State, output.Text), before, "", func() error {
		_, err := p.store.EndBlock(p.t.Context(), row.id, output)
		return err
	})
}

func (p *protocol) repeatAnEnd(before []protocolRow) {
	p.t.Helper()
	ended := slices.DeleteFunc(slices.Clone(before), func(row protocolRow) bool { return !row.state.Ended() })
	if len(ended) == 0 {
		return
	}
	row, snapshot := ended[p.pick(len(ended))], p.snapshot()
	p.command("repeat "+row.block, before, "", func() error {
		_, err := p.store.EndBlock(
			p.t.Context(),
			row.id,
			pipeline.Output{State: controllerapi.BlockFailed, Text: "yes"},
		)
		return err
	})
	if p.snapshot() != snapshot {
		p.fail("a repeated end changed something")
	}
}

func (p *protocol) runAgain() {
	p.t.Helper()
	before := p.rows()
	block := before[p.pick(len(before))].block
	if !slices.ContainsFunc(before, func(row protocolRow) bool {
		return row.block == block && row.counted == pipeline.CountedNow
	}) {
		return
	}
	p.since = before[len(before)-1].id
	p.command("again "+block, before, block, func() error {
		_, err := p.store.RunAgain(p.t.Context(), p.run, block)
		return err
	})
	if !slices.ContainsFunc(p.running(), func(row protocolRow) bool { return row.block == block }) {
		p.fail("a block that is run again runs")
	}
	for _, row := range p.rows()[:len(before)] {
		if row.counted != pipeline.CountedNo && p.liesAhead(block, row.block, nil) {
			p.fail("%s still counts although %s before it is run again", row.block, block)
		}
	}
}

// command carries out one change; forced names the block that starts whatever its connections say.
func (p *protocol) command(name string, before []protocolRow, forced string, change func() error) {
	p.t.Helper()
	p.trace = append(p.trace, name)
	if err := change(); err != nil {
		p.fail("%s: %v", name, err)
	}
	rows := p.rows()
	p.checkCounts(rows)
	p.checkState(rows, name == "stop")
	for _, row := range rows[len(before):] {
		if row.block != forced {
			p.checkStart(row, before, rows)
			if row.state == controllerapi.BlockRunning && p.isJoin(row.block) {
				p.joins++
			}
		}
	}
	if forced == "" {
		p.checkRound(before, rows)
	}
}

// withoutSync leaves out the wait for the disk: many short transactions are tested here, not a power loss.
func (f *fixture) withoutSync() {
	f.t.Helper()
	f.db.SetMaxOpenConns(1)
	_, err := f.db.ExecContext(f.t.Context(), `PRAGMA synchronous = OFF`)
	require.NoError(f.t, err)
}

func runProtocol(f *fixture, pick choose) *protocol {
	f.t.Helper()
	return runProtocolDefinition(f, pick, generatePipeline(pick))
}

func runProtocolDefinition(f *fixture, pick choose, definition controllerapi.Pipeline) *protocol {
	f.t.Helper()
	p := &protocol{
		fixture: f, pick: pick, definition: definition, waysBack: make(map[controllerapi.Connection]bool),
	}
	for _, connection := range p.definition.Connections {
		if connection.From != "" && everyPathPasses(p.definition, connection.To, connection.From) {
			p.waysBack[connection] = true
		}
	}
	p.definition.Name = fmt.Sprintf("P%d", f.count(`SELECT COUNT(*) FROM pipelines`))
	progress, err := f.store.StartRun(f.t.Context(), Launch{PipelineID: f.save(p.definition).ID})
	require.NoError(f.t, err)
	p.run = progress.RunID
	p.command("start", nil, "", func() error { return nil })
	p.drive()
	return p
}

func loopAndJoinTrace() []byte {
	trace := []byte{0}
	for _, outcome := range []byte{0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 0} {
		trace = append(trace, 3, 0, outcome, 1, 0)
	}
	return append(trace, 0)
}

func protocolChoices(data []byte) choose {
	at := 0
	return func(n int) int {
		if at == len(data) {
			return n - 1
		}
		at++
		return int(data[at-1]) % n
	}
}
