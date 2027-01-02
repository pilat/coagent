package pipeline

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/controllerapi"
)

const (
	maxBlocks        = 30
	maxInputs        = 20
	maxSchedules     = 20
	maxReferences    = 20
	maxLimit         = 100
	maxScriptBytes   = 64 * 1024
	maxTextBytes     = 16 * 1024
	maxDocumentBytes = 128 * 1024
)

const nameRule = "starts with a letter, has at most 40 letters, digits, spaces, _ or - and does not end with a space"

var validName = regexp.MustCompile(`^[A-Za-z]([A-Za-z0-9 _-]{0,38}[A-Za-z0-9_-])?$`)

// CheckModel refuses a model that is not configured or an effort that the model does not accept.
type CheckModel func(model, effort string) error

type validator struct {
	level
	withinLimits bool
	hasItems     bool
	inputs       map[string]bool
	variables    map[string]string
	problems     []controllerapi.PipelineProblem
}

// Validate reports up to 100 independent problems, including above 30 blocks or 128 KiB.
// Within both limits it also checks connections, block references and paths on the declared graph.
func Validate(
	definition controllerapi.Pipeline,
	checkModel CheckModel,
	checkImage func(string) error,
	checkSchedule func(expression, zone string) error,
) []controllerapi.PipelineProblem {
	v := &validator{
		definition: definition,
		hasItems: slices.ContainsFunc(definition.Blocks, func(block controllerapi.Block) bool {
			return forEach(block) != nil
		}),
		inputs:    make(map[string]bool),
		variables: make(map[string]string),
	}

	v.withinLimits = v.checkWhole()

	if err := checkImage(definition.Image); err != nil {
		v.report("", "The image %v.", err)
	}

	v.checkInputs()
	v.checkSchedules(checkSchedule)
	v.checkBlocks(checkModel)

	return v.problems
}

// checkBlocks checks the blocks and connections of one level, and through its groups those of the level below.
func (v *validator) checkBlocks(checkModel CheckModel) {
	if v.withinLimits {
		graph := declaredGraph(v.definition)
		v.graph = &graph
	}

	for _, block := range v.definition.Blocks {
		v.checkName(block)
		v.checkBlock(block, checkModel)
	}

	if v.graph != nil {
		v.checkConnections()
		v.checkPaths()
	}
}

func (v *validator) checkWhole() bool {
	withinLimits := true

	if !validName.MatchString(v.definition.Name) {
		v.report("", "The name of a pipeline %s.", nameRule)
	}

	if count := len(v.definition.AllBlocks()); count == 0 || count > maxBlocks {
		v.report("", "A pipeline has 1 to %d blocks; this one has %d.", maxBlocks, count)

		if count > maxBlocks {
			withinLimits = false
		}
	}

	document, err := json.Marshal(v.definition)
	if err != nil {
		v.report("", "The pipeline cannot be stored: %v.", err)
		return false
	}

	if len(document) > maxDocumentBytes {
		v.report("", "The pipeline takes %d bytes; at most %d fit.", len(document), maxDocumentBytes)

		withinLimits = false
	}

	return withinLimits
}

func (v *validator) checkInputs() {
	if count := len(v.definition.Inputs); count > maxInputs {
		v.report("", "A pipeline has at most %d inputs; this one has %d.", maxInputs, count)
	}

	for _, input := range v.definition.Inputs {
		v.inputs[input.Name] = true

		if !validName.MatchString(input.Name) {
			v.report("", "The name of an input %s; %q does not.", nameRule, input.Name)
			continue
		}

		if owner := v.claim(input.Name, variableName(inputVariable, input.Name)); owner != "" {
			v.report(
				"",
				"The input %q is named too much like %q: scripts could not tell them apart.",
				input.Name,
				owner,
			)
		}
	}
}

func (v *validator) checkName(block controllerapi.Block) {
	if !validName.MatchString(block.Name) {
		v.report(block.Name, "The name of a block %s.", nameRule)
		return
	}

	if block.Name == inputWord {
		v.report(block.Name, "The name %q stands for the inputs of a run.", inputWord)
	}

	if block.Name == itemWord && v.hasItems {
		v.report(block.Name, "The name %q stands for the item of a group.", itemWord)
	}

	variable := variableName(blockVariable, block.Name)
	if owner := v.claim(block.Name, variable, variable+errorsVariable, variable+statusVariable); owner != "" {
		v.report(block.Name, "The name is too much like %q: scripts could not tell them apart.", owner)
	}
}

// claim takes the environment variables for owner, or returns who has one of them already.
func (v *validator) claim(owner string, variables ...string) string {
	for _, variable := range variables {
		if taken := v.variables[variable]; taken != "" {
			return taken
		}
	}

	for _, variable := range variables {
		v.variables[variable] = owner
	}

	return ""
}

func (v *validator) checkAI(block controllerapi.Block, checkModel CheckModel) {
	if block.Script != "" {
		v.report(block.Name, "An AI block has no program.")
	}

	settings := block.Settings()
	if err := checkModel(settings.Model, settings.Effort); err != nil {
		v.report(block.Name, "%s.", err)
	}

	if size := len(settings.Instructions); size > maxTextBytes {
		v.report(block.Name, "The instructions take %d bytes; at most %d fit.", size, maxTextBytes)
	}

	if size := len(settings.Message); size > maxTextBytes {
		v.report(block.Name, "The message takes %d bytes; at most %d fit.", size, maxTextBytes)
	}

	if strings.TrimSpace(settings.Message) == "" {
		v.report(block.Name, "The message is empty.")
	}

	v.checkReferences("The message", settings.Message, v.known(block.Name),
		func(format string, args ...any) { v.report(block.Name, format, args...) })
}

// Nil known leaves block references unchecked when the document is too large for graph work.
// Input references remain independent of the graph.
func (v *validator) checkReferences(
	place, template string,
	known map[string]bool,
	report func(format string, args ...any),
) {
	if len(template) > maxTextBytes {
		return
	}

	refs := references(template)
	if len(refs) > maxReferences {
		report("%s names %d values; at most %d fit.", place, len(refs), maxReferences)
		return
	}

	for _, ref := range refs {
		switch {
		case ref.input:
			if !v.inputs[ref.name] {
				report("%s names the input %q, which the pipeline does not have.", place, ref.name)
			}
		case v.item && ref.name == itemWord:
			if !ref.known() || (ref.part != "" && ref.part != jsonPart) {
				report("%s asks the item for something else than .%s with a path.", place, jsonPart)
			}
		case known == nil:
			continue
		case !known[ref.name]:
			report("%s names %q, which is no block that can run before.", place, ref.name)
		case !ref.known():
			report("%s asks %q for something else than .%s, .%s, .%s or .%s with a path.",
				place, ref.name, errorsPart, statusPart, logPart, jsonPart)
		}
	}
}

func (v *validator) checkCommand(block controllerapi.Block) {
	if !block.Kind.Command() {
		v.report(block.Name, "There is no kind of block called %q.", block.Kind)
		return
	}

	if block.AI != nil {
		v.report(block.Name, "Only an AI block has settings for a model.")
	}

	switch {
	case strings.TrimSpace(block.Script) == "":
		v.report(block.Name, "The program is empty.")
	case len(block.Script) > maxScriptBytes:
		v.report(block.Name, "The program takes %d bytes; at most %d fit.", len(block.Script), maxScriptBytes)
	case strings.Contains(block.Script, "\x00"):
		v.report(block.Name, "The program contains a NUL byte.")
	}
}
