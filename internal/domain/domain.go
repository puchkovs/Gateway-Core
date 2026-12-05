// Package domain defines immutable inference contracts independent of transport.
package domain

import (
	"crypto/rand"
	"encoding/hex"
	"math"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"
)

type RequestID string
type PrincipalID string
type TenantID string
type ModelAlias string
type DeploymentID string
type Operation string

const (
	Chat   Operation = "chat"
	Models Operation = "models"
)

type ProtocolProfile string

const Chat1 ProtocolProfile = "gc-chat-1"

var idPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func ValidID(s string) bool { return idPattern.MatchString(s) }
func NewRequestID() (RequestID, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", Err(Internal)
	}
	return RequestID("gc_" + hex.EncodeToString(b[:])), nil
}
func ValidRequestID(id RequestID) bool {
	s := string(id)
	if len(s) != 35 || s[:3] != "gc_" {
		return false
	}
	_, e := hex.DecodeString(s[3:])
	return e == nil
}

type MessageRole string

const (
	System    MessageRole = "system"
	User      MessageRole = "user"
	Assistant MessageRole = "assistant"
)

type Message struct {
	role    MessageRole
	content string
}

func NewMessage(role MessageRole, content string) (Message, error) {
	if (role != User && role != Assistant) || !utf8.ValidString(content) || len(content) > 262144 {
		return Message{}, Err(InvalidRequest)
	}
	return Message{role, content}, nil
}
func (m Message) Role() MessageRole { return m.role }
func (m Message) Content() string   { return m.content }

type ChatInput struct {
	SystemInstruction *string
	Model             ModelAlias
	Messages          []Message
	OutputCap         int
	Stream            bool
	Temperature       *float64
	Stop              []string
	IncludeUsage      bool
}
type ChatRequest struct {
	system       *string
	model        ModelAlias
	messages     []Message
	outputCap    int
	stream       bool
	temperature  *float64
	stop         []string
	includeUsage bool
}

func NewChat(in ChatInput) (ChatRequest, error) {
	if !ValidID(string(in.Model)) || (len(in.Messages) == 0 && in.SystemInstruction == nil) || len(in.Messages) > 256 || (in.SystemInstruction != nil && len(in.Messages) > 255) || in.OutputCap < 1 || in.OutputCap > 4096 || len(in.Stop) > 4 || (!in.Stream && in.IncludeUsage) {
		return ChatRequest{}, Err(InvalidRequest)
	}
	total := 0
	for _, m := range in.Messages {
		if _, e := NewMessage(m.role, m.content); e != nil {
			return ChatRequest{}, Err(InvalidRequest)
		}
		total += len(m.content)
	}
	var system *string
	if in.SystemInstruction != nil {
		v := *in.SystemInstruction
		if !utf8.ValidString(v) || len(v) > 262144 {
			return ChatRequest{}, Err(InvalidRequest)
		}
		total += len(v)
		system = &v
	}
	if total > 262144 {
		return ChatRequest{}, Err(ResourceLimit)
	}
	var temp *float64
	if in.Temperature != nil {
		v := *in.Temperature
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 2 {
			return ChatRequest{}, Err(InvalidRequest)
		}
		temp = &v
	}
	for _, s := range in.Stop {
		if !utf8.ValidString(s) || len(s) > 256 {
			return ChatRequest{}, Err(InvalidRequest)
		}
	}
	return ChatRequest{system: system, model: in.Model, messages: slices.Clone(in.Messages), outputCap: in.OutputCap, stream: in.Stream, temperature: temp, stop: slices.Clone(in.Stop), includeUsage: in.IncludeUsage}, nil
}
func (c ChatRequest) SystemInstruction() (string, bool) {
	if c.system == nil {
		return "", false
	}
	return *c.system, true
}
func (c ChatRequest) Model() ModelAlias   { return c.model }
func (c ChatRequest) Messages() []Message { return slices.Clone(c.messages) }
func (c ChatRequest) OutputCap() int      { return c.outputCap }
func (c ChatRequest) Stream() bool        { return c.stream }
func (c ChatRequest) Temperature() (float64, bool) {
	if c.temperature == nil {
		return 0, false
	}
	return *c.temperature, true
}
func (c ChatRequest) Stop() []string     { return slices.Clone(c.stop) }
func (c ChatRequest) IncludeUsage() bool { return c.includeUsage }
func (c ChatRequest) Valid() bool {
	_, e := NewChat(ChatInput{SystemInstruction: c.system, Model: c.model, Messages: c.messages, OutputCap: c.outputCap, Stream: c.stream, Temperature: c.temperature, Stop: c.stop, IncludeUsage: c.includeUsage})
	return e == nil
}

type Request struct {
	id   RequestID
	chat ChatRequest
}

func NewRequest(id RequestID, chat ChatRequest) (Request, error) {
	if !ValidRequestID(id) || !chat.Valid() {
		return Request{}, Err(InvalidRequest)
	}
	return Request{id, chat}, nil
}
func (r Request) ID() RequestID     { return r.id }
func (r Request) Chat() ChatRequest { return r.chat }

type CapabilityProfile struct {
	chat, text, stream, temperature, stop bool
	outputCap                             int
}

func NewCapabilities(names []string, cap int) (CapabilityProfile, error) {
	p := CapabilityProfile{outputCap: cap}
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			return CapabilityProfile{}, Err(UnsupportedCapability)
		}
		seen[n] = true
		switch n {
		case "chat":
			p.chat = true
		case "text":
			p.text = true
		case "stream":
			p.stream = true
		case "temperature":
			p.temperature = true
		case "stop":
			p.stop = true
		default:
			return CapabilityProfile{}, Err(UnsupportedCapability)
		}
	}
	if !p.chat || !p.text || cap < 1 || cap > 4096 {
		return CapabilityProfile{}, Err(UnsupportedCapability)
	}
	return p, nil
}
func (p CapabilityProfile) Supports(c ChatRequest) bool {
	_, t := c.Temperature()
	return c.Valid() && p.chat && p.text && c.OutputCap() <= p.outputCap && (!c.Stream() || p.stream) && (!t || p.temperature) && (len(c.stop) == 0 || p.stop)
}
func (c ChatRequest) RequiredCapabilities() []string {
	r := []string{"chat", "text"}
	if c.stream {
		r = append(r, "stream")
	}
	if c.temperature != nil {
		r = append(r, "temperature")
	}
	if len(c.stop) > 0 {
		r = append(r, "stop")
	}
	return r
}

type Candidate struct {
	id       DeploymentID
	priority int
}

func NewCandidate(id DeploymentID, priority int) (Candidate, error) {
	if !ValidID(string(id)) || priority < 0 || priority > 127 {
		return Candidate{}, Err(InvalidRequest)
	}
	return Candidate{id, priority}, nil
}
func (c Candidate) ID() DeploymentID { return c.id }
func (c Candidate) Priority() int    { return c.priority }

type PlanInput struct {
	KeyID           string
	Request         Request
	Principal       PrincipalID
	Tenant          TenantID
	ConfigRevision  string
	AliasRevision   int
	Candidates      []Candidate
	MaxAttempts     int
	ReplayPolicy    string
	Deadline        time.Time
	Profile         ProtocolProfile
	PricingRevision string
}
type RequestPlan struct {
	keyID          string
	request        Request
	principal      PrincipalID
	tenant         TenantID
	configRevision string
	aliasRevision  int
	candidates     []Candidate
	attempts       int
	replay         string
	deadline       time.Time
	profile        ProtocolProfile
	pricing        string
}

func NewPlan(in PlanInput) (RequestPlan, error) {
	if (in.KeyID != "" && !ValidID(in.KeyID)) || !ValidRequestID(in.Request.ID()) || !in.Request.Chat().Valid() || !ValidID(string(in.Principal)) || !ValidID(string(in.Tenant)) || len(in.ConfigRevision) != 64 || in.AliasRevision < 1 || len(in.Candidates) == 0 || len(in.Candidates) > 8 || in.MaxAttempts < 1 || in.MaxAttempts > 3 || in.ReplayPolicy != "safe_only" || (in.Deadline.IsZero() || time.Until(in.Deadline) <= 0 || time.Until(in.Deadline) > 120*time.Second) || in.Profile != Chat1 || in.PricingRevision != "" {
		return RequestPlan{}, Err(InvalidRequest)
	}
	if _, e := hex.DecodeString(in.ConfigRevision); e != nil {
		return RequestPlan{}, Err(InvalidRequest)
	}
	seen := map[DeploymentID]bool{}
	for _, c := range in.Candidates {
		if _, e := NewCandidate(c.id, c.priority); e != nil || seen[c.id] {
			return RequestPlan{}, Err(InvalidRequest)
		}
		seen[c.id] = true
	}
	return RequestPlan{in.KeyID, in.Request, in.Principal, in.Tenant, in.ConfigRevision, in.AliasRevision, slices.Clone(in.Candidates), in.MaxAttempts, in.ReplayPolicy, in.Deadline, in.Profile, in.PricingRevision}, nil
}
func (p RequestPlan) KeyID() string                  { return p.keyID }
func (p RequestPlan) Request() Request               { return p.request }
func (p RequestPlan) PrincipalID() PrincipalID       { return p.principal }
func (p RequestPlan) TenantID() TenantID             { return p.tenant }
func (p RequestPlan) ConfigRevision() string         { return p.configRevision }
func (p RequestPlan) AliasRevision() int             { return p.aliasRevision }
func (p RequestPlan) Operation() Operation           { return Chat }
func (p RequestPlan) RequiredCapabilities() []string { return p.request.chat.RequiredCapabilities() }
func (p RequestPlan) Candidates() []Candidate        { return slices.Clone(p.candidates) }
func (p RequestPlan) MaxAttempts() int               { return p.attempts }
func (p RequestPlan) ReplayPolicy() string           { return p.replay }
func (p RequestPlan) Deadline() time.Time            { return p.deadline }
func (p RequestPlan) Profile() ProtocolProfile       { return p.profile }
func (p RequestPlan) PricingRevision() string        { return p.pricing }
