package httpsignatureutils

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
)

var (
	ErrInvalidSignature      = errors.New("invalid signature")
	ErrMissingSignature      = errors.New("missing signature")
	ErrMissingSignatureInput = errors.New("missing signature input")
)

type ValidationOptions struct {
	Request   *http.Request
	Headers   http.Header
	PublicKey ed25519.PublicKey
	// KeyID limits verification to signatures that name this key.
	// Signatures for other keys are ignored. When KeyID is empty and the
	// request carries more than one signature, a signature that does not
	// verify with this public key is ignored.
	KeyID string
}

func NewValidationOptions(r *http.Request, headers http.Header, publicKey ed25519.PublicKey) *ValidationOptions {
	return &ValidationOptions{
		Request:   r,
		Headers:   headers,
		PublicKey: publicKey,
	}
}

func ValidateSignature(opts *ValidationOptions) error {
	sigInput := opts.Headers.Get("Signature-Input")
	if sigInput == "" {
		return ErrMissingSignatureInput
	}

	sig := opts.Headers.Get("Signature")
	if sig == "" {
		return ErrMissingSignature
	}

	members, err := parseSignatureInput(sigInput)
	if err != nil {
		return err
	}

	signatures, rawSignature := signatureValues(sig, members)
	if signatures == nil && rawSignature == "" {
		return ErrInvalidSignature
	}

	// A single signature, or a caller that named the key, must verify.
	// With several signatures and no key id, keep the signature this key made.
	mustVerify := opts.KeyID != "" || len(members) == 1

	checked := 0
	for _, member := range members {
		if opts.KeyID != "" && member.params["keyid"] != opts.KeyID {
			continue
		}
		if err := verifyMember(opts, member, signatures, rawSignature); err != nil {
			if mustVerify {
				return err
			}
			continue
		}
		checked++
	}

	if checked == 0 {
		return ErrInvalidSignature
	}
	return nil
}

func verifyMember(
	opts *ValidationOptions,
	member signatureInputMember,
	signatures map[string]string,
	rawSignature string,
) error {
	if len(member.components) == 0 || member.params["created"] == "0" {
		return ErrInvalidSignature
	}
	if alg := member.params["alg"]; alg != "" && alg != "ed25519" {
		return ErrInvalidSignature
	}

	encoded := rawSignature
	if signatures != nil {
		encoded = signatures[member.label]
	}
	if encoded == "" {
		return ErrInvalidSignature
	}

	baseString, err := createSignatureBase(opts.Request, member.components, member.serializedParams)
	if err != nil {
		return ErrInvalidSignature
	}

	sigBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return ErrInvalidSignature
	}
	if !ed25519.Verify(opts.PublicKey, []byte(baseString), sigBytes) {
		return ErrInvalidSignature
	}
	return nil
}

// signatureValues accepts an RFC 9421 Signature dictionary and, for callers
// that still pass the bare base64 value from CreateSignatureHeaders, a raw
// signature when the request carries exactly one signature input.
func signatureValues(header string, members []signatureInputMember) (map[string]string, string) {
	if strings.Contains(header, "=:") {
		signatures, err := parseSignatureHeader(header)
		if err != nil {
			return nil, ""
		}
		return signatures, ""
	}
	if len(members) == 1 {
		return nil, header
	}
	return nil, ""
}

func createSignatureBase(req *http.Request, components []string, signatureParams string) (string, error) {
	var parts []string
	for _, comp := range components {
		if comp != strings.ToLower(comp) {
			return "", ErrInvalidSignature
		}
		var value string
		switch comp {
		case "@method":
			value = req.Method
		case "@target-uri":
			urlStr := req.URL.String()
			if req.URL.Path == "" {
				urlStr += "/"
			}
			value = urlStr
		default:
			value = req.Header.Get(comp)
			if value == "" {
				return "", ErrMissingRequiredHeader
			}
		}
		parts = append(parts, `"`+comp+`": `+value)
	}
	parts = append(parts, `"@signature-params": `+signatureParams)
	return strings.Join(parts, "\n"), nil
}
