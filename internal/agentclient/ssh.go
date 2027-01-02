package agentclient

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

const maxSSHRefusal = 4 << 10

// CarrySSH carries one connection of a box's ssh to a name of box.ssh, through the relay that proxyURL names, until
// either side ends it. A refusal is the error's text.
func CarrySSH(ctx context.Context, proxyURL, name, port string, in io.Reader, out io.Writer) error {
	proxy, err := url.Parse(proxyURL)
	if err != nil || proxy.Host == "" {
		return errors.New("HTTP_PROXY does not name the box's way to the network")
	}

	relay, err := (&net.Dialer{}).DialContext(ctx, "tcp", proxy.Host)
	if err != nil {
		return fmt.Errorf("reach the box's way to the network: %w", err)
	}
	defer relay.Close()

	stop := context.AfterFunc(ctx, func() { _ = relay.Close() })
	defer stop()

	server, err := requestSSH(relay, net.JoinHostPort(name, port))
	if err != nil {
		return err
	}
	defer server.Close()

	go func() {
		defer relay.Close()

		_, _ = io.Copy(relay, in)
	}()

	if _, err := io.Copy(out, server); err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("carry the connection to %s: %w", name, err)
	}

	return nil
}

// requestSSH returns the response's body to read on from, because it may already hold the server's first bytes.
func requestSSH(relay io.ReadWriter, address string) (io.ReadCloser, error) {
	if _, err := fmt.Fprintf(relay, "GET ssh://%[1]s HTTP/1.1\r\nHost: %[1]s\r\n\r\n", address); err != nil {
		return nil, fmt.Errorf("ask for %s: %w", address, err)
	}

	response, err := http.ReadResponse(bufio.NewReader(relay), nil)
	if err != nil {
		return nil, fmt.Errorf("read the answer for %s: %w", address, err)
	}

	if response.StatusCode == http.StatusOK {
		return response.Body, nil
	}
	defer response.Body.Close()

	reason, err := io.ReadAll(io.LimitReader(response.Body, maxSSHRefusal))
	if err != nil {
		return nil, fmt.Errorf("read the refusal for %s: %w", address, err)
	}

	return nil, errors.New(strings.TrimSpace(string(reason)))
}
