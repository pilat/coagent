package pipeline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

const maxItems = 100

// Item is what the blocks of a group are carried out for.
type Item struct {
	Number int
	Text   string
	// From is the block whose output the list is; empty when an input of the run gives it.
	From string
}

// Items reads the list of a group as JSON values. An empty list is no error: there is nothing to do.
func (v Values) Items(each controllerapi.ForEach) ([]json.RawMessage, error) {
	ref := parseReference(strings.TrimSpace(each.List))
	text, cut, absence := v.text(ref)

	if cut || ref.part == jsonPart && v.Blocks[ref.name].TextCut {
		return nil, fmt.Errorf("the list %s is too long: its beginning was cut off", each.List)
	}

	if absence != "" {
		return nil, fmt.Errorf("the list %s is not there: %s", each.List, strings.Trim(absence, "()"))
	}

	read := lines
	if each.Format == controllerapi.ListJSON {
		read = array
	}

	items, err := read(text)
	if err != nil {
		return nil, fmt.Errorf("the list %s cannot be read: %w", each.List, err)
	}

	if len(items) > maxItems {
		return nil, fmt.Errorf("the list %s has %d items; at most %d fit", each.List, len(items), maxItems)
	}

	return items, nil
}

// NewItem returns one item of a group's stored list; numbers begin with 1.
func NewItem(each controllerapi.ForEach, items []json.RawMessage, number int) *Item {
	item := &Item{Number: number, Text: ItemText(items[number-1])}
	if ref := parseReference(strings.TrimSpace(each.List)); !ref.input {
		item.From = ref.name
	}

	return item
}

// ItemText shows an item as references give it: a text without quotes, anything else as compact JSON.
func ItemText(item json.RawMessage) string {
	text, _ := field(string(item), nil)

	return text
}

func (i Item) field(ref reference) (string, bool, string) {
	if ref.part != jsonPart {
		return i.Text, false, ""
	}

	text, found := field(i.Text, ref.path)
	if !found {
		return "", false, noItemSentence
	}

	return text, false, ""
}

func lines(text string) ([]json.RawMessage, error) {
	items := []json.RawMessage{}

	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		item, err := encode(line)
		if err != nil {
			return nil, err
		}

		items = append(items, item)
	}

	return items, nil
}

func array(text string) ([]json.RawMessage, error) {
	var items []json.RawMessage
	if json.Unmarshal([]byte(text), &items) != nil || items == nil {
		return nil, errors.New("it is no JSON array")
	}

	return items, nil
}

// encode leaves <, > and & as they are: the result is read by people and models.
func encode(value any) (json.RawMessage, error) {
	var encoded bytes.Buffer

	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encode as JSON: %w", err)
	}

	return bytes.TrimSuffix(encoded.Bytes(), []byte("\n")), nil
}
