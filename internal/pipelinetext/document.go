package pipelinetext

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/pilat/coagent/internal/controllerapi"
)

// documentRunes keeps a document whole in one tool result: a model that saved a cut one would lose the rest.
const documentRunes = 20000

// ParseDocument reads a pipeline that a model wrote. A field that no pipeline has is an error, never ignored.
func ParseDocument(document []byte) (controllerapi.Pipeline, error) {
	var quoted string
	if json.Unmarshal(document, &quoted) == nil {
		document = []byte(quoted)
	}

	document = bytes.TrimSpace(document)
	if len(document) == 0 || document[0] != '{' {
		return controllerapi.Pipeline{}, errors.New("the document is no pipeline: a JSON object is required")
	}

	definition := controllerapi.Pipeline{
		Inputs: []controllerapi.PipelineInput{}, Schedules: []controllerapi.PipelineSchedule{},
		Blocks: []controllerapi.Block{}, Connections: []controllerapi.Connection{},
	}

	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&definition); err != nil {
		return controllerapi.Pipeline{}, fmt.Errorf("the document is no pipeline: %w", err)
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return controllerapi.Pipeline{}, errors.New("the document is no pipeline: something follows the JSON object")
	}

	return definition, nil
}

// DocumentText shows a pipeline as its model may save it again.
func DocumentText(definition controllerapi.Pipeline) (string, error) {
	var document strings.Builder

	encoder := json.NewEncoder(&document)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")

	if err := encoder.Encode(definition); err != nil {
		return "", fmt.Errorf("encode pipeline %q: %w", definition.Name, err)
	}

	if size := utf8.RuneCountInString(document.String()); size > documentRunes {
		return "", fmt.Errorf("pipeline %q has %d characters and can be read here only up to %d; "+
			"the user can change it in the pipeline's editor", definition.Name, size, documentRunes)
	}

	return fmt.Sprintf(
		"Pipeline %q, pipeline_id %d, revision %d, last saved by %s at %s.\n\n%s",
		definition.Name,
		definition.ID,
		definition.Revision,
		author(definition.SavedBy),
		moment(definition.UpdatedAt),
		document.String(),
	), nil
}

// ProblemsText says why a document was not saved.
func ProblemsText(problems []controllerapi.PipelineProblem) string {
	lines := make([]string, 1, 1+len(problems))
	lines[0] = "Nothing was saved. Correct this and call save_pipeline again:"

	for _, problem := range problems {
		place := ""

		switch {
		case problem.ConnectionTo != "" && problem.Block == "":
			place = fmt.Sprintf("connection from the start to %q: ", problem.ConnectionTo)
		case problem.ConnectionTo != "":
			place = fmt.Sprintf("connection from %q to %q: ", problem.Block, problem.ConnectionTo)
		case problem.Block != "":
			place = fmt.Sprintf("block %q: ", problem.Block)
		}

		lines = append(lines, "- "+place+problem.Text)
	}

	return strings.Join(lines, "\n")
}

func author(savedBy string) string {
	if savedBy == controllerapi.SavedByChat {
		return "this chat"
	}

	return "the user"
}
