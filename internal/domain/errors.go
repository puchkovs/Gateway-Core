package domain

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
)

type Error struct {
	code  Code
	param string
}

func Err(c Code) *Error {
	if c < InvalidRequest || c > Cancelled {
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
	code      Code
	certainty ExecutionCertainty
	send      SendState
}

func NewAttemptError(code Code, certainty ExecutionCertainty, send SendState) (AttemptError, error) {
	if (code != UpstreamAuth && code != UpstreamProtocol && code != OutcomeUnknown && code != DeadlineExceeded) || certainty > Completed || send > Sent || certainty == NotDispatched && send != NotSent || certainty == Completed && send != Sent {
		return AttemptError{}, Err(InvalidRequest)
	}
	return AttemptError{code, certainty, send}, nil
}
func (a AttemptError) Code() Code                    { return a.code }
func (a AttemptError) Certainty() ExecutionCertainty { return a.certainty }
func (a AttemptError) SendState() SendState          { return a.send }
func (a AttemptError) Error() string                 { return Err(a.code).Error() }
