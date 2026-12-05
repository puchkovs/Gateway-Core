package execution

import (
	"errors"
	"os"

	"github.com/puchkovs/gateway-core/internal/config"
)

const maxCredentialBytes = 4096

func credential(ref config.SecretRef, required bool) (string, error) {
	var value string
	switch {
	case ref.Env != "":
		value = os.Getenv(ref.Env)
	case ref.File != "":
		var err error
		value, err = readSecretFile(ref.File)
		if err != nil {
			return "", credentialError()
		}
	case !required:
		return "", nil
	}
	if len(value) == 0 || len(value) > maxCredentialBytes {
		return "", credentialError()
	}
	for _, b := range []byte(value) {
		if b <= ' ' || b >= 127 {
			return "", credentialError()
		}
	}
	return value, nil
}

func credentialError() error { return errors.New("execution: invalid credential") }

// ValidateCredentials checks configured provider secret references without
// opening network connections. Values are resolved again at dispatch.
func ValidateCredentials(c config.Config) error {
	for _, p := range c.Providers {
		var ref config.SecretRef
		if p.Credential != nil {
			ref = *p.Credential
		}
		if _, err := credential(ref, p.Adapter == "openai"); err != nil {
			return err
		}
	}
	return nil
}

// ResolvePepper uses the same protected file boundary as provider credentials.
func ResolvePepper(ref config.SecretRef) ([]byte, error) {
	value, err := credential(ref, true)
	if err != nil || len(value) < 32 {
		return nil, credentialError()
	}
	return []byte(value), nil
}
