//go:build integration && linux

package main

import (
	"bytes"
	"html"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const walkPackageCommand = `set -eu
mkdir -p walk-package/DEBIAN walk-package/usr/local/bin
printf 'Package: coagent-walk\nVersion: 1\nArchitecture: all\nMaintainer: Walk <walk@example.test>\nDescription: local walk fixture\n' > walk-package/DEBIAN/control
printf '#!/bin/sh\nprintf "walk-installed-ok\\n"\n' > walk-package/usr/local/bin/walk-installed
chmod 755 walk-package/usr/local/bin/walk-installed
dpkg-deb --build walk-package walk.deb
sudo apt-get install -y ./walk.deb
walk-installed`

const walkProcessMarker = "walk-process-environments:"

var (
	walkFolderPattern = regexp.MustCompile(`The skill's files are in (.*?)\. Relative paths`)
	walkUploadPattern = regexp.MustCompile(`(?m)^- path: (.+)$`)
)

type walkProvider struct {
	project  string
	value    string
	mu       sync.Mutex
	requests map[string][]byte
	leaked   bool
}

func (p *walkProvider) reply(request processModelRequest) processModelReply {
	p.mu.Lock()
	p.requests[request.marker()] = append([]byte(nil), request.Raw...)
	p.mu.Unlock()

	return walkReply(request, p.project)
}

func (p *walkProvider) observe(raw []byte) {
	p.mu.Lock()
	p.leaked = p.leaked || walkRequestHasValue(raw, p.value)
	p.mu.Unlock()
}

func (p *walkProvider) request(marker string) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]byte(nil), p.requests[marker]...)
}

func (p *walkProvider) leakedValue() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.leaked
}

func walkRequestHasValue(request []byte, value string) bool {
	return bytes.Contains(request, []byte(value))
}

func walkReply(request processModelRequest, project string) processModelReply {
	switch request.marker() {
	case "e2e:schedule":
		return walkScheduleReply(request)
	case "e2e:skill", "e2e:upload", "e2e:sent":
		return walkFileReply(request)
	case "e2e:subagent", "e2e:child":
		return walkTaskReply(request, project)
	case "e2e:mcp", "e2e:mcp-call":
		return walkMCPReply(request, project)
	case "e2e:pipeline":
		return processModelReply{Text: walkPipelineAnswer}
	default:
		return walkRuntimeReply(request, project)
	}
}

func walkScheduleReply(request processModelRequest) processModelReply {
	for _, message := range request.Messages {
		if message.Role == "tool" && strings.Contains(processMessageText(message.Content), "Schedule tick #") {
			return processModelReply{Text: "tick-confirmed"}
		}
	}
	if _, ok := request.result("walk-schedule"); !ok {
		return processCall("walk-schedule", "schedule", map[string]any{"action": "create", "cron": "* * * * *"})
	}
	return processModelReply{Text: "schedule-set"}
}

func walkFileReply(request processModelRequest) processModelReply {
	switch request.marker() {
	case "e2e:skill":
		folder := walkRequestPath(request, walkFolderPattern)
		if folder == "" {
			return processModelReply{Text: "skill-folder-missing"}
		}
		return walkBashReply(
			request,
			"walk-skill",
			processQuote(filepath.Join(folder, "scripts", "run.sh")),
			"skill-confirmed",
		)
	case "e2e:upload":
		path := walkRequestPath(request, walkUploadPattern)
		if path == "" {
			return processModelReply{Text: "upload-path-missing"}
		}
		return walkBashReply(request, "walk-upload", "cat "+processQuote(path), "upload-confirmed")
	case "e2e:sent":
		return walkSentReply(request)
	default:
		return processModelReply{Text: "ready"}
	}
}

func walkTaskReply(request processModelRequest, project string) processModelReply {
	switch request.marker() {
	case "e2e:subagent":
		if _, ok := request.result("walk-subagent"); !ok {
			return processCall("walk-subagent", "task", map[string]any{
				"prompt": "e2e:child write the file", "description": "write a project file", "subagent_type": "general",
			})
		}
		return processModelReply{Text: "subagent-confirmed"}
	case "e2e:child":
		if _, ok := request.result("walk-child"); !ok {
			return processCall("walk-child", "write", map[string]any{
				"file_path": filepath.Join(project, "child.txt"), "content": "child file\n",
			})
		}
		return processModelReply{Text: "child-confirmed"}
	default:
		return processModelReply{Text: "ready"}
	}
}

func walkMCPReply(request processModelRequest, project string) processModelReply {
	switch request.marker() {
	case "e2e:mcp":
		return processMCPReply(request, filepath.Join(project, "mcp.py"))
	case "e2e:mcp-call":
		if _, ok := request.result("walk-mcp"); !ok {
			return processCall("walk-mcp", "mcp__probe__ping", map[string]any{})
		}
		return processModelReply{Text: "mcp-confirmed"}
	default:
		return processModelReply{Text: "ready"}
	}
}

func walkRuntimeReply(request processModelRequest, project string) processModelReply {
	switch request.marker() {
	case "e2e:package":
		return walkBashReply(request, "walk-package", walkPackageCommand, "package-confirmed")
	case "e2e:shared-package":
		return walkBashReply(request, "walk-shared-package", "walk-installed", "shared-package-confirmed")
	case "e2e:keys":
		return walkBashReply(
			request,
			"walk-keys",
			"env; printf '"+walkProcessMarker+"\\n'; for process_env in /proc/[0-9]*/environ; do "+
				"tr '\\000' '\\n' 2>/dev/null < \"$process_env\" || true; done; "+
				"curl --max-time 10 --noproxy '' -sS "+
				"-w '\\nmetadata-http=%{http_code}\\n' http://169.254.169.254/",
			"keys-confirmed",
		)
	case "e2e:stop":
		return walkBashReply(request, "walk-stop", "printf ready > "+processQuote(filepath.Join(project, "stop-ready"))+
			"; exec sleep 4711", "stop-unexpectedly-finished")
	case "e2e:after-stop":
		return processModelReply{Text: "new-agent-answered"}
	case "e2e:other-after-stop":
		return processModelReply{Text: "other-unaffected"}
	case "e2e:clear":
		return walkReadReply(request, "walk-clear", "clear-confirmed")
	case "e2e:background":
		if _, ok := request.result("walk-background"); !ok {
			return processCall("walk-background", "bash", map[string]any{
				"command": "printf 'background-visible\\n'; exec sleep 120", "background": true,
			})
		}
		return processModelReply{Text: "background-confirmed"}
	case "e2e:restart":
		return walkReadReply(request, "walk-restart", "restart-confirmed")
	case "e2e:package-after-restart":
		return walkBashReply(request, "walk-package-after-restart", "walk-installed", "package-survived")
	default:
		return processModelReply{Text: "ready"}
	}
}

func walkBashReply(request processModelRequest, call, command, answer string) processModelReply {
	if _, ok := request.result(call); !ok {
		return processCall(call, "bash", map[string]any{"command": command, "timeout": 30000})
	}

	return processModelReply{Text: answer}
}

func walkReadReply(request processModelRequest, call, answer string) processModelReply {
	if _, ok := request.result(call); !ok {
		return processCall(call, "read", map[string]any{"file_path": "payload.txt"})
	}

	return processModelReply{Text: answer}
}

func walkSentReply(request processModelRequest) processModelReply {
	if _, ok := request.result("walk-make-file"); !ok {
		return processCall("walk-make-file", "bash", map[string]any{
			"command": "printf 'project payload\\n' > payload.txt; printf 'file-created\\n'",
		})
	}
	if _, ok := request.result("walk-send-file"); !ok {
		return processCall("walk-send-file", "send_file", map[string]any{"file_path": "payload.txt"})
	}

	return processModelReply{Text: "sent-confirmed"}
}

func walkRequestPath(request processModelRequest, pattern *regexp.Regexp) string {
	for _, message := range slices.Backward(request.Messages) {
		if message.Role != "user" {
			continue
		}
		match := pattern.FindStringSubmatch(processMessageText(message.Content))
		if len(match) == 2 {
			return html.UnescapeString(match[1])
		}
	}

	return ""
}
