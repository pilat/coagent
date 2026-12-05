package sessionstore

import (
	"cmp"
	"slices"
	"sort"
)

// roundRow is a SubagentRound with the stored message ids its anchors resolve from.
type roundRow struct {
	SubagentRound

	fromMessage    int64
	openingMessage int64
	resultMessage  int64
}

// messageOutput pairs a root output row with the message it was published for.
type messageOutput struct {
	id, message int64
}

// roundAnchors resolves stored message ids into root output rows and subagent round numbers.
type roundAnchors struct {
	rootID  int64
	rounds  map[int64][]roundRow
	outputs []messageOutput
	byMsg   map[int64]int64
	after   []int64
}

func (a *roundAnchors) resolve(childID, parentID int64) []SubagentRound {
	rows := a.rounds[childID]
	resolved := make([]SubagentRound, 0, len(rows))

	for _, row := range rows {
		round := row.SubagentRound

		switch {
		case row.FromSessionID == a.rootID:
			round.FromOutputID = a.outputOf(row.fromMessage)
		case row.FromSessionID != 0:
			round.FromRound = a.roundAt(row.FromSessionID, row.fromMessage)
		}

		// A foreground result, delivered or not, is its call's tool result: it lands in the step that made the call.
		foreground := row.Blocking && row.EndState != "" && row.FromSessionID == parentID

		switch {
		case foreground && parentID == a.rootID:
			round.ToOutputID = a.outputOf(row.fromMessage)
		case foreground:
			round.ToRound = a.roundAt(parentID, row.fromMessage)
		case row.resultMessage == 0:
		case parentID == a.rootID:
			round.ToOutputID = a.firstOutputAfter(row.resultMessage)
		default:
			round.ToRound = a.roundAt(parentID, row.resultMessage)
		}

		resolved = append(resolved, round)
	}

	return resolved
}

// roundAt is the subagent's round in which message was written, by the rule roundOf applies.
func (a *roundAnchors) roundAt(sessionID, message int64) int64 {
	rows := a.rounds[sessionID]
	openings := make([]roundOpening, len(rows))

	for i, row := range rows {
		openings[i] = roundOpening{seq: row.Seq, message: row.openingMessage}
	}

	return roundOf(openings, message)
}

// outputOf is the root's first output row published for message: the step showing the call.
func (a *roundAnchors) outputOf(message int64) int64 {
	a.index()

	return a.byMsg[message]
}

// firstOutputAfter is the root's first output row for a message newer than message.
func (a *roundAnchors) firstOutputAfter(message int64) int64 {
	a.index()

	i := sort.Search(len(a.outputs), func(i int) bool { return a.outputs[i].message > message })
	if i == len(a.outputs) {
		return 0
	}

	return a.after[i]
}

// index sorts outputs by message and keeps, per position, the smallest output id at or after it.
func (a *roundAnchors) index() {
	if a.byMsg != nil {
		return
	}

	slices.SortFunc(a.outputs, func(x, y messageOutput) int {
		return cmp.Or(cmp.Compare(x.message, y.message), cmp.Compare(x.id, y.id))
	})

	a.byMsg = make(map[int64]int64, len(a.outputs))
	a.after = make([]int64, len(a.outputs))

	for i := len(a.outputs) - 1; i >= 0; i-- {
		a.byMsg[a.outputs[i].message] = a.outputs[i].id

		a.after[i] = a.outputs[i].id
		if i+1 < len(a.outputs) && a.after[i+1] < a.after[i] {
			a.after[i] = a.after[i+1]
		}
	}
}
