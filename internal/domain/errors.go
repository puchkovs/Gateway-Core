package domain

import "time"

type Code uint8

const (
	InvalidRequest Code = iota + 1
	InvalidAPIKey
	PermissionDenied
	UnknownModel
	UnsupportedCapability
	UnsupportedOperation
	ResourceLimit
	DeadlineExceeded
	Internal
	NoHealthyUpstream
	UnsupportedEndpoint
	NotFound
	MethodNotAllowed
	UnsupportedMediaType
	UnsupportedHeader
	GatewayRateLimit
	LedgerUnavailable
	UpstreamAuth
	UpstreamProtocol
	OutcomeUnknown
	Cancelled
	UpstreamRateLimit
	UpstreamTimeout
	UpstreamModel
	GatewayConcurrencyLimit
	GatewayOverloaded
)

type Error struct {
	code  Code
	param string
}

func Err(c Code) *Error {
	if c < InvalidRequest || c > GatewayOverloaded {
		c = Internal
	}
	return &Error{code: c}
}

// WithParam accepts only fixed public field names, never arbitrary input.
func WithParam(c Code, param string) *Error {
	e := Err(c)
	switch param {
	case "model", "messages", "max_tokens", "max_completion_tokens", "temperature", "stop", "stream", "stream_options", "store", "n":
		e.param = param
	}
	return e
}
func (e *Error) Code() Code {
	if e == nil {
		return Internal
	}
	return e.code
}
func (e *Error) Param() string { return e.param }
func (e *Error) Error() string { return "gateway: " + e.code.String() }
func (c Code) String() string {
	switch c {
	case InvalidRequest:
		return "invalid_request"
	case InvalidAPIKey:
		return "invalid_api_key"
	case PermissionDenied, UnknownModel:
		return "permission_denied"
	case UnsupportedCapability:
		return "unsupported_parameter"
	case UnsupportedOperation, UnsupportedEndpoint:
		return "unsupported_endpoint"
	case ResourceLimit:
		return "request_too_large"
	case DeadlineExceeded:
		return "deadline_exceeded"
	case NoHealthyUpstream:
		return "no_healthy_upstream"
	case NotFound:
		return "not_found"
	case MethodNotAllowed:
		return "method_not_allowed"
	case UnsupportedMediaType:
		return "unsupported_media_type"
	case UnsupportedHeader:
		return "unsupported_header"
	case GatewayConcurrencyLimit:
		return "gateway_concurrency_limit"
	case GatewayOverloaded:
		return "gateway_overloaded"
	case GatewayRateLimit:
		return "gateway_rate_limit"
	case LedgerUnavailable:
		return "ledger_unavailable"
	case UpstreamAuth:
		return "upstream_auth_error"
	case UpstreamProtocol:
		return "upstream_protocol_error"
	case OutcomeUnknown:
		return "outcome_unknown"
	case Cancelled:
		return "cancelled"
	case UpstreamRateLimit:
		return "upstream_rate_limit"
	case UpstreamTimeout:
		return "upstream_timeout"
	case UpstreamModel:
		return "upstream_model_error"
	default:
		return "internal_error"
	}
}

type ExecutionCertainty uint8

const (
	CertaintyUnknown ExecutionCertainty = iota
	NotDispatched
	Rejected
	Completed
)

type SendState uint8

const (
	SendUnknown SendState = iota
	NotSent
	Sent
)

type AttemptError struct {
	httpStatus        int
	stage             AttemptStage
	retryAfter        *time.Duration
	usage             *Usage
	providerRequestID string
	code              Code
	certainty         ExecutionCertainty
	send              SendState
}

func NewAttemptError(code Code, certainty ExecutionCertainty, send SendState) (AttemptError, error) {
	if (code != UpstreamAuth && code != UpstreamProtocol && code != OutcomeUnknown && code != DeadlineExceeded && code != Cancelled && code != UpstreamRateLimit && code != UpstreamTimeout && code != UpstreamModel) || certainty > Completed || send > Sent || certainty == NotDispatched && send != NotSent || certainty == Completed && send != Sent {
		return AttemptError{}, Err(InvalidRequest)
	}
	return AttemptError{code: code, certainty: certainty, send: send}, nil
}
func (a AttemptError) Code() Code                    { return a.code }
func (a AttemptError) Certainty() ExecutionCertainty { return a.certainty }
func (a AttemptError) SendState() SendState          { return a.send }
func (a AttemptError) Error() string                 { return Err(a.code).Error() }

type AttemptStage string

const (
	StageUnknown AttemptStage = "unknown"
	StageDial    AttemptStage = "dial"
	StageTLS     AttemptStage = "tls"
	StageHeaders AttemptStage = "headers"
	StageBody    AttemptStage = "body"
)

type AttemptErrorData struct {
	Code              Code
	Certainty         ExecutionCertainty
	Send              SendState
	HTTPStatus        int
	Stage             AttemptStage
	RetryAfter        *time.Duration
	Usage             *Usage
	ProviderRequestID string
}

func NewAttemptErrorData(d AttemptErrorData) (AttemptError, error) {
	a, e := NewAttemptError(d.Code, d.Certainty, d.Send)
	if e != nil {
		return AttemptError{}, e
	}
	if d.HTTPStatus != 0 && (d.HTTPStatus < 100 || d.HTTPStatus > 599) || d.ProviderRequestID != "" && !ValidID(d.ProviderRequestID) {
		return AttemptError{}, Err(InvalidRequest)
	}
	switch d.Stage {
	case StageUnknown, StageDial, StageTLS, StageHeaders, StageBody:
	default:
		return AttemptError{}, Err(InvalidRequest)
	}
	a.httpStatus = d.HTTPStatus
	a.stage = d.Stage
	a.providerRequestID = d.ProviderRequestID
	if d.RetryAfter != nil {
		v := *d.RetryAfter
		if v < 0 {
			return AttemptError{}, Err(InvalidRequest)
		}
		a.retryAfter = &v
	}
	if d.Usage != nil {
		v := *d.Usage
		a.usage = &v
	}
	return a, nil
}
func (a AttemptError) HTTPStatus() (int, bool) { return a.httpStatus, a.httpStatus != 0 }
func (a AttemptError) Stage() AttemptStage {
	if a.stage == "" {
		return StageUnknown
	}
	return a.stage
}
func (a AttemptError) RetryAfter() (time.Duration, bool) {
	if a.retryAfter == nil {
		return 0, false
	}
	return *a.retryAfter, true
}
func (a AttemptError) Usage() (Usage, bool) {
	if a.usage == nil {
		return Usage{}, false
	}
	return *a.usage, true
}
func (a AttemptError) ProviderRequestID() string { return a.providerRequestID }

// RateError carries a safe, relative local admission hint.
type RateError struct{ Wait time.Duration }

func (e RateError) Error() string                     { return Err(GatewayRateLimit).Error() }
func (e RateError) Unwrap() error                     { return Err(GatewayRateLimit) }
func (e RateError) RetryAfter() (time.Duration, bool) { return e.Wait, e.Wait >= 0 }
