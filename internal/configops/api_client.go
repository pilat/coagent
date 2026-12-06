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

var (
	errAPIShape = errors.New("api is not a block mapping coagent can edit in place; " +
		"rewrite api in block style and rerun")
	errAPIDrift = errors.New("the edit would change more than the api client; " +
		"rewrite api in block style and rerun")
	errAPIEmptyListen = errors.New("api.listen is present but empty; " +
		"set it to a loopback address such as 127.0.0.1:7878 or delete the line, then rerun")
)

// APIClientEdit is what an operator-run command ensures in config.yaml's api section.
type APIClientEdit struct {
	// Listen is written only when api.listen is absent.
	Listen string
	// ID names the operator entry that is added, or whose token hash is replaced.
	ID          string
	TokenSHA256 string
}

// lineEdit changes a document line by line, so every byte it does not insert or
// replace stays as the operator wrote it.
type lineEdit struct {
	lines   [][]byte
	nl      string
	inserts map[int]string
}

// EnsureAPIClient edits doc in place: inserted or replaced lines only, verified by
// re-parsing to differ from doc in api.listen (when absent) and the edit.ID entry alone.
func EnsureAPIClient(doc []byte, edit APIClientEdit) ([]byte, error) {
	before, err := config.ParseUnifiedConfig(doc)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	out, err := editAPI(doc, &root, before.API.Listen == "", edit)
	if err != nil {
		return nil, err
	}

	after, err := config.ParseUnifiedConfig(out)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errAPIDrift, err)
	}

	want := *before
	want.API = expectedAPI(before.API, edit)

	if !reflect.DeepEqual(&want, after) {
		return nil, errAPIDrift
	}

	return out, nil
}

func editAPI(doc []byte, root *yaml.Node, addListen bool, edit APIClientEdit) ([]byte, error) {
	e := &lineEdit{lines: bytes.SplitAfter(doc, []byte("\n")), nl: lineEnding(doc), inserts: map[int]string{}}
	if len(root.Content) == 0 {
		return e.appendAPI(doc, addListen, edit), nil
	}

	top := root.Content[0]
	if top.Kind != yaml.MappingNode || top.Style&yaml.FlowStyle != 0 {
		return nil, errAPIShape
	}

	key, api := mappingEntry(top, "api")
	if key == nil {
		return e.appendAPI(doc, addListen, edit), nil
	}

	if api.Kind != yaml.MappingNode || api.Style&yaml.FlowStyle != 0 || len(api.Content) == 0 {
		return nil, errAPIShape
	}

	if listen, _ := mappingEntry(api, "listen"); addListen && listen != nil {
		return nil, errAPIEmptyListen
	}

	indent := api.Content[0].Column - 1

	var head string
	if addListen {
		head = e.listenLine(indent, edit.Listen)
	}

	_, clients := mappingEntry(api, "clients")

	switch {
	case clients == nil:
		head += strings.Repeat(" ", indent) + "clients:" + e.nl + e.clientItem(indent+2, edit)
	case clients.Kind != yaml.SequenceNode || clients.Style&yaml.FlowStyle != 0:
		return nil, errAPIShape
	default:
		if err := e.ensureItem(clients, edit); err != nil {
			return nil, err
		}
	}

	// A node's Line is 1-based, so it is the 0-based index of the line after the api key.
	e.inserts[key.Line] += head

	return e.bytes(), nil
}

// ensureItem replaces the entry's token hash on its own line, or inserts the
// entry before the sequence's first dash at that dash's column.
func (e *lineEdit) ensureItem(clients *yaml.Node, edit APIClientEdit) error {
	for _, item := range clients.Content {
		if _, id := mappingEntry(item, "id"); id == nil || id.Value != edit.ID {
			continue
		}

		_, hash := mappingEntry(item, "token_sha256")
		if hash == nil || hash.Kind != yaml.ScalarNode || hash.Value == "" {
			return errAPIShape
		}

		line := e.lines[hash.Line-1]
		start := min(hash.Column-1, len(line))

		if !bytes.Contains(line[start:], []byte(hash.Value)) {
			return errAPIShape
		}

		replaced := bytes.Replace(line[start:], []byte(hash.Value), []byte(edit.TokenSHA256), 1)
		e.lines[hash.Line-1] = append(bytes.Clone(line[:start]), replaced...)

		return nil
	}

	e.inserts[clients.Line-1] += e.clientItem(clients.Column-1, edit)

	return nil
}

func (e *lineEdit) appendAPI(doc []byte, addListen bool, edit APIClientEdit) []byte {
	out := bytes.Clone(doc)
	if len(out) > 0 {
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, e.nl...)
		}

		out = append(out, e.nl...)
	}

	out = append(out, "api:"+e.nl...)
	if addListen {
		out = append(out, e.listenLine(2, edit.Listen)...)
	}

	return append(out, "  clients:"+e.nl+e.clientItem(4, edit)...)
}

// listenLine quotes the address: an IPv6 literal starts with '[', a flow sequence.
func (e *lineEdit) listenLine(indent int, listen string) string {
	return strings.Repeat(" ", indent) + `listen: "` + listen + `"` + e.nl
}

// clientItem quotes the hash so a digits-only one stays a string.
func (e *lineEdit) clientItem(dash int, edit APIClientEdit) string {
	keys := strings.Repeat(" ", dash+2)

	return strings.Repeat(" ", dash) + "- id: " + edit.ID + e.nl +
		keys + "role: " + config.APIRoleOperator + e.nl +
		keys + `token_sha256: "` + edit.TokenSHA256 + `"` + e.nl
}

func (e *lineEdit) bytes() []byte {
	var out bytes.Buffer

	for i, line := range e.lines {
		out.WriteString(e.inserts[i])
		out.Write(line)
	}

	return out.Bytes()
}

// expectedAPI is the api section the edit must produce: the entry inserted
// first, before every existing client, or replaced where it was.
func expectedAPI(api config.APIConfig, edit APIClientEdit) config.APIConfig {
	entry := config.APIClientEntry{ID: edit.ID, Role: config.APIRoleOperator, TokenSHA256: edit.TokenSHA256}
	if api.Listen == "" {
		api.Listen = edit.Listen
	}

	i := slices.IndexFunc(api.Clients, func(c config.APIClientEntry) bool { return c.ID == edit.ID })
	if i < 0 {
		api.Clients = append([]config.APIClientEntry{entry}, api.Clients...)

		return api
	}

	api.Clients = slices.Clone(api.Clients)
	api.Clients[i] = entry

	return api
}

func mappingEntry(node *yaml.Node, name string) (*yaml.Node, *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		return nil, nil
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == name {
			return node.Content[i], node.Content[i+1]
		}
	}

	return nil, nil
}

func lineEnding(doc []byte) string {
	if bytes.Contains(doc, []byte("\r\n")) {
		return "\r\n"
	}

	return "\n"
}
