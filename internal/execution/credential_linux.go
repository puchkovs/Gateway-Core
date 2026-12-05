package execution

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func readSecretFile(path string) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return "", credentialError()
	}
	const flags = syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NOFOLLOW
	dir, err := syscall.Open("/", flags|syscall.O_DIRECTORY, 0)
	if err != nil {
		return "", err
	}
	parts := strings.Split(path[1:], "/")
	for _, part := range parts[:len(parts)-1] {
		next, err := syscall.Openat(dir, part, flags|syscall.O_DIRECTORY, 0)
		_ = syscall.Close(dir)
		if err != nil {
			return "", err
		}
		dir = next
	}
	fd, err := syscall.Openat(dir, parts[len(parts)-1], flags|syscall.O_NONBLOCK, 0)
	_ = syscall.Close(dir)
	if err != nil {
		return "", err
	}
	f := os.NewFile(uintptr(fd), "gatewaycore credential")
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Mode() != 0600 || info.Size() > maxCredentialBytes+2 {
		return "", credentialError()
	}
	buf, err := io.ReadAll(io.LimitReader(f, maxCredentialBytes+3))
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(buf), "\n"), "\r"), nil
}
