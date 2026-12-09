package authn

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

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
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(audience) == "" {
		return nil, errors.New("oidc issuer and audience are required")
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := &http.Client{Timeout: timeout}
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
