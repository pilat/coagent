//go:build integration

package scripts

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const ratchetAdvice = "the server reads a project's file only through its agent: docs/coding-style.md#files-a-server-package-opens; if the file is the server's own, type the new value into scripts/ratchet.values by hand"

type ratchetFixture struct {
	root string
	env  []string
}

func TestRatchet_CountsPathCallsOfServerPackages(t *testing.T) {
	// Each tree starts Go tools, so bound concurrency independently of -parallel.
	slots := make(chan struct{}, 2)
	for _, awk := range ratchetAwks(t) {
		t.Run(awk, func(t *testing.T) {
			t.Parallel()
			if awk == "system" {
				t.Run("counting", func(t *testing.T) {
					t.Parallel()
					ratchetCheckCases(t, awk, slots)
				})
				t.Run("sides", func(t *testing.T) {
					t.Parallel()
					ratchetCheckSides(t, awk, slots)
				})
				t.Run("architecture", func(t *testing.T) {
					t.Parallel()
					ratchetCheckArchitecture(t, awk, slots)
				})
				ratchetCheckRefusals(t, awk, slots)
			}
			t.Run("comparison", func(t *testing.T) {
				t.Parallel()
				ratchetCheckComparison(t, awk, slots)
			})
			t.Run("record", func(t *testing.T) {
				t.Parallel()
				ratchetCheckRecord(t, awk, slots)
			})
		})
	}
}

func ratchetCheckCases(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	f := newRatchetFixture(t, awk, slots)
	cases := ratchetCases()
	values := f.read(t, "scripts/ratchet.values")
	for i, tc := range cases {
		if tc.dotRefuseLine != 0 {
			continue
		}
		dir := fmt.Sprintf("internal/case%d", i)
		f.write(t, dir+"/fixture.go", tc.source(filepath.Base(dir)))
		values += "lines " + dir + " 1000\n"
	}
	f.write(t, "scripts/ratchet.values", values)
	output, err := f.run()
	if err == nil {
		t.Fatalf("expected counted cases to fail the gate:\n%s", output)
	}
	for i, tc := range cases {
		if tc.dotRefuseLine != 0 {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			key := fmt.Sprintf("paths internal/case%d ", i)
			if tc.count == 0 {
				if strings.Contains(output, key) {
					t.Fatalf("free call counted:\n%s", output)
				}
				return
			}
			want := fmt.Sprintf("%sgrew from 0 to %d\n", key, tc.count)
			if !strings.Contains(output, want) || !strings.Contains(output, ratchetAdvice) {
				t.Fatalf("want %q and advice, got:\n%s", want, output)
			}
		})
	}
}

func ratchetCheckComparison(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	f := newRatchetFixture(t, awk, slots)
	f.write(t, "internal/daemon/fixture.go", "package daemon\nimport \"os\"\nvar f = os.ReadFile //nolint:unused\n")
	before := f.read(t, "scripts/ratchet.values")
	values := strings.ReplaceAll(before, "lines cmd/coagent 1000", "lines cmd/coagent 1")
	values = strings.ReplaceAll(values, "edges agent 8", "edges agent 7")
	values = strings.ReplaceAll(values, "edges total 8", "edges total 7")
	values = strings.ReplaceAll(values, "anyprojectdeps total 1", "anyprojectdeps total 0")
	f.write(t, "scripts/ratchet.values", values)
	output, err := f.run()
	if err == nil {
		t.Fatalf("expected growth to fail the gate:\n%s", output)
	}
	for _, want := range []string{
		"lines cmd/coagent grew from 1 to 3",
		"edges agent grew from 7 to 8",
		"edges total grew from 7 to 8",
		"anyprojectdeps total grew from 0 to 1",
		"nolint total grew from 0 to 1",
		"paths internal/daemon grew from 0 to 1",
		ratchetAdvice,
		"raise it deliberately in this PR",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q; got:\n%s", want, output)
		}
	}
	// Legacy growth must not mask a swallowed counter failure.
	f.write(t, "scripts/ratchet.values", before)
	f.write(t, "internal/daemon/fixture.go", "package daemon\nfunc broken( {\n")
	output, err = f.run()
	const diagnostic = "internal/daemon/fixture.go:2:"
	if err == nil || !strings.Contains(output, diagnostic) || f.read(t, "scripts/ratchet.values") != before {
		t.Fatalf("must propagate the counter failure without writing: %v\n%s", err, output)
	}
	ratchetAssertRefused(t, f, diagnostic)
}

func ratchetAwks(t *testing.T) []string {
	t.Helper()
	names := []string{"system"}
	for _, name := range []string{"mawk", "gawk"} {
		if _, err := exec.LookPath(name); err == nil {
			names = append(names, name)
		}
	}
	return names
}

func newRatchetFixture(t *testing.T, awk string, slots chan struct{}) *ratchetFixture {
	t.Helper()
	slots <- struct{}{}
	t.Cleanup(func() { <-slots })
	f := &ratchetFixture{
		root: t.TempDir(),
		env: append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOWORK=off", "GOTOOLCHAIN=local",
			"UV_OFFLINE=1", "GOMAXPROCS=2", "GOFLAGS=-trimpath -mod=readonly -p=2"),
	}
	f.copyProgram(t)
	script, err := os.ReadFile("ratchet.sh")
	if err != nil {
		t.Fatal(err)
	}
	f.write(t, "scripts/ratchet.sh", string(script))
	components := []string{
		"agent",
		"safefile",
		"git",
		"sessionfile",
		"sandboxpolicy",
		"config",
		"coagenthome",
		"bashsandbox",
		"tool/builtin",
		"daemon",
		"environment",
	}
	arch := "components:\n  main: { in: cmd/coagent }\n"
	values := "anyprojectdeps total 1\nedges agent 8\nedges total 8\nnolint total 0\npaths internal/environment 1\npaths cmd/coagent 1\nlines cmd/coagent 1000\nlines cmd/pathcalls 1000\npaths cmd/pathcalls 1000\n"
	for _, name := range components {
		component := strings.ReplaceAll(name, "tool/", "")
		arch += "  " + component + ": { in: internal/" + name + " }\n"
		values += "lines internal/" + name + " 1000\n"
		f.write(t, "internal/"+name+"/fixture.go", "package "+filepath.Base(name)+"\nimport \"os\"\nvar f = os.Open\n")
	}
	f.write(t, "internal/agent/fixture.go", "package agent\n")
	f.write(t, "internal/daemon/fixture.go", "package daemon\n")
	f.write(t, "cmd/coagent/fixture.go", "package main\nimport \"os\"\nvar f = os.Open\n")
	arch += "deps:\n  agent:\n    mayDependOn: [safefile, git, sessionfile, sandboxpolicy, config, coagenthome, bashsandbox, builtin]\n  main:\n    anyProjectDeps: true\n"
	f.write(t, ".go-arch-lint.yml", arch)
	f.write(t, "scripts/ratchet.values", values)
	if awk != "system" {
		f.useAwk(t, awk)
	}
	return f
}

func (f *ratchetFixture) copyProgram(t *testing.T) {
	t.Helper()
	program, err := os.ReadFile("../cmd/pathcalls/pathcalls.go")
	if err != nil {
		t.Fatal(err)
	}
	f.write(t, "cmd/pathcalls/pathcalls.go", string(program))
	f.write(t, "go.mod", "module github.com/pilat/coagent\n\ngo 1.27.1\n\nrequire gopkg.in/yaml.v3 v3.0.1\n")
	f.write(t, "go.sum", "gopkg.in/yaml.v3 v3.0.1 h1:fxVm/GzAzEWqLHuvctI91KS9hhNmmWOoWu0XTYJS7CA=\n"+
		"gopkg.in/yaml.v3 v3.0.1/go.mod h1:K4uyk7z7BCEPqu6E+C64Yfv1cQ7kz7rIZviUmN+EgEM=\n")
}

func (f *ratchetFixture) useAwk(t *testing.T, name string) {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.root, "bin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(dir, "awk")); err != nil {
		t.Fatal(err)
	}
	f.env = append(f.env, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func (f *ratchetFixture) write(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join(f.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *ratchetFixture) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (f *ratchetFixture) run(args ...string) (string, error) {
	cmd := exec.Command("sh", append([]string{"scripts/ratchet.sh"}, args...)...)
	cmd.Dir = f.root
	cmd.Env = f.env
	data, err := cmd.CombinedOutput()
	return string(data), err
}
