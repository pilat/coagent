package boxssh

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

type offeredSession struct {
	channel  ssh.Channel
	requests chan *ssh.Request
	accepted chan struct{}
	err      error
}

type sessionChannel struct {
	ssh.Channel
	output io.Writer
	status func(string, []byte)
}

func TestServeChannels_ReleasesSessionsWaitingForTheBox(t *testing.T) {
	f := newFixture(t, "nas")
	ctx, end := context.WithCancel(t.Context())
	offers, done := f.serveOffers(ctx, t, end)
	waiting := newOfferedSession(t)
	offers <- waiting
	awaitSession(t, waiting.accepted, "accept while waiting for a call")

	finished := newOfferedSession(t)
	status := make(chan struct{})
	finished.channel.(*sessionChannel).status = func(string, []byte) { close(status) }
	startOfferedSession(finished, "true")
	offers <- finished
	awaitSession(t, status, "exit status")
	require.Len(t, f.server.slots, 2)

	end()
	awaitSession(t, done, "serveChannels to return")
	assert.Empty(t, f.server.slots)
}

func TestServeChannels_CancelsTheConnectionAfterAcceptFails(t *testing.T) {
	f := newFixture(t, "nas")
	ctx, end := context.WithCancel(t.Context())
	offers, done := f.serveOffers(ctx, t, end)
	failed := newOfferedSession(t)
	failed.err = errors.New("accept failed")
	offers <- failed
	awaitSession(t, failed.accepted, "failed accept")
	awaitSession(t, ctx.Done(), "connection context to end after failed accept")
	awaitSession(t, done, "serveChannels to return after failed accept")
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	assert.Empty(t, f.server.slots)
}

func TestServeChannels_ReapsSSHDespiteABlockedChannelWrite(t *testing.T) {
	f := newFixture(t, "nas")
	ctx, end := context.WithCancel(t.Context())
	offers, done := f.serveOffers(ctx, t, end)
	session := newOfferedSession(t)
	writing, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release) })
	session.channel.(*sessionChannel).output = callbackWriter(func(data []byte) (int, error) {
		close(writing)
		<-release

		return len(data), nil
	})
	startOfferedSession(session, "echo output; exec sleep 300")
	offers <- session
	awaitSession(t, writing, "blocked write")
	body, err := os.ReadFile(filepath.Join(f.home, "pid"))
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(body)))
	require.NoError(t, err)

	end()
	awaitSession(t, done, "serveChannels to return despite the blocked write")
	assert.Empty(t, f.server.slots)
	assert.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "the ssh process must already be reaped")
}

func TestServe_ClosesTheClientWhenItsContextEnds(t *testing.T) {
	f := newFixture(t, "nas")
	client, end, err := f.dial(t, "nas", "deploy")
	require.NoError(t, err)
	disconnected := make(chan struct{})

	go func() {
		defer close(disconnected)

		_ = client.Wait()
	}()

	end()
	awaitSession(t, disconnected, "the client to disconnect")
}

func TestServe_DeliversLargeOutputBeforeStatusWithASlowReader(t *testing.T) {
	f := newFixture(t, "nas")
	client, _, err := f.dial(t, "nas", "deploy")
	require.NoError(t, err)
	channel, requests, err := client.OpenChannel("session", nil)
	require.NoError(t, err)
	defer channel.Close()
	const size = 3 * 1024 * 1024
	command := "head -c " + strconv.Itoa(size) + " /dev/zero; printf end; exit 7"
	ok, err := channel.SendRequest("exec", true, ssh.Marshal(struct{ Command string }{command}))
	require.NoError(t, err)
	require.True(t, ok)

	select {
	case request := <-requests:
		t.Fatalf("got %v before the reader opened the SSH window", request)
	case <-time.After(100 * time.Millisecond):
	}
	var output strings.Builder
	_, err = io.Copy(&output, channel)
	require.NoError(t, err)
	assert.Equal(t, size+3, output.Len())
	assert.True(t, strings.HasSuffix(output.String(), "end"), "the end of the output is missing")
	request := <-requests
	require.NotNil(t, request)
	assert.Equal(t, "exit-status", request.Type)
	var exit struct{ Status uint32 }
	require.NoError(t, ssh.Unmarshal(request.Payload, &exit))
	assert.EqualValues(t, 7, exit.Status)
}

func TestServe_PinsTheSSHArgumentsAndAskpass(t *testing.T) {
	f := newFixture(t, "nas")
	t.Setenv("SSH_ASKPASS_REQUIRE", "force")
	session, stdout, stderr := f.session(t)
	const command = `printf '%s' "$SSH_ASKPASS_REQUIRE"`
	require.NoError(t, session.Run(command), stderr.String())
	assert.Equal(t, "never", stdout.String())
	assert.Equal(t, []string{
		"-oBatchMode=yes",
		"-oStrictHostKeyChecking=yes",
		"-oUpdateHostKeys=no",
		"-oControlPath=none",
		"-oClearAllForwardings=yes",
		"-oForwardAgent=no",
		"-oForwardX11=no",
		"-k",
		"-oPermitLocalCommand=no",
		"-oRemoteCommand=none",
		"-oEscapeChar=none",
		"-l", "deploy", "-p", "2222", "-T", "--", "nas", command,
	}, f.arguments(t))
}

func (f *fixture) serveOffers(
	ctx context.Context,
	t *testing.T,
	end context.CancelFunc,
) (chan<- ssh.NewChannel, <-chan struct{}) {
	t.Helper()
	offers := make(chan ssh.NewChannel, 2)
	done := make(chan struct{})
	t.Cleanup(func() {
		end()
		close(offers)
		awaitSession(t, done, "serveChannels cleanup")
	})
	go func() {
		defer close(done)

		f.server.serveChannels(ctx, end, "nas", offers)
	}()

	return offers, done
}

func newOfferedSession(t *testing.T) *offeredSession {
	t.Helper()
	requests := make(chan *ssh.Request, 1)
	t.Cleanup(func() { close(requests) })

	return &offeredSession{
		channel:  &sessionChannel{output: io.Discard},
		requests: requests,
		accepted: make(chan struct{}),
	}
}

func startOfferedSession(session *offeredSession, command string) {
	session.requests <- &ssh.Request{Type: "exec", Payload: ssh.Marshal(struct{ Command string }{command})}
}

func awaitSession(t *testing.T, done <-chan struct{}, operation string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", operation)
	}
}

func (s *offeredSession) ChannelType() string { return "session" }
func (s *offeredSession) ExtraData() []byte   { return nil }

func (s *offeredSession) Accept() (ssh.Channel, <-chan *ssh.Request, error) {
	close(s.accepted)

	return s.channel, s.requests, s.err
}

func (*offeredSession) Reject(ssh.RejectionReason, string) error { return nil }

func (*sessionChannel) Close() error                  { return nil }
func (*sessionChannel) Read([]byte) (int, error)      { return 0, io.EOF }
func (*sessionChannel) Stderr() io.ReadWriter         { return discardStream{} }
func (c *sessionChannel) Write(p []byte) (int, error) { return c.output.Write(p) }

func (c *sessionChannel) SendRequest(name string, _ bool, payload []byte) (bool, error) {
	if c.status != nil {
		c.status(name, payload)
	}

	return false, nil
}

type discardStream struct{}

func (discardStream) Read([]byte) (int, error)    { return 0, io.EOF }
func (discardStream) Write(p []byte) (int, error) { return len(p), nil }

type callbackWriter func([]byte) (int, error)

func (write callbackWriter) Write(p []byte) (int, error) { return write(p) }
