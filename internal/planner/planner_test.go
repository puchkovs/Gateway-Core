package planner_test

import (
	"context"
	"fmt"
	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/catalog"
	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/planner"
	"github.com/puchkovs/gateway-core/internal/testsupport"
	"strings"
	"sync"
	"testing"
	"time"
)

func request(t *testing.T, alias string, stream bool, temp *float64, cap int) domain.Request {
	t.Helper()
	m, e := domain.NewMessage(domain.User, "secret-prompt-canary")
	if e != nil {
		t.Fatal(e)
	}
	c, e := domain.NewChat(domain.ChatInput{Model: domain.ModelAlias(alias), Messages: []domain.Message{m}, OutputCap: cap, Stream: stream, Temperature: temp})
	if e != nil {
		t.Fatal(e)
	}
	id, e := domain.NewRequestID()
	if e != nil {
		t.Fatal(e)
	}
	r, e := domain.NewRequest(id, c)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestCapabilityAwarePlans(t *testing.T) {
	for _, name := range []string{"priority", "stream_filter", "temperature_filter", "cap_filter", "deployment_filter", "no_candidates", "operation_denied", "unknown", "no_deadline", "cancelled", "expired"} {
		t.Run(name, func(t *testing.T) {
			f := testsupport.IdentityFixture(t)
			stream := false
			var temp *float64
			cap := 32
			alias := "chat-a"
			want := 2
			wantError := false
			switch name {
			case "priority":
				f.Config.Aliases[0].Targets[0].Priority = 2
			case "stream_filter":
				stream = true
				want = 1
			case "temperature_filter":
				v := 0.5
				temp = &v
				want = 1
			case "cap_filter":
				cap = 4096
				want = 1
			case "deployment_filter":
				f.Config.Principals[0].AllowDeployments = []string{"d-b"}
				want = 1
			case "no_candidates":
				f.Config.Principals[0].AllowDeployments = []string{}
				wantError = true
			case "operation_denied":
				f.Config.Tenants[0].Operations = []string{"models"}
				wantError = true
			case "unknown":
				alias = "unknown"
				wantError = true
			case "no_deadline", "cancelled", "expired":
				wantError = true
			}
			c, e := catalog.New(f.Config)
			if e != nil {
				t.Fatal(e)
			}
			a, e := access.New(f.Config, f.Peppers)
			if e != nil {
				t.Fatal(e)
			}
			subject, e := a.Authenticate([]string{"Bearer " + f.KeyA})
			if e != nil {
				t.Fatal(e)
			}
			p := planner.New(c)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if name == "no_deadline" {
				ctx = context.Background()
			}
			if name == "cancelled" {
				cancel()
			}
			if name == "expired" {
				past, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				defer stop()
				ctx = past
			}
			plan, e := p.Plan(ctx, subject, request(t, alias, stream, temp, cap))
			if wantError {
				if e == nil {
					t.Fatal("invalid plan accepted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if len(plan.Candidates()) != want || plan.ConfigRevision() != c.Revision() || plan.PrincipalID() != "principal-a" || plan.TenantID() != "tenant-a" || plan.MaxAttempts() != 2 || plan.Profile() != domain.Chat1 || plan.AliasRevision() != 1 {
				t.Fatal("lost plan fields")
			}
			if name == "priority" && plan.Candidates()[0].ID() != "d-b" {
				t.Fatal("priority order")
			}
			if name == "deployment_filter" && plan.Candidates()[0].ID() != "d-b" {
				t.Fatal("forbidden candidate retained")
			}
			representation := fmt.Sprintf("%#v", plan)
			for _, secret := range []string{f.KeyA, string(f.Peppers[1]), f.Config.Providers[0].BaseURL, "GC_FIXTURE_PEPPER"} {
				if strings.Contains(representation, secret) {
					t.Fatal("credential or endpoint in request plan")
				}
			}
			var wg sync.WaitGroup
			for i := 0; i < 16; i++ {
				wg.Go(func() {
					if _, e := p.Plan(ctx, subject, request(t, alias, stream, temp, cap)); e != nil {
						t.Error(e)
					}
				})
			}
			wg.Wait()
		})
	}
}
func TestDiscoveryUsesPlanPermissions(t *testing.T) {
	f := testsupport.IdentityFixture(t)
	f.Config.Keys[0].AllowAliases = append(f.Config.Keys[0].AllowAliases, "chat-b")
	f.Config.Principals[0].AllowAliases = append(f.Config.Principals[0].AllowAliases, "chat-b")
	f.Config.Tenants[0].AllowAliases = append(f.Config.Tenants[0].AllowAliases, "chat-b")
	c, e := catalog.New(f.Config)
	if e != nil {
		t.Fatal(e)
	}
	a, e := access.New(f.Config, f.Peppers)
	if e != nil {
		t.Fatal(e)
	}
	s, e := a.Authenticate([]string{"Bearer " + f.KeyA})
	if e != nil {
		t.Fatal(e)
	}
	list := planner.New(c).Discover(s)
	if len(list) != 2 || list[0] != "chat-a" || list[1] != "chat-b" {
		t.Fatal("discovery order")
	}
}
