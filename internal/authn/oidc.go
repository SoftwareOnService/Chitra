package authn

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// NewOIDCVerifierWithRetry performs OIDC discovery with retry logic for local dev.
// Retries up to maxRetries times with exponential backoff.
func NewOIDCVerifierWithRetry(
	ctx context.Context,
	issuer, discoveryURL, audience, orgClaim, userClaim string,
	timeout time.Duration,
	maxRetries int,
	baseDelay time.Duration,
) (*OIDCVerifier, error) {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		v, err := NewOIDCVerifierWithDiscovery(ctx, issuer, discoveryURL, audience, orgClaim, userClaim, timeout)
		if err == nil {
			return v, nil
		}
		lastErr = err
		if attempt < maxRetries {
			delay := baseDelay * time.Duration(1<<attempt) // exponential backoff
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	return nil, fmt.Errorf("oidc provider discovery failed after %d retries: %w", maxRetries, lastErr)
}

var (
	// ErrMissingToken is returned when no bearer token is supplied.
	ErrMissingToken = errors.New("missing bearer token")
	// ErrInvalidToken is returned when a token fails signature or claim validation.
	ErrInvalidToken = errors.New("invalid bearer token")
	// ErrMissingClaims is returned when a verified token lacks the identity claims.
	ErrMissingClaims = errors.New("token is missing required claims")
)

// Claims are the identity attributes Chitra needs from a verified token.
type Claims struct {
	Subject string
	OrgID   string
}

// TokenVerifier verifies a raw bearer token and returns its identity claims.
type TokenVerifier interface {
	Verify(ctx context.Context, rawToken string) (Claims, error)
}

// OIDCVerifier verifies JWTs issued by an OIDC provider such as Zitadel.
// Signature, issuer, audience, expiry, and not-before are all validated by
// go-oidc; this type only maps provider claims onto Chitra identities.
type OIDCVerifier struct {
	verifier  *oidc.IDTokenVerifier
	audience  string
	orgClaim  string
	userClaim string
	client    *http.Client
}

// NewOIDCVerifier performs OIDC discovery and builds a JWT verifier.
// The issuer must be the exact issuer URL configured in the identity provider.
func NewOIDCVerifier(
	ctx context.Context,
	issuer, audience, orgClaim, userClaim string,
	timeout time.Duration,
) (*OIDCVerifier, error) {
	return NewOIDCVerifierWithDiscovery(ctx, issuer, "", audience, orgClaim, userClaim, timeout)
}

// NewOIDCVerifierWithDiscovery performs OIDC discovery using an optional
// internal discoveryURL (e.g. http://zitadel:8080 inside Docker) while
// preserving the public issuer URL for Host header routing and JWT iss checks.
func NewOIDCVerifierWithDiscovery(
	ctx context.Context,
	issuer, discoveryURL, audience, orgClaim, userClaim string,
	timeout time.Duration,
) (*OIDCVerifier, error) {
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(audience) == "" {
		return nil, errors.New("oidc issuer and audience are required")
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	transport, err := newDiscoveryTransport(issuer, discoveryURL)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: timeout, Transport: transport}
	ctx = oidc.ClientContext(ctx, client)

	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("discover oidc provider: %w", err)
	}
	if strings.TrimSpace(orgClaim) == "" {
		orgClaim = "urn:zitadel:iam:org:id"
	}
	if strings.TrimSpace(userClaim) == "" {
		userClaim = "sub"
	}
	return &OIDCVerifier{
		verifier:  provider.Verifier(&oidc.Config{ClientID: audience}),
		audience:  audience,
		orgClaim:  orgClaim,
		userClaim: userClaim,
		client:    client,
	}, nil
}

// Verify validates a raw JWT and extracts the Chitra identity claims.
func (v *OIDCVerifier) Verify(ctx context.Context, rawToken string) (Claims, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Claims{}, ErrMissingToken
	}
	ctx = oidc.ClientContext(ctx, v.client)

	token, err := v.verifier.Verify(ctx, rawToken)
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	var claims map[string]any
	if err := token.Claims(&claims); err != nil {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	subject := stringClaim(claims, v.userClaim)
	orgID := stringClaim(claims, v.orgClaim)
	if orgID == "" && v.orgClaim == "urn:zitadel:iam:org:id" {
		orgID = zitadelOrgFromRoles(claims, v.audience)
	}
	if subject == "" || orgID == "" {
		return Claims{}, fmt.Errorf("%w: %s/%s", ErrMissingClaims, v.userClaim, v.orgClaim)
	}
	return Claims{Subject: subject, OrgID: orgID}, nil
}

func stringClaim(claims map[string]any, key string) string {
	value, ok := claims[key]
	if !ok {
		return ""
	}
	if typed, ok := value.(string); ok {
		return strings.TrimSpace(typed)
	}
	return ""
}

// zitadelOrgFromRoles extracts a single unambiguous org ID from Zitadel's
// project roles claims when urn:zitadel:iam:org:id is not emitted directly.
func zitadelOrgFromRoles(claims map[string]any, audience string) string {
	keys := []string{
		fmt.Sprintf("urn:zitadel:iam:org:project:%s:roles", audience),
		"urn:zitadel:iam:org:project:roles",
	}
	for _, key := range keys {
		rolesMap, ok := claims[key].(map[string]any)
		if !ok {
			continue
		}
		var found string
		ambiguous := false
		for _, orgsVal := range rolesMap {
			orgsMap, ok := orgsVal.(map[string]any)
			if !ok {
				continue
			}
			for orgID := range orgsMap {
				orgID = strings.TrimSpace(orgID)
				if orgID == "" {
					continue
				}
				if found == "" {
					found = orgID
				} else if found != orgID {
					ambiguous = true
					break
				}
			}
			if ambiguous {
				break
			}
		}
		if !ambiguous && found != "" {
			return found
		}
	}
	return ""
}

type discoveryRoundTripper struct {
	base       http.RoundTripper
	issuerURL  *url.URL
	targetURL  *url.URL
}

func newDiscoveryTransport(issuer, discoveryURL string) (http.RoundTripper, error) {
	discoveryURL = strings.TrimSpace(discoveryURL)
	if discoveryURL == "" {
		return http.DefaultTransport, nil
	}
	issuerURL, err := url.Parse(strings.TrimSpace(issuer))
	if err != nil || issuerURL.Host == "" {
		return nil, fmt.Errorf("invalid oidc issuer url %q", issuer)
	}
	targetURL, err := url.Parse(discoveryURL)
	if err != nil || targetURL.Host == "" {
		return nil, fmt.Errorf("invalid oidc discovery url %q", discoveryURL)
	}
	return &discoveryRoundTripper{
		base:      http.DefaultTransport,
		issuerURL: issuerURL,
		targetURL: targetURL,
	}, nil
}

func (d *discoveryRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme == d.issuerURL.Scheme && req.URL.Host == d.issuerURL.Host {
		cloned := req.Clone(req.Context())
		cloned.Host = d.issuerURL.Host
		cloned.URL.Scheme = d.targetURL.Scheme
		cloned.URL.Host = d.targetURL.Host
		return d.base.RoundTrip(cloned)
	}
	return d.base.RoundTrip(req)
}
