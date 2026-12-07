package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestKeys(t *testing.T) (dir, pubPath, edSeed, mlSeed string) {
	t.Helper()
	dir = t.TempDir()
	keyDir := filepath.Join(dir, "keys")
	if err := generateToDir(keyDir); err != nil {
		t.Fatalf("generateToDir: %v", err)
	}
	edRaw, err := os.ReadFile(filepath.Join(keyDir, "ed25519.seed"))
	if err != nil {
		t.Fatalf("read ed25519.seed: %v", err)
	}
	mlRaw, err := os.ReadFile(filepath.Join(keyDir, "mldsa65.seed"))
	if err != nil {
		t.Fatalf("read mldsa65.seed: %v", err)
	}
	return dir, filepath.Join(keyDir, "oviron-signing-hybrid.pub"), strings.TrimSpace(string(edRaw)), strings.TrimSpace(string(mlRaw))
}

func TestSignVerifyRoundtrip(t *testing.T) {
	dir, pubPath, edSeed, mlSeed := setupTestKeys(t)
	artifact := filepath.Join(dir, "test.aar")
	if err := os.WriteFile(artifact, []byte("hello hybrid world"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}

	if err := signFile(pubPath, artifact, edSeed, mlSeed); err != nil {
		t.Fatalf("signFile: %v", err)
	}
	if err := verifyFile(pubPath, artifact); err != nil {
		t.Fatalf("verifyFile: %v", err)
	}
}

func TestTamperedFileRejected(t *testing.T) {
	dir, pubPath, edSeed, mlSeed := setupTestKeys(t)
	artifact := filepath.Join(dir, "test.aar")
	if err := os.WriteFile(artifact, []byte("original payload"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if err := signFile(pubPath, artifact, edSeed, mlSeed); err != nil {
		t.Fatalf("signFile: %v", err)
	}

	if err := os.WriteFile(artifact, []byte("tampered payload"), 0o644); err != nil {
		t.Fatalf("overwrite artifact: %v", err)
	}
	if err := verifyFile(pubPath, artifact); err == nil {
		t.Fatal("expected verifyFile to fail for tampered payload")
	}
}

func flipFirstByteB64(t *testing.T, b64 string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	raw[0] ^= 0xff
	return base64.StdEncoding.EncodeToString(raw)
}

func TestTamperedEd25519SigRejected(t *testing.T) {
	dir, pubPath, edSeed, mlSeed := setupTestKeys(t)
	artifact := filepath.Join(dir, "test.aar")
	if err := os.WriteFile(artifact, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if err := signFile(pubPath, artifact, edSeed, mlSeed); err != nil {
		t.Fatalf("signFile: %v", err)
	}

	sigPath := artifact + ".sig"
	raw, err := os.ReadFile(sigPath)
	if err != nil {
		t.Fatalf("read sig: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	lines[1] = "ed25519:" + flipFirstByteB64(t, strings.TrimPrefix(lines[1], "ed25519:"))
	if err := os.WriteFile(sigPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write tampered sig: %v", err)
	}

	if err := verifyFile(pubPath, artifact); err == nil {
		t.Fatal("expected verifyFile to fail when Ed25519 signature is tampered")
	}
}

func TestTamperedMLDSA65SigRejected(t *testing.T) {
	dir, pubPath, edSeed, mlSeed := setupTestKeys(t)
	artifact := filepath.Join(dir, "test.aar")
	if err := os.WriteFile(artifact, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if err := signFile(pubPath, artifact, edSeed, mlSeed); err != nil {
		t.Fatalf("signFile: %v", err)
	}

	sigPath := artifact + ".sig"
	raw, err := os.ReadFile(sigPath)
	if err != nil {
		t.Fatalf("read sig: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	lines[2] = "mldsa65:" + flipFirstByteB64(t, strings.TrimPrefix(lines[2], "mldsa65:"))
	if err := os.WriteFile(sigPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write tampered sig: %v", err)
	}

	if err := verifyFile(pubPath, artifact); err == nil {
		t.Fatal("expected verifyFile to fail when ML-DSA-65 signature is tampered")
	}
}

func TestWrongKeyRejected(t *testing.T) {
	dir1, pubPath1, edSeed1, mlSeed1 := setupTestKeys(t)
	_, pubPath2, _, _ := setupTestKeys(t)

	artifact := filepath.Join(dir1, "test.aar")
	if err := os.WriteFile(artifact, []byte("payload"), 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}

	// Signing with mismatched pub key must fail.
	if err := signFile(pubPath2, artifact, edSeed1, mlSeed1); err == nil {
		t.Fatal("expected signFile to reject mismatched public key")
	}

	// Signing with matching key then verifying against another public key must fail.
	if err := signFile(pubPath1, artifact, edSeed1, mlSeed1); err != nil {
		t.Fatalf("signFile: %v", err)
	}
	if err := verifyFile(pubPath2, artifact); err == nil {
		t.Fatal("expected verifyFile to fail with wrong public key")
	}
}

func TestGenerateRefusesOverwrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "keys")
	if err := generateToDir(dir); err != nil {
		t.Fatalf("first generateToDir: %v", err)
	}
	if err := generateToDir(dir); err == nil {
		t.Fatal("expected second generateToDir to refuse overwriting existing keys")
	}
}
