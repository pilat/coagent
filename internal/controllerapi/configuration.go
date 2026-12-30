package controllerapi

import "context"

// Difference kinds and changes compare saved settings with those in use; they never carry values.
const (
	DifferenceNewBoxImage DifferenceKind = "box_image"
	DifferenceBoxSecret   DifferenceKind = "box_secret"
	// DifferenceOther stands for every setting that ConfigurationSettings does not hold.
	DifferenceOther DifferenceKind = "other"

	DifferenceAdded   DifferenceChange = "added"
	DifferenceChanged DifferenceChange = "changed"
	DifferenceRemoved DifferenceChange = "removed"
)

// ConfigurationController reads and changes the operator's configuration file.
type ConfigurationController interface {
	Configuration(ctx context.Context) (*ConfigurationInfo, error)
	// ChangeConfiguration returns the revision it wrote.
	ChangeConfiguration(ctx context.Context, revision string, change ConfigurationChange) (string, error)
	// ApplyConfiguration restarts the daemon with the file of this revision.
	ApplyConfiguration(ctx context.Context, revision string) error
	// DiscardConfiguration returns the file to the one the daemon started with; it returns the revision it wrote.
	DiscardConfiguration(ctx context.Context, revision string) (string, error)
}

// ConfigurationInfo is what the configuration file says beside what the daemon uses.
// Settings are returned as written in the file.
type ConfigurationInfo struct {
	Revision string
	// Saved is nil when the file is not valid; Problem then says why.
	Saved   *ConfigurationSettings
	Problem string
	// InUse is nil when the daemon has no copy of the file it started with.
	InUse          *ConfigurationSettings
	RestartPending bool
	Pending        []ConfigurationDifference
	RolledBack     bool
	Refused        []ConfigurationDifference
	SecretNames    []string
}

// ConfigurationSettings are the settings that a ConfigurationChange can change.
type ConfigurationSettings struct {
	NewBoxImage string
	BoxSecrets  []SecretInfo
}

// DifferenceKind names what kind of setting differs.
type DifferenceKind string

// DifferenceChange names what happened to a setting.
type DifferenceChange string

// ConfigurationDifference names one setting that differs between two configurations.
type ConfigurationDifference struct {
	Kind   DifferenceKind
	Name   string
	Change DifferenceChange
}

// ConfigurationChange is one change of the file; exactly one field is set.
type ConfigurationChange struct {
	NewBoxImage     *string
	PutBoxSecret    *SecretInfo
	RemoveBoxSecret string
}
