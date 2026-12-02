package testsupport

import (
	"encoding/base64"
	"encoding/hex"
	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/config"
	"strings"
	"testing"
)

// Identities contains synthetic local-only test credentials, never live keys.
type Identities struct {
	Config     config.Config
	KeyA, KeyB string
	Peppers    map[int][]byte
}

func IdentityFixture(t testing.TB) Identities {
	t.Helper()
	c, e := config.Parse(strings.NewReader(`{"schema_version":1,"secrets":{"client_key_pepper":{"env":"GC_FIXTURE_PEPPER"}},"providers":[{"id":"mock","adapter":"mock","base_url":"http://127.0.0.1:18080","network_policy":{"allow_exact":["127.0.0.1:18080"]}}],"deployments":[{"id":"d-a","provider":"mock","model":"internal-a","capabilities":["chat","text","stream","temperature","stop"],"output_cap_max":4096},{"id":"d-b","provider":"mock","model":"internal-b","capabilities":["chat","text"],"output_cap_max":256}],"aliases":[{"id":"chat-a","revision":1,"strategy":"priority","targets":[{"deployment":"d-a","priority":0},{"deployment":"d-b","priority":1}]},{"id":"chat-b","revision":2,"strategy":"static","targets":[{"deployment":"d-b","priority":0}]}]}`))
	if e != nil {
		t.Fatal(e)
	}
	pepper := []byte(strings.Repeat("synthetic-pepper-", 2))
	out := Identities{Config: c, Peppers: map[int][]byte{1: pepper}}
	for i, name := range []string{"a", "b"} {
		secret := []byte(strings.Repeat(string(byte('x'+i)), 32))
		id := strings.Repeat(string(byte('1'+i)), 32)
		digest := access.Digest(secret, pepper)
		key := "gc_live_" + id + "." + base64.RawURLEncoding.EncodeToString(secret)
		out.Config.Keys = append(out.Config.Keys, config.Key{ID: id, Tenant: "tenant-" + name, Principal: "principal-" + name, Hash: hex.EncodeToString(digest[:]), PepperVersion: 1, AllowAliases: []string{"chat-" + name}})
		out.Config.Tenants = append(out.Config.Tenants, config.Tenant{ID: "tenant-" + name, Enabled: true, AllowAliases: []string{"chat-" + name}, Operations: []string{"chat", "models"}})
		out.Config.Principals = append(out.Config.Principals, config.Principal{ID: "principal-" + name, Tenant: "tenant-" + name, AllowAliases: []string{"chat-" + name}, Operations: []string{"chat", "models"}})
		if i == 0 {
			out.KeyA = key
		} else {
			out.KeyB = key
		}
	}
	return out
}
