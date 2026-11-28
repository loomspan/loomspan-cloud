package cloudbackend

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudconfig"
)

func connectPostgres(ctx context.Context, settings cloudconfig.Postgres) (*sql.DB, error) {
	config, err := postgresConfig(settings)
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDB(*config)
	db.SetMaxOpenConns(8)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func postgresConfig(settings cloudconfig.Postgres) (*pgx.ConnConfig, error) {
	password, err := os.ReadFile(settings.PasswordFile)
	if err != nil {
		return nil, databaseSettingError("startup.postgres.password-file: cannot read password file")
	}
	if len(password) == 0 || bytes.IndexByte(password, 0) >= 0 {
		return nil, databaseSettingError("startup.postgres.password-file: expected a nonempty password without NUL")
	}
	// pgx requires a parsed config. Keep its initializer independent of operator
	// values and block service file loading before it can run.
	if os.Getenv("PGSERVICE") != "" {
		return nil, databaseSettingError("unset PGSERVICE to use the mounted Cloud database configuration")
	}
	config, err := pgx.ParseConfig("host=127.0.0.1 port=5432 user=loomspan password=placeholder dbname=postgres " +
		"sslmode=disable sslrootcert='' sslcertmode=disable sslnegotiation=postgres sslsni=1 connect_timeout=5 " +
		"target_session_attrs=any min_protocol_version=3.0 max_protocol_version=3.0 channel_binding=prefer require_auth=''")
	if err != nil {
		return nil, databaseSettingError("initialize native Postgres driver")
	}
	config.Host = settings.Host
	config.Port = settings.Port
	config.Database = settings.Database
	config.User = settings.User
	config.Password = string(password)
	config.RuntimeParams = map[string]string{"application_name": "loomspan-cloud"}

	switch settings.TLSMode {
	case "verify-full":
		config.TLSConfig = &tls.Config{ServerName: settings.Host, MinVersion: tls.VersionTLS12}
		if settings.RootCAFile != "" {
			contents, err := os.ReadFile(settings.RootCAFile)
			if err != nil {
				return nil, databaseSettingError("startup.postgres.tls.root-ca-file: cannot read CA file")
			}
			roots := x509.NewCertPool()
			if !roots.AppendCertsFromPEM(contents) {
				return nil, databaseSettingError("startup.postgres.tls.root-ca-file: expected PEM certificates")
			}
			config.TLSConfig.RootCAs = roots
		}
	case "disable":
	default:
		return nil, databaseSettingError("startup.postgres.tls.mode: expected verify-full or disable")
	}
	return config, nil
}
