package handler

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"os"
	"path/filepath"

	"nilswitt.dev/tmd-kit/serverkey"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// generatedKeyBits matches store.minRSAKeyBits.
const generatedKeyBits = 2048

type keyPairResponse struct {
	PrivateKeyPEM string `json:"privateKeyPem"`
	PublicKeyPEM  string `json:"publicKeyPem"`
}

// GenerateKeyPairHandler serves POST /keys/generate (admin-only): a fresh RSA
// key pair, PEM-encoded and never stored, so registering an API key needs no
// external tooling.
func GenerateKeyPairHandler(_ *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		key, err := rsa.GenerateKey(rand.Reader, generatedKeyBits)
		if err != nil {
			http.Error(w, "failed to generate key pair", http.StatusInternalServerError)
			return
		}

		privDER, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			http.Error(w, "failed to encode private key", http.StatusInternalServerError)
			return
		}

		pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if err != nil {
			http.Error(w, "failed to encode public key", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, keyPairResponse{
			PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})),
			PublicKeyPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})),
		})
	}
}

type serverPublicKeyResponse struct {
	PublicKeyPEM string `json:"publicKeyPem"`
}

// ServerPublicKeyHandler serves GET /server/public-key (admin-only). An admin
// registers it on another instance as an API key with this server's UUID as id,
// since that is the `kid` this server signs with for every remote.
func ServerPublicKeyHandler(_ *postgres.Store, keysDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		pemBytes, err := os.ReadFile(filepath.Join(keysDir, serverkey.PublicKeyFileName)) //nolint:gosec // G304: keysDir is a server-operator-supplied startup flag, not request input
		if err != nil {
			http.Error(w, "failed to read server public key", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, serverPublicKeyResponse{PublicKeyPEM: string(pemBytes)})
	}
}
