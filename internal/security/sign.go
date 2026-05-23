package security

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"

	"net-copy/internal/protocol"
)

var ErrMissingPublicKey = errors.New("paired device is missing public key; pair the device again")

func SignManifest(privateKey ed25519.PrivateKey, manifest protocol.Manifest) (string, error) {
	digest, err := ManifestDigest(manifest)
	if err != nil {
		return "", err
	}
	return encode(ed25519.Sign(privateKey, digest)), nil
}

func VerifyManifest(publicKey ed25519.PublicKey, manifest protocol.Manifest, signature string) error {
	raw, err := decode(signature)
	if err != nil {
		return err
	}
	if len(raw) != ed25519.SignatureSize {
		return fmt.Errorf("invalid signature size %d", len(raw))
	}
	digest, err := ManifestDigest(manifest)
	if err != nil {
		return err
	}
	if !ed25519.Verify(publicKey, digest, raw) {
		return fmt.Errorf("invalid signature")
	}
	return nil
}

func ManifestDigest(manifest protocol.Manifest) ([]byte, error) {
	data, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return sum[:], nil
}

func DecodePublicKey(raw string) (ed25519.PublicKey, error) {
	data, err := decode(raw)
	if err != nil {
		return nil, err
	}
	if len(data) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid public key size %d", len(data))
	}
	return ed25519.PublicKey(data), nil
}

func Fingerprint(rawPublicKey string) (string, error) {
	pub, err := DecodePublicKey(rawPublicKey)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(pub)
	return fmt.Sprintf("%x", sum[:]), nil
}

func EqualPublicKey(rawPublicKey string, key any) (bool, error) {
	expected, err := DecodePublicKey(rawPublicKey)
	if err != nil {
		return false, err
	}
	actual, ok := key.(ed25519.PublicKey)
	if !ok {
		return false, fmt.Errorf("server certificate does not use ed25519")
	}
	return bytes.Equal(expected, actual), nil
}

func encode(data []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(data)
}

func decode(data string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(data)
}
