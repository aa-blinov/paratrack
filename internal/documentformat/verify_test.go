package documentformat

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func rewritePackage(t *testing.T, original []byte, names []string, replacements map[string][]byte, comment string, modified time.Time) []byte {
	t.Helper()
	_, contents, _ := zipEntries(t, original)
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range names {
		data, exists := replacements[name]
		if !exists {
			data = contents[name]
		}
		header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified, CreatorVersion: 3<<8 | 20}
		header.SetMode(0644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.SetComment(comment); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestVerifyDetectsPayloadTampering(t *testing.T) {
	original := mustBuild(t, testDocument(), testOptions(ProfileAll))
	reader, _, names := zipEntries(t, original)
	for _, name := range []string{validationName, readmeName, invoicePDFName, actPDFName, sessionsCSVName, oneCXMLName, edoXMLName} {
		t.Run(name, func(t *testing.T) {
			tampered := rewritePackage(t, original, names, map[string][]byte{name: []byte("tampered")}, reader.Comment, fixedZipTime)
			if err := Verify(tampered); !errors.Is(err, ErrHashMismatch) {
				t.Fatalf("Verify() error = %v, want ErrHashMismatch", err)
			}
		})
	}
}

func TestVerifyDetectsSameSizeHashTampering(t *testing.T) {
	original := mustBuild(t, testDocument(), testOptions(ProfileEDO))
	reader, contents, names := zipEntries(t, original)
	mutated := append([]byte(nil), contents[sessionsCSVName]...)
	mutated[len(mutated)-2] ^= 1
	if len(mutated) != len(contents[sessionsCSVName]) {
		t.Fatal("test mutation changed the entry size")
	}
	tampered := rewritePackage(t, original, names, map[string][]byte{sessionsCSVName: mutated}, reader.Comment, fixedZipTime)
	if err := Verify(tampered); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("Verify() error = %v, want ErrHashMismatch", err)
	}
}

func TestVerifyDetectsManifestTampering(t *testing.T) {
	original := mustBuild(t, testDocument(), testOptions(ProfileEDO))
	reader, contents, names := zipEntries(t, original)
	manifestData := append([]byte(nil), contents[manifestName]...)
	manifestData = bytes.Replace(manifestData, []byte("INV-2026-018"), []byte("INV-2026-999"), 1)
	tampered := rewritePackage(t, original, names, map[string][]byte{manifestName: manifestData}, reader.Comment, fixedZipTime)
	if err := Verify(tampered); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("Verify() error = %v, want ErrHashMismatch", err)
	}
}

func TestVerifyRejectsLayoutAndMetadataTampering(t *testing.T) {
	original := mustBuild(t, testDocument(), testOptions(ProfileEDO))
	reader, _, names := zipEntries(t, original)

	reversed := append([]string(nil), names...)
	for left, right := 0, len(reversed)-1; left < right; left, right = left+1, right-1 {
		reversed[left], reversed[right] = reversed[right], reversed[left]
	}
	duplicated := append(append([]string(nil), names...), names[0])
	traversal := append([]string(nil), names...)
	traversal[1] = "../validation.json"
	for _, test := range []struct {
		name     string
		names    []string
		comment  string
		modified time.Time
		wantErr  error
	}{
		{"reordered", reversed, reader.Comment, fixedZipTime, ErrInvalidArchive},
		{"duplicated", duplicated, reader.Comment, fixedZipTime, ErrInvalidArchive},
		{"path traversal", traversal, reader.Comment, fixedZipTime, ErrInvalidArchive},
		{"missing comment", names, "", fixedZipTime, ErrInvalidArchive},
		{"wrong comment", names, manifestCommentPrefix + strings.Repeat("0", 64), fixedZipTime, ErrHashMismatch},
		{"changed timestamp", names, reader.Comment, fixedZipTime.Add(time.Hour), ErrInvalidArchive},
	} {
		t.Run(test.name, func(t *testing.T) {
			tampered := rewritePackage(t, original, test.names, nil, test.comment, test.modified)
			if err := Verify(tampered); !errors.Is(err, test.wantErr) {
				t.Fatalf("Verify() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestVerifyRejectsMalformedInput(t *testing.T) {
	var emptyZIP bytes.Buffer
	writer := zip.NewWriter(&emptyZIP)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{nil, []byte("not a zip"), make([]byte, 128), emptyZIP.Bytes()} {
		if err := Verify(data); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("Verify(%d bytes) error = %v, want ErrInvalidArchive", len(data), err)
		}
	}
}

func TestVerifyFileDetectsTampering(t *testing.T) {
	original := mustBuild(t, testDocument(), testOptions(ProfileEDO))
	reader, _, names := zipEntries(t, original)
	tampered := rewritePackage(t, original, names, map[string][]byte{sessionsCSVName: []byte("tampered")}, reader.Comment, fixedZipTime)
	path := filepath.Join(t.TempDir(), "tampered.zip")
	if err := os.WriteFile(path, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(path); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("VerifyFile() error = %v, want ErrHashMismatch", err)
	}
}
