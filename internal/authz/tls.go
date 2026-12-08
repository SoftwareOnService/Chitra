package authz

import (
	"crypto/tls"

	"google.golang.org/grpc/credentials"
)

func systemTLS() credentials.TransportCredentials {
	return credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
}
