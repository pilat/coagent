package processsupervisor

import (
	"fmt"
	"strings"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

const commandExcerptRunes = 80

// RenderRunning keeps error text stable because the loop detector compares it.
func RenderRunning(processes []sessionwire.Process) string {
	return renderRunning(processes, time.Time{})
}

// RenderRunningAt includes current running time and captured size.
func RenderRunningAt(processes []sessionwire.Process, now time.Time) string {
	return renderRunning(processes, now)
}

func renderRunning(processes []sessionwire.Process, now time.Time) string {
	var out strings.Builder

	for _, process := range processes {
		fmt.Fprintf(&out, "- process %s (started %s, deadline %s", process.ID,
			process.CreatedAt.Local().Format("15:04:05"), process.Deadline.Local().Format("15:04:05 MST"))

		if !now.IsZero() {
			running := max(now.Sub(process.CreatedAt), 0).Round(time.Second)
			fmt.Fprintf(&out, ", running %s, %d bytes of output", running, process.OutputSize)
		}

		out.WriteString(")")

		if command := commandExcerpt(process.Command); command != "" {
			out.WriteString(": " + command)
		}

		fmt.Fprintf(&out, "; output file %s\n", process.OutputPath)
	}

	return out.String()
}

func commandExcerpt(command string) string {
	runes := []rune(strings.Join(strings.Fields(command), " "))
	if len(runes) <= commandExcerptRunes {
		return string(runes)
	}

	return string(runes[:commandExcerptRunes]) + "…"
}
