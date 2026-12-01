package applicationclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
)

const NamespaceCatalogMaxBytes = 64 << 20

type NamespaceCatalog struct {
	Namespace          string
	InstanceID         string
	GenerationID       string
	PublicationVersion *string
	Entries            []NamespaceCatalogEntry
}

type NamespaceCatalogEntry struct {
	LocalName    string
	Description  string
	InputSchema  json.RawMessage
	OutputSchema json.RawMessage
	AccessPolicy NamespaceCatalogAccessPolicy
}

type NamespaceCatalogAccessPolicy struct {
	AllOf []NamespaceCatalogAccessClause `json:"allOf"`
}

type NamespaceCatalogAccessClause struct {
	Kind  string   `json:"kind"`
	Roles []string `json:"roles"`
}

func (clause *NamespaceCatalogAccessClause) UnmarshalJSON(body []byte) error {
	var wire struct {
		Kind  string
		Roles []*string
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return err
	}
	if wire.Roles == nil {
		return errors.New("catalog policy clause requires a roles array")
	}
	roles := make([]string, 0, len(wire.Roles))
	for _, role := range wire.Roles {
		if role == nil {
			return errors.New("catalog policy roles must be strings")
		}
		roles = append(roles, *role)
	}
	*clause = NamespaceCatalogAccessClause{Kind: wire.Kind, Roles: roles}
	return nil
}

func (client *Client) NamespaceCatalog(ctx context.Context, credential Credential, namespace string) (NamespaceCatalog, []byte, error) {
	if !skillidentity.ValidNamespace(namespace) {
		return NamespaceCatalog{}, nil, newFailure(FailureInvalidArgument, "", nil)
	}
	body, instanceID, err := client.Get(ctx, client.address.NamespaceCatalogEndpoint(namespace), NamespaceCatalogMaxBytes, credential)
	if err != nil {
		return NamespaceCatalog{}, nil, err
	}
	catalog, err := DecodeNamespaceCatalog(body, namespace)
	if err != nil {
		return NamespaceCatalog{}, nil, err
	}
	if catalog.InstanceID != instanceID {
		return NamespaceCatalog{}, nil, protocolReason("namespace_catalog_instance")
	}
	return catalog, body, nil
}

// DecodeNamespaceCatalog validates the same complete wire document used by the
// authenticated engine read and by the durable cache.
func DecodeNamespaceCatalog(body []byte, namespace string) (NamespaceCatalog, error) {
	var wire struct {
		Namespace          string
		InstanceID         string
		GenerationID       string
		PublicationVersion json.RawMessage
		Entries            []struct {
			Name         string
			Description  *string
			InputSchema  string
			OutputSchema json.RawMessage
			AccessPolicy NamespaceCatalogAccessPolicy
		}
	}
	if !utf8.Valid(body) || json.Unmarshal(body, &wire) != nil || !skillidentity.ValidNamespace(namespace) || wire.Namespace != namespace ||
		strings.TrimSpace(wire.GenerationID) == "" || wire.Entries == nil {
		return NamespaceCatalog{}, protocolReason("namespace_catalog")
	}
	if _, err := responseInstanceID([]string{wire.InstanceID}); err != nil {
		return NamespaceCatalog{}, protocolReason("namespace_catalog_instance")
	}
	catalog := NamespaceCatalog{
		Namespace: wire.Namespace, InstanceID: wire.InstanceID, GenerationID: wire.GenerationID,
		Entries: make([]NamespaceCatalogEntry, 0, len(wire.Entries)),
	}
	if json.Unmarshal(wire.PublicationVersion, &catalog.PublicationVersion) != nil {
		return NamespaceCatalog{}, protocolReason("namespace_catalog_version")
	}
	seen := make(map[string]bool, len(wire.Entries))
	for _, entry := range wire.Entries {
		_, name, _ := strings.Cut(entry.Name, ":")
		input := json.RawMessage(entry.InputSchema)
		var output *string
		if !skillidentity.ValidQualified(entry.Name, namespace, name) || seen[name] || entry.Description == nil ||
			!catalogSchemaObject(input) || json.Unmarshal(entry.OutputSchema, &output) != nil ||
			!validCatalogPolicy(entry.AccessPolicy) {
			return NamespaceCatalog{}, protocolReason("namespace_catalog_entry")
		}
		item := NamespaceCatalogEntry{
			LocalName: name, Description: *entry.Description, InputSchema: input, AccessPolicy: entry.AccessPolicy,
		}
		if output != nil {
			item.OutputSchema = json.RawMessage(*output)
			if !catalogSchemaObject(item.OutputSchema) {
				return NamespaceCatalog{}, protocolReason("namespace_catalog_output")
			}
		}
		catalog.Entries = append(catalog.Entries, item)
		seen[name] = true
	}
	return catalog, nil
}

func catalogSchemaObject(schema json.RawMessage) bool {
	return bytes.HasPrefix(bytes.TrimSpace(schema), []byte{'{'}) && json.Valid(schema)
}

func validCatalogPolicy(policy NamespaceCatalogAccessPolicy) bool {
	if len(policy.AllOf) == 0 {
		return false
	}
	for _, clause := range policy.AllOf {
		switch clause.Kind {
		case "ROLES":
		case "UNRESTRICTED", "DENIED":
			if len(clause.Roles) != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}
