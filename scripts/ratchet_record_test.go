//go:build integration

package scripts

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

var ratchetArchitectureCases = []struct {
	name string
	line string
	want string
}{
	{
		name: "component comment",
		line: "  agent: { in: internal/agent } # internal/daemon",
		want: "paths internal/daemon grew from 0 to 1",
	},
	{
		name: "component inline list",
		line: "  agent: { in: [internal/agent, api/agent] }",
		want: "paths internal/daemon grew from 0 to 1",
	},
	{
		name: "component multiline list",
		line: "  agent:\n    in:\n      - internal/agent",
		want: "paths internal/daemon grew from 0 to 1",
	},
	{
		name: "other component multiline list",
		line: "  agent: { in: internal/agent }\n  other:\n    in:\n      - internal/daemon",
		want: "paths internal/daemon grew from 0 to 1",
	},
}

var ratchetSideCases = []struct {
	name     string
	recorded int
	want     string
}{
	{
		name: "internal/unlisted",
		want: "paths internal/unlisted grew from 0 to 1",
	},
	{
		name: "internal/safefile",
	},
	{
		name:     "cmd/coagent",
		recorded: 1,
		want:     "paths cmd/coagent grew from 1 to 2",
	},
	{
		name:     "internal/environment",
		recorded: 1,
		want:     "paths internal/environment grew from 1 to 2",
	},
}

var ratchetInvalidArchitectureCases = []struct {
	name       string
	old        string
	line       string
	want       string
	lineOffset int
}{
	{
		name: "component mapping",
		old:  "  agent: { in: internal/agent }",
		line: "  agent: { in: {bad: internal/agent} }",
	},
	{
		name: "component sequence mapping",
		old:  "  agent: { in: internal/agent }",
		line: "  agent: { in: [{bad: internal/agent}] }",
	},
	{
		name: "component nested sequence",
		old:  "  agent: { in: internal/agent }",
		line: "  agent: { in: [[internal/agent]] }",
	},
	{
		name: "dependency sequence mapping",
		old:  "mayDependOn: [safefile, git, sessionfile, sandboxpolicy, config, coagenthome, bashsandbox, builtin, loader, wrapper, logger]",
		line: "mayDependOn: [{bad: safefile}]",
	},
	{
		name: "component recursive glob",
		old:  "  safefile: { in: internal/safefile }",
		line: "  safefile: { in: internal/safefile/** }",
		want: "ratchet needs directory names",
	},
	{
		name: "component wildcard list",
		old:  "  safefile: { in: internal/safefile }",
		line: "  safefile: { in: [internal/safefile, internal/x/*] }",
		want: "ratchet needs directory names",
	},
	{
		name: "component question glob",
		old:  "  safefile: { in: internal/safefile }",
		line: "  safefile: { in: 'internal/safefil?' }",
		want: "ratchet needs directory names",
	},
	{
		name: "component class glob",
		old:  "  safefile: { in: internal/safefile }",
		line: "  safefile: { in: 'internal/safefil[e]' }",
		want: "ratchet needs directory names",
	},
	{
		name: "component brace glob",
		old:  "  safefile: { in: internal/safefile }",
		line: "  safefile: { in: 'internal/{safefile,git}' }",
		want: "ratchet needs directory names",
	},
	{
		name:       "component multiline glob",
		old:        "  safefile: { in: internal/safefile }",
		line:       "  safefile:\n    in:\n      - internal/safefile\n      - internal/x/**",
		want:       "ratchet needs directory names",
		lineOffset: 3,
	},
}

func ratchetCheckSides(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	f := newRatchetFixture(t, awk, slots)
	if output, err := f.run(); err != nil {
		t.Fatalf("recorded environment call: %v\n%s", err, output)
	}
	for _, tc := range ratchetSideCases {
		packageName := filepath.Base(tc.name)
		if strings.HasPrefix(tc.name, "cmd/") {
			packageName = "main"
		}
		f.write(
			t,
			tc.name+"/fixture.go",
			"package "+packageName+"\nimport \"os\"\n"+strings.Repeat("var f = os.Stat\n", tc.recorded+1),
		)
	}
	output, err := f.run()
	if err == nil {
		t.Fatalf("expected side cases to fail the gate:\n%s", output)
	}
	for _, tc := range ratchetSideCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.want == "" {
				if strings.Contains(output, "paths "+tc.name+" ") {
					t.Fatalf("agent-side call counted:\n%s", output)
				}
			} else if !strings.Contains(output, tc.want+"\n") {
				t.Fatalf("want %q, got %v\n%s", tc.want, err, output)
			}
		})
	}
}

func ratchetCheckArchitecture(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	for _, tc := range ratchetArchitectureCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRatchetFixture(t, awk, slots)
			arch := strings.ReplaceAll(f.read(t, ".go-arch-lint.yml"), "  agent: { in: internal/agent }", tc.line)
			if tc.name == "component comment" {
				arch = strings.ReplaceAll(arch, "  daemon: { in: internal/daemon }\n", "")
			}
			f.write(t, ".go-arch-lint.yml", arch)
			f.write(t, "internal/daemon/fixture.go", "package daemon\nimport \"os\"\nvar f = os.ReadFile\n")
			if output, err := f.run(); err == nil || !strings.Contains(output, tc.want) {
				t.Fatalf("want %q, got %v\n%s", tc.want, err, output)
			}
		})
	}
	ratchetCheckUnknownSide(t, awk, slots)
	ratchetCheckInvalidArchitecture(t, awk, slots)
}

func ratchetCheckInvalidArchitecture(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	for _, tc := range ratchetInvalidArchitectureCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRatchetFixture(t, awk, slots)
			arch := strings.ReplaceAll(f.read(t, ".go-arch-lint.yml"), tc.old, tc.line)
			f.write(t, ".go-arch-lint.yml", arch)
			line := strings.Count(arch[:strings.Index(arch, tc.line)], "\n") + 1 + tc.lineOffset
			want := tc.want
			if want == "" {
				want = "expected a name"
			}
			ratchetAssertRefused(t, f, fmt.Sprintf(".go-arch-lint.yml:%d: %s", line, want))
		})
	}
}

func ratchetCheckUnknownSide(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	for _, replacement := range []string{"internal/absent", "internal/agent"} {
		t.Run(replacement, func(t *testing.T) {
			t.Parallel()
			f := newRatchetFixture(t, awk, slots)
			arch := f.read(t, ".go-arch-lint.yml")
			if replacement == "internal/agent" {
				arch = strings.ReplaceAll(
					arch,
					"mayDependOn: [safefile, git, sessionfile, sandboxpolicy, config, coagenthome, bashsandbox, builtin, loader, wrapper, logger]",
					"anyProjectDeps: false",
				)
			} else {
				arch = strings.ReplaceAll(arch, "internal/agent", replacement)
			}
			f.write(t, ".go-arch-lint.yml", arch)
			if output, err := f.run(); err == nil ||
				!strings.Contains(output, "ratchet cannot tell which side internal/agent is on") {
				t.Fatalf("unknown agent side: %v\n%s", err, output)
			}
		})
	}
}

func ratchetCheckRecord(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	t.Run("raises holds and keeps second call stable", func(t *testing.T) {
		t.Parallel()
		ratchetCheckStableHolder(t, awk, slots)
	})
	t.Run("refuses growth", func(t *testing.T) {
		t.Parallel()
		f := newRatchetFixture(t, awk, slots)
		before := f.read(t, "scripts/ratchet.values")
		f.write(t, "internal/daemon/fixture.go", "package daemon\nimport \"os\"\nvar f = os.ReadFile\n")
		output, err := f.run("record")
		if err == nil || !strings.Contains(output, ratchetAdvice) || f.read(t, "scripts/ratchet.values") != before {
			t.Fatalf("record must refuse path growth without writing: %v\n%s", err, output)
		}
	})
	t.Run("lowers paths and raises lines", func(t *testing.T) {
		t.Parallel()
		f := newRatchetFixture(t, awk, slots)
		before := f.read(t, "scripts/ratchet.values")
		before = strings.ReplaceAll(before, "paths internal/environment 1", "paths internal/environment 2")
		before = strings.ReplaceAll(before, "lines cmd/coagent 1000", "lines cmd/coagent 1")
		f.write(t, "scripts/ratchet.values", before)
		output, err := f.run("record")
		after := f.read(t, "scripts/ratchet.values")
		if err != nil || !strings.Contains(after, "paths internal/environment 1\n") ||
			!strings.Contains(after, "lines cmd/coagent 3\n") {
			t.Fatalf("record must lower paths and raise lines: %v\n%s\n%s", err, output, after)
		}
	})
	t.Run("empty record", func(t *testing.T) {
		t.Parallel()
		f := newRatchetFixture(t, awk, slots)
		f.write(t, "scripts/ratchet.values", "")
		for _, args := range [][]string{nil, {"record"}} {
			output, err := f.run(args...)
			if err == nil || !strings.Contains(output, "restore it from Git") ||
				f.read(t, "scripts/ratchet.values") != "" {
				t.Fatalf("empty record must be refused without writing: %v\n%s", err, output)
			}
		}
	})
}
