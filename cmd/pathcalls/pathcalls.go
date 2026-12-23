package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const archFile = ".go-arch-lint.yml"

var (
	harmless = map[string]*regexp.Regexp{
		"os": regexp.MustCompile(
			"^(Args|DevNull|DirEntry|Environ|Err[A-Z][A-Za-z]*|Executable|Exit|File|FileInfo|FileMode|Get[a-z]*id|Interrupt|Is(Exist|NotExist|Permission)|Kill|Mode[A-Za-z]*|O_[A-Z]+|PathError|Signal|Std(err|in|out)|UserHomeDir)$",
		),
		"path/filepath": regexp.MustCompile(
			"^(Abs|Base|Clean|Dir|Ext|FromSlash|IsAbs|IsLocal|Join|Match|Rel|Separator|SkipAll|SkipDir|Split|ToSlash)$",
		),
		"syscall":               regexp.MustCompile("^([A-Z][A-Z0-9_]*|Errno|Signal|Stat_t|SysProcAttr)$"),
		"golang.org/x/sys/unix": regexp.MustCompile("^([A-Z][A-Z0-9_]*|Errno|Signal|Stat_t|SysProcAttr)$"),
		"os/exec":               regexp.MustCompile("^(Err[A-Z][A-Za-z]*|Error|ExitError)$"),
		"internal/sessionfile":  regexp.MustCompile("^(Err[A-Z][A-Za-z]*|File|Inspected|NamesInput|Note)$"),
		"internal/sandboxpolicy": regexp.MustCompile(
			"^(Action|Entry|Kind|Mode|ObjectKind|Policy|ProjectRules|Request|Rule|Section)[A-Za-z]*$",
		),
	}
	counted = map[string]*regexp.Regexp{
		"net/http":        regexp.MustCompile("^(Dir|FileServer|ServeFile)"),
		"crypto/tls":      regexp.MustCompile("^LoadX509KeyPair$"),
		"database/sql":    regexp.MustCompile("^Open"),
		"internal/config": regexp.MustCompile("^Load[A-Z]"),
	}
	chargedImports = regexp.MustCompile("^(C|archive/zip|debug/.*|go/(build|parser)|io/ioutil|plugin)$")
	exempt         = map[string]bool{"internal/coagenthome": true, "internal/config": true}
)

type architecture struct {
	Components map[string]map[string]yaml.Node `yaml:"components"`
	Deps       map[string]map[string]yaml.Node `yaml:"deps"`
}

type measure struct {
	agent    map[string]bool
	direct   map[string]int
	mentions map[mention]int
}

type mention struct {
	caller string
	target string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	agent, err := agentPackages()
	if err != nil {
		return err
	}

	m := measure{agent: agent, direct: make(map[string]int), mentions: make(map[mention]int)}
	input := bufio.NewScanner(os.Stdin)

	for input.Scan() {
		if err := m.file(input.Text()); err != nil {
			return err
		}
	}

	if err := input.Err(); err != nil {
		return fmt.Errorf("read file list: %w", err)
	}

	totals := maps.Clone(m.direct)
	for reference, count := range m.mentions {
		if m.agent[reference.target] && m.direct[reference.target] > 0 && !exempt[reference.target] {
			totals[reference.caller] += count
		}
	}

	for _, dir := range slices.Sorted(maps.Keys(totals)) {
		if !m.agent[dir] && totals[dir] > 0 {
			if _, err := fmt.Fprintf(os.Stdout, "paths %s %d\n", dir, totals[dir]); err != nil {
				return fmt.Errorf("write path counts: %w", err)
			}
		}
	}

	return nil
}

func agentPackages() (map[string]bool, error) {
	body, err := os.ReadFile(archFile)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", archFile, err)
	}

	var config architecture
	if err := yaml.Unmarshal(body, &config); err != nil {
		return nil, fmt.Errorf("parse %s: %w", archFile, err)
	}

	owners := make(map[string]string)

	for name, component := range config.Components {
		paths, err := names(component["in"])
		if err != nil {
			return nil, err
		}

		for _, path := range paths {
			if strings.ContainsAny(path.Value, "*?[{") {
				return nil, fmt.Errorf("%s:%d: ratchet needs directory names", archFile, path.Line)
			}

			owners[path.Value] = name
		}
	}

	agent := owners["internal/agent"]

	edges, ok := config.Deps[agent]["mayDependOn"]
	if agent == "" || !ok || (edges.Kind == yaml.SequenceNode && len(edges.Content) == 0) {
		return nil, fmt.Errorf("%s: ratchet cannot tell which side internal/agent is on", archFile)
	}

	reached, err := config.reached(agent)
	if err != nil {
		return nil, err
	}

	sides := make(map[string]bool)
	for path, owner := range owners {
		sides[path] = reached[owner]
	}

	return sides, nil
}

func (a architecture) reached(agent string) (map[string]bool, error) {
	reached := make(map[string]bool)

	pending := []string{agent}
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]

		if reached[name] {
			continue
		}

		reached[name] = true

		if node, ok := a.Deps[name]["mayDependOn"]; ok {
			next, err := names(node)
			if err != nil {
				return nil, err
			}

			for _, dependency := range next {
				pending = append(pending, dependency.Value)
			}
		}
	}

	return reached, nil
}

func names(node yaml.Node) ([]*yaml.Node, error) {
	if node.Kind == yaml.ScalarNode {
		return []*yaml.Node{&node}, nil
	}

	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s:%d: expected a name or list of names", archFile, node.Line)
	}

	for _, value := range node.Content {
		if value.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("%s:%d: expected a name", archFile, value.Line)
		}
	}

	return node.Content, nil
}

func (m *measure) file(name string) error {
	positions := token.NewFileSet()

	tree, err := parser.ParseFile(positions, name, nil, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}

	dir := filepath.ToSlash(filepath.Dir(name))
	if tree.Name.Name != "main" && tree.Name.Name != filepath.Base(dir) {
		position := positions.Position(tree.Name.Pos())

		return fmt.Errorf("%s: package %q must be %q or main", position, tree.Name.Name, filepath.Base(dir))
	}

	imports, err := m.imports(tree, positions, name, dir)
	if err != nil {
		return err
	}

	for _, group := range tree.Comments {
		for _, comment := range group.List {
			if strings.HasPrefix(comment.Text, "//go:linkname") {
				m.direct[dir]++
			}
		}
	}

	ast.Inspect(tree, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			m.selector(selector, imports, dir)
		}

		return true
	})

	return nil
}

func (m *measure) imports(tree *ast.File, positions *token.FileSet, name, dir string) (map[string]string, error) {
	imports := make(map[string]string)

	for _, spec := range tree.Imports {
		// Parsing has already validated import string literals.
		path, _ := strconv.Unquote(spec.Path.Value)
		path = strings.TrimPrefix(path, "github.com/pilat/coagent/")

		local := filepath.Base(path)
		if spec.Name != nil {
			local = spec.Name.Name
		}

		if local == "." {
			line := positions.Position(spec.Pos()).Line
			return nil, fmt.Errorf("%s:%d: ratchet refuses dot import of %q", name, line, path)
		}

		imports[local] = path
		if chargedImports.MatchString(path) {
			m.direct[dir]++
		}
	}

	return imports, nil
}

func (m *measure) selector(selector *ast.SelectorExpr, imports map[string]string, dir string) {
	name := selector.Sel.Name
	if name == "ParseFiles" || name == "ParseGlob" {
		m.direct[dir]++
		return
	}

	local, ok := selector.X.(*ast.Ident)
	if !ok || local.Obj != nil {
		return
	}

	path := imports[local.Name]
	if safe := harmless[path]; safe != nil && safe.MatchString(name) {
		return
	}

	if rule := counted[path]; rule != nil {
		if rule.MatchString(name) {
			m.direct[dir]++
		}

		return
	}

	if strings.HasPrefix(path, "internal/") {
		m.mentions[mention{caller: dir, target: path}]++
	} else if harmless[path] != nil {
		m.direct[dir]++
	}
}
