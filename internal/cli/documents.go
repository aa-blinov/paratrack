package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/aa-blinov/paratrack/internal/documentformat"
)

// runDocumentsVerify checks an exchange package without a server or account.
// The hash is an integrity check, not an electronic signature.
func runDocumentsVerify(rt *Runtime, args []string) error {
	if len(args) == 0 || args[0] != "verify" {
		return &ExitError{Code: 2}
	}
	path := ""
	expected := ""
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "--sha256" && i+1 < len(args):
			i++
			expected = strings.ToLower(strings.TrimSpace(args[i]))
		case strings.HasPrefix(args[i], "--sha256="):
			expected = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(args[i], "--sha256=")))
		case path == "" && !strings.HasPrefix(args[i], "-"):
			path = args[i]
		default:
			return &ExitError{Code: 2}
		}
	}
	if path == "" {
		return &ExitError{Code: 2}
	}
	if err := documentformat.VerifyFile(path); err != nil {
		return err
	}
	if expected != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read exchange package: %w", err)
		}
		sum := sha256.Sum256(data)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), expected) {
			return fmt.Errorf("exchange package SHA-256 does not match")
		}
	}
	_, _ = fmt.Fprintf(rt.Out, "OK: %s\n", path)
	return nil
}
