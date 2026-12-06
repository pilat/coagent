package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"slices"
	"time"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/install"
)

const (
	defaultWebListen = "127.0.0.1:7878"
	webClientID      = "web"
	webReadyTimeout  = 60 * time.Second
)

const (
	webOpen webStep = iota
	webRestart
	webNoService
)

// webLink carries the token in the fragment, which a browser never sends to the server.
type webLink struct {
	listen string
	token  string
	// replaced: an existing web client's token was replaced without --new-token.
	replaced bool
}

type webStep int

// runWeb provisions the web client and prints its signed-in link. It never opens
// a browser, so the token stays out of every other process's arguments.
func runWeb(ctx context.Context, args []string) int {
	newToken := slices.Equal(args, []string{"--new-token"})
	if len(args) > 0 && !newToken {
		fmt.Fprintln(os.Stderr, "usage: coagent web [--new-token]")
		return exitError
	}

	if geteuid() == 0 {
		fmt.Fprintln(os.Stderr, "run coagent web as your login user; root's home is not where your config lives")
		return exitError
	}

	link, apply, err := prepareWeb(ctx, defaultWebListen, newToken)
	if err != nil {
		fmt.Fprintf(os.Stderr, "web client not set up: %v\n", err)
		return exitError
	}

	info := serviceInfo(ctx)

	switch nextWebStep(apply, info.Installed, info.Active) {
	case webRestart:
		if code := runDaemonVerb(ctx, install.ActionRestart); code != exitOK {
			link.print()
			fmt.Fprintln(os.Stderr, "run `coagent restart` to apply the change")

			return code
		}
	case webNoService:
		link.print()
		fmt.Println("no coagent service is installed — `coagent install` sets it up; " +
			"a daemon you run yourself needs a restart after a change")

		return exitOK
	case webOpen:
	}

	return openWeb(ctx, link)
}

// installAndOpenWeb prepares the config before the privileged install, so the
// install's own restart applies it: one sudo prompt, one restart.
func installAndOpenWeb(ctx context.Context) int {
	link, _, prepErr := prepareWeb(ctx, defaultWebListen, false)
	if code := escalate(ctx, install.ActionInstall); code != exitOK {
		return code
	}

	if prepErr != nil {
		fmt.Fprintf(os.Stderr, "web client not set up: %v\n", prepErr)
		return exitOK
	}

	_ = openWeb(ctx, link)

	return exitOK
}

func nextWebStep(apply, installed, active bool) webStep {
	switch {
	case !installed:
		return webNoService
	case apply || !active:
		return webRestart
	default:
		return webOpen
	}
}

// openWeb prints the link only once the daemon is ready and the listener accepts.
func openWeb(ctx context.Context, link webLink) int {
	st, err := waitReady(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the daemon is not ready: %v\n", err)
		link.print()

		return exitError
	}

	printSkew(st.GetBinaryVersion())

	conn, err := (&net.Dialer{Timeout: statusTimeout}).DialContext(ctx, "tcp", link.listen)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nothing answers on %s (%v) — see the daemon log\n", link.listen, err)
		link.print()

		return exitError
	}

	_ = conn.Close()

	link.print()

	return exitOK
}

func waitReady(ctx context.Context) (*coagentv1.GetStatusResponse, error) {
	socket, err := coagenthome.Join(coagenthome.SocketFileName)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, webReadyTimeout)
	defer cancel()

	for {
		st, _, err := fetchStatus(ctx, socket)
		if err == nil {
			return st, nil
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("no answer within %s: %w", webReadyTimeout, err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func serviceInfo(ctx context.Context) install.Info {
	mgr, err := install.New()
	if err != nil {
		return install.Info{}
	}

	return mgr.Info(ctx)
}

func (l webLink) url() string {
	return "http://" + l.listen + "/#token=" + l.token
}

func (l webLink) print() {
	if l.replaced {
		fmt.Println("replaced the existing web client's token; the old one stops working in every browser")
	}

	fmt.Printf("web client  %s\n", l.url())
}
