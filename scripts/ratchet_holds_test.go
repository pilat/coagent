//go:build integration

package scripts

import (
	"strings"
	"testing"
)

func ratchetCheckNewHolder(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	f := newRatchetFixture(t, awk, slots)
	f.write(t, "internal/logger/fixture.go", "package logger\nimport \"os\"\nvar first = os.Open\n")
	f.write(t, "internal/daemon/fixture.go", "package daemon\nimport \"github.com/pilat/coagent/internal/logger\"\nvar name = logger.Named\n")
	output, err := f.run()
	if err == nil {
		t.Fatalf("new shared holder must fail the gate:\n%s", output)
	}
	for _, want := range []string{
		"holds internal/logger grew from 0 to 1",
		"paths internal/daemon grew from 0 to 1",
		ratchetAdvice,
		"raise it deliberately in this PR",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("want %q; got:\n%s", want, output)
		}
	}
}

func ratchetCheckStableHolder(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	f := newRatchetFixture(t, awk, slots)
	f.write(t, "internal/logger/fixture.go", "package logger\nimport \"os\"\nvar first = os.Open\n")
	f.write(t, "internal/daemon/fixture.go", "package daemon\nimport \"github.com/pilat/coagent/internal/logger\"\nvar name = logger.Named\n")
	f.write(t, "scripts/ratchet.values", f.read(t, "scripts/ratchet.values")+"paths internal/daemon 1\n")
	if output, err := f.run("record"); err != nil {
		t.Fatalf("record may raise holds: %v\n%s", err, output)
	}
	before := f.read(t, "scripts/ratchet.values")
	if !strings.Contains(before, "holds internal/logger 1\n") {
		t.Fatalf("missing recorded holder:\n%s", before)
	}
	f.write(t, "internal/logger/fixture.go", "package logger\nimport \"os\"\nvar first, second = os.Open, os.ReadFile\n")
	if output, err := f.run(); err != nil {
		t.Fatalf("second call changes no measure: %v\n%s", err, output)
	}
	if output, err := f.run("record"); err != nil || f.read(t, "scripts/ratchet.values") != before {
		t.Fatalf("second call changes no record: %v\n%s", err, output)
	}
}
