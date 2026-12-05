package execution

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/puchkovs/gateway-core/internal/config"
)

func TestDialPolicy(t *testing.T) {
	for _, raw := range []string{"0.1.2.3", "127.0.0.1", "10.1.2.3", "169.254.169.254", "168.63.129.16", "100.100.100.200", "192.0.2.1", "240.0.0.1", "::", "::1", "fc00::1", "fe80::1", "ff02::1", "::ffff:127.0.0.1", "64:ff9b::a00:1", "2002:7f00:1::", "2001:db8::1", "3fff::1"} {
		if publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("accepted special IP %s", raw)
		}
	}
	for _, raw := range []string{"8.8.8.8", "2606:4700::1111"} {
		if !publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("rejected public IP %s", raw)
		}
	}
	lookup := func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if network != "ip" || host != "fixture.example" {
			t.Fatal("unexpected DNS input")
		}
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	if _, err := validateAddresses(context.Background(), "fixture.example:443", false, lookup); err == nil {
		t.Fatal("accepted mixed DNS answer")
	}
	for _, raw := range []string{"127.1:443", "2130706433:443", "0x7f000001:443"} {
		if _, err := validateAddresses(context.Background(), raw, false, lookup); err == nil {
			t.Errorf("accepted ambiguous endpoint %s", raw)
		}
	}
	if _, err := validateAddresses(context.Background(), "[::1]:443", true, lookup); err != nil {
		t.Fatal(err)
	}
}

func TestCredentialFile(t *testing.T) {
	directory := t.TempDir()
	secret := filepath.Join(directory, "credential")
	if err := os.WriteFile(secret, []byte("synthetic-value\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	value, err := credential(config.SecretRef{File: secret}, true)
	if err != nil || value != "synthetic-value" {
		t.Fatal("valid file rejected")
	}
	link := filepath.Join(directory, "link")
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}
	parentLink := filepath.Join(directory, "parent")
	if err := os.Symlink(directory, parentLink); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Join(parentLink, "credential"), directory, "relative"} {
		if _, err := credential(config.SecretRef{File: path}, true); err == nil {
			t.Fatal("unsafe file accepted")
		}
	}
	if err := os.Chmod(secret, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := credential(config.SecretRef{File: secret}, true); err == nil {
		t.Fatal("unsafe mode accepted")
	}
}

func FuzzEgress(f *testing.F) {
	for _, s := range []string{"127.0.0.1:80", "[::ffff:127.0.0.1]:443", "8.8.8.8:443", "fixture.example:443", "0x7f000001:443"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, address string) {
		if len(address) > 512 {
			return
		}
		ips, err := validateAddresses(context.Background(), address, false, func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		})
		if err == nil {
			for _, ip := range ips {
				if !publicIP(ip) {
					t.Fatal("unsafe candidate")
				}
			}
		}
	})
}
