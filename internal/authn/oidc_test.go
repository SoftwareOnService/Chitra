package authn

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testAudience = "chitra-api"

type fakeIDP struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	kid    string
}

func newFakeIDP(t *testing.T) *fakeIDP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	idp := &fakeIDP{key: key, kid: "test-key"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"issuer":                                idp.server.URL,
			"authorization_endpoint":                idp.server.URL + "/authorize",
			"token_endpoint":                        idp.server.URL + "/token",
			"jwks_uri":                              idp.server.URL + "/jwks",
			"response_types_supported":              []string{"code"},
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA",
				"kid": idp.kid,
				"use": "sig",
				"alg": "RS256",
				"n":   base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes()),
			}},
		})
	})
	idp.server = httptest.NewServer(mux)
	t.Cleanup(idp.server.Close)
	return idp
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	require.NoError(t, json.NewEncoder(w).Encode(value))
}

func (f *fakeIDP) sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"alg": "RS256", "kid": f.kid, "typ": "JWT"}
	headerJSON, err := json.Marshal(header)
	require.NoError(t, err)
	claimsJSON, err := json.Marshal(claims)
	require.NoError(t, err)

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	require.NoError(t, err)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func (f *fakeIDP) claims(overrides map[string]any) map[string]any {
	claims := map[string]any{
		"iss":                    f.server.URL,
		"aud":                    testAudience,
		"sub":                    "user-1",
		"exp":                    time.Now().Add(time.Hour).Unix(),
		"iat":                    time.Now().Add(-time.Minute).Unix(),
		"urn:zitadel:iam:org:id": "org-1",
	}
	for key, value := range overrides {
		claims[key] = value
	}
	return claims
}

func newVerifier(t *testing.T, idp *fakeIDP) *OIDCVerifier {
	t.Helper()
	verifier, err := NewOIDCVerifier(
		context.Background(),
		idp.server.URL,
		testAudience,
		"urn:zitadel:iam:org:id",
		"sub",
		5*time.Second,
	)
	require.NoError(t, err)
	return verifier
}

func TestOIDCVerifierAcceptsValidToken(t *testing.T) {
	idp := newFakeIDP(t)
	verifier := newVerifier(t, idp)
	token := idp.sign(t, idp.claims(nil))

	claims, err := verifier.Verify(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, "user-1", claims.Subject)
	assert.Equal(t, "org-1", claims.OrgID)
}

func TestOIDCVerifierUsesConfiguredClaims(t *testing.T) {
	idp := newFakeIDP(t)
	verifier, err := NewOIDCVerifier(
		context.Background(),
		idp.server.URL,
		testAudience,
		"org_id",
		"email",
		5*time.Second,
	)
	require.NoError(t, err)
	token := idp.sign(t, idp.claims(map[string]any{
		"org_id": "org-2",
		"email":  "artist@example.com",
	}))

	claims, err := verifier.Verify(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, "artist@example.com", claims.Subject)
	assert.Equal(t, "org-2", claims.OrgID)
}

func TestOIDCVerifierRejectsInvalidTokens(t *testing.T) {
	idp := newFakeIDP(t)
	verifier := newVerifier(t, idp)

	tests := []struct {
		name  string
		token func() string
		want  error
	}{
		{
			name:  "empty token",
			token: func() string { return "   " },
			want:  ErrMissingToken,
		},
		{
			name:  "malformed token",
			token: func() string { return "not-a-jwt" },
			want:  ErrInvalidToken,
		},
		{
			name: "wrong audience",
			token: func() string {
				return idp.sign(t, idp.claims(map[string]any{"aud": "another-api"}))
			},
			want: ErrInvalidToken,
		},
		{
			name: "wrong issuer",
			token: func() string {
				return idp.sign(t, idp.claims(map[string]any{"iss": "https://evil.example.com"}))
			},
			want: ErrInvalidToken,
		},
		{
			name: "expired",
			token: func() string {
				return idp.sign(t, idp.claims(map[string]any{
					"exp": time.Now().Add(-time.Hour).Unix(),
					"iat": time.Now().Add(-2 * time.Hour).Unix(),
				}))
			},
			want: ErrInvalidToken,
		},
		{
			name: "missing org claim",
			token: func() string {
				return idp.sign(t, idp.claims(map[string]any{"urn:zitadel:iam:org:id": ""}))
			},
			want: ErrMissingClaims,
		},
		{
			name: "missing subject",
			token: func() string {
				return idp.sign(t, idp.claims(map[string]any{"sub": ""}))
			},
			want: ErrMissingClaims,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := verifier.Verify(context.Background(), tt.token())
			require.Error(t, err)
			assert.True(t, errors.Is(err, tt.want), "expected %v, got %v", tt.want, err)
		})
	}
}

func TestNewOIDCVerifierRequiresIssuerAndAudience(t *testing.T) {
	_, err := NewOIDCVerifier(context.Background(), "", testAudience, "", "", time.Second)
	require.Error(t, err)

	_, err = NewOIDCVerifier(context.Background(), "https://issuer.example.com", "", "", "", time.Second)
	require.Error(t, err)
}

func TestNewOIDCVerifierReportsDiscoveryFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	_, err := NewOIDCVerifier(context.Background(), server.URL, testAudience, "", "", time.Second)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "discover oidc provider")
}

func TestStringClaimRejectsNonStrings(t *testing.T) {
	assert.Equal(t, "value", stringClaim(map[string]any{"key": " value "}, "key"))
	assert.Empty(t, stringClaim(map[string]any{"key": 42}, "key"))
	assert.Empty(t, stringClaim(map[string]any{}, "key"))
}

func TestOIDCVerifierWithDiscoveryURL(t *testing.T) {
	idp := newFakeIDP(t)
	publicIssuer := "http://localhost:8081"
	var seenHosts []string

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHosts = append(seenHosts, r.Host)
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			writeJSON(t, w, map[string]any{
				"issuer":                                publicIssuer,
				"authorization_endpoint":                publicIssuer + "/authorize",
				"token_endpoint":                        publicIssuer + "/token",
				"jwks_uri":                              publicIssuer + "/jwks",
				"response_types_supported":              []string{"code"},
				"subject_types_supported":               []string{"public"},
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/jwks":
			resp, err := http.Get(idp.server.URL + "/jwks")
			require.NoError(t, err)
			defer resp.Body.Close()
			w.Header().Set("Content-Type", "application/json")
			var body any
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
			writeJSON(t, w, body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(proxy.Close)

	verifier, err := NewOIDCVerifierWithDiscovery(
		context.Background(),
		publicIssuer,
		proxy.URL,
		testAudience,
		"urn:zitadel:iam:org:id",
		"sub",
		5*time.Second,
	)
	require.NoError(t, err)

	token := idp.sign(t, idp.claims(map[string]any{"iss": publicIssuer}))
	claims, err := verifier.Verify(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, "user-1", claims.Subject)
	assert.Equal(t, "org-1", claims.OrgID)
	assert.Equal(t, []string{"localhost:8081", "localhost:8081"}, seenHosts)
}

func TestOIDCVerifierFallsBackToZitadelProjectRolesOrg(t *testing.T) {
	idp := newFakeIDP(t)
	verifier := newVerifier(t, idp)
	claimsMap := idp.claims(map[string]any{
		"urn:zitadel:iam:org:project:roles": map[string]any{
			"chitra_admin": map[string]any{
				"403180533221228549": "atelier-studio.localhost",
			},
		},
	})
	delete(claimsMap, "urn:zitadel:iam:org:id")

	claims, err := verifier.Verify(context.Background(), idp.sign(t, claimsMap))
	require.NoError(t, err)
	assert.Equal(t, "user-1", claims.Subject)
	assert.Equal(t, "403180533221228549", claims.OrgID)
}
