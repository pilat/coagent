package configops

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
)

// ReplaceSummary is the applied receipt's one-liner; it restates the deletion
// semantics so a model cannot read an applied fragment as a merge.
const ReplaceSummary = "replaced the ENTIRE configuration document — every section or entry absent from it was deleted"

// Service is the whole-document mutation layer: config_edit or the operator CLI
// stages a candidate, commits it, and leaves a marker for boot rollback.
type Service interface {
	// StageDocument validates a caller-supplied complete candidate document —
	// strict parse, secrets resolved, defaults and semantic checks applied —
	// and returns the staged candidate without writing. It is the raw-document
	// editing path for config_edit.
	StageDocument(candidate []byte) (*Staged, Verdict)
	// StageEdit validates a host-authored edit of the live document like
	// StageDocument, without the models guard: the edit keeps whatever models it has.
	StageEdit(candidate []byte) (*Staged, Verdict)
	// Commit replaces config.yaml with a staged candidate, leaving behind the
	// pending-apply marker that lets the daemon roll back a failed boot.
	Commit(staged *Staged, p Pending) Verdict
	// LoadPending reads the pending-apply marker; nil when there is none.
	LoadPending() (*Pending, error)
	// ResolvePending decides what a boot makes of a marker, rolling back when the
	// startup validation it wrapped failed. The marker stays until ClearPending.
	ResolvePending(p Pending, bootErr error) (Outcome, error)
	// ClearPending removes the marker p came from — the caller's acknowledgement
	// that boot resolved it. A marker superseded by a newer apply is left alone.
	ClearPending(p Pending) error
	// KeepBooted keeps the file of this revision as the one a failed boot returns to;
	// a file that has changed since it was loaded is not kept.
	KeepBooted(revision string) error
	// ReadCopy reads a config that this service kept beside config.yaml.
	ReadCopy(kept Copy) ([]byte, error)
	// Secrets reads the secrets file as the next boot would.
	Secrets() (config.Secrets, error)
	// ConfigHash is the current file's sha256, "" when there is no file.
	ConfigHash() (string, error)
	// ConfigPath is where the config this service mutates lives.
	ConfigPath() string
	// ReadDocument reads config.yaml for an agent, through one link at most.
	ReadDocument() ([]byte, error)
}

// Staged is a validated candidate config: the exact bytes that will replace
// config.yaml, plus what the apply pipeline needs to describe and verify itself.
type Staged struct {
	// Data is the rendered candidate — raw, with ${VAR} references intact.
	Data []byte
	// Hash is Data's sha256, hex-encoded. The pending-apply marker carries it so
	// a daemon booting after a crash can tell "the write landed" from "it never
	// happened".
	Hash string
	// Summary is the whole-document receipt's one-liner.
	Summary string
}

var _ Service = (*svc)(nil)

type svc struct {
	configPath  string
	secretsPath string
	now         func() time.Time
}

func New(configPath, secretsPath string) Service {
	return &svc{configPath: configPath, secretsPath: secretsPath, now: time.Now}
}

func (s *svc) ConfigPath() string { return s.configPath }

func (s *svc) ReadDocument() ([]byte, error) {
	data, err := coagenthome.ReadOwnFile(s.configPath)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	return data, nil
}

func (s *svc) Secrets() (config.Secrets, error) {
	secrets, err := config.LoadSecretsFrom(s.secretsPath)
	if err != nil {
		return nil, fmt.Errorf("load secrets: %w", err)
	}

	return secrets, nil
}

// StageDocument validates the complete candidate as given. Credentials may be
// literal values or ${VAR} references; semantic validation resolves against a
// fresh disk read. The staged bytes are the validated candidate verbatim —
// user formatting is preserved and the hash matches what a boot will parse.
func (s *svc) StageDocument(candidate []byte) (*Staged, Verdict) {
	if len(bytes.TrimSpace(candidate)) == 0 {
		return nil, Reject("", errors.New("empty configuration document"))
	}

	parsed, err := config.ParseUnifiedConfig(candidate)
	if err != nil {
		return nil, Reject("", err)
	}

	if len(parsed.Models) == 0 {
		return nil, Reject(
			"",
			errors.New(
				"complete replacement configuration must include at least one model; configuration fragments cannot replace the live document",
			),
		)
	}

	staged, v := s.StageEdit(candidate)
	if v.Failed() {
		return nil, v
	}

	staged.Summary = ReplaceSummary

	return staged, v
}

func (s *svc) StageEdit(candidate []byte) (*Staged, Verdict) {
	// A candidate that cannot be committed is refused before the caller acts on it.
	if _, err := configTarget(s.configPath); err != nil {
		return nil, Reject("", err)
	}

	secrets, err := config.LoadSecretsFrom(s.secretsPath)
	if err != nil {
		return nil, Reject("", err)
	}

	if _, err := config.ParseAndResolve(candidate, secrets); err != nil {
		return nil, Reject("", err)
	}

	sum := sha256.Sum256(candidate)

	return &Staged{Data: candidate, Hash: hex.EncodeToString(sum[:])}, OK()
}

// Commit's write order is the contract — backup, marker, config. The marker's
// hash is what tells the next boot whether the write ever landed.
func (s *svc) Commit(staged *Staged, p Pending) Verdict {
	if staged == nil {
		return Reject("", errors.New("nothing staged"))
	}

	target, err := configTarget(s.configPath)
	if err != nil {
		return Reject("", err)
	}

	bak, err := backupConfig(s.configPath, s.now().Format(backupStamp))
	if err != nil {
		return Reject("", err)
	}

	p.BakPath = bak
	p.NewHash = staged.Hash

	if err := writeMarker(s.markerPath(), p); err != nil {
		return Reject("", err)
	}

	if err := writeConfigFile(target, staged.Data); err != nil {
		return Reject("", err)
	}

	pruneBackups(s.configPath)

	return OK()
}
