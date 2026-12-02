package config

import "github.com/puchkovs/gateway-core/internal/domain"

// Explicit policy arrays narrow the legacy per-key Alpha permissions.
func validateAccess(c Config) error {
	for _, d := range c.Deployments {
		if _, e := domain.NewCapabilities(d.Capabilities, d.OutputCapMax); e != nil {
			return invalid("capability_profile")
		}
	}
	if len(c.Tenants) > 1024 || len(c.Principals) > 1024 {
		return invalid("policy_limit")
	}
	aliases := map[string]bool{}
	deployments := map[string]bool{}
	for _, a := range c.Aliases {
		aliases[a.ID] = true
	}
	for _, d := range c.Deployments {
		deployments[d.ID] = true
	}
	scopes := func(aa, ops, dd []string) error {
		for _, pair := range []struct {
			list  []string
			known map[string]bool
		}{{aa, aliases}, {ops, map[string]bool{"chat": true, "models": true}}, {dd, deployments}} {
			if len(pair.list) > 128 {
				return invalid("permission_limit")
			}
			seen := map[string]bool{}
			for _, v := range pair.list {
				if !pair.known[v] || seen[v] {
					return invalid("permissions")
				}
				seen[v] = true
			}
		}
		return nil
	}
	tenants := map[string]bool{}
	principals := map[string]string{}
	for _, t := range c.Tenants {
		if !identifier.MatchString(t.ID) || tenants[t.ID] {
			return invalid("tenant")
		}
		tenants[t.ID] = true
		if e := scopes(t.AllowAliases, t.Operations, t.AllowDeployments); e != nil {
			return e
		}
	}
	for _, p := range c.Principals {
		if !identifier.MatchString(p.ID) || !identifier.MatchString(p.Tenant) || principals[p.ID] != "" || c.Tenants != nil && !tenants[p.Tenant] {
			return invalid("principal")
		}
		principals[p.ID] = p.Tenant
		if e := scopes(p.AllowAliases, p.Operations, p.AllowDeployments); e != nil {
			return e
		}
	}
	for _, k := range c.Keys {
		if c.Tenants != nil && !tenants[k.Tenant] {
			return invalid("key_tenant")
		}
		if k.Principal != "" && (principals[k.Principal] != k.Tenant) {
			return invalid("key_principal")
		}
		if c.Principals != nil && k.Principal == "" {
			return invalid("key_principal")
		}
		if e := scopes(k.AllowAliases, k.Operations, k.AllowDeployments); e != nil {
			return e
		}
	}
	return nil
}
