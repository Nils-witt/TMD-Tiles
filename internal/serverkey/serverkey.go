// Package serverkey gives this instance a persistent RSA key pair, stored in
// the keys directory.
package serverkey

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// keyBits is larger than webserver's generatedKeyBits since this key pair
// persists for the server's lifetime.
const keyBits = 4096

// The key pair's file names within the keys directory.
const (
	PrivateKeyFileName = "server.key"
	PublicKeyFileName  = "server.pub"
)

// EnsureLoadPrivateKey creates the key pair in keysDir if needed and returns
// its private key.
func EnsureLoadPrivateKey(keysDir string) (*rsa.PrivateKey, error) {
	if err := EnsureKeyPair(keysDir); err != nil {
		return nil, fmt.Errorf("ensure server key pair: %w", err)
	}

	serverPrivateKey, err := LoadPrivateKey(keysDir)
	if err != nil {
		return nil, fmt.Errorf("load server key pair: %w", err)
	}

	return serverPrivateKey, nil
}

// EnsureKeyPair generates a 4096-bit server.key/server.pub pair (PEM, PKCS8 and
// PKIX) in dir unless server.key exists.
func EnsureKeyPair(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create keys dir: %w", err)
	}

	privatePath := filepath.Join(dir, PrivateKeyFileName)

	if _, err := os.Stat(privatePath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat %s: %w", privatePath, err)
	}

	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return fmt.Errorf("generate server key pair: %w", err)
	}

	privDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return fmt.Errorf("encode server private key: %w", err)
	}

	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return fmt.Errorf("encode server public key: %w", err)
	}

	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	if err := os.WriteFile(privatePath, privatePEM, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", privatePath, err)
	}

	publicPath := filepath.Join(dir, PublicKeyFileName)

	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	if err := os.WriteFile(publicPath, publicPEM, 0o644); err != nil { //nolint:gosec // G306: a public key is meant to be readable, not a secret
		return fmt.Errorf("write %s: %w", publicPath, err)
	}

	return nil
}

// LoadPrivateKey returns the key that signs every outbound sync request: one
// identity for all remotes, matching the public half ServerPublicKeyHandler
// serves. EnsureKeyPair must have run first.
func LoadPrivateKey(dir string) (*rsa.PrivateKey, error) {
	privatePath := filepath.Join(dir, PrivateKeyFileName)

	pemBytes, err := os.ReadFile(privatePath) //nolint:gosec // G304: dir is a server-operator-supplied startup flag, not request input
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", privatePath, err)
	}

	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("%s: not a valid PEM file", privatePath)
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", privatePath, err)
	}

	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New(privatePath + ": not an RSA private key")
	}

	return rsaKey, nil
}
