package backgroundprocess

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

const commandExcerptRunes = 80

// Running returns the session's own advertised running processes, oldest first.
func (s *svc) Running(ctx context.Context, sessionID int64) ([]Process, error) {
	processes, err := s.store.ListRunningBySessions(ctx, []int64{sessionID})
	if err != nil {
		return nil, fmt.Errorf("list running processes: %w", err)
	}

	processes = slices.DeleteFunc(processes, func(p Process) bool { return p.AdvertisedAt == nil })

	s.mu.Lock()
	for i := range processes {
		processes[i].Command = s.liveRecords[processes[i].ID].Command
	}
	s.mu.Unlock()

	slices.SortFunc(processes, func(a, b Process) int { return cmp.Compare(a.ID, b.ID) })

	return processes, nil
}

// RenderRunning keeps error text stable because the loop detector compares it.
func RenderRunning(processes []Process) string {
	return renderRunning(processes, time.Time{})
}

// RenderRunningAt includes current running time and captured size.
func RenderRunningAt(processes []Process, now time.Time) string {
	return renderRunning(processes, now)
}

func renderRunning(processes []Process, now time.Time) string {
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
