package cli

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/puchkovs/gateway-core/internal/access"
	"github.com/puchkovs/gateway-core/internal/config"
	"github.com/puchkovs/gateway-core/internal/domain"
)

func options(args []string, names ...string) map[string]string {
	opts := make(map[string]string, len(names))
	for len(args) > 0 {
		flag, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		known := false
		for _, name := range names {
			if flag == name {
				known = true
			}
		}
		if !known || opts[flag] != "" {
			return nil
		}
		if !inline {
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return nil
			}
			value = args[0]
			args = args[1:]
		}
		if value == "" {
			return nil
		}
		opts[flag] = value
	}
	return opts
}

func createKey(args []string, getenv func(string) string, out, diagnostic io.Writer) int {
	opts := options(args, "--tenant", "--output-secret-file")
	tenant, path := opts["--tenant"], opts["--output-secret-file"]
	pepper := []byte(getenv("GC_KEY_PEPPER"))
	defer clear(pepper)
	if !domain.ValidID(tenant) || path == "" || len(pepper) < 32 || len(pepper) > 4096 {
		fmt.Fprintln(diagnostic, "configuration: invalid_key_creation_arguments_or_pepper")
		return 2
	}
	id := make([]byte, 16)
	secret := make([]byte, 32)
	defer clear(secret)
	_, _ = rand.Read(id)
	_, _ = rand.Read(secret)
	keyID := hex.EncodeToString(id)
	secretFile, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		fmt.Fprintln(diagnostic, "state: secret_file_create_failed")
		return 3
	}
	_, err = fmt.Fprintf(secretFile, "gc_live_%s.%s\n", keyID, base64.RawURLEncoding.EncodeToString(secret))
	closeErr := secretFile.Close()
	if err != nil || closeErr != nil {
		fmt.Fprintln(diagnostic, "state: secret_file_write_failed")
		return 3
	}
	digest := access.Digest(secret, pepper)
	descriptor := struct {
		ID            string   `json:"id"`
		Tenant        string   `json:"tenant"`
		Hash          string   `json:"hash"`
		PepperVersion int      `json:"pepper_version"`
		AllowAliases  []string `json:"allow_aliases"`
	}{keyID, tenant, hex.EncodeToString(digest[:]), 1, []string{}}
	if json.NewEncoder(out).Encode(descriptor) != nil {
		return 1
	}
	return 0
}

func inspectModel(args []string, getenv func(string) string, out, diagnostic io.Writer) int {
	opts := options(args, "--alias", "--config")
	path := opts["--config"]
	if path == "" {
		path = getenv("GC_CONFIG")
	}
	if !domain.ValidID(opts["--alias"]) || path == "" {
		fmt.Fprintln(diagnostic, "configuration: invalid_model_inspect_arguments")
		return 2
	}
	c, err := config.Load(path)
	if err != nil {
		fmt.Fprintln(diagnostic, err)
		return 2
	}
	for _, alias := range c.Aliases {
		if alias.ID != opts["--alias"] {
			continue
		}
		type profile struct {
			Capabilities []string `json:"capabilities"`
			OutputCapMax int      `json:"output_cap_max"`
		}
		profiles := make([]profile, 0, len(alias.Targets))
		for _, target := range alias.Targets {
			for _, deployment := range c.Deployments {
				if deployment.ID == target.Deployment {
					profiles = append(profiles, profile{deployment.Capabilities, deployment.OutputCapMax})
					break
				}
			}
		}
		if json.NewEncoder(out).Encode(struct {
			Alias    string    `json:"alias"`
			Profiles []profile `json:"profiles"`
		}{alias.ID, profiles}) != nil {
			return 1
		}
		return 0
	}
	fmt.Fprintln(diagnostic, "configuration: alias_not_found")
	return 2
}

// healthcheck is the container probe for the default public listener.
func healthcheck(ctx context.Context) int {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:8080/healthz", nil)
	if err != nil {
		return 1
	}
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
