// The release is deliberately fixed. Nothing in the download folder, environment
// or user profile can supply a replacement signer, trust root or setup payload.
package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

const (
	issuer        = "https://token.actions.githubusercontent.com"
	identity      = "https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/.github/workflows/sigstore.yml@refs/heads/main"
	revision      = "14a5b3b4c331cd5419faa62bb7c3e40cf86e7f6f"
	setupHash     = "7f4fe0181fc6cafe9f758b28be6fd843250f0cf74cefc35e147afc6284a32cf2"
	signatureHash = "6c4480368f6b0dff5ff26b7545de494461f4607ea88e47a1ec908048701cc1d0"
	rootHash      = "6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66"
)

//go:embed setup.exe
var setup []byte

//go:embed setup.sigstore.json
var signature []byte

//go:embed trusted_root.json
var trust []byte

func hash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func verifyRelease() error {
	if hash(trust) != rootHash || hash(signature) != signatureHash || hash(setup) != setupHash {
		return errors.New("the installer or its verification data has changed")
	}
	return checkSignature(setup, signature, trust, identity, revision)
}

// Require the recorded signing time, Fulcio certificate transparency and
// Rekor evidence. The short-lived signing certificate expires after signing.
func checkSignature(payload, sig, roots []byte, workflow, commit string) error {
	tr, err := root.NewTrustedRootFromJSON(roots)
	if err != nil {
		return fmt.Errorf("Sigstore trust root: %w", err)
	}
	var b bundle.Bundle
	if err := b.UnmarshalJSON(sig); err != nil {
		return fmt.Errorf("Sigstore bundle: %w", err)
	}
	v, err := verify.NewVerifier(tr, verify.WithTransparencyLog(1),
		verify.WithSignedTimestamps(1), verify.WithSignedCertificateTimestamps(1))
	if err != nil {
		return err
	}
	id, err := verify.NewShortCertificateIdentity(issuer, "", workflow, "")
	if err != nil {
		return err
	}
	id.Extensions.GithubWorkflowSHA = commit
	_, err = v.Verify(&b, verify.NewPolicy(verify.WithArtifact(bytes.NewReader(payload)), verify.WithCertificateIdentity(id)))
	return err
}
