package cloudbackend

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
)

const (
	RetentionListenAddressEnv = "LOOMSPAN_RETENTION_LISTEN_ADDRESS"
	RetentionServerTLSDir     = "/etc/loomspan/retention-server-tls"
	RetentionWorkerTLSDir     = "/etc/loomspan/retention-worker-tls"
	retentionServerName       = "loomspan-retention-api.loomspan-management.svc"
	retentionClientURI        = "spiffe://loomspan-cloud/management/retention"
	RetentionServerURL        = "https://" + retentionServerName + ":8081"
)

func readRetentionTLS(directory string) (tls.Certificate, *x509.CertPool, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("open retention TLS projection: %w", err)
	}
	defer root.Close()
	// Kubernetes replaces ..data atomically. Pin one generation for all reads.
	if _, err := root.Lstat("..data"); err == nil {
		root, err = root.OpenRoot("..data")
		if err != nil {
			return tls.Certificate{}, nil, fmt.Errorf("open retention TLS generation: %w", err)
		}
		defer root.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return tls.Certificate{}, nil, fmt.Errorf("inspect retention TLS generation: %w", err)
	}
	certPEM, certErr := root.ReadFile("tls.crt")
	keyPEM, keyErr := root.ReadFile("tls.key")
	caPEM, caErr := root.ReadFile("ca.crt")
	if err := errors.Join(certErr, keyErr, caErr); err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("read retention TLS projection: %w", err)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, nil, fmt.Errorf("load retention TLS key pair: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return tls.Certificate{}, nil, errors.New("invalid retention CA projection")
	}
	return cert, roots, nil
}

func retentionServerTLS(directory string) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			cert, roots, err := readRetentionTLS(directory)
			if err != nil {
				return nil, err
			}
			return &tls.Config{
				MinVersion:             tls.VersionTLS12,
				Certificates:           []tls.Certificate{cert},
				ClientCAs:              roots,
				ClientAuth:             tls.RequireAndVerifyClientCert,
				SessionTicketsDisabled: true,
				VerifyConnection: func(state tls.ConnectionState) error {
					uris := state.PeerCertificates[0].URIs
					if len(uris) != 1 || uris[0].String() != retentionClientURI {
						return errors.New("unrecognized retention workload identity")
					}
					return nil
				},
			}, nil
		},
	}
}
