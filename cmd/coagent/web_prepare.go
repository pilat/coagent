package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configops"
	"github.com/pilat/coagent/internal/localapi"
)

// prepareWeb makes config.yaml hold api.listen and the operator client web, and
// web.token its token. apply reports a config the daemon has not booted on yet.
func prepareWeb(ctx context.Context, defaultListen string, newToken bool) (webLink, bool, error) {
	ops, err := newConfigOps()
	if err != nil {
		return webLink{}, false, err
	}

	doc, err := os.ReadFile(ops.ConfigPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return webLink{}, false, fmt.Errorf("read config: %w", err)
	}

	cfg, err := config.ParseUnifiedConfig(doc)
	if err != nil {
		return webLink{}, false, err
	}

	link := webLink{listen: cfg.API.Listen}
	if link.listen == "" {
		if err := probeListen(ctx, defaultListen); err != nil {
			return webLink{}, false, err
		}

		link.listen = defaultListen
	}

	token, reused, err := webToken(cfg.API.Clients, newToken)
	if err != nil {
		return webLink{}, false, err
	}

	link.token = token
	link.replaced = !reused && !newToken && slices.ContainsFunc(cfg.API.Clients, isWebClient)

	if reused && cfg.API.Listen != "" {
		// A marker left by a declined restart still needs one.
		pending, err := ops.LoadPending()

		return link, pending != nil, err
	}

	if err := commitWeb(ops, doc, link, !reused); err != nil {
		return webLink{}, false, err
	}

	return link, true, nil
}

// webToken returns web.token's token while the operator client web holds its hash,
// else a new one. A web client with another role is the operator's choice.
func webToken(clients []config.APIClientEntry, newToken bool) (string, bool, error) {
	i := slices.IndexFunc(clients, isWebClient)
	if i >= 0 && clients[i].Role != config.APIRoleOperator {
		return "", false, fmt.Errorf("api client %q has role %q; coagent web provisions only an operator client "+
			"— rename or remove it and rerun", webClientID, clients[i].Role)
	}

	token, err := readWebToken()
	if err != nil {
		return "", false, err
	}

	if !newToken && i >= 0 && token != "" && localapi.TokenHash(token) == clients[i].TokenSHA256 {
		return token, true, nil
	}

	token, err = localapi.NewToken()

	return token, false, err
}

// commitWeb writes a new token before the config, so a crash between them leaves a
// mismatch the next run rotates. A reused token stays put: a rename lifts running sandboxes' mask.
func commitWeb(ops configops.Service, doc []byte, link webLink, writeToken bool) error {
	out, err := configops.EnsureAPIClient(doc, configops.APIClientEdit{
		Listen:      link.listen,
		ID:          webClientID,
		TokenSHA256: localapi.TokenHash(link.token),
	})
	if err != nil {
		return err
	}

	staged, v := ops.StageEdit(out)
	if v.Failed() {
		return errors.New(v.Reason())
	}

	if writeToken {
		if err := writeWebToken(link.token); err != nil {
			return err
		}
	}

	if v := ops.Commit(staged, configops.Pending{}); v.Failed() {
		return errors.New(v.Reason())
	}

	return nil
}

func isWebClient(c config.APIClientEntry) bool { return c.ID == webClientID }

func probeListen(ctx context.Context, address string) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("%w; set api.listen to a free loopback port in config.yaml and rerun", err)
	}

	return listener.Close()
}

func readWebToken() (string, error) {
	path, err := coagenthome.Join(coagenthome.WebTokenFileName)
	if err != nil {
		return "", err
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("read web token: %w", err)
	}

	return strings.TrimSpace(string(data)), nil
}

// writeWebToken replaces web.token by rename; CreateTemp makes the file 0600.
func writeWebToken(token string) error {
	dir, err := coagenthome.Dir()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	f, err := os.CreateTemp(dir, coagenthome.WebTokenFileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("write web token: %w", err)
	}

	defer func() { _ = os.Remove(f.Name()) }()

	_, err = f.WriteString(token + "\n")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, coagenthome.WebTokenFileName))
	}

	if err != nil {
		return fmt.Errorf("write web token: %w", err)
	}

	return nil
}
