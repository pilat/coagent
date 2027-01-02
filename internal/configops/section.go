package configops

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/pilat/coagent/internal/config"
)

const sectionIndent = 2

// editSection changes one top-level section of config.yaml. Every line outside the section stays as the operator
// wrote it; inside it comments stay, while blank lines and indentation become the encoder's.
func editSection(doc []byte, name, entry string, edit func(section *yaml.Node) error) ([]byte, error) {
	e := &lineEdit{lines: bytes.SplitAfter(doc, []byte("\n")), nl: lineEnding(doc)}

	start, end, err := e.section(doc, name)
	if err != nil {
		return nil, err
	}

	section, err := e.encodeSection(name, bytes.Join(e.lines[start:end], nil), edit)
	if err != nil {
		return nil, err
	}

	before := bytes.Join(e.lines[:start], nil)
	if len(before) > 0 && !bytes.HasSuffix(before, []byte("\n")) {
		before = append(before, e.nl...)
	}

	out := slices.Concat(before, section, bytes.Join(e.lines[end:], nil))
	if err := sameOutside(doc, out, name, entry); err != nil {
		return nil, err
	}

	return out, nil
}

// section returns the section's lines as a half-open range, empty at the end of a document that lacks it.
func (e *lineEdit) section(doc []byte, name string) (int, int, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return 0, 0, fmt.Errorf("parsing config file: %w", err)
	}

	if len(root.Content) == 0 {
		return len(e.lines), len(e.lines), nil
	}

	top := root.Content[0]
	if top.Kind != yaml.MappingNode || top.Style&yaml.FlowStyle != 0 || top.Column != 1 {
		return 0, 0, sectionShapeError(name)
	}

	start, end := len(e.lines), len(e.lines)

	for i := 0; i < len(top.Content); i += 2 {
		if top.Content[i].Value != name {
			continue
		}

		start = top.Content[i].Line - 1
		if i+2 < len(top.Content) {
			end = top.Content[i+2].Line - 1
		}
	}

	// Blank lines and comments in the first column belong to what follows the section.
	for end > start+1 && outsideSection(e.lines[end-1]) {
		end--
	}

	return start, end, nil
}

func (e *lineEdit) encodeSection(name string, text []byte, edit func(section *yaml.Node) error) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(text, &root); err != nil {
		return nil, sectionShapeError(name)
	}

	if len(root.Content) == 0 {
		root = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}

	section, err := child(root.Content[0], name)
	if err != nil {
		return nil, err
	}

	if err := edit(section); err != nil {
		return nil, err
	}

	if len(section.Content) == 0 {
		return nil, nil
	}

	var out bytes.Buffer

	clearMergeTags(section)

	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(sectionIndent)

	if err := encoder.Encode(&root); err != nil {
		return nil, fmt.Errorf("encode %s: %w", name, err)
	}

	return bytes.ReplaceAll(out.Bytes(), []byte("\n"), []byte(e.nl)), nil
}

func outsideSection(line []byte) bool {
	return len(bytes.TrimSpace(line)) == 0 || bytes.HasPrefix(line, []byte("#"))
}

func clearMergeTags(node *yaml.Node) {
	if node.Tag == "!!merge" && node.Style&yaml.TaggedStyle == 0 {
		node.Tag = ""
	}

	for _, child := range node.Content {
		clearMergeTags(child)
	}
}

// sameOutside protects other sections and entries from changes through YAML anchors.
func sameOutside(before, after []byte, name, entry string) error {
	var was, is map[string]any
	if err := errors.Join(yaml.Unmarshal(before, &was), yaml.Unmarshal(after, &is)); err != nil {
		return sectionShapeError(name)
	}

	if name == providersSection || name == modelsSection {
		if err := sameEntries(before, after, name, entry); err != nil {
			return err
		}
	}

	delete(was, name)
	delete(is, name)

	if len(was)+len(is) > 0 && !reflect.DeepEqual(was, is) {
		return sectionShapeError(name)
	}

	return nil
}

func sameEntries(before, after []byte, name, entry string) error {
	var kept [2]map[string]any

	for i, document := range [][]byte{before, after} {
		var settings struct {
			Providers map[string]config.ProviderEntry `yaml:"providers"`
			Models    []config.ModelEntry             `yaml:"models"`
		}
		if err := yaml.Unmarshal(document, &settings); err != nil {
			return sectionShapeError(name)
		}

		kept[i] = make(map[string]any)

		if name == providersSection {
			for name, provider := range settings.Providers {
				kept[i][name] = provider
			}
		} else {
			for _, model := range settings.Models {
				kept[i][model.ID] = model
			}
		}

		delete(kept[i], entry)
	}

	if !reflect.DeepEqual(kept[0], kept[1]) {
		return fmt.Errorf(
			"the edit would also change another %s through a YAML anchor; edit config.yaml on the server",
			strings.TrimSuffix(name, "s"),
		)
	}

	return nil
}

func sectionShapeError(name string) error {
	return fmt.Errorf(
		"%s cannot be edited in place as config.yaml is written now; edit it on the server",
		name,
	)
}

// child returns the named collection of a mapping and adds an empty mapping where there is none.
// An alias is refused: an edit of it would be lost, or would change the place it points to.
func child(parent *yaml.Node, name string) (*yaml.Node, error) {
	_, value := mappingEntry(parent, name)
	if value == nil {
		value = &yaml.Node{Kind: yaml.MappingNode}
		setEntry(parent, name, value)
	}

	if value.Kind == yaml.ScalarNode && value.ShortTag() == "!!null" {
		*value = yaml.Node{Kind: yaml.MappingNode, LineComment: value.LineComment}
	}

	if value.Kind != yaml.MappingNode && value.Kind != yaml.SequenceNode {
		return nil, sectionShapeError(name)
	}

	return value, nil
}

// asList makes a list of what child returns for a collection that was missing or empty.
func asList(node *yaml.Node, section string) error {
	if node.Kind == yaml.MappingNode && len(node.Content) == 0 {
		node.Kind = yaml.SequenceNode
		node.Tag = ""
	}

	if node.Kind != yaml.SequenceNode {
		return sectionShapeError(section)
	}

	return nil
}

// setEntry keeps the comment that stands beside a replaced value.
func setEntry(parent *yaml.Node, name string, value *yaml.Node) {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value != name {
			continue
		}

		previous := parent.Content[i+1]
		value.LineComment = previous.LineComment

		if previous.Kind == yaml.ScalarNode && value.Kind == yaml.ScalarNode {
			value.Style = previous.Style
		}

		parent.Content[i+1] = value

		return
	}

	parent.Content = append(parent.Content, scalar(name), value)
}

func removeEntry(parent *yaml.Node, name string) bool {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == name {
			parent.Content = slices.Delete(parent.Content, i, i+2)

			return true
		}
	}

	return false
}

func scalar(value string) *yaml.Node {
	node := &yaml.Node{}
	node.SetString(strings.TrimSpace(value))

	return node
}

// setList replaces a list of texts; an equal one keeps its comments and its layout.
func setList(parent *yaml.Node, name string, values []string) {
	list := &yaml.Node{Kind: yaml.SequenceNode}
	for _, value := range values {
		list.Content = append(list.Content, scalar(value))
	}

	_, current := mappingEntry(parent, name)
	if current != nil && slices.EqualFunc(current.Content, list.Content, sameText) {
		return
	}

	setEntry(parent, name, list)
}

func sameText(left, right *yaml.Node) bool { return left.Value == right.Value }
