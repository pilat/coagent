//go:build integration

package scripts

import (
	"fmt"
	"strings"
	"testing"
)

const ratchetImportAdvice = "ratchet refuses dot import"

var ratchetImportCases = []ratchetCase{
	{
		name: "dot module import",
		code: ratchetBody("import . \"github.com/pilat/coagent/internal/git\"", "New()"), dotRefuseLine: 1,
	},
	{
		name: "dot html template import",
		code: "import . \"html/template\"", dotRefuseLine: 1,
	},
	{
		name: "dot text template import",
		code: "import . \"text/template\"", dotRefuseLine: 1,
	},
	{
		name: "unrelated dot import",
		code: ratchetBody("import . \"fmt\"", "Println(p)"), dotRefuseLine: 1,
	},
}

func ratchetCheckRefusals(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	t.Run("imports", func(t *testing.T) {
		t.Parallel()
		for _, dir := range []string{"daemon", "safefile"} {
			t.Run(dir, func(t *testing.T) {
				t.Parallel()
				ratchetCheckImports(t, awk, dir, slots)
			})
		}
	})
	t.Run("shared dot import", func(t *testing.T) {
		t.Parallel()
		ratchetCheckSharedDotImport(t, newRatchetFixture(t, awk, slots))
	})
	t.Run("package names", func(t *testing.T) {
		t.Parallel()
		ratchetCheckPackageNames(t, awk, slots)
	})
	t.Run("invalid source", func(t *testing.T) {
		t.Parallel()
		ratchetCheckInvalidSource(t, awk, slots)
	})
}

func ratchetCheckImports(t *testing.T, awk, dir string, slots chan struct{}) {
	t.Helper()
	for _, tc := range ratchetCases() {
		if tc.dotRefuseLine == 0 {
			continue
		}

		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := newRatchetFixture(t, awk, slots)
			line := tc.dotRefuseLine + 1

			filename := "internal/" + dir + "/refusal.go"
			server.write(t, filename, tc.source(dir))
			want := fmt.Sprintf("%s:%d: %s", filename, line, ratchetImportAdvice)
			ratchetAssertRefused(t, server, want)
		})
	}
}

func ratchetCheckSharedDotImport(t *testing.T, server *ratchetFixture) {
	t.Helper()
	const filename = "internal/safefile/fixture.go"
	server.write(t, filename, "package safefile\nimport . \"os\"\nfunc Read(p string) { ReadFile(p) }\n")
	server.write(
		t,
		"internal/daemon/shared.go",
		"package daemon\nimport \"github.com/pilat/coagent/internal/safefile\"\nvar f = safefile.Read\n",
	)
	ratchetAssertRefused(t, server, filename+":2: "+ratchetImportAdvice)
}

func ratchetCheckPackageNames(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	for _, dir := range []string{"daemon", "safefile"} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			server := newRatchetFixture(t, awk, slots)
			filename := "internal/" + dir + "/fixture.go"
			server.write(t, filename, "package files\nimport \"os\"\nfunc Read(p string) { os.ReadFile(p) }\n")
			server.write(
				t,
				"internal/daemon/shared.go",
				"package daemon\nimport \"github.com/pilat/coagent/internal/safefile\"\nvar f = files.Read\n",
			)
			ratchetAssertRefused(t, server, filename+":1:", "package", "\"files\"", "\""+dir+"\"")
		})
	}
}

func ratchetCheckInvalidSource(t *testing.T, awk string, slots chan struct{}) {
	t.Helper()
	for _, dir := range []string{"internal/daemon", "internal/safefile"} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			server := newRatchetFixture(t, awk, slots)
			filename := dir + "/invalid.go"
			packageName := strings.TrimPrefix(dir, "internal/")
			server.write(t, filename, "package "+packageName+"\nfunc broken( {\n")
			ratchetAssertRefused(t, server, filename+":2:", "expected")
		})
	}
}

func ratchetAssertRefused(t *testing.T, f *ratchetFixture, wants ...string) {
	t.Helper()
	before := f.read(t, "scripts/ratchet.values")
	output, err := f.run("record")
	if err == nil || f.read(t, "scripts/ratchet.values") != before {
		t.Fatalf("must refuse without writing: %v\n%s", err, output)
	}

	for _, want := range wants {
		if !strings.Contains(output, want) {
			t.Errorf("want %q; got:\n%s", want, output)
		}
	}
}
