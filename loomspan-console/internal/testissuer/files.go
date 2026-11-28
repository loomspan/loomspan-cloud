package testissuer

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	CAFile         = "ca.pem"
	LeafFile       = "leaf.pem"
	LeafKeyFile    = "leaf-key.pem"
	signingKeyFile = "signing-key.pem"
	issuerFile     = "issuer"
)

func Initialize(directory, issuer string) error {
	material, err := GenerateTLS(issuer, time.Now())
	if err != nil {
		return err
	}
	key, err := GenerateKey()
	if err != nil {
		return err
	}
	private, err := encodePrivateKey(key.private)
	if err != nil {
		return err
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		return err
	}
	for name, data := range map[string][]byte{
		CAFile: material.CA, LeafFile: material.Certificate, LeafKeyFile: material.PrivateKey,
		signingKeyFile: private, issuerFile: []byte(issuer),
	} {
		if err := os.WriteFile(filepath.Join(directory, name), data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func Load(directory string) (string, Key, error) {
	issuer, err := os.ReadFile(filepath.Join(directory, issuerFile))
	if err != nil {
		return "", Key{}, err
	}
	value := strings.TrimSpace(string(issuer))
	if _, err := parseIssuer(value); err != nil {
		return "", Key{}, err
	}
	data, err := os.ReadFile(filepath.Join(directory, signingKeyFile))
	if err != nil {
		return "", Key{}, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" {
		return "", Key{}, errors.New("invalid fixture signing key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return "", Key{}, err
	}
	private, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || private.Curve != elliptic.P256() {
		return "", Key{}, errors.New("fixture signing key must be P-256")
	}
	key, err := signingKey(private)
	return value, key, err
}

func Rotate(directory string) error {
	if _, _, err := Load(directory); err != nil {
		return err
	}
	key, err := GenerateKey()
	if err != nil {
		return err
	}
	private, err := encodePrivateKey(key.private)
	if err != nil {
		return err
	}
	target, err := os.CreateTemp(directory, "next-signing-key-*")
	if err != nil {
		return err
	}
	defer os.Remove(target.Name())
	_, writeErr := target.Write(private)
	if err := errors.Join(writeErr, target.Close()); err != nil {
		return err
	}
	return os.Rename(target.Name(), filepath.Join(directory, signingKeyFile))
}

func encodePrivateKey(key *ecdsa.PrivateKey) ([]byte, error) {
	data, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: data}), nil
}
