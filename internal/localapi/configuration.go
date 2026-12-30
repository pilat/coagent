package localapi

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

var (
	differenceKinds = map[controllerapi.DifferenceKind]coagentv1.ConfigurationDifference_Kind{
		controllerapi.DifferenceNewBoxImage: coagentv1.ConfigurationDifference_KIND_NEW_BOX_IMAGE,
		controllerapi.DifferenceBoxSecret:   coagentv1.ConfigurationDifference_KIND_BOX_SECRET,
		controllerapi.DifferenceOther:       coagentv1.ConfigurationDifference_KIND_OTHER,
	}
	differenceChanges = map[controllerapi.DifferenceChange]coagentv1.ConfigurationDifference_Change{
		controllerapi.DifferenceAdded:   coagentv1.ConfigurationDifference_CHANGE_ADDED,
		controllerapi.DifferenceChanged: coagentv1.ConfigurationDifference_CHANGE_CHANGED,
		controllerapi.DifferenceRemoved: coagentv1.ConfigurationDifference_CHANGE_REMOVED,
	}
)

type configurationService struct{}

func (configurationService) GetConfiguration(
	ctx context.Context,
	_ *coagentv1.GetConfigurationRequest,
) (*coagentv1.GetConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	current, err := author.control.Configuration(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.GetConfigurationResponse{
		Revision:       current.Revision,
		Saved:          configurationSettings(current.Saved),
		Problem:        current.Problem,
		InUse:          configurationSettings(current.InUse),
		RestartPending: current.RestartPending,
		Pending:        configurationDifferences(current.Pending),
		RolledBack:     current.RolledBack,
		Refused:        configurationDifferences(current.Refused),
		SecretNames:    current.SecretNames,
	}

	return response, nil
}

func (configurationService) ChangeConfiguration(
	ctx context.Context,
	req *coagentv1.ChangeConfigurationRequest,
) (*coagentv1.ChangeConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	change, err := configurationChange(req)
	if err != nil {
		return nil, err
	}

	revision, err := author.control.ChangeConfiguration(ctx, req.GetRevision(), change)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.ChangeConfigurationResponse{Revision: revision}, nil
}

func (configurationService) ApplyConfiguration(
	ctx context.Context,
	req *coagentv1.ApplyConfigurationRequest,
) (*coagentv1.ApplyConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.ApplyConfiguration(ctx, req.GetRevision()); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.ApplyConfigurationResponse{}, nil
}

func (configurationService) DiscardConfiguration(
	ctx context.Context,
	req *coagentv1.DiscardConfigurationRequest,
) (*coagentv1.DiscardConfigurationResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	revision, err := author.control.DiscardConfiguration(ctx, req.GetRevision())
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.DiscardConfigurationResponse{Revision: revision}, nil
}

func configurationSettings(settings *controllerapi.ConfigurationSettings) *coagentv1.Configuration {
	if settings == nil {
		return nil
	}

	saved := &coagentv1.Configuration{
		NewBoxImage: settings.NewBoxImage,
	}
	for _, entry := range settings.BoxSecrets {
		saved.BoxSecrets = append(
			saved.BoxSecrets,
			&coagentv1.Secret{Name: entry.Name, Hosts: entry.Hosts},
		)
	}

	return saved
}

func configurationDifferences(
	differences []controllerapi.ConfigurationDifference,
) []*coagentv1.ConfigurationDifference {
	listed := make([]*coagentv1.ConfigurationDifference, 0, len(differences))
	for _, difference := range differences {
		listed = append(listed, &coagentv1.ConfigurationDifference{
			Kind:   differenceKinds[difference.Kind],
			Name:   difference.Name,
			Change: differenceChanges[difference.Change],
		})
	}

	return listed
}

func configurationChange(req *coagentv1.ChangeConfigurationRequest) (controllerapi.ConfigurationChange, error) {
	var change controllerapi.ConfigurationChange

	switch entry := req.GetChange().(type) {
	case *coagentv1.ChangeConfigurationRequest_NewBoxImage:
		change.NewBoxImage = &entry.NewBoxImage
	case *coagentv1.ChangeConfigurationRequest_PutBoxSecret:
		change.PutBoxSecret = &controllerapi.SecretInfo{
			Name:  entry.PutBoxSecret.GetName(),
			Hosts: entry.PutBoxSecret.GetHosts(),
		}
	case *coagentv1.ChangeConfigurationRequest_RemoveBoxSecret:
		change.RemoveBoxSecret = entry.RemoveBoxSecret
	default:
		return change, connect.Errorf(connect.CodeInvalidArgument, "change is required")
	}

	return change, nil
}
