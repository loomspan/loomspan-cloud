package cloudconfig

import (
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
	"go.yaml.in/yaml/v4"
)

// ReadStartup validates both sections from the same file contents.
func ReadStartup(path string) (Startup, *Reloadable, error) {
	fields, err := read(path)
	if err != nil {
		return Startup{}, nil, err
	}
	startup, err := decodeStartup(fields["startup"])
	if err != nil {
		return Startup{}, nil, err
	}
	reloadable, err := decodeReloadable(fields["reloadable"])
	return startup, reloadable, err
}

// ReadReloadable ignores the contents of startup until the next process start.
func ReadReloadable(path string) (*Reloadable, error) {
	fields, err := read(path)
	if err != nil {
		return nil, err
	}
	return decodeReloadable(fields["reloadable"])
}

// ReadMissionTimeoutPolicy inspects the installed timeout settings without
// initializing other startup dependencies.
func ReadMissionTimeoutPolicy(path string) (MissionTimeoutPolicy, error) {
	root, err := read(path)
	if err != nil {
		return MissionTimeoutPolicy{}, err
	}
	fields, err := startupFields(root["startup"])
	if err != nil {
		return MissionTimeoutPolicy{}, err
	}
	return decodeMissionTimeoutPolicy(fields)
}

func read(path string) (map[string]*yaml.Node, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read Cloud configuration: %w", err)
	}
	defer file.Close()
	decoder := yaml.NewDecoder(file)
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		// YAML scanner and decoder errors can quote the input.
		return nil, errors.New("parse Cloud configuration: expected a valid YAML document")
	}
	if document.Kind != yaml.DocumentNode || len(document.Content) != 1 {
		return nil, errors.New("parse Cloud configuration: expected a YAML mapping")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("parse Cloud configuration: expected a single YAML document")
	}
	return mapping(document.Content[0], "configuration", "startup", "reloadable")
}

func mapping(node *yaml.Node, path string, allowed ...string) (map[string]*yaml.Node, error) {
	if node == nil || node.Kind != yaml.MappingNode || node.ShortTag() != "!!map" {
		return nil, fmt.Errorf("%s: expected a mapping", path)
	}
	fields := make(map[string]*yaml.Node, len(allowed))
	for index := 0; index < len(node.Content); index += 2 {
		key := node.Content[index]
		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
			return nil, fmt.Errorf("%s: expected a string field name at line %d", path, key.Line)
		}
		if _, present := fields[key.Value]; present {
			return nil, fmt.Errorf("%s.%s: duplicate field", path, key.Value)
		}
		known := false
		for _, field := range allowed {
			if key.Value == field {
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("%s: unknown field at line %d", path, key.Line)
		}
		fields[key.Value] = node.Content[index+1]
	}
	return fields, nil
}

func requiredString(node *yaml.Node, path string) (string, error) {
	if node == nil || node.Kind != yaml.ScalarNode || node.ShortTag() != "!!str" ||
		strings.TrimSpace(node.Value) == "" || strings.ContainsRune(node.Value, 0) {
		return "", fmt.Errorf("%s: expected a nonempty string", path)
	}
	return node.Value, nil
}

func integer(node *yaml.Node, path string) (int64, error) {
	var value int64
	if node == nil || node.Kind != yaml.ScalarNode || node.ShortTag() != "!!int" ||
		node.Decode(&value) != nil || value < 0 {
		return 0, fmt.Errorf("%s: expected a nonnegative integer", path)
	}
	return value, nil
}

const missionTimeoutDefaultKey = "mission-timeout-default"
const missionTimeoutMaximumKey = "mission-timeout-maximum"
const supabasePublishableKey = "supabase-publishable-key"

func startupFields(node *yaml.Node) (map[string]*yaml.Node, error) {
	return mapping(node, "startup", "issuer", "postgres", supabasePublishableKey, missionTimeoutDefaultKey, missionTimeoutMaximumKey)
}

func decodeStartup(node *yaml.Node) (Startup, error) {
	fields, err := startupFields(node)
	if err != nil {
		return Startup{}, err
	}
	issuer, err := requiredString(fields["issuer"], "startup.issuer")
	if err != nil {
		return Startup{}, err
	}
	address, err := url.Parse(issuer)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" ||
		address.User != nil || address.RawQuery != "" || address.ForceQuery ||
		strings.Contains(issuer, "#") || strings.Contains(address.Host, ";") || strings.HasSuffix(address.Host, ":") {
		return Startup{}, errors.New("startup.issuer: expected an absolute HTTPS URL with a host and without user information, query or fragment")
	}
	if strings.HasPrefix(address.Host, "[") || strings.Contains(address.Hostname(), ":") {
		ip, err := netip.ParseAddr(address.Hostname())
		if err != nil || !ip.Is6() || !strings.HasPrefix(address.Host, "[") {
			return Startup{}, errors.New("startup.issuer: expected a bracketed IPv6 address")
		}
	}
	if address.Port() != "" {
		port, err := strconv.ParseUint(address.Port(), 10, 16)
		if err != nil || port == 0 {
			return Startup{}, errors.New("startup.issuer: port must be between 1 and 65535")
		}
	}
	publishableKey, err := requiredString(fields[supabasePublishableKey], "startup."+supabasePublishableKey)
	suffix, publishable := strings.CutPrefix(publishableKey, "sb_publishable_")
	if err != nil || !publishable || suffix == "" || strings.ContainsFunc(suffix, func(character rune) bool {
		return !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '_' || character == '-')
	}) {
		return Startup{}, errors.New("startup.supabase-publishable-key: expected an sb_publishable_ key")
	}
	policy, err := decodeMissionTimeoutPolicy(fields)
	if err != nil {
		return Startup{}, err
	}
	database, err := decodePostgres(fields["postgres"])
	return Startup{
		Issuer: issuer, IssuerOrigin: (&url.URL{Scheme: address.Scheme, Host: address.Host}).String(),
		SupabasePublishableKey: publishableKey, Postgres: database, MissionTimeout: policy,
	}, err
}

func decodeMissionTimeoutPolicy(fields map[string]*yaml.Node) (MissionTimeoutPolicy, error) {
	policy := DefaultMissionTimeoutPolicy()
	for _, setting := range []struct {
		key   string
		value *time.Duration
	}{{missionTimeoutDefaultKey, &policy.Default}, {missionTimeoutMaximumKey, &policy.Maximum}} {
		if field := fields[setting.key]; field != nil {
			path := "startup." + setting.key
			raw, err := requiredString(field, path)
			if err != nil {
				return MissionTimeoutPolicy{}, err
			}
			duration, err := time.ParseDuration(raw)
			if err != nil || duration <= 0 {
				return MissionTimeoutPolicy{}, fmt.Errorf("%s: expected a positive duration with an explicit unit", path)
			}
			*setting.value = duration
		}
	}
	return policy, policy.Validate()
}

func decodePostgres(node *yaml.Node) (Postgres, error) {
	const path = "startup.postgres"
	fields, err := mapping(node, path, "host", "port", "database", "user", "tls", "password-file")
	if err != nil {
		return Postgres{}, err
	}
	var database Postgres
	for _, item := range []struct {
		key string
		to  *string
	}{{"host", &database.Host}, {"database", &database.Database}, {"user", &database.User}, {"password-file", &database.PasswordFile}} {
		*item.to, err = requiredString(fields[item.key], path+"."+item.key)
		if err != nil {
			return Postgres{}, err
		}
	}
	if !validPostgresHost(database.Host) {
		return Postgres{}, errors.New("startup.postgres.host: expected a hostname or bare IP address with the port in startup.postgres.port")
	}
	if !absolutePath(database.PasswordFile) {
		return Postgres{}, errors.New("startup.postgres.password-file: expected an absolute path")
	}
	port, err := integer(fields["port"], path+".port")
	if err != nil || port < 1 || port > 65535 {
		return Postgres{}, errors.New("startup.postgres.port: expected an integer between 1 and 65535")
	}
	database.Port = uint16(port)
	tls, err := mapping(fields["tls"], path+".tls", "mode", "root-ca-file")
	if err != nil {
		return Postgres{}, err
	}
	database.TLSMode, err = requiredString(tls["mode"], path+".tls.mode")
	if err != nil {
		return Postgres{}, err
	}
	switch database.TLSMode {
	case "verify-full", "disable":
	default:
		return Postgres{}, errors.New("startup.postgres.tls.mode: expected verify-full or disable")
	}
	if ca, exists := tls["root-ca-file"]; exists {
		database.RootCAFile, err = requiredString(ca, path+".tls.root-ca-file")
		if err != nil {
			return Postgres{}, err
		}
		if database.TLSMode != "verify-full" || !absolutePath(database.RootCAFile) {
			return Postgres{}, errors.New("startup.postgres.tls.root-ca-file: expected an absolute path with verify-full")
		}
	}
	return database, nil
}

var hostnameLabel = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func validPostgresHost(host string) bool {
	if strings.ContainsAny(host, ",/\\[] \t\r\n") {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	name := strings.TrimSuffix(host, ".")
	if len(name) > 253 {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if !hostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func absolutePath(path string) bool {
	// Windows developers may read the same Linux example and mount contract locally.
	return strings.HasPrefix(path, "/") || filepath.IsAbs(path)
}

func decodeReloadable(node *yaml.Node) (*Reloadable, error) {
	snapshot := &Reloadable{
		interval:  60 * time.Second,
		defaults:  Quotas{defaultQuotaBytes, defaultQuotaBytes, defaultQuotaBytes},
		overrides: make(map[string]Quotas),
		skipped:   make(map[string]error),
	}
	if node == nil {
		return snapshot, nil
	}
	fields, err := mapping(node, "reloadable", "subscription-permission-check-interval", "quota-defaults", "application-overrides")
	if err != nil {
		return nil, err
	}
	const interval = "reloadable.subscription-permission-check-interval"
	if value, exists := fields["subscription-permission-check-interval"]; exists {
		raw, err := requiredString(value, interval)
		if err != nil {
			return nil, err
		}
		snapshot.interval, err = time.ParseDuration(raw)
		if err != nil || snapshot.interval <= 0 {
			return nil, fmt.Errorf("%s: expected a positive duration", interval)
		}
	}
	if value, exists := fields["quota-defaults"]; exists {
		snapshot.defaults, err = decodeQuotas(value, "reloadable.quota-defaults", snapshot.defaults)
		if err != nil {
			return nil, err
		}
	}
	if value, exists := fields["application-overrides"]; exists {
		if value.Kind != yaml.MappingNode || value.ShortTag() != "!!map" {
			return nil, errors.New("reloadable.application-overrides: expected a mapping")
		}
		snapshot.decodeOverrides(value)
	}
	return snapshot, nil
}

func (snapshot *Reloadable) decodeOverrides(node *yaml.Node) {
	for index := 0; index < len(node.Content); index += 2 {
		key := node.Content[index]
		namespace := key.Value
		if key.Kind != yaml.ScalarNode {
			namespace = fmt.Sprintf("line %d", key.Line)
		}
		if _, skipped := snapshot.skipped[namespace]; skipped {
			continue
		}
		if _, duplicate := snapshot.overrides[namespace]; duplicate {
			snapshot.skipped[namespace] = errors.New("duplicate application override")
			delete(snapshot.overrides, namespace)
			continue
		}
		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" || !cloudidentity.ValidApplicationNamespace(namespace) {
			snapshot.skipped[namespace] = errors.New("invalid application namespace")
			continue
		}
		quotas, err := decodeQuotas(node.Content[index+1], "application override", snapshot.defaults)
		if err != nil {
			snapshot.skipped[namespace] = err
			continue
		}
		snapshot.overrides[namespace] = quotas
	}
}

func decodeQuotas(node *yaml.Node, path string, quotas Quotas) (Quotas, error) {
	fields, err := mapping(node, path, "manual-upload-bytes", "engine-trace-bytes", "pack-history-bytes")
	if err != nil {
		return Quotas{}, err
	}
	for _, item := range []struct {
		key string
		to  *int64
	}{{"manual-upload-bytes", &quotas.ManualUploadBytes}, {"engine-trace-bytes", &quotas.EngineTraceBytes}, {"pack-history-bytes", &quotas.PackHistoryBytes}} {
		if value, exists := fields[item.key]; exists {
			*item.to, err = integer(value, path+"."+item.key)
			if err != nil {
				return Quotas{}, err
			}
		}
	}
	return quotas, nil
}
