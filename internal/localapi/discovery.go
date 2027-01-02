package localapi

import (
	"context"
	"path/filepath"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/v1"
	"github.com/pilat/coagent/internal/controllerapi"
)

type discoveryService struct{}

func (discoveryService) ListModels(
	ctx context.Context,
	_ *coagentv1.ListModelsRequest,
) (*coagentv1.ListModelsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	result, err := author.control.ListModels(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListModelsResponse{}
	for _, entry := range result.Models {
		response.Models = append(response.Models, model(entry))
	}

	return response, nil
}

func (discoveryService) ListSkills(
	ctx context.Context,
	req *coagentv1.ListSkillsRequest,
) (*coagentv1.ListSkillsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	result, err := author.control.ListSkills(ctx, controllerapi.ConfigSkillsData{SessionID: req.GetSessionId()})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListSkillsResponse{}
	for _, entry := range result.Skills {
		response.Skills = append(response.Skills, skill(entry))
	}

	return response, nil
}

func (discoveryService) ListCommands(
	ctx context.Context,
	req *coagentv1.ListCommandsRequest,
) (*coagentv1.ListCommandsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	// The skills read carries the root check and authorization for the whole response.
	result, err := author.control.ListSkills(ctx, controllerapi.ConfigSkillsData{SessionID: req.GetSessionId()})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListCommandsResponse{}
	for _, command := range controllerapi.SessionCommands {
		response.Commands = append(response.Commands, &coagentv1.SlashCommand{
			Text:           command.Name,
			ArgumentHint:   command.ArgumentHint,
			Description:    command.Description,
			TakesArguments: command.Arguments,
			ReadOnly:       command.ReadOnly,
			Immediate:      command.Immediate,
		})
	}

	for _, entry := range result.Skills {
		response.Skills = append(response.Skills, &coagentv1.SlashCommand{
			Text:           controllerapi.CommandSkill + " " + entry.Name,
			ArgumentHint:   "[args]",
			Description:    entry.Description,
			TakesArguments: true,
		})
	}

	return response, nil
}

func (discoveryService) ListProjects(
	ctx context.Context,
	_ *coagentv1.ListProjectsRequest,
) (*coagentv1.ListProjectsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	result, err := author.control.ListRecentProjects(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListProjectsResponse{}
	for _, entry := range result.Projects {
		response.Projects = append(response.Projects, project(entry))
	}

	return response, nil
}

func (discoveryService) ListSpawnFavorites(
	ctx context.Context,
	_ *coagentv1.ListSpawnFavoritesRequest,
) (*coagentv1.ListSpawnFavoritesResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	paths, err := author.control.SpawnFavorites(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.ListSpawnFavoritesResponse{Paths: paths}, nil
}

func (discoveryService) CreateProject(
	ctx context.Context,
	req *coagentv1.CreateProjectRequest,
) (*coagentv1.CreateProjectResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if req.GetWorkDir() != "" && !filepath.IsAbs(req.GetWorkDir()) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "work_dir must be an absolute path")
	}

	result, err := author.control.CreateProject(ctx, controllerapi.ProjectCreateData{
		Name: req.GetName(), Temporary: req.GetTemporary(), WorkDir: req.GetWorkDir(),
	})
	if err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.CreateProjectResponse{Path: result.Path, Name: result.Name}, nil
}

func (discoveryService) ListBoxes(
	ctx context.Context,
	_ *coagentv1.ListBoxesRequest,
) (*coagentv1.ListBoxesResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	result, err := author.control.ListBoxes(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListBoxesResponse{DefaultBoxImage: result.DefaultBoxImage}
	for _, entry := range result.Boxes {
		response.Boxes = append(response.Boxes, &coagentv1.Box{
			WorkDir:     entry.WorkDir,
			ProjectName: entry.ProjectName,
			ForImage:    entry.ForImage,
			Image:       entry.Image,
			Running:     entry.Running,
			ContainerId: entry.ContainerID,
		})
	}

	return response, nil
}

func (discoveryService) ListSecrets(
	ctx context.Context,
	_ *coagentv1.ListSecretsRequest,
) (*coagentv1.ListSecretsResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	secrets, err := author.control.ListSecrets(ctx)
	if err != nil {
		return nil, refusal(ctx, err)
	}

	response := &coagentv1.ListSecretsResponse{}
	for _, entry := range secrets {
		response.Secrets = append(response.Secrets, &coagentv1.Secret{Name: entry.Name, Hosts: entry.Hosts})
	}

	return response, nil
}

func (discoveryService) CreateBox(
	ctx context.Context,
	req *coagentv1.CreateBoxRequest,
) (*coagentv1.CreateBoxResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.CreateBox(ctx, req.GetWorkDir(), req.GetForImage(), req.GetReplace()); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.CreateBoxResponse{}, nil
}

// StopBox stops the box selected by the authenticated operator.
func (discoveryService) StopBox(
	ctx context.Context,
	req *coagentv1.StopBoxRequest,
) (*coagentv1.StopBoxResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.StopBox(ctx, req.GetWorkDir(), req.GetForImage()); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.StopBoxResponse{}, nil
}

func (discoveryService) RemoveBox(
	ctx context.Context,
	req *coagentv1.RemoveBoxRequest,
) (*coagentv1.RemoveBoxResponse, error) {
	author, err := clientFrom(ctx)
	if err != nil {
		return nil, err
	}

	if err := author.control.RemoveBox(ctx, req.GetWorkDir(), req.GetForImage(), req.GetHomeFiles()); err != nil {
		return nil, refusal(ctx, err)
	}

	return &coagentv1.RemoveBoxResponse{}, nil
}

func model(entry controllerapi.ConfigModelInfo) *coagentv1.Model {
	return &coagentv1.Model{
		Id: entry.ID, Name: entry.Name, DisplayName: entry.DisplayName,
		InputPrice: entry.InputPrice, OutputPrice: entry.OutputPrice,
		EffortLevels: entry.EffortLevels, DefaultEffort: entry.DefaultEffort, CatalogStale: entry.CatalogStale,
		ContextWindow: int64(entry.ContextWindow),
	}
}

func skill(entry controllerapi.ConfigSkillInfo) *coagentv1.Skill {
	return &coagentv1.Skill{Name: entry.Name, Description: entry.Description}
}

func project(entry controllerapi.RecentProjectInfo) *coagentv1.Project {
	result := &coagentv1.Project{
		Name: entry.Name, Temporary: entry.Temporary, WorkDir: entry.Path, UnderProjectsRoot: entry.UnderProjectsRoot,
	}
	if entry.LastActivity != nil {
		result.LastActivity = timestamppb.New(*entry.LastActivity)
	}

	return result
}
