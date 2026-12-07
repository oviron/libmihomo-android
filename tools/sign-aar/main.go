package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	sigVersion   = "v1"
	envEd25519   = "AAR_ED25519_KEY"
	envMLDSA65   = "AAR_MLDSA65_KEY"
	pubFileMode  = 0o644
	seedFileMode = 0o600
)

type hybridPub struct {
	ed25519 ed25519.PublicKey
	mldsa65 *mldsa.PublicKey
}

type hybridSig struct {
	ed25519 []byte
	mldsa65 []byte
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "sign-aar: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("sign-aar", flag.ContinueOnError)
	genDir := fs.String("gen-dir", "", "generate hybrid keypair and write seeds (0600) + oviron-signing-hybrid.pub to dir")
	signMode := fs.Bool("sign", false, "sign <file> using "+envEd25519+" and "+envMLDSA65+" env vars")
	verifyMode := fs.Bool("verify", false, "verify <file>.sig against <file>")
	pubPath := fs.String("pub", "oviron-signing-hybrid.pub", "path to hybrid public key file")

	if err := fs.Parse(args); err != nil {
		return err
	}

	modes := 0
	if *genDir != "" {
		modes++
	}
	if *signMode {
		modes++
	}
	if *verifyMode {
		modes++
	}
	if modes != 1 {
		return errors.New("specify exactly one of -gen-dir, -sign, or -verify")
	}

	if *genDir != "" {
		if fs.NArg() != 0 {
			return errors.New("-gen-dir takes no positional arguments")
		}
		return generateToDir(*genDir)
	}

	if fs.NArg() != 1 {
		return errors.New("expected exactly one <file> argument")
	}
	targetPath := fs.Arg(0)

	if *signMode {
		edSeed := strings.TrimSpace(os.Getenv(envEd25519))
		mlSeed := strings.TrimSpace(os.Getenv(envMLDSA65))
		return signFile(*pubPath, targetPath, edSeed, mlSeed)
	}

	return verifyFile(*pubPath, targetPath)
}

func generateToDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}

	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate Ed25519 key: %w", err)
	}

	mlPriv, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return fmt.Errorf("generate ML-DSA-65 key: %w", err)
	}

	edSeedB64 := base64.StdEncoding.EncodeToString(edPriv.Seed())
	mlSeedB64 := base64.StdEncoding.EncodeToString(mlPriv.Bytes())

	if err := writeNewFile(filepath.Join(dir, "ed25519.seed"), []byte(edSeedB64+"\n"), seedFileMode); err != nil {
		return fmt.Errorf("write ed25519.seed: %w", err)
	}
	if err := writeNewFile(filepath.Join(dir, "mldsa65.seed"), []byte(mlSeedB64+"\n"), seedFileMode); err != nil {
		return fmt.Errorf("write mldsa65.seed: %w", err)
	}

	pubContent := formatPub(edPub, mlPriv.PublicKey().Bytes())
	pubOut := filepath.Join(dir, "oviron-signing-hybrid.pub")
	if err := writeNewFile(pubOut, []byte(pubContent), pubFileMode); err != nil {
		return fmt.Errorf("write public key: %w", err)
	}

	fmt.Printf("Generated hybrid keypair in %s (public key: %s)\n", dir, pubOut)
	return nil
}

func writeNewFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func formatPub(edPub ed25519.PublicKey, mlPubBytes []byte) string {
	return fmt.Sprintf("ed25519:%s\nmldsa65:%s\n",
		base64.StdEncoding.EncodeToString(edPub),
		base64.StdEncoding.EncodeToString(mlPubBytes),
	)
}

func parsePub(path string) (*hybridPub, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read public key %s: %w", path, err)
	}

	var edBytes, mlBytes []byte
	for i, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("invalid public key line %d", i+1)
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(v))
		if err != nil {
			return nil, fmt.Errorf("decode %s public key: %w", k, err)
		}
		switch k {
		case "ed25519":
			if edBytes != nil {
				return nil, errors.New("duplicate ed25519 public key")
			}
			if len(decoded) != ed25519.PublicKeySize {
				return nil, fmt.Errorf("invalid ed25519 public key length: %d", len(decoded))
			}
			edBytes = decoded
		case "mldsa65":
			if mlBytes != nil {
				return nil, errors.New("duplicate mldsa65 public key")
			}
			mlBytes = decoded
		default:
			return nil, fmt.Errorf("unknown public key algorithm %q", k)
		}
	}

	if edBytes == nil || mlBytes == nil {
		return nil, errors.New("public key file must contain both ed25519 and mldsa65 entries")
	}

	mlPub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), mlBytes)
	if err != nil {
		return nil, fmt.Errorf("parse mldsa65 public key: %w", err)
	}

	return &hybridPub{
		ed25519: ed25519.PublicKey(edBytes),
		mldsa65: mlPub,
	}, nil
}

func signFile(pubPath, targetPath, edSeedB64, mlSeedB64 string) error {
	if edSeedB64 == "" {
		return fmt.Errorf("%s is empty", envEd25519)
	}
	if mlSeedB64 == "" {
		return fmt.Errorf("%s is empty", envMLDSA65)
	}

	edSeed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(edSeedB64))
	if err != nil {
		return fmt.Errorf("decode %s: %w", envEd25519, err)
	}
	if len(edSeed) != ed25519.SeedSize {
		return fmt.Errorf("%s must decode to %d bytes, got %d", envEd25519, ed25519.SeedSize, len(edSeed))
	}

	mlSeed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(mlSeedB64))
	if err != nil {
		return fmt.Errorf("decode %s: %w", envMLDSA65, err)
	}
	if len(mlSeed) != mldsa.PrivateKeySize {
		return fmt.Errorf("%s must decode to %d bytes, got %d", envMLDSA65, mldsa.PrivateKeySize, len(mlSeed))
	}

	edPriv := ed25519.NewKeyFromSeed(edSeed)
	mlPriv, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), mlSeed)
	if err != nil {
		return fmt.Errorf("construct mldsa65 private key: %w", err)
	}

	pub, err := parsePub(pubPath)
	if err != nil {
		return err
	}

	if !bytes.Equal(edPriv.Public().(ed25519.PublicKey), pub.ed25519) {
		return errors.New("Ed25519 private key does not match public key")
	}
	if !bytes.Equal(mlPriv.PublicKey().Bytes(), pub.mldsa65.Bytes()) {
		return errors.New("ML-DSA-65 private key does not match public key")
	}

	data, err := os.ReadFile(targetPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", targetPath, err)
	}

	edSig := ed25519.Sign(edPriv, data)
	mlSig, err := mlPriv.Sign(rand.Reader, data, nil)
	if err != nil {
		return fmt.Errorf("mldsa65 sign: %w", err)
	}

	sigContent := fmt.Sprintf("%s\ned25519:%s\nmldsa65:%s\n",
		sigVersion,
		base64.StdEncoding.EncodeToString(edSig),
		base64.StdEncoding.EncodeToString(mlSig),
	)

	sigPath := targetPath + ".sig"
	if err := os.WriteFile(sigPath, []byte(sigContent), pubFileMode); err != nil {
		return fmt.Errorf("write %s: %w", sigPath, err)
	}
	return nil
}

func parseSig(path string) (*hybridSig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read signature %s: %w", path, err)
	}

	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 3 {
		return nil, errors.New("signature file has too few lines")
	}
	if strings.TrimSpace(lines[0]) != sigVersion {
		return nil, fmt.Errorf("unsupported signature version %q", strings.TrimSpace(lines[0]))
	}

	var edSig, mlSig []byte
	for i, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("invalid signature line %d", i+2)
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(v))
		if err != nil {
			return nil, fmt.Errorf("decode %s signature: %w", k, err)
		}
		switch k {
		case "ed25519":
			if edSig != nil {
				return nil, errors.New("duplicate ed25519 signature")
			}
			edSig = decoded
		case "mldsa65":
			if mlSig != nil {
				return nil, errors.New("duplicate mldsa65 signature")
			}
			mlSig = decoded
		default:
			return nil, fmt.Errorf("unknown signature algorithm %q", k)
		}
	}

	if edSig == nil || mlSig == nil {
		return nil, errors.New("signature file must contain both ed25519 and mldsa65 entries")
	}

	return &hybridSig{
		ed25519: edSig,
		mldsa65: mlSig,
	}, nil
}

func verifyFile(pubPath, targetPath string) error {
	pub, err := parsePub(pubPath)
	if err != nil {
		return err
	}

	data, err := os.ReadFile(targetPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", targetPath, err)
	}

	sig, err := parseSig(targetPath + ".sig")
	if err != nil {
		return err
	}

	if !ed25519.Verify(pub.ed25519, data, sig.ed25519) {
		return errors.New("Ed25519 signature verification failed")
	}
	if err := mldsa.Verify(pub.mldsa65, data, sig.mldsa65, nil); err != nil {
		return fmt.Errorf("ML-DSA-65 signature verification failed: %w", err)
	}

	return nil
}
