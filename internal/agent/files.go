package agent

import (
	"errors"
	"fmt"
	"os"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/safefile"
	"github.com/pilat/coagent/internal/sessionfile"
	"github.com/pilat/coagent/internal/tool/builtin"
)

func (a *Agent) readFile(request *agentv1.ReadFile) (*agentv1.AnswerRequest, error) {
	file := &agentv1.FileContent{
		Offset: request.GetOffset(),
		State:  agentv1.FileState_FILE_STATE_READ,
	}

	var err error

	switch target := request.GetFile().(type) {
	case *agentv1.ReadFile_SentFile:
		sent := sessionfile.File{
			Path: target.SentFile.GetPath(),
			Size: target.SentFile.GetSizeBytes(),
		}

		file.Content, _, err = sessionfile.ReadSent(a.tree.ProjectID, sent,
			request.GetOffset(), int(request.GetMaxBytes()))
		file.SizeBytes = sent.Size
	case *agentv1.ReadFile_ProcessOutputPath:
		var part processsupervisor.OutputPart

		part, err = processsupervisor.ReadOutput(
			target.ProcessOutputPath, request.GetOffset(), request.GetMaxBytes())
		file.Content = part.Content
		file.Offset = part.Start
		file.SizeBytes = part.Size
	default:
		return nil, errors.New("file read has no target")
	}

	switch {
	case errors.Is(err, os.ErrNotExist):
		file.State = agentv1.FileState_FILE_STATE_MISSING
	case errors.Is(err, sessionfile.ErrChanged):
		file.State = agentv1.FileState_FILE_STATE_CHANGED
	case err != nil:
		return nil, fileCause(err)
	}

	return &agentv1.AnswerRequest{File: file}, nil
}

func (a *Agent) putFile(request *agentv1.PutFile) (*agentv1.AnswerRequest, error) {
	path := request.GetPath()

	var err error

	if path == "" {
		var file sessionfile.File

		file, err = sessionfile.SaveInput(a.tree.ProjectID, request.GetSessionId(),
			request.GetName(), request.GetContent())
		path = file.Path
	} else {
		err = sessionfile.AppendInput(a.tree.ProjectID, path, request.GetOffset(), request.GetContent())
	}

	if err != nil {
		return nil, fmt.Errorf("save input file: %w", err)
	}

	return &agentv1.AnswerRequest{Path: path}, nil
}

func (a *Agent) inspectFiles(request *agentv1.InspectFiles) (*agentv1.AnswerRequest, error) {
	policy, err := builtin.EffectivePolicy(a.tree)
	if err != nil {
		return nil, fmt.Errorf("prepare input-file policy: %w", err)
	}

	answer := &agentv1.AnswerRequest{}

	for _, path := range request.GetPaths() {
		file := sessionfile.Inspect(a.tree.ProjectID, path, func(path string) bool {
			return safefile.Readable(policy, path)
		})
		answer.Files = append(answer.Files, &agentv1.InspectedFile{
			SizeBytes: file.Size,
			Image:     file.Image,
			Uploaded:  file.Uploaded,
			Refusal:   file.Refusal,
		})
	}

	return answer, nil
}

func fileCause(err error) error {
	if pathError, ok := errors.AsType[*os.PathError](err); ok {
		return pathError.Err
	}

	return err
}
