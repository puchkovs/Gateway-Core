package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/puchkovs/gateway-core/internal/domain"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSafeErrorMapping(t *testing.T) {
	tests := []struct {
		err    error
		status int
	}{{domain.Err(domain.InvalidRequest), 400}, {domain.Err(domain.InvalidAPIKey), 401}, {domain.Err(domain.PermissionDenied), 403}, {domain.Err(domain.UnknownModel), 403}, {domain.Err(domain.UnsupportedCapability), 400}, {domain.Err(domain.UnsupportedOperation), 501}, {domain.Err(domain.ResourceLimit), 413}, {domain.Err(domain.DeadlineExceeded), 504}, {domain.Err(domain.Internal), 500}, {domain.Err(domain.GatewayRateLimit), 429}, {domain.Err(domain.LedgerUnavailable), 503}, {domain.Err(domain.UpstreamAuth), 502}, {domain.Err(domain.UpstreamProtocol), 502}, {domain.Err(domain.OutcomeUnknown), 502}, {context.Canceled, 500}, {context.DeadlineExceeded, 504}, {errors.New("secret-raw-provider-canary"), 500}}
	a, e := domain.NewAttemptError(domain.UpstreamAuth, domain.Rejected, domain.Sent)
	if e != nil {
		t.Fatal(e)
	}
	tests = append(tests, struct {
		err    error
		status int
	}{a, 502})
	tests = append(tests, struct {
		err    error
		status int
	}{&a, 502})
	id, e := domain.NewRequestID()
	if e != nil {
		t.Fatal(e)
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		got := writeError(w, id, tt.err)
		if got != tt.status || w.Code != tt.status {
			t.Fatal(tt.err, w.Code)
		}
		var env envelope
		if json.Unmarshal(w.Body.Bytes(), &env) != nil || strings.Contains(w.Body.String(), "canary") {
			t.Fatal("unsafe error envelope")
		}
		if tt.status == 401 && w.Header().Get("WWW-Authenticate") == "" {
			t.Fatal("missing auth challenge")
		}
	}
}
