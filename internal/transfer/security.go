package transfer

import (
	"net-copy/internal/config"
	"net-copy/internal/protocol"
	"net-copy/internal/security"
)

func signManifest(store *config.Store, manifest protocol.Manifest) (string, error) {
	privateKey, err := store.PrivateKey()
	if err != nil {
		return "", err
	}
	return security.SignManifest(privateKey, manifest)
}
