//go:build integration && linux

package main

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func processAssertGone(t *testing.T, children []int) {
	t.Helper()
	require.Eventually(t, func() bool {
		for _, pid := range children {
			if !processGone(pid) {
				return false
			}
		}

		return true
	}, 10*time.Second, 10*time.Millisecond, "an agent, command, guardian or MCP process survived")
}

func processHasGuardian(children []int) bool {
	for _, pid := range children {
		if slices.Contains(processArguments(pid), "__coagent_process_guardian") {
			return true
		}
	}

	return false
}

func processMCPReply(request processModelRequest, script string) processModelReply {
	if _, ok := request.result("add-mcp"); !ok {
		return processCall("add-mcp", "mcp_add", map[string]any{
			"name": "probe", "scope": "project", "command": "python3", "args": []string{"-u", script},
		})
	}

	return processModelReply{Text: "mcp-configured"}
}
