package domain_test

import (
	"github.com/puchkovs/gateway-core/internal/domain"
	"math"
	"strings"
	"testing"
	"time"
)

func chat(t *testing.T) domain.ChatRequest {
	t.Helper()
	m, e := domain.NewMessage(domain.User, "fixture")
	if e != nil {
		t.Fatal(e)
	}
	r, e := domain.NewChat(domain.ChatInput{Model: "chat-a", Messages: []domain.Message{m}, OutputCap: 16})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestCanonicalInvariants(t *testing.T) {
	for _, role := range []domain.MessageRole{domain.User, domain.Assistant} {
		if _, e := domain.NewMessage(role, ""); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := domain.NewMessage("tool", "x"); e == nil {
		t.Fatal("unsupported role")
	}
	base := chat(t)
	msg := base.Messages()
	msg[0] = domain.Message{}
	if base.Messages()[0].Role() != domain.User {
		t.Fatal("mutable messages")
	}
	invalid := []domain.ChatInput{{Model: "bad/id", Messages: base.Messages(), OutputCap: 1}, {Model: "a", OutputCap: 1}, {Model: "a", Messages: base.Messages(), OutputCap: 0}, {Model: "a", Messages: base.Messages(), OutputCap: 4097}, {Model: "a", Messages: base.Messages(), OutputCap: 1, IncludeUsage: true}}

	for i, in := range invalid {
		if _, e := domain.NewChat(in); e == nil {
			t.Fatalf("invalid input %d", i)
		}
	}
	for _, v := range []float64{-1, 3, math.NaN(), math.Inf(1)} {
		if _, e := domain.NewChat(domain.ChatInput{Model: "a", Messages: base.Messages(), OutputCap: 1, Temperature: &v}); e == nil {
			t.Fatal("invalid sampling")
		}
	}
	temp := 0.5
	in := domain.ChatInput{Model: "a", Messages: base.Messages(), OutputCap: 1, Temperature: &temp, Stop: []string{"x"}}
	copied, e := domain.NewChat(in)
	if e != nil {
		t.Fatal(e)
	}
	temp = 2
	in.Stop[0] = "changed"
	v, _ := copied.Temperature()
	if v != 0.5 || copied.Stop()[0] != "x" {
		t.Fatal("mutable sampling")
	}
	if _, e := domain.NewRequest("client-controlled", base); e == nil {
		t.Fatal("unsafe request ID")
	}
}
func TestUsageAndFinish(t *testing.T) {
	var unknown domain.Count
	if v, known := unknown.Value(); v != 0 || known {
		t.Fatal("unknown became zero")
	}
	zero, e := domain.KnownCount(0)
	if e != nil {
		t.Fatal(e)
	}
	if v, known := zero.Value(); v != 0 || !known {
		t.Fatal("known zero lost")
	}
	input, _ := domain.KnownCount(100)
	cached, _ := domain.KnownCount(20)
	out, _ := domain.KnownCount(10)
	reason, _ := domain.KnownCount(4)
	u, e := domain.NewUsage(input, cached, out, reason, domain.UsageReported, domain.UsageFinal)
	if e != nil {
		t.Fatal(e)
	}
	if v, _ := u.Input().Value(); v != 100 {
		t.Fatal("cached added to total")
	}
	if v, _ := u.Output().Value(); v != 10 {
		t.Fatal("reasoning added to total")
	}
	if _, e := domain.KnownCount(-1); e == nil {
		t.Fatal("negative count")
	}
	if _, e := domain.NewUsage(cached, input, out, reason, domain.UsageReported, domain.UsageFinal); e == nil {
		t.Fatal("subset exceeds total")
	}
	if _, e := domain.NewUsage(input, cached, out, reason, domain.UsageUnknown, domain.UsageFinal); e == nil {
		t.Fatal("unknown reported")
	}
	if domain.ParseFinish("new-provider-reason") != domain.FinishUnknown {
		t.Fatal("unknown finish converted")
	}
	if _, e := domain.NewChatResult("x", "new-provider-reason", u); e == nil {
		t.Fatal("invalid result")
	}
	if _, e := domain.NewChatResult("x", domain.FinishUnknown, u); e != nil {
		t.Fatal(e)
	}
}
func TestImmutablePlan(t *testing.T) {
	id, e := domain.NewRequestID()
	if e != nil {
		t.Fatal(e)
	}
	r, _ := domain.NewRequest(id, chat(t))
	c, _ := domain.NewCandidate("d", 0)
	in := domain.PlanInput{Request: r, Principal: "p", Tenant: "t", ConfigRevision: strings.Repeat("a", 64), AliasRevision: 1, Candidates: []domain.Candidate{c}, MaxAttempts: 2, ReplayPolicy: "safe_only", Deadline: time.Now().Add(time.Second), Profile: domain.Chat1}
	p, e := domain.NewPlan(in)
	if e != nil {
		t.Fatal(e)
	}
	in.Candidates[0] = domain.Candidate{}
	got := p.Candidates()
	got[0] = domain.Candidate{}
	if p.Candidates()[0].ID() != "d" {
		t.Fatal("mutable candidates")
	}
	for _, change := range []func(*domain.PlanInput){func(i *domain.PlanInput) { i.MaxAttempts = 4 }, func(i *domain.PlanInput) { i.ReplayPolicy = "unsafe" }, func(i *domain.PlanInput) { i.ConfigRevision = "bad" }, func(i *domain.PlanInput) { i.Candidates = nil }, func(i *domain.PlanInput) { i.Profile = "unknown" }, func(i *domain.PlanInput) { i.Deadline = time.Time{} }} {
		v := in
		v.Candidates = []domain.Candidate{c}
		change(&v)
		if _, e := domain.NewPlan(v); e == nil {
			t.Fatal("invalid plan accepted")
		}
	}
	if p.Operation() != domain.Chat || p.PrincipalID() != "p" || p.TenantID() != "t" || p.PricingRevision() != "" || p.RequiredCapabilities()[0] != "chat" || p.Request().ID() != id || p.MaxAttempts() != 2 || p.ReplayPolicy() != "safe_only" || p.Profile() != domain.Chat1 || p.ConfigRevision() != strings.Repeat("a", 64) || p.AliasRevision() != 1 || p.Deadline().IsZero() {
		t.Fatal("lost plan fields")
	}
}
func TestAttemptContracts(t *testing.T) {
	a, e := domain.NewAttemptError(domain.UpstreamAuth, domain.Rejected, domain.Sent)
	if e != nil || a.Code() != domain.UpstreamAuth || a.Certainty() != domain.Rejected || a.SendState() != domain.Sent {
		t.Fatal(e)
	}
	if _, e := domain.NewAttemptError(domain.OutcomeUnknown, domain.NotDispatched, domain.Sent); e == nil {
		t.Fatal("impossible send certainty")
	}
	if strings.Contains(domain.WithParam(domain.Internal, "secret-canary").Error(), "canary") {
		t.Fatal("unsafe error")
	}
}

func TestUsageDimensions(t *testing.T) {
	total, _ := domain.KnownCount(100)
	cached, _ := domain.KnownCount(20)
	uncached, _ := domain.KnownCount(80)
	write, _ := domain.KnownCount(5)
	u, e := domain.NewUsageData(domain.UsageData{InputTotal: total, InputCached: cached, InputUncached: uncached, CacheWrite: write, Quality: domain.UsageReported, Completeness: domain.UsageFinal, Revision: 2, ContractRevision: "fixture-v1"})
	if e != nil {
		t.Fatal(e)
	}
	if v, ok := u.CacheWrite().Value(); v != 5 || !ok {
		t.Fatal("cache-write lost")
	}
	if v, _ := u.InputUncached().Value(); v != 80 {
		t.Fatal("uncached lost")
	}
	if u.Revision() != 2 || u.ContractRevision() != "fixture-v1" {
		t.Fatal("revision lost")
	}
	if _, e := domain.NewUsageData(domain.UsageData{InputTotal: cached, InputUncached: total, Quality: domain.UsageReported}); e == nil {
		t.Fatal("inconsistent dimensions")
	}
}

func TestSystemInstructionIsSeparate(t *testing.T) {
	m, e := domain.NewMessage(domain.User, "u")
	if e != nil {
		t.Fatal(e)
	}
	system := "s"
	c, e := domain.NewChat(domain.ChatInput{SystemInstruction: &system, Model: "a", Messages: []domain.Message{m}, OutputCap: 1})
	if e != nil {
		t.Fatal(e)
	}
	system = "changed"
	if text, ok := c.SystemInstruction(); !ok || text != "s" || len(c.Messages()) != 1 || c.Messages()[0].Role() != domain.User || !c.Valid() {
		t.Fatal("system instruction mixed with ordinary messages")
	}
	if _, e := domain.NewMessage(domain.System, "s"); e == nil {
		t.Fatal("system role admitted into canonical ordinary messages")
	}
}

func TestProviderEnvelopeMetadata(t *testing.T) {
	r, e := domain.NewChatResultData(domain.ChatResultData{Content: "fixture", Finish: domain.FinishStop, ServedModel: "fixture-model", ProviderRequestID: "req_fixture"})
	if e != nil || r.ServedModel() != "fixture-model" || r.ProviderRequestID() != "req_fixture" {
		t.Fatal(e)
	}
	wait := time.Second
	usage := domain.Usage{}
	a, e := domain.NewAttemptErrorData(domain.AttemptErrorData{Code: domain.UpstreamAuth, Certainty: domain.Rejected, Send: domain.Sent, HTTPStatus: 401, Stage: domain.StageHeaders, RetryAfter: &wait, Usage: &usage, ProviderRequestID: "req_fixture"})
	if e != nil {
		t.Fatal(e)
	}
	wait = 0
	if v, ok := a.HTTPStatus(); !ok || v != 401 {
		t.Fatal("status lost")
	}
	if v, ok := a.RetryAfter(); !ok || v != time.Second {
		t.Fatal("mutable retry metadata")
	}
	if _, ok := a.Usage(); !ok || a.Stage() != domain.StageHeaders || a.ProviderRequestID() != "req_fixture" {
		t.Fatal("metadata lost")
	}
}
