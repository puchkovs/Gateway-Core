// Package api exposes the bounded Alpha HTTP surface.
package api

import (
	"context"
	"encoding/json"
	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/planner"
	"github.com/puchkovs/gateway-core/internal/telemetry"
	"io"
	"log"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// PlanConsumer executes a verified plan and returns the canonical result.
// A nil consumer fails closed.
type PlanConsumer func(context.Context, domain.RequestPlan) (domain.ChatResult, error)
type StreamConsumer func(context.Context, domain.RequestPlan) (domain.EventStream, error)

type Foundation struct {
	ready              func() bool
	metrics            func(io.Writer) error
	settings           config.Request
	streamSettings     config.Stream
	stream             StreamConsumer
	slots              chan struct{}
	access             *access.Store
	planner            *planner.Planner
	consume            PlanConsumer
	logger             *telemetry.Logger
	public, management string
}

func New(c config.Config, a *access.Store, p *planner.Planner, consume PlanConsumer, l *telemetry.Logger, streams ...StreamConsumer) (*Foundation, error) {
	if e := config.Validate(c); e != nil {
		return nil, e
	}
	if a == nil || p == nil {
		return nil, domain.Err(domain.Internal)
	}
	f := &Foundation{settings: c.Request, streamSettings: c.Stream, slots: make(chan struct{}, c.Admission.HeaderSlots), access: a, planner: p, consume: consume, logger: l, public: c.API.Listen, management: c.Management.Listen}
	if len(streams) > 0 {
		f.stream = streams[0]
	}
	return f, nil
}

// WithReadiness binds the execution runtime before serving traffic.
func (f *Foundation) WithReadiness(ready func() bool) *Foundation {
	bound := *f
	bound.ready = ready
	return &bound
}
func (f *Foundation) WithMetrics(write func(io.Writer) error) *Foundation {
	bound := *f
	bound.metrics = write
	return &bound
}
func (f *Foundation) PublicHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.handle(w, r, false) })
}
func (f *Foundation) ManagementHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.handle(w, r, true) })
}

// Server applies wire header/time bounds as well as the handler's exact checks.
func (f *Foundation) Server(management bool) *http.Server {
	handler := f.PublicHandler()
	addr := f.public
	if management {
		handler = f.ManagementHandler()
		addr = f.management
	}
	return &http.Server{Addr: addr, Handler: handler, MaxHeaderBytes: f.settings.HeadersMaxBytes, ReadHeaderTimeout: time.Duration(f.settings.HeaderTimeoutMs) * time.Millisecond, IdleTimeout: 30 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
}

var correlation = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
var digits = regexp.MustCompile(`^[0-9]{1,6}$`)

func values(h http.Header, name string) []string {
	var out []string
	for k, v := range h {
		if strings.EqualFold(k, name) {
			out = append(out, v...)
		}
	}
	return out
}
func (f *Foundation) headers(r *http.Request) (time.Duration, error) {
	total := len(r.Host) + len(r.Method) + len(r.RequestURI)
	for k, vs := range r.Header {
		total += len(k) + 4
		for _, v := range vs {
			total += len(v) + 2
			for _, c := range []byte(v) {
				if c < 32 && c != '\t' || c == 127 {
					return 0, domain.Err(domain.InvalidRequest)
				}
			}
		}
	}
	if total > f.settings.HeadersMaxBytes {
		return 0, domain.Err(domain.ResourceLimit)
	}
	for _, name := range []string{"Authorization", "Content-Type", "Content-Length", "X-Correlation-ID", "X-Gateway-Timeout-Ms", "Idempotency-Key", "Content-Encoding"} {
		if len(values(r.Header, name)) > 1 {
			return 0, domain.Err(domain.InvalidRequest)
		}
	}
	if len(values(r.Header, "Idempotency-Key")) > 0 {
		return 0, domain.Err(domain.UnsupportedHeader)
	}
	if v := values(r.Header, "X-Correlation-ID"); len(v) > 0 && !correlation.MatchString(v[0]) {
		return 0, domain.Err(domain.InvalidRequest)
	}
	timeout := time.Duration(f.settings.TimeoutMs) * time.Millisecond
	if v := values(r.Header, "X-Gateway-Timeout-Ms"); len(v) > 0 {
		if !digits.MatchString(v[0]) {
			return 0, domain.Err(domain.InvalidRequest)
		}
		n, e := strconv.Atoi(v[0])
		if e != nil || n < 100 || n > 120000 {
			return 0, domain.Err(domain.InvalidRequest)
		}
		if time.Duration(n)*time.Millisecond < timeout {
			timeout = time.Duration(n) * time.Millisecond
		}
	}
	return timeout, nil
}
func (f *Foundation) handle(w http.ResponseWriter, r *http.Request, management bool) {
	started := time.Now()
	id, e := domain.NewRequestID()
	if e != nil {
		writeError(w, "", domain.Err(domain.Internal))
		return
	}
	w.Header().Set("X-Request-ID", string(id))
	w.Header().Set("Cache-Control", "no-store")
	code := domain.Internal
	httpStatus := 500
	op := domain.Operation("")
	committed := false
	fail := func(err error) {
		// Early rejections must not block while net/http drains an incomplete body.
		r.Close = true
		w.Header().Set("Connection", "close")
		code = safeError(err).Code()
		httpStatus = writeError(w, id, err)
	}
	defer func() {
		if recover() != nil {
			if !committed {
				fail(domain.Err(domain.Internal))
			} else {
				httpStatus = http.StatusOK
				code = domain.Internal
			}
		}
		if f.logger != nil {
			f.logger.Request(id, op, code, httpStatus, time.Since(started))
		}
	}()
	path := r.URL.Path
	if !management && path == "/v1/chat/completions" {
		op = domain.Chat
	}
	method := ""
	if management {
		switch path {
		case "/readyz", "/metrics":
			method = "GET"
		}
	} else {
		switch path {
		case "/healthz", "/v1/models":
			method = "GET"
		case "/v1/chat/completions", "/v1/responses":
			method = "POST"
		}
	}
	if method == "" {
		fail(domain.Err(domain.NotFound))
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		fail(domain.Err(domain.MethodNotAllowed))
		return
	}
	if method == "GET" && (r.ContentLength != 0 || len(r.TransferEncoding) > 0) {
		r.Close = true
		w.Header().Set("Connection", "close")
	}
	timeout, e := f.headers(r)
	if e != nil {
		fail(e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	r = r.WithContext(ctx)
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	default:
		fail(domain.Err(domain.NoHealthyUpstream))
		return
	}
	if path == "/healthz" {
		w.Header().Set("Content-Type", "application/json")
		httpStatus = 200
		code = 0
		_ = json.NewEncoder(w).Encode(struct {
			Status string `json:"status"`
		}{"ok"})
		return
	}
	authStart := time.Now()
	subject, e := f.access.Authenticate(values(r.Header, "Authorization"))
	if f.logger != nil && op == domain.Chat {
		f.logger.Stage("auth", time.Since(authStart))
	}
	if e != nil {
		fail(e)
		return
	}
	if ctx.Err() != nil {
		fail(ctx.Err())
		return
	}
	if management {
		if path == "/metrics" {
			if f.metrics == nil {
				fail(domain.Err(domain.UnsupportedEndpoint))
				return
			}
			control := http.NewResponseController(w)
			if deadline, ok := ctx.Deadline(); ok && control.SetWriteDeadline(deadline) == nil {
				defer control.SetWriteDeadline(time.Time{})
			}
			w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
			code = 0
			httpStatus = http.StatusOK
			_ = f.metrics(w)
		} else if f.ready != nil && f.ready() {
			w.Header().Set("Content-Type", "application/json")
			code = 0
			httpStatus = http.StatusOK
			_, _ = io.WriteString(w, "{\"status\":\"ready\"}\n")
		} else {
			fail(domain.Err(domain.NoHealthyUpstream))
		}
		return
	}
	switch path {
	case "/v1/responses":
		fail(domain.Err(domain.UnsupportedEndpoint))
		return
	case "/v1/models":
		op = domain.Models
		if !subject.Allows(domain.Models, "", "") {
			fail(domain.Err(domain.PermissionDenied))
			return
		}
		type model struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			Created int64  `json:"created"`
			OwnedBy string `json:"owned_by"`
		}
		data := []model{}
		for _, a := range f.planner.Discover(subject) {
			data = append(data, model{string(a), "model", 0, "gateway-core"})
		}
		w.Header().Set("Content-Type", "application/json")
		httpStatus = 200
		code = 0
		_ = json.NewEncoder(w).Encode(struct {
			Object string  `json:"object"`
			Data   []model `json:"data"`
		}{"list", data})
		return
	case "/v1/chat/completions":
		op = domain.Chat
		w.Header().Set("X-Gateway-API-Profile", string(domain.Chat1))
		ct := values(r.Header, "Content-Type")
		if len(ct) != 1 {
			fail(domain.Err(domain.UnsupportedMediaType))
			return
		}
		media, params, e := mime.ParseMediaType(ct[0])
		if e != nil || media != "application/json" || len(params) > 1 || len(params) == 1 && !strings.EqualFold(params["charset"], "utf-8") {
			fail(domain.Err(domain.UnsupportedMediaType))
			return
		}
		if len(values(r.Header, "Content-Encoding")) > 0 {
			fail(domain.Err(domain.UnsupportedMediaType))
			return
		}
		if r.ContentLength > int64(f.settings.BodyMaxBytes) {
			fail(domain.Err(domain.ResourceLimit))
			return
		}
		bodyDeadline := time.Now().Add(time.Duration(f.settings.BodyTimeoutMs) * time.Millisecond)
		overall, _ := ctx.Deadline()
		if overall.Before(bodyDeadline) {
			bodyDeadline = overall
		}
		controller := http.NewResponseController(w)
		_ = controller.SetReadDeadline(bodyDeadline)
		// A read deadline unblocks real server reads when the context is cancelled.
		stopped := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(stopped)
			select {
			case <-ctx.Done():
				_ = controller.SetReadDeadline(time.Now())
			case <-done:
			}
		}()
		parseStart := time.Now()
		chat, err := ParseChat(r.Body, f.settings.BodyMaxBytes, f.settings.JsonMaxDepth)
		if f.logger != nil {
			f.logger.Stage("parse", time.Since(parseStart))
		}
		close(done)
		<-stopped
		if err != nil || ctx.Err() != nil {
			r.Close = true
			w.Header().Set("Connection", "close")
		} else {
			_ = controller.SetReadDeadline(time.Time{})
		}
		if err != nil && !time.Now().Before(bodyDeadline) {
			fail(domain.Err(domain.DeadlineExceeded))
			return
		}
		if ctx.Err() != nil {
			fail(ctx.Err())
			return
		}
		if err != nil {
			fail(err)
			return
		}
		request, e := domain.NewRequest(id, chat)
		if e != nil {
			fail(e)
			return
		}
		routeStart := time.Now()
		plan, e := f.planner.Plan(ctx, subject, request)
		if f.logger != nil {
			f.logger.Stage("route", time.Since(routeStart))
		}
		if e != nil {
			fail(e)
			return
		}
		if ctx.Err() != nil {
			fail(ctx.Err())
			return
		}
		if chat.Stream() {
			if f.stream == nil {
				fail(domain.WithParam(domain.UnsupportedCapability, "stream"))
				return
			}
			streamCode, err := f.serveStream(ctx, w, plan, started, &committed)
			if committed {
				httpStatus = http.StatusOK
				code = streamCode
			} else if err != nil {
				fail(err)
			}
			return
		}
		if f.consume == nil {
			fail(domain.Err(domain.NoHealthyUpstream))
			return
		}
		result, e := f.consume(ctx, plan)
		if ctx.Err() != nil {
			fail(ctx.Err())
			return
		}
		if e != nil {
			fail(e)
			return
		}
		response, e := chatResponse(id, chat.Model(), started, result)
		if e != nil {
			fail(e)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		httpStatus, code = http.StatusOK, 0
		if deadline, ok := ctx.Deadline(); ok {
			controller := http.NewResponseController(w)
			if controller.SetWriteDeadline(deadline) == nil {
				defer controller.SetWriteDeadline(time.Time{})
			}
		}
		if f.logger != nil {
			f.logger.Usage(result.Usage())
		}
		_ = json.NewEncoder(w).Encode(response)
	}
}
