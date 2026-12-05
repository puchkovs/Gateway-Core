package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/puchkovs/gateway-core/internal/domain"
	"net/http"
	"strconv"
	"time"
)

type errorDetail struct {
	Message   string  `json:"message"`
	Type      string  `json:"type"`
	Param     *string `json:"param"`
	Code      string  `json:"code"`
	RequestID string  `json:"request_id"`
}
type envelope struct {
	Error errorDetail `json:"error"`
}

func safeError(err error) *domain.Error {
	if errors.Is(err, context.DeadlineExceeded) {
		return domain.Err(domain.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) {
		return domain.Err(domain.Cancelled)
	}
	var e *domain.Error
	if errors.As(err, &e) && e != nil {
		return e
	}
	var attempt domain.AttemptError
	if errors.As(err, &attempt) {
		return domain.Err(attempt.Code())
	}
	var pointer *domain.AttemptError
	if errors.As(err, &pointer) && pointer != nil {
		return domain.Err(pointer.Code())
	}
	return domain.Err(domain.Internal)
}
func status(code domain.Code) int {
	switch code {
	case domain.InvalidRequest, domain.UnsupportedCapability, domain.UnsupportedHeader:
		return 400
	case domain.InvalidAPIKey:
		return 401
	case domain.PermissionDenied, domain.UnknownModel:
		return 403
	case domain.NotFound:
		return 404
	case domain.MethodNotAllowed:
		return 405
	case domain.ResourceLimit:
		return 413
	case domain.UnsupportedMediaType:
		return 415
	case domain.GatewayRateLimit, domain.GatewayConcurrencyLimit, domain.UpstreamRateLimit:
		return 429
	case domain.UpstreamAuth, domain.UpstreamProtocol, domain.OutcomeUnknown, domain.UpstreamModel:
		return 502
	case domain.GatewayOverloaded, domain.NoHealthyUpstream, domain.LedgerUnavailable:
		return 503
	case domain.DeadlineExceeded, domain.UpstreamTimeout:
		return 504
	case domain.UnsupportedOperation, domain.UnsupportedEndpoint:
		return 501
	default:
		return 500
	}
}
func writeError(w http.ResponseWriter, id domain.RequestID, err error) int {
	e := safeError(err)
	s := status(e.Code())
	kind := "invalid_request_error"
	if s >= 500 {
		kind = "upstream_error"
	}
	if s == 500 {
		kind = "internal_error"
	}
	if e.Code() == domain.UpstreamRateLimit {
		kind = "upstream_error"
	}
	if s == 401 {
		kind = "authentication_error"
	}
	if s == 403 {
		kind = "permission_error"
	}
	var param *string
	if e.Param() != "" {
		v := e.Param()
		param = &v
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if s == 401 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="gateway-core"`)
	}
	if e.Code() == domain.UpstreamRateLimit || e.Code() == domain.GatewayRateLimit {
		var attempt interface{ RetryAfter() (time.Duration, bool) }
		if errors.As(err, &attempt) {
			if retry, ok := attempt.RetryAfter(); ok {
				seconds := retry / time.Second
				if retry%time.Second != 0 {
					seconds++
				}
				w.Header().Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
			}
		}
	}
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(envelope{errorDetail{"Request could not be completed.", kind, param, e.Code().String(), string(id)}})
	return s
}
