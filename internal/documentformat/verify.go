package documentformat

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// Verify checks the fixed package layout, entry order and timestamps, the
// manifest hash in the ZIP comment, and the size and SHA-256 of every payload
// entry. It does not claim sender authenticity: an attacker who rewrites both
// the entries and the manifest can recompute these hashes.
func Verify(data []byte) error {
	if len(data) == 0 || len(data) > maxPackageLen {
		return fmt.Errorf("%w: package size must be between 1 and %d bytes", ErrInvalidArchive, maxPackageLen)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidArchive, err)
	}
	if len(reader.File) == 0 {
		return fmt.Errorf("%w: package has no entries", ErrInvalidArchive)
	}
	if len(reader.File) > maxZipEntries {
		return fmt.Errorf("%w: too many entries", ErrInvalidArchive)
	}
	comment := reader.Comment
	if !strings.HasPrefix(comment, manifestCommentPrefix) {
		return fmt.Errorf("%w: manifest hash is missing from the ZIP comment", ErrInvalidArchive)
	}
	manifestHash := strings.TrimPrefix(comment, manifestCommentPrefix)
	if len(manifestHash) != sha256.Size*2 {
		return fmt.Errorf("%w: malformed manifest hash", ErrInvalidArchive)
	}
	if _, err := hex.DecodeString(manifestHash); err != nil {
		return fmt.Errorf("%w: malformed manifest hash", ErrInvalidArchive)
	}

	manifestFile := reader.File[0]
	if manifestFile.UncompressedSize64 > maxManifestLen {
		return fmt.Errorf("%w: manifest.json is too large", ErrInvalidArchive)
	}
	manifestData, err := readZIPEntry(manifestFile)
	if err != nil {
		return err
	}
	if manifestFile.Name != manifestName {
		return fmt.Errorf("%w: manifest.json must be the first entry", ErrInvalidArchive)
	}
	if sha256Hex(manifestData) != manifestHash {
		return fmt.Errorf("%w: manifest.json", ErrHashMismatch)
	}
	if len(manifestData) > maxManifestLen {
		return fmt.Errorf("%w: manifest.json is too large", ErrInvalidArchive)
	}
	var decoded manifest
	decoder := json.NewDecoder(bytes.NewReader(manifestData))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return fmt.Errorf("%w: decode manifest.json: %v", ErrInvalidArchive, err)
	}
	if err := ensureJSONEnd(decoder); err != nil {
		return fmt.Errorf("%w: decode manifest.json: %v", ErrInvalidArchive, err)
	}
	if decoded.Format != formatName || decoded.Version != formatVersion {
		return fmt.Errorf("%w: unsupported manifest format or version", ErrInvalidArchive)
	}
	if err := validateProfile(decoded.Profile); err != nil {
		return fmt.Errorf("%w: manifest profile: %v", ErrInvalidArchive, err)
	}
	if decoded.Signature.Status != "unsigned" || decoded.Signature.Signed {
		return fmt.Errorf("%w: this package format only accepts unsigned manifests", ErrInvalidArchive)
	}

	expectedNames := packageEntryNames(decoded.Profile)
	if len(reader.File) != len(expectedNames) || len(decoded.Entries) != len(expectedNames)-1 {
		return fmt.Errorf("%w: entry count does not match the profile", ErrInvalidArchive)
	}
	for i, file := range reader.File {
		if file.Name != expectedNames[i] {
			return fmt.Errorf("%w: entry %d is %q, want %q", ErrInvalidArchive, i, file.Name, expectedNames[i])
		}
		if file.FileInfo().IsDir() || strings.Contains(file.Name, `\`) || strings.Contains(file.Name, "..") {
			return fmt.Errorf("%w: unsafe entry %q", ErrInvalidArchive, file.Name)
		}
		if !file.Modified.Equal(fixedZipTime) {
			return fmt.Errorf("%w: entry %q has a non-fixed timestamp", ErrInvalidArchive, file.Name)
		}
		if file.Flags&1 != 0 {
			return fmt.Errorf("%w: encrypted entry %q is not supported", ErrInvalidArchive, file.Name)
		}
		if file.Method != zip.Store && file.Method != zip.Deflate {
			return fmt.Errorf("%w: unsupported compression for %q", ErrInvalidArchive, file.Name)
		}
	}
	for i, entry := range decoded.Entries {
		if entry.Path != expectedNames[i+1] {
			return fmt.Errorf("%w: manifest entry %d is %q, want %q", ErrInvalidArchive, i, entry.Path, expectedNames[i+1])
		}
		file := reader.File[i+1]
		data, err := readZIPEntry(file)
		if err != nil {
			return err
		}
		if int64(len(data)) != entry.Size {
			return fmt.Errorf("%w: %s size is %d, want %d", ErrHashMismatch, entry.Path, len(data), entry.Size)
		}
		if sha256Hex(data) != entry.SHA256 {
			return fmt.Errorf("%w: %s", ErrHashMismatch, entry.Path)
		}
	}
	return nil
}

// VerifyFile reads a package with a bounded reader and applies Verify.
func VerifyFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open exchange package: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxPackageLen+1))
	if err != nil {
		return fmt.Errorf("read exchange package: %w", err)
	}
	if len(data) > maxPackageLen {
		return fmt.Errorf("%w: package exceeds %d bytes", ErrInvalidArchive, maxPackageLen)
	}
	return Verify(data)
}

func readZIPEntry(file *zip.File) ([]byte, error) {
	if file.UncompressedSize64 > maxEntryLen {
		return nil, fmt.Errorf("%w: entry %q exceeds %d bytes", ErrInvalidArchive, file.Name, maxEntryLen)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: open entry %q: %v", ErrInvalidArchive, file.Name, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, maxEntryLen+1))
	closeErr := reader.Close()
	if readErr != nil {
		return nil, fmt.Errorf("%w: read entry %q: %v", ErrInvalidArchive, file.Name, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("%w: close entry %q: %v", ErrInvalidArchive, file.Name, closeErr)
	}
	if len(data) > maxEntryLen {
		return nil, fmt.Errorf("%w: entry %q exceeds %d bytes", ErrInvalidArchive, file.Name, maxEntryLen)
	}
	return data, nil
}

func ensureJSONEnd(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON value")
		}
		return err
	}
	return nil
}
