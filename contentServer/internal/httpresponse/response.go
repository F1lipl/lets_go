package httpresponse

import (
	"context"
	"errors"
	"net/http"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/trace"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// Envelope is the single external response shape used by business APIs.
type Envelope struct {
	ErrorCode int    `json:"errorCode"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

// WriteSuccess renders business data at the HTTP boundary.
func WriteSuccess(ctx context.Context, w http.ResponseWriter, data any) {
	httpx.WriteJsonCtx(ctx, w, http.StatusOK, Envelope{
		ErrorCode: ecode.Success.Int(),
		Message:   ecode.Success.Message(),
		Data:      data,
		RequestID: trace.TraceIDFromContext(ctx),
	})
}

// WriteError maps an application error to a stable external response. The
// underlying cause is logged for diagnosis but is never returned to clients.
func WriteError(ctx context.Context, w http.ResponseWriter, err error) {
	code := codeFromError(err)
	if code >= ecode.InternalError {
		logx.WithContext(ctx).Errorw(
			"content api request failed",
			logx.Field("errorCode", code.Int()),
			logx.Field("detail", errorDetail(err)),
		)
	}

	httpx.WriteJsonCtx(ctx, w, statusFor(code), Envelope{
		ErrorCode: code.Int(),
		Message:   code.Message(),
		RequestID: trace.TraceIDFromContext(ctx),
	})
}

func statusFor(code ecode.Code) int {
	switch code {
	case ecode.Success:
		return http.StatusOK
	case ecode.InvalidRequest, ecode.InvalidCursor, ecode.InvalidPageSize,
		ecode.InvalidPostID, ecode.InvalidUserID,
		ecode.InvalidRevisionID, ecode.InvalidMediaAssetID,
		ecode.InvalidVisibility,
		ecode.InvalidLifecycleStatus,
		ecode.InvalidVersion, ecode.InvalidBatchPostIDs,
		ecode.DraftContentInvalid, ecode.TagNameInvalid, ecode.InvalidTagID,
		ecode.TooManyTags, ecode.MediaTypeUnsupported, ecode.MediaSizeExceeded:
		return http.StatusBadRequest
	case ecode.RequestIdentityInvalid:
		return http.StatusUnauthorized
	case ecode.PostNotVisible:
		return http.StatusForbidden
	case ecode.PostNotFound, ecode.DraftNotFound, ecode.RevisionNotFound,
		ecode.MediaAssetNotFound, ecode.TagNotFound:
		return http.StatusNotFound
	case ecode.PostAlreadyDeleted, ecode.PostOperationNotAllowed,
		ecode.PostNotPublished, ecode.DraftVersionConflict,
		ecode.PublishNotAllowed, ecode.MediaAssetNotReady, ecode.MediaAssetInUse,
		ecode.MediaUploadIncomplete, ecode.MediaHashMismatch,
		ecode.MediaProcessingFailed, ecode.TagUnavailable, ecode.PostVersionConflict:
		return http.StatusConflict
	case ecode.MediaUploadExpired:
		return http.StatusGone
	case ecode.DependencyUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func codeFromError(err error) ecode.Code {
	switch {
	case errors.Is(err, domain.ErrMediaAssetNotReady):
		return ecode.MediaAssetNotReady
	case errors.Is(err, domain.ErrMediaAssetNotFound):
		return ecode.MediaAssetNotFound
	case errors.Is(err, domain.ErrDraftNotFound):
		return ecode.DraftNotFound
	case errors.Is(err, domain.ErrDraftContentInvalid):
		return ecode.DraftContentInvalid
	case errors.Is(err, domain.ErrPublishNotAllowed):
		return ecode.PublishNotAllowed
	case errors.Is(err, domain.ErrInvalidPost),
		errors.Is(err, domain.ErrDraftPostMismatch):
		return ecode.InvalidRequest
	case errors.Is(err, domain.ErrInvalidDraftID):
		return ecode.InvalidDraftID
	case errors.Is(err, domain.ErrInvalidPostID):
		return ecode.InvalidPostID
	case errors.Is(err, domain.ErrInvalidUserID):
		return ecode.InvalidUserID
	case errors.Is(err, domain.ErrInvalidRevisionID):
		return ecode.InvalidRevisionID
	case errors.Is(err, domain.ErrInvalidAssetID):
		return ecode.InvalidMediaAssetID
	case errors.Is(err, domain.ErrInvalidLifecycleStatus):
		return ecode.InvalidLifecycleStatus
	case errors.Is(err, domain.ErrInvalidVisibility):
		return ecode.InvalidVisibility
	case errors.Is(err, domain.ErrInvalidVersion):
		return ecode.InvalidVersion
	case errors.Is(err, domain.ErrDraftVersionConflict):
		return ecode.DraftVersionConflict
	case errors.Is(err, domain.ErrPostNotFound):
		return ecode.PostNotFound
	case errors.Is(err, domain.ErrPostNotPublished):
		return ecode.PostNotPublished
	case errors.Is(err, domain.ErrPostNotVisible):
		return ecode.PostNotVisible
	case errors.Is(err, domain.ErrRevisionNotFound):
		return ecode.RevisionNotFound
	case errors.Is(err, domain.ErrPostAlreadyDeleted):
		return ecode.PostAlreadyDeleted
	case errors.Is(err, domain.ErrPostOperationNotAllowed):
		return ecode.PostOperationNotAllowed
	case errors.Is(err, domain.ErrPostVersionConflict):
		return ecode.PostVersionConflict
	case errors.Is(err, domain.ErrTagNameInvalid):
		return ecode.TagNameInvalid
	case errors.Is(err, domain.ErrTooManyTags):
		return ecode.TooManyTags
	case errors.Is(err, domain.ErrTagUnavailable):
		return ecode.TagUnavailable
	case errors.Is(err, domain.ErrTagNotFound):
		return ecode.TagNotFound
	default:
		return ecode.FromError(err)
	}
}

func errorDetail(err error) string {
	var coded *ecode.Error
	if errors.As(err, &coded) && coded.Cause() != nil {
		return coded.Cause().Error()
	}
	if err != nil {
		return err.Error()
	}

	return "unknown error"
}
