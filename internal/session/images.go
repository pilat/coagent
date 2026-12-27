package session

import (
	"context"
	"slices"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/safefile"
)

// ImageAuthorizer rechecks a historical reference against the current file access.
type ImageAuthorizer interface {
	AuthorizeRead(canonical, rootIdentity string) error
}

func (s *Session) withImages(ctx context.Context, messages []llmwire.Message, modalities []string) []llmwire.Message {
	resolved := slices.Clone(messages)
	log := logger.Ctx(ctx).Named("session.images")

	for i := range resolved {
		resolved[i].Images = slices.Clone(resolved[i].Images)

		for j, ref := range resolved[i].Images {
			resolved[i].Images[j].Data, resolved[i].Images[j].OmitReason = resolveImage(
				modalities, ref, s.imageAuthorizer, log,
			)
		}
	}

	return resolved
}

func resolveImage(
	modalities []string,
	ref llmwire.ImageRef,
	authorizer ImageAuthorizer,
	log *zap.Logger,
) ([]byte, string) {
	data, reason := func() ([]byte, string) {
		if !slices.Contains(modalities, "image") {
			return nil, llmwire.ImageOmitReasonNoVision
		}

		if !llmwire.IsSupportedImageMime(ref.Mime) {
			return nil, llmwire.ImageOmitReasonUnsupported
		}

		if authorizer != nil && authorizer.AuthorizeRead(ref.Path, ref.ReadRootID) != nil {
			return nil, llmwire.ImageOmitReasonUnreadable
		}

		data, err := safefile.ReadFileAtRoot(ref.ReadRoot, ref.ReadRootID, ref.Path)
		if err != nil {
			return nil, llmwire.ImageOmitReasonUnreadable
		}

		return data, ""
	}()
	if reason != "" {
		log.Debug("image_degraded", zap.String("path", ref.Path), zap.String("reason", reason))
	}

	return data, reason
}
