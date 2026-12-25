package openpayments_test

import (
	"context"
	"net/http"
	"testing"

	openpayments "github.com/interledger/open-payments-go"
	testutils "github.com/interledger/open-payments-go/internal/testutils"
	"github.com/stretchr/testify/assert"
)

func TestWalletAddressGet(t *testing.T) {
	reqPath := "/.well-known/pay"
	wa := testutils.NewMockWalletAddressBuilder().Build()

	mockServer := testutils.Mock(http.MethodGet, reqPath, http.StatusOK, wa)
	defer mockServer.Close()
	client := openpayments.NewClient(openpayments.WithHTTPClientUnauthed(mockServer.Client()))

	res, err := client.WalletAddress.Get(context.Background(), openpayments.WalletAddressGetParams{
		URL: mockServer.URL + reqPath,
	})

	assert.NoError(t, err)
	assert.Equal(t, wa, res)
}

func TestWalletAddressKeysGet(t *testing.T) {
	reqPath := "/.well-known/pay"
	jwks := testutils.NewMockJWKBuilder().BuildSet()

	mockServer := testutils.Mock(http.MethodGet, reqPath+"/jwks.json", http.StatusOK, jwks)
	defer mockServer.Close()
	client := openpayments.NewClient(openpayments.WithHTTPClientUnauthed(mockServer.Client()))

	res, err := client.WalletAddress.GetKeys(context.Background(), openpayments.WalletAddressGetKeysParams{
		URL: mockServer.URL + reqPath,
	})

	assert.NoError(t, err)
	assert.Equal(t, jwks, res)
}

func TestWalletAddressKeysSkipUnsupportedTypes(t *testing.T) {
	reqPath := "/.well-known/pay"
	supported := testutils.NewMockJWKBuilder().Build()
	body := map[string]any{
		"keys": []any{
			supported,
			map[string]any{
				"kid": "rsa-key",
				"alg": "RS256",
				"kty": "RSA",
				"n":   "abc",
				"e":   "AQAB",
			},
			map[string]any{
				"kid": "broken",
				"alg": "EdDSA",
				"kty": "OKP",
				"crv": "Ed25519",
			},
		},
	}

	mockServer := testutils.Mock(http.MethodGet, reqPath+"/jwks.json", http.StatusOK, body)
	defer mockServer.Close()
	client := openpayments.NewClient(openpayments.WithHTTPClientUnauthed(mockServer.Client()))

	res, err := client.WalletAddress.GetKeys(context.Background(), openpayments.WalletAddressGetKeysParams{
		URL: mockServer.URL + reqPath,
	})

	assert.NoError(t, err)
	assert.NotNil(t, res.Keys)
	assert.Len(t, *res.Keys, 2)
	assert.Equal(t, supported.Kid, (*res.Keys)[0].Kid)
	assert.Equal(t, "broken", (*res.Keys)[1].Kid)
}
