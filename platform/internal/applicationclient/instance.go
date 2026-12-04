package applicationclient

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
)

// Framework emits decimal seconds from its Duration, whose range exceeds Go's Duration.
var missionTimeoutSeconds = regexp.MustCompile(`^[0-9]{1,19}(\.[0-9]{1,9})?s$`)

type NamespacePublications []NamespacePublication

func (rows *NamespacePublications) UnmarshalJSON(data []byte) error {
	var decoded []NamespacePublication
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if decoded == nil {
		return fmt.Errorf("namespaces must be an array")
	}
	seen := make(map[string]bool, len(decoded))
	for _, row := range decoded {
		if seen[row.Namespace] {
			return fmt.Errorf("duplicate namespace")
		}
		seen[row.Namespace] = true
	}
	*rows = decoded
	return nil
}

type NamespacePublication struct {
	Namespace               string  `json:"namespace"`
	GenerationID            string  `json:"generationId"`
	PublicationVersion      *string `json:"publicationVersion"`
	TracePersistencePolicy  string  `json:"tracePersistencePolicy"`
	MissionTimeout          string  `json:"missionTimeout"`
	PriorGenerationsDrained bool    `json:"priorGenerationsDrained"`
}

func (namespace *NamespacePublication) UnmarshalJSON(data []byte) error {
	type wire NamespacePublication
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if _, present := fields["publicationVersion"]; !present {
		return fmt.Errorf("publicationVersion is required")
	}
	drain := string(fields["priorGenerationsDrained"])
	if drain != "true" && drain != "false" {
		return fmt.Errorf("priorGenerationsDrained must be a boolean")
	}
	decoded.PriorGenerationsDrained = drain == "true"
	if !skillidentity.ValidNamespace(decoded.Namespace) || strings.TrimSpace(decoded.GenerationID) == "" {
		return fmt.Errorf("namespace or generation ID is invalid")
	}
	switch decoded.TracePersistencePolicy {
	case "NEVER", "ONERROR", "ALWAYS":
	default:
		return fmt.Errorf("tracePersistencePolicy must be NEVER, ONERROR or ALWAYS")
	}
	if !missionTimeoutSeconds.MatchString(decoded.MissionTimeout) || !strings.ContainsAny(decoded.MissionTimeout, "123456789") {
		return fmt.Errorf("missionTimeout must be positive decimal seconds with an s suffix")
	}
	*namespace = NamespacePublication(decoded)
	return nil
}
