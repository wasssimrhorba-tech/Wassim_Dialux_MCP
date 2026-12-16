package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// Exercise the cryptographic policy independently of the exact-byte checks.
func TestSignaturePolicy(t *testing.T) {
	if err := verifyRelease(); err != nil {
		t.Fatal(err)
	}
	corrupt := bytes.Clone(setup)
	corrupt[len(corrupt)-1] ^= 1
	var decoded map[string]any
	if err := json.Unmarshal(signature, &decoded); err != nil {
		t.Fatal(err)
	}
	material := decoded["verificationMaterial"].(map[string]any)
	without := func(field string) []byte {
		t.Helper()
		value, ok := material[field]
		if !ok {
			t.Fatalf("missing %s", field)
		}
		delete(material, field)
		data, err := json.Marshal(decoded)
		material[field] = value
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	raw, err := base64.StdEncoding.DecodeString(decoded["messageSignature"].(map[string]any)["signature"].(string))
	if err != nil {
		t.Fatal(err)
	}
	flipped := bytes.Clone(raw)
	flipped[len(flipped)-1] ^= 1
	bad := bytes.Replace(signature, []byte(base64.StdEncoding.EncodeToString(raw)), []byte(base64.StdEncoding.EncodeToString(flipped)), 1)
	for _, tc := range []struct {
		name             string
		payload, sig     []byte
		workflow, commit string
	}{
		{"payload", corrupt, signature, identity, revision},
		{"signature", setup, bad, identity, revision},
		{"timestamp", setup, without("timestampVerificationData"), identity, revision},
		{"log", setup, without("tlogEntries"), identity, revision},
		{"workflow", setup, signature, identity + "-other", revision},
		{"commit", setup, signature, identity, strings.Repeat("a", 40)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkSignature(tc.payload, tc.sig, trust, tc.workflow, tc.commit); err == nil {
				t.Fatal("accepted an invalid signature or policy")
			}
		})
	}
}
