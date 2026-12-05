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
