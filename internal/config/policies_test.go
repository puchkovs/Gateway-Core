package config_test

import (
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/testsupport"
	"testing"
)

func TestExplicitPolicyValidation(t *testing.T) {
	for _, name := range []string{"tenant_conflict", "principal_conflict", "foreign_principal", "missing_tenant", "dangling_permission", "unknown_operation", "duplicate_permission", "unknown_deployment"} {
		t.Run(name, func(t *testing.T) {
			f := testsupport.IdentityFixture(t)
			switch name {
			case "tenant_conflict":
				f.Config.Tenants[1].ID = f.Config.Tenants[0].ID
			case "principal_conflict":
				f.Config.Principals[1].ID = f.Config.Principals[0].ID
			case "foreign_principal":
				f.Config.Keys[0].Principal = "principal-b"
			case "missing_tenant":
				f.Config.Keys[0].Tenant = "missing"
			case "dangling_permission":
				f.Config.Keys[0].AllowAliases = []string{"missing"}
			case "unknown_operation":
				f.Config.Keys[0].Operations = []string{"embeddings"}
			case "duplicate_permission":
				f.Config.Keys[0].Operations = []string{"chat", "chat"}
			case "unknown_deployment":
				f.Config.Tenants[0].AllowDeployments = []string{"missing"}
			}
			if e := config.Validate(f.Config); e == nil {
				t.Fatal("invalid policy accepted")
			}
		})
	}
}
