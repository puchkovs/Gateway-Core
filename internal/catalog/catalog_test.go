package catalog_test

import (
	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/testsupport"
	"testing"
)

func TestFrozenCatalog(t *testing.T) {
	f := testsupport.IdentityFixture(t)
	c, e := catalog.New(f.Config)
	if e != nil {
		t.Fatal(e)
	}
	rev := c.Revision()
	if len(rev) != 64 || c.Attempts() != 2 || c.ReplayPolicy() != "safe_only" {
		t.Fatal("snapshot metadata")
	}
	a, ok := c.Resolve("chat-a")
	if !ok || a.Revision() != 1 || a.ID() != "chat-a" || a.Targets()[0].ID() != "d-a" {
		t.Fatal("alias resolution")
	}
	targets := a.Targets()
	targets[0] = targets[1]
	f.Config.Aliases[0].Targets[0].Deployment = "d-b"
	f.Config.Deployments[0].Model = "mutated"
	f.Config.Providers[0].BaseURL = "https://mutated.invalid"
	original, _ := c.Resolve("chat-a")
	d, _ := c.Deployment("d-a")
	if original.Targets()[0].ID() != "d-a" || d.InternalModel() != "internal-a" || d.Endpoint().BaseURL() != "http://127.0.0.1:18080" || c.Revision() != rev {
		t.Fatal("mutable snapshot")
	}
	if d.Endpoint().ProviderID() != "mock" || d.Endpoint().Adapter() != "mock" || d.Endpoint().CredentialRef() != (config.SecretRef{}) || d.ID() != "d-a" {
		t.Fatal("descriptor")
	}
	allow := d.Endpoint().AllowExact()
	allow[0] = "changed"
	if d.Endpoint().AllowExact()[0] == "changed" {
		t.Fatal("mutable network policy")
	}
	aliases := c.Aliases()
	aliases[0] = "changed"
	if c.Aliases()[0] != "chat-a" {
		t.Fatal("mutable discovery")
	}
}
func TestInvalidReferencesAndProfiles(t *testing.T) {
	for _, name := range []string{"dangling", "duplicate", "cycle", "incompatible", "unknown-profile"} {
		t.Run(name, func(t *testing.T) {
			f := testsupport.IdentityFixture(t)
			switch name {
			case "dangling":
				f.Config.Deployments[0].Provider = "missing"
			case "duplicate":
				f.Config.Deployments[1].ID = "d-a"
			case "cycle":
				f.Config.Aliases[0].Targets[0].Deployment = "chat-a"
			case "incompatible":
				f.Config.Deployments[0].Capabilities = []string{"stream"}
			case "unknown-profile":
				f.Config.Deployments[0].Capabilities = []string{"chat", "text", "tools"}
			}
			if _, e := catalog.New(f.Config); e == nil {
				t.Fatal("invalid catalog")
			}
		})
	}
}
