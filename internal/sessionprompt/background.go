package sessionprompt

import (
	"fmt"
	"strings"

	"github.com/pilat/coagent/internal/sessionwire"
)

// BackgroundSectionMarker identifies the host-authored snapshot inside checkpoints.
const BackgroundSectionMarker = "\n\n# Active background work\n"

// BuildActiveBackgroundSection keeps live process and subagent context across compaction.
func BuildActiveBackgroundSection(processes string, links []sessionwire.ActiveSubagent) string {
	if processes == "" && len(links) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString(BackgroundSectionMarker)
	b.WriteString(
		"Snapshot from activation start: these processes and subagents were running or awaiting result delivery. " +
			"Later Bash, task, cancellation, and completion observations take precedence. " +
			"Their result arrives automatically in a later turn; do not use timers to poll. " +
			"Continue useful independent work; when none remains, briefly report what is still running and end the response.\n",
	)

	b.WriteString(processes)

	for _, l := range links {
		kind := "background"
		if l.Blocking {
			kind = "blocking"
		}

		fmt.Fprintf(&b, "- #%d (%s): %s\n", l.ChildID, kind, l.State)
	}

	return b.String()
}
