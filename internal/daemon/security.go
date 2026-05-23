package daemon

import (
	"net-copy/internal/config"
	"net-copy/internal/protocol"
	"net-copy/internal/security"
)

func verifyPrepare(device config.Device, req protocol.PrepareRequest) error {
	if device.PublicKey == "" {
		return security.ErrMissingPublicKey
	}
	publicKey, err := security.DecodePublicKey(device.PublicKey)
	if err != nil {
		return err
	}
	return security.VerifyManifest(publicKey, req.Manifest, req.Signature)
}
