// Package catalog freezes operator descriptors without resolving endpoints or secrets.
package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
	"slices"
	"sort"
)

type EndpointDescriptor struct {
	providerID, adapter, baseURL string
	credential                   *config.SecretRef
	allowExact                   []string
}

func (e EndpointDescriptor) ProviderID() string { return e.providerID }
func (e EndpointDescriptor) Adapter() string    { return e.adapter }
func (e EndpointDescriptor) BaseURL() string    { return e.baseURL }
func (e EndpointDescriptor) CredentialRef() config.SecretRef {
	if e.credential == nil {
		return config.SecretRef{}
	}
	return *e.credential
}
func (e EndpointDescriptor) AllowExact() []string { return slices.Clone(e.allowExact) }

type Deployment struct {
	id                   domain.DeploymentID
	model                string
	openAIOutputCapField string
	endpoint             EndpointDescriptor
	capabilities         domain.CapabilityProfile
}

func (d Deployment) ID() domain.DeploymentID            { return d.id }
func (d Deployment) InternalModel() string              { return d.model }
func (d Deployment) OpenAIOutputCapField() string       { return d.openAIOutputCapField }
func (d Deployment) Endpoint() EndpointDescriptor       { return d.endpoint }
func (d Deployment) Supports(r domain.ChatRequest) bool { return d.capabilities.Supports(r) }

type Alias struct {
	id       domain.ModelAlias
	revision int
	targets  []domain.Candidate
}

func (a Alias) ID() domain.ModelAlias       { return a.id }
func (a Alias) Revision() int               { return a.revision }
func (a Alias) Targets() []domain.Candidate { return slices.Clone(a.targets) }

type Snapshot struct {
	revision    string
	aliases     map[domain.ModelAlias]Alias
	deployments map[domain.DeploymentID]Deployment
	attempts    int
	replay      string
}

func New(c config.Config) (*Snapshot, error) {
	if e := config.Validate(c); e != nil {
		return nil, e
	}
	b, e := json.Marshal(c)
	if e != nil {
		return nil, domain.Err(domain.Internal)
	}
	sum := sha256.Sum256(b)
	s := &Snapshot{revision: hex.EncodeToString(sum[:]), aliases: map[domain.ModelAlias]Alias{}, deployments: map[domain.DeploymentID]Deployment{}, attempts: c.Retries.MaxAttempts, replay: c.Retries.ReplayPolicy}
	providers := map[string]EndpointDescriptor{}
	for _, p := range c.Providers {
		var ref *config.SecretRef
		if p.Credential != nil {
			v := *p.Credential
			ref = &v
		}
		providers[p.ID] = EndpointDescriptor{p.ID, p.Adapter, p.BaseURL, ref, slices.Clone(p.NetworkPolicy.AllowExact)}
	}
	for _, d := range c.Deployments {
		caps, e := domain.NewCapabilities(d.Capabilities, d.OutputCapMax)
		if e != nil {
			return nil, e
		}
		s.deployments[domain.DeploymentID(d.ID)] = Deployment{domain.DeploymentID(d.ID), d.Model, d.OpenAIOutputCapField, providers[d.Provider], caps}
	}
	for _, a := range c.Aliases {
		targets := []domain.Candidate{}
		for _, t := range a.Targets {
			target, e := domain.NewCandidate(domain.DeploymentID(t.Deployment), t.Priority)
			if e != nil {
				return nil, e
			}
			targets = append(targets, target)
		}
		sort.SliceStable(targets, func(i, j int) bool {
			if targets[i].Priority() == targets[j].Priority() {
				return targets[i].ID() < targets[j].ID()
			}
			return targets[i].Priority() < targets[j].Priority()
		})
		s.aliases[domain.ModelAlias(a.ID)] = Alias{domain.ModelAlias(a.ID), a.Revision, targets}
	}
	return s, nil
}
func (s *Snapshot) Revision() string                          { return s.revision }
func (s *Snapshot) Attempts() int                             { return s.attempts }
func (s *Snapshot) ReplayPolicy() string                      { return s.replay }
func (s *Snapshot) Resolve(a domain.ModelAlias) (Alias, bool) { v, ok := s.aliases[a]; return v, ok }
func (s *Snapshot) Deployment(id domain.DeploymentID) (Deployment, bool) {
	v, ok := s.deployments[id]
	return v, ok
}
func (s *Snapshot) Aliases() []domain.ModelAlias {
	r := make([]domain.ModelAlias, 0, len(s.aliases))
	for k := range s.aliases {
		r = append(r, k)
	}
	slices.Sort(r)
	return r
}
