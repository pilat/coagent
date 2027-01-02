//go:build integration && linux

package egress

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/boxssh"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/todo"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 5 && os.Args[1] == environment.AgentMode {
		os.Exit(runNetworkProbe())
	}
	if len(os.Args) == 5 && os.Args[1] == boxssh.ConnectMode {
		ctx := context.Background()
		if err := agentclient.CarrySSH(ctx, os.Args[2], os.Args[3], os.Args[4], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runNetworkProbe() int {
	if _, err := io.WriteString(os.Stdout, environment.AgentReady); err != nil {
		return 2
	}
	token, err := io.ReadAll(os.Stdin)
	if err != nil {
		return 2
	}
	relay, err := agentclient.NewRelay(context.Background(), os.Args[4], os.Args[3], string(token))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer relay.Close()
	go relay.Serve()
	if _, err := os.Stat("/run/coagent/ssh_config"); err != nil && os.Getenv("BOX_CRED") == "" {
		if err := networkProbeDefaultClient(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		if err := networkProbeWebFetch(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "box loopback")
	}))
	defer local.Close()
	command := exec.Command("sh", "/run/coagent/egress-probe.sh", local.URL)
	command.Stdout = os.Stderr
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 3
	}
	return 0
}

func networkProbeDefaultClient() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://public.example.test/go", nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK || string(body) != "public test host" {
		return fmt.Errorf("default HTTP client: status %d, body %q", response.StatusCode, body)
	}
	return nil
}

func networkProbeWebFetch() error {
	folder, err := os.Getwd()
	if err != nil {
		return err
	}
	stack, err := builtin.BuildStack(context.Background(), builtin.StackConfig{
		Tree:   sessionwire.Tree{WorkDir: folder},
		Loader: loader.New(),
		Todo:   todo.New(),
	})
	if err != nil {
		return err
	}
	defer stack.Close()
	result, err := stack.Registry.Get("webfetch").
		Execute(context.Background(), []byte(`{"url":"http://public.example.test/webfetch"}`))
	if err != nil {
		return err
	}
	if result.Output != "public test host" {
		return fmt.Errorf("webfetch returned %q", result.Output)
	}
	for _, scheme := range []string{"http", "https"} {
		params := fmt.Sprintf(`{"url":%q}`, scheme+"://169.254.169.254/")
		_, err := stack.Registry.Get("webfetch").Execute(context.Background(), []byte(params))
		if err == nil {
			return fmt.Errorf("webfetch reached a refused %s address", scheme)
		}
		host := "169.254.169.254"
		if scheme == "https" {
			host += ":443"
		}
		sentence := "coagent: " + host + " does not lead to a public address, and a box reaches only public hosts"
		if !strings.Contains(err.Error(), sentence) {
			return fmt.Errorf("webfetch lost the %s refusal: %w", scheme, err)
		}
	}
	return nil
}
