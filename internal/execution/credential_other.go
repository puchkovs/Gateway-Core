//go:build !linux

package execution

func readSecretFile(string) (string, error) { return "", credentialError() }
