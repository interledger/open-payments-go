package openpayments

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	was "github.com/interledger/open-payments-go/generated/walletaddressserver"
)

type WalletAddressService struct {
	DoUnsigned RequestDoer
}

type WalletAddressGetParams struct {
	URL string // The full URL of the wallet address resource.
}
type WalletAddressGetKeysParams struct {
	URL string // The full URL of the wallet address resource.
}

func (wa *WalletAddressService) Get(ctx context.Context, params WalletAddressGetParams) (was.WalletAddress, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, params.URL, nil)
	if err != nil {
		return was.WalletAddress{}, err
	}

	resp, err := wa.DoUnsigned(req)
	if err != nil {
		return was.WalletAddress{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return was.WalletAddress{}, newClientErrorFromResponse(req, resp)
	}

	var walletAddressResponse was.WalletAddress
	err = json.NewDecoder(resp.Body).Decode(&walletAddressResponse)
	if err != nil {
		return was.WalletAddress{}, fmt.Errorf("failed to decode response body: %w", err)
	}

	return walletAddressResponse, nil
}

func (wa *WalletAddressService) GetKeys(ctx context.Context, params WalletAddressGetKeysParams) (was.JsonWebKeySet, error) {
	url := params.URL + "/jwks.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return was.JsonWebKeySet{}, err
	}

	resp, err := wa.DoUnsigned(req)
	if err != nil {
		return was.JsonWebKeySet{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return was.JsonWebKeySet{}, newClientErrorFromResponse(req, resp)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return was.JsonWebKeySet{}, fmt.Errorf("failed to read response body: %w", err)
	}

	keyResponse, err := decodeWalletKeys(body)
	if err != nil {
		return was.JsonWebKeySet{}, fmt.Errorf("failed to decode response body: %w", err)
	}

	return keyResponse, nil
}

// decodeWalletKeys keeps keys this client can use and skips other key types.
// A malformed Ed25519 key is still returned so callers can reject it.
func decodeWalletKeys(body []byte) (was.JsonWebKeySet, error) {
	var document struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		return was.JsonWebKeySet{}, err
	}

	keys := make([]was.JsonWebKey, 0, len(document.Keys))
	for _, raw := range document.Keys {
		if !supportedWalletKey(raw) {
			continue
		}
		var key was.JsonWebKey
		if err := json.Unmarshal(raw, &key); err != nil {
			return was.JsonWebKeySet{}, err
		}
		keys = append(keys, key)
	}

	return was.JsonWebKeySet{Keys: &keys}, nil
}

func supportedWalletKey(raw json.RawMessage) bool {
	var key map[string]any
	if err := json.Unmarshal(raw, &key); err != nil {
		return true
	}
	expected := map[string]string{"alg": "EdDSA", "kty": "OKP", "crv": "Ed25519"}
	for field, want := range expected {
		value, ok := key[field].(string)
		if ok && value != want {
			return false
		}
	}
	return true
}
