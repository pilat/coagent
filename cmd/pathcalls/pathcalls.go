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
	"slices"
	"strconv"
	"strings"
)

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

	holding := m.holding()
	values := make(map[string]int)

	for directory, count := range m.direct {
		if !m.agent[directory] {
			values["paths "+directory] = count
		}
	}

	for reference, count := range m.mentions {
		if !m.agent[reference.caller] && holding[reference.target] {
			values["paths "+reference.caller] += count
		}
	}

	for directory := range holding {
		values["holds "+directory] = 1
	}

	for _, key := range slices.Sorted(maps.Keys(values)) {
		if _, err := fmt.Fprintf(os.Stdout, "%s %d\n", key, values[key]); err != nil {
			return fmt.Errorf("write path measures: %w", err)
		}
	}

	return nil
}

func (m *measure) holding() map[string]bool {
	holding := make(map[string]bool)

	for directory := range m.direct {
		if m.agent[directory] && !exempt[directory] {
			holding[directory] = true
		}
	}

	for changed := true; changed; {
		changed = false

		for reference := range m.mentions {
			if holding[reference.target] && m.agent[reference.caller] &&
				!exempt[reference.caller] && !holding[reference.caller] {
				holding[reference.caller] = true
				changed = true
			}
		}
	}

	return holding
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
