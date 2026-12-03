package access_test

import (
	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/domain"
	"github.com/puchkovs/gateway-core/internal/testsupport"
	"strings"
	"sync"
	"testing"
)

func TestBearerAuthentication(t *testing.T) {
	f := testsupport.IdentityFixture(t)
	s, e := access.New(f.Config, f.Peppers)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range [][]string{nil, {""}, {f.KeyA}, {"Basic " + f.KeyA}, {"Bearer " + f.KeyA + " "}, {"Bearer " + f.KeyA, "Bearer " + f.KeyA}, {"Bearer gc_live_bad.secret"}, {"Bearer " + strings.Replace(f.KeyA, "1111", "9999", 1)}} {
		if _, e := s.Authenticate(v); e == nil || e.Error() != "gateway: invalid_api_key" {
			t.Fatal("authentication bypass", e)
		}
	}
	if _, e := s.Authenticate([]string{"bearer " + f.KeyA}); e != nil {
		t.Fatal("auth scheme is case insensitive", e)
	}
	subject, e := s.Authenticate([]string{"Bearer " + f.KeyA})
	if e != nil {
		t.Fatal(e)
	}
	if subject.Principal() != "principal-a" || subject.Tenant() != "tenant-a" || !subject.Allows(domain.Chat, "chat-a", "d-a") || subject.Allows(domain.Chat, "chat-b", "d-b") || subject.Allows("embeddings", "chat-a", "d-a") {
		t.Fatal("scope leak")
	}
	f.Config.Keys[0].AllowAliases[0] = "chat-b"
	f.Peppers[1][0] ^= 1
	if _, e := s.Authenticate([]string{"Bearer " + f.KeyA}); e != nil {
		t.Fatal("mutable snapshot", e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Go(func() {
			if _, e := s.Authenticate([]string{"Bearer " + f.KeyA}); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
}
func TestPoliciesFailClosed(t *testing.T) {
	for _, name := range []string{"disabled-tenant", "no-principal-operations", "no-tenant-aliases", "empty-key-operations", "deployment-denied", "cross-tenant"} {
		t.Run(name, func(t *testing.T) {
			f := testsupport.IdentityFixture(t)
			switch name {
			case "disabled-tenant":
				f.Config.Tenants[0].Enabled = false
			case "no-principal-operations":
				f.Config.Principals[0].Operations = nil
			case "no-tenant-aliases":
				f.Config.Tenants[0].AllowAliases = nil
			case "empty-key-operations":
				f.Config.Keys[0].Operations = []string{}
			case "deployment-denied":
				f.Config.Keys[0].AllowDeployments = []string{}
			case "cross-tenant":
				f.Config.Keys[0].Principal = "principal-b"
			}
			s, e := access.New(f.Config, f.Peppers)
			if name == "cross-tenant" {
				if e == nil {
					t.Fatal("foreign principal bound")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			subject, e := s.Authenticate([]string{"Bearer " + f.KeyA})
			if name == "disabled-tenant" {
				if e == nil {
					t.Fatal("disabled tenant accepted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if subject.Allows(domain.Chat, "chat-a", "d-a") {
				t.Fatal("policy escalation")
			}
		})
	}
}
func FuzzAuthorization(f *testing.F) {
	fixture := testsupport.IdentityFixture(f)
	s, e := access.New(fixture.Config, fixture.Peppers)
	if e != nil {
		f.Fatal(e)
	}
	f.Add("Bearer " + fixture.KeyA)
	f.Add("Basic secret-canary")
	f.Fuzz(func(t *testing.T, v string) {
		subject, e := s.Authenticate([]string{v})
		if e == nil && (len(v) != 91 || !strings.EqualFold(v[:7], "Bearer ") || (v[7:] != fixture.KeyA && v[7:] != fixture.KeyB) || subject.Principal() == "") {
			t.Fatal("unexpected authentication")
		}
		if e != nil && strings.Contains(e.Error(), "canary") {
			t.Fatal("secret leak")
		}
	})
}

func TestRuntimeKeyMaterial(t *testing.T) {
	for _, name := range []string{"missing-pepper", "short-pepper", "label-id", "uppercase-id"} {
		t.Run(name, func(t *testing.T) {
			f := testsupport.IdentityFixture(t)
			switch name {
			case "missing-pepper":
				f.Peppers = nil
			case "short-pepper":
				f.Peppers[1] = []byte("short")
			case "label-id":
				f.Config.Keys[0].ID = "legacy-label"
			case "uppercase-id":
				f.Config.Keys[0].ID = strings.Repeat("AB", 16)
			}
			if _, e := access.New(f.Config, f.Peppers); e == nil {
				t.Fatal("unsafe runtime key bootstrap accepted")
			}
		})
	}
	f := testsupport.IdentityFixture(t)
	s, e := access.New(f.Config, f.Peppers)
	if e != nil {
		t.Fatal(e)
	}
	wrong := strings.Split(f.KeyA, ".")[0] + "." + strings.Split(f.KeyB, ".")[1]
	if _, e := s.Authenticate([]string{"Bearer " + wrong}); e == nil {
		t.Fatal("incorrect secret accepted for known key ID")
	}
}
