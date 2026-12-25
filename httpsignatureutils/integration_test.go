package httpsignatureutils

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
)

func TestCreateAndValidateSignature(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("failed to generate keypair: %v", err)
	}

	body := bytes.NewBufferString("test body")
	req, err := http.NewRequest("POST", "https://example.com/resource", body)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}

	contentHeaders := CreateContentHeaders(body.Bytes())
	req.Header.Set("Content-Digest", contentHeaders.ContentDigest)
	req.Header.Set("Content-Length", contentHeaders.ContentLength)
	req.Header.Set("Content-Type", contentHeaders.ContentType)

	sigHeaders, err := CreateSignatureHeaders(SignOptions{
		Request:    req,
		PrivateKey: privateKey,
		KeyID:      "test-key",
	})
	if err != nil {
		t.Fatalf("failed to sign request: %v", err)
	}
	req.Header.Set("Signature", "sig1=:"+sigHeaders.Signature+":")
	req.Header.Set("Signature-Input", sigHeaders.SignatureInput)

	err = ValidateSignature(
		NewValidationOptions(req, req.Header, publicKey),
	)
	if err != nil {
		t.Fatalf("signature validation failed: %v", err)
	}

	// CreateSignatureHeaders still returns the bare signature bytes.
	t.Run("RawSignature", func(t *testing.T) {
		req.Header.Set("Signature", sigHeaders.Signature)
		err = ValidateSignature(
			NewValidationOptions(req, req.Header, publicKey),
		)
		if err != nil {
			t.Fatalf("raw signature validation failed: %v", err)
		}
	})

	// negative test - bad signature should fail
	t.Run("InvalidSignature", func(t *testing.T) {
		badSig := []byte(sigHeaders.Signature)
		badSig[0] ^= 0xFF
		req.Header.Set("Signature", "sig1=:"+string(badSig)+":")

		err = ValidateSignature(
			NewValidationOptions(req, req.Header, publicKey),
		)
		if err == nil {
			t.Fatal("expected validation to fail with bad signature, but it passed")
		}
	})

	t.Run("AlgorithmMismatch", func(t *testing.T) {
		mismatchedInput := strings.Replace(sigHeaders.SignatureInput, `alg="ed25519"`, `alg="rsa-pss-sha512"`, 1)
		members, err := parseSignatureInput(mismatchedInput)
		if err != nil {
			t.Fatalf("failed to parse mismatched signature input: %v", err)
		}
		baseString, err := createSignatureBase(req, members[0].components, members[0].serializedParams)
		if err != nil {
			t.Fatalf("failed to build signature base: %v", err)
		}
		req.Header.Set("Signature-Input", mismatchedInput)
		req.Header.Set("Signature", "sig1=:"+base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, []byte(baseString)))+":")
		err = ValidateSignature(
			NewValidationOptions(req, req.Header, publicKey),
		)
		if err == nil {
			t.Fatal("expected validation to fail when alg does not match the key")
		}
	})

	t.Run("MultipleSignaturesVerifyTheMatchingKey", func(t *testing.T) {
		_, otherPrivate, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatalf("failed to generate second keypair: %v", err)
		}
		otherHeaders, err := CreateSignatureHeaders(SignOptions{
			Request:    req,
			PrivateKey: otherPrivate,
			KeyID:      "other-key",
		})
		if err != nil {
			t.Fatalf("failed to sign with second key: %v", err)
		}
		req.Header.Set("Signature-Input", sigHeaders.SignatureInput+", "+strings.Replace(otherHeaders.SignatureInput, "sig1=", "sig2=", 1))
		req.Header.Set("Signature", "sig1=:"+sigHeaders.Signature+":, sig2=:"+otherHeaders.Signature+":")

		if err = ValidateSignature(NewValidationOptions(req, req.Header, publicKey)); err != nil {
			t.Fatalf("expected the signature from the supplied key to verify: %v", err)
		}

		opts := NewValidationOptions(req, req.Header, publicKey)
		opts.KeyID = "test-key"
		if err = ValidateSignature(opts); err != nil {
			t.Fatalf("expected the matching signature to verify: %v", err)
		}

		opts.KeyID = "missing-key"
		if err = ValidateSignature(opts); err == nil {
			t.Fatal("expected validation to fail when no signature names the key id")
		}
	})
}
