// Package access authenticates client credentials and intersects operator policies.
package access

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
	"slices"
	"strings"
)

type scope struct{ aliases, ops, deployments []string }
type Subject struct {
	keyID     string
	principal domain.PrincipalID
	tenant    domain.TenantID
	scopes    []scope
}

func (s Subject) KeyID() string                 { return s.keyID }
func (s Subject) Principal() domain.PrincipalID { return s.principal }
func (s Subject) Tenant() domain.TenantID       { return s.tenant }
func (s Subject) Allows(op domain.Operation, alias domain.ModelAlias, deployment domain.DeploymentID) bool {
	if s.principal == "" || s.tenant == "" || len(s.scopes) == 0 {
		return false
	}
	for _, p := range s.scopes {
		if !slices.Contains(p.ops, string(op)) {
			return false
		}
		if alias != "" && !slices.Contains(p.aliases, string(alias)) {
			return false
		}
		if deployment != "" && p.deployments != nil && !slices.Contains(p.deployments, string(deployment)) {
			return false
		}
	}
	return true
}

type key struct {
	digest  [32]byte
	pepper  []byte
	subject Subject
	enabled bool
}
type Store struct {
	keys  map[string]key
	dummy []byte
}

// Digest binds the decoded 32-byte random secret component to an operator pepper.
func Digest(secret, pepper []byte) [32]byte {
	m := hmac.New(sha256.New, pepper)
	m.Write(secret)
	var out [32]byte
	copy(out[:], m.Sum(nil))
	return out
}
func New(c config.Config, peppers map[int][]byte) (*Store, error) {
	if e := config.Validate(c); e != nil {
		return nil, e
	}
	s := &Store{keys: map[string]key{}, dummy: make([]byte, 32)}
	tenants := map[string]config.Tenant{}
	principals := map[string]config.Principal{}
	for _, t := range c.Tenants {
		tenants[t.ID] = t
	}
	for _, p := range c.Principals {
		principals[p.ID] = p
	}
	cp := func(a, o, d []string) scope { return scope{slices.Clone(a), slices.Clone(o), slices.Clone(d)} }
	for _, k := range c.Keys {
		id, e := hex.DecodeString(k.ID)
		if e != nil || len(id) != 16 || strings.ToLower(k.ID) != k.ID {
			return nil, domain.Err(domain.InvalidRequest)
		}
		pepper := peppers[k.PepperVersion]
		if len(pepper) < 32 || len(pepper) > 4096 {
			return nil, domain.Err(domain.InvalidRequest)
		}
		raw, e := hex.DecodeString(k.Hash)
		if e != nil || len(raw) != 32 {
			return nil, domain.Err(domain.InvalidRequest)
		}
		ops := k.Operations
		if ops == nil {
			ops = []string{"chat", "models"}
		}
		subject := Subject{keyID: k.ID, principal: domain.PrincipalID(k.ID), tenant: domain.TenantID(k.Tenant), scopes: []scope{cp(k.AllowAliases, ops, k.AllowDeployments)}}
		enabled := true
		if c.Tenants != nil {
			t := tenants[k.Tenant]
			enabled = t.Enabled
			subject.scopes = append(subject.scopes, cp(t.AllowAliases, t.Operations, t.AllowDeployments))
		}
		if c.Principals != nil {
			p := principals[k.Principal]
			subject.principal = domain.PrincipalID(p.ID)
			subject.scopes = append(subject.scopes, cp(p.AllowAliases, p.Operations, p.AllowDeployments))
		}
		entry := key{pepper: slices.Clone(pepper), subject: subject, enabled: enabled}
		copy(entry.digest[:], raw)
		s.keys[k.ID] = entry
	}
	return s, nil
}
func (s *Store) Authenticate(values []string) (Subject, error) {
	deny := func() (Subject, error) { return Subject{}, domain.Err(domain.InvalidAPIKey) }
	if len(values) != 1 {
		return deny()
	}
	v := values[0]
	if len(v) != 91 || !strings.EqualFold(v[:7], "Bearer ") || !strings.HasPrefix(v[7:], "gc_live_") {
		return deny()
	}
	token := strings.TrimPrefix(v[7:], "gc_live_")
	parts := strings.Split(token, ".")
	if len(parts) != 2 || len(parts[0]) != 32 || len(parts[1]) != 43 {
		return deny()
	}
	id, e := hex.DecodeString(parts[0])
	if e != nil || len(id) != 16 || strings.ToLower(parts[0]) != parts[0] {
		return deny()
	}
	secret, e := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if e != nil || len(secret) != 32 {
		return deny()
	}
	entry, ok := s.keys[parts[0]]
	pepper := entry.pepper
	if !ok {
		pepper = s.dummy
	}
	digest := Digest(secret, pepper)
	equal := hmac.Equal(digest[:], entry.digest[:])
	if !ok || !equal || !entry.enabled {
		return deny()
	}
	return entry.subject, nil
}
