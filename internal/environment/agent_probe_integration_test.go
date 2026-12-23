//go:build integration && linux

package environment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pilat/coagent/internal/bashsandbox"
	"github.com/pilat/coagent/internal/procexec"
	"github.com/pilat/coagent/internal/sandboxpolicy"
	"github.com/pilat/coagent/internal/sessionwire"
)

const probeRequestVariable = "COAGENT_TEST_AGENT_REQUEST"

type agentProbeRequest struct {
	Action       string
	Tree         sessionwire.Tree
	OutputRoot   string
	ReportPath   string
	WritePaths   []string
	ReadPaths    []string
	Directories  []string
	Sockets      []string
	Socket       string
	DeniedFile   string
	DeniedFolder string
	VisibleFile  string
	DeniedSocket string
	Outside      string
}

type agentProbeReport struct {
	PID                int
	TokenOnStdin       bool
	TokenInEnvironment bool
	Arguments          []string
	EnvironmentDigest  string
	EnvironmentKeys    []string
	Descriptors        map[string]string
	PIDNamespace       string
	PIDs               []int
	Writes             map[string]string
	Reads              map[string]string
	Directories        map[string][]string
	DirectoryErrors    map[string]string
	Connections        map[string]bool
	ImageWriteError    string
	NestedError        string
	ChildPID           int
}

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == AgentMode {
		os.Exit(runAgentProbe())
	}
	if len(os.Args) > 1 && os.Args[1] == "__coagent_probe_inner" {
		os.Exit(runInnerProbe())
	}

	os.Exit(m.Run())
}

func runAgentProbe() int {
	procexec.CloseImageOnExec(3)
	data, err := os.ReadFile(os.Getenv(probeRequestVariable))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 21
	}
	var request agentProbeRequest
	if err := json.Unmarshal(data, &request); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 22
	}
	token, err := io.ReadAll(os.Stdin)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 22
	}
	if request.Action == "fail" {
		_, _ = fmt.Fprint(os.Stderr, "first cause\nlast cause without newline")
		return 23
	}

	report := inspectAgentProbe(token)
	probeAgentFiles(request, &report)
	if request.Tree.Sandbox.Enabled {
		image, err := os.OpenFile("/dev/coagent", os.O_WRONLY, 0)
		report.ImageWriteError = probeError(err)
		if image != nil {
			_ = image.Close()
		}
	}
	if request.Action == "nested" {
		report.NestedError = probeError(runNestedProbe(request))
	}
	if request.Action == "hang" {
		report.ChildPID, err = startProbeChild(request)
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			return 24
		}
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		return 25
	}
	if err := os.WriteFile(request.ReportPath, encoded, 0o600); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 26
	}
	if request.Action != "exit" {
		time.Sleep(time.Hour)
	}

	return 0
}

func inspectAgentProbe(token []byte) agentProbeReport {
	report := agentProbeReport{
		PID:             os.Getpid(),
		TokenOnStdin:    string(token) == "test-key",
		Arguments:       os.Args,
		Descriptors:     make(map[string]string),
		Writes:          make(map[string]string),
		Reads:           make(map[string]string),
		Directories:     make(map[string][]string),
		DirectoryErrors: make(map[string]string),
		Connections:     make(map[string]bool),
	}
	env := os.Environ()
	report.EnvironmentDigest = environmentDigest(env)
	for _, value := range env {
		name, _, _ := strings.Cut(value, "=")
		report.EnvironmentKeys = append(report.EnvironmentKeys, name)
		if strings.Contains(value, string(token)) {
			report.TokenInEnvironment = true
		}
	}
	entries, _ := os.ReadDir("/proc/self/fd")
	for _, entry := range entries {
		if target, err := os.Readlink(filepath.Join("/proc/self/fd", entry.Name())); err == nil {
			report.Descriptors[entry.Name()] = target
		}
	}
	report.PIDNamespace, _ = os.Readlink("/proc/self/ns/pid")
	entries, _ = os.ReadDir("/proc")
	for _, entry := range entries {
		if pid, err := strconv.Atoi(entry.Name()); err == nil {
			report.PIDs = append(report.PIDs, pid)
		}
	}

	return report
}

func runNestedProbe(request agentProbeRequest) error {
	policy, err := sandboxpolicy.Compile(request.Tree.PolicyRequest(request.OutputRoot))
	if err != nil {
		return fmt.Errorf("compile nested policy: %w", err)
	}
	runner, err := bashsandbox.New(bashsandbox.Config{
		Enabled: true,
		Policy:  policy,
		WorkDir: request.Tree.WorkDir,
	}, nil)
	if err != nil {
		return fmt.Errorf("build nested runner: %w", err)
	}
	image, err := procexec.OpenImage()
	if err != nil {
		return err
	}
	defer image.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd, err := runner.Command(ctx, procexec.Request{
		Image:   image,
		Args:    []string{"__coagent_probe_inner"},
		WorkDir: request.Tree.WorkDir,
	})
	if err != nil {
		return fmt.Errorf("prepare nested probe: %w", err)
	}
	defer procexec.CloseExtraFiles(cmd)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nested probe: %w: %s", err, output)
	}

	return nil
}

func runInnerProbe() int {
	data, err := os.ReadFile(os.Getenv(probeRequestVariable))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var request agentProbeRequest
	if json.Unmarshal(data, &request) != nil {
		return 2
	}
	if err := os.WriteFile(filepath.Join(request.Tree.WorkDir, "nested-write"), []byte("nested"), 0o600); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 3
	}
	if os.WriteFile(request.Outside, []byte("escape"), 0o600) == nil {
		_, _ = fmt.Fprintln(os.Stderr, "nested command wrote outside its project")
		return 4
	}
	for _, path := range []string{request.Socket, request.DeniedSocket} {
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			_ = conn.Close()
			_, _ = fmt.Fprintln(os.Stderr, "nested command reached a masked socket")
			return 5
		}
	}
	if value, err := os.ReadFile(request.DeniedFile); err == nil && len(value) != 0 {
		_, _ = fmt.Fprintln(os.Stderr, "nested command read a masked file")
		return 6
	}
	if _, err := os.ReadFile(filepath.Join(request.DeniedFolder, "secret")); err == nil {
		_, _ = fmt.Fprintln(os.Stderr, "nested command read a masked folder")
		return 7
	}
	if value, err := os.ReadFile(request.VisibleFile); err != nil || string(value) != "visible" {
		_, _ = fmt.Fprintln(os.Stderr, "nested command lost the allowed file", err)
		return 8
	}

	return 0
}

func startProbeChild(request agentProbeRequest) (int, error) {
	policy, err := sandboxpolicy.Compile(request.Tree.PolicyRequest(request.OutputRoot))
	if err != nil {
		return 0, err
	}
	runner, err := bashsandbox.New(bashsandbox.Config{
		Enabled: true,
		Policy:  policy,
		WorkDir: request.Tree.WorkDir,
	}, nil)
	if err != nil {
		return 0, err
	}
	cmd, err := runner.BashCommand(context.Background(), "exec sleep 100", request.Tree.WorkDir)
	if err != nil {
		return 0, err
	}
	defer procexec.CloseExtraFiles(cmd)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	go func() { _ = cmd.Wait() }()

	return cmd.Process.Pid, nil
}

func environmentDigest(env []string) string {
	values := slices.Clone(env)
	slices.Sort(values)
	digest := sha256.Sum256([]byte(strings.Join(values, "\x00")))
	return hex.EncodeToString(digest[:])
}

func probeError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
