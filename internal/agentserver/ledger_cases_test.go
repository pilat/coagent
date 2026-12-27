package agentserver

import (
	"context"
	"time"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/sessionwire"
)

type protocolLedgerCase struct {
	name     string
	rootOnly bool
	command  string
	want     protocolLedgerCall
	call     func(context.Context, *agentclient.Client) error
}

func protocolLedgerCases(record *sessionwire.SessionRecord) []protocolLedgerCase {
	caller := record.ID
	project := record.ProjectID
	wakeAt := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	cases := []protocolLedgerCase{
		{
			name:     "recurring",
			rootOnly: true,
			want: protocolLedgerCall{
				method: "AddRecurring",
				caller: caller,
				cron:   "CRON_TZ=UTC 0 9 * * *",
				text:   "daily check",
				fresh:  true,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.AddRecurring(ctx, caller, "CRON_TZ=UTC 0 9 * * *", "daily check", true)

				return err
			},
		},
		{
			name: "sleep",
			want: protocolLedgerCall{
				method: "AddSleep",
				caller: caller,
				callID: "sleep-call",
				wakeAt: wakeAt,
				text:   "sleep complete",
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.AddSleep(ctx, caller, "sleep-call", wakeAt, "sleep complete")

				return err
			},
		},
		{
			name:     "list schedules",
			rootOnly: true,
			want: protocolLedgerCall{
				method: "ListSchedules",
				caller: caller,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.ListSchedules(ctx, caller)

				return err
			},
		},
		{
			name:     "remove schedule",
			rootOnly: true,
			want: protocolLedgerCall{
				method: "RemoveSchedule",
				caller: caller,
				id:     31,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				return client.RemoveSchedule(ctx, caller, 31)
			},
		},
		{
			name: "pending background wait",
			want: protocolLedgerCall{
				method: "HasPendingBackgroundWait",
				caller: caller,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.HasPendingBackgroundWait(ctx, caller)

				return err
			},
		},
		{
			name: "save memory",
			want: protocolLedgerCall{
				method:  "SaveMemory",
				project: &project,
				text:    "remember",
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.SaveMemory(ctx, caller, "remember")

				return err
			},
		},
		{
			name: "delete memory",
			want: protocolLedgerCall{
				method:  "DeleteMemory",
				project: &project,
				id:      31,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				return client.DeleteMemory(ctx, caller, 31)
			},
		},
		{
			name: "list memories",
			want: protocolLedgerCall{
				method:  "ListMemoryTexts",
				project: &project,
			},
			call: func(ctx context.Context, client *agentclient.Client) error {
				_, err := client.ListMemories(ctx, caller)

				return err
			},
		},
	}

	cases = append(cases, protocolMCPAndBudgetCases(record)...)

	return cases
}
