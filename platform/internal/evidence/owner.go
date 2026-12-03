package evidence

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/target"
)

// Source identifies the authority and lifecycle owner of installed evidence.
type Source string

const (
	SourceTarget      Source = "TARGET"
	SourceImported    Source = "IMPORTED"
	SourceSavedUpload Source = "SAVED_UPLOAD"
	SourceRetainedRun Source = "RETAINED_RUN"
)

func (source Source) Persistent() bool {
	return source == SourceSavedUpload || source == SourceRetainedRun
}

// Owner is a comparable artifact owner. Its ID is the target scope, an opaque
// process-local import owner, or the authorized saved destination namespace.
type Owner struct {
	source      Source
	id          string
	targetScope target.ScopeID
}

// Reference is the adapter-safe evidence selector. Imported references never
// expose the service-owned process-local owner ID.
type Reference struct {
	Source         Source
	TargetScope    target.ScopeID
	SavedNamespace string
	Retained       RetainedSelection
}

type RetainedSelection struct {
	Namespace string
	CreatedAt time.Time
	SessionID string
	TraceID   string
}

func ForRetainedRun(selection RetainedSelection) Reference {
	return Reference{Source: SourceRetainedRun, Retained: selection}
}

func (ref Reference) PersistentOwner() Owner {
	if ref.Source == SourceSavedUpload {
		return SavedUpload(ref.SavedNamespace)
	}
	s := ref.Retained
	digest := sha256.Sum256(fmt.Appendf(nil, "%q:%d:%q:%q", s.Namespace, s.CreatedAt.UnixNano(), s.SessionID, s.TraceID))
	return Owner{source: SourceRetainedRun, id: base64.RawURLEncoding.EncodeToString(digest[:])}
}

func ForTarget(scope target.ScopeID) Reference {
	return Reference{Source: SourceTarget, TargetScope: scope}
}

func ForImported() Reference { return Reference{Source: SourceImported} }

func ForSavedUpload(namespace string) Reference {
	return Reference{Source: SourceSavedUpload, SavedNamespace: namespace}
}

func (ref Reference) Valid() bool {
	switch ref.Source {
	case SourceTarget:
		return ref.TargetScope != "" && ref.SavedNamespace == "" && ref.Retained == (RetainedSelection{})
	case SourceImported:
		return ref.TargetScope == "" && ref.SavedNamespace == "" && ref.Retained == (RetainedSelection{})
	case SourceSavedUpload:
		return ref.TargetScope == "" && skillidentity.ValidNamespace(ref.SavedNamespace) && ref.Retained == (RetainedSelection{})
	case SourceRetainedRun:
		return ref.TargetScope == "" && ref.SavedNamespace == "" && skillidentity.ValidNamespace(ref.Retained.Namespace) &&
			!ref.Retained.CreatedAt.IsZero() && ref.Retained.SessionID != "" && ref.Retained.TraceID != ""
	default:
		return false
	}
}

func (ref Reference) ID() string {
	if ref.Source == SourceTarget {
		return string(ref.TargetScope)
	}
	return string(ref.Source)
}

func Target(scope target.ScopeID) Owner {
	return Owner{source: SourceTarget, id: string(scope), targetScope: scope}
}

func SavedUpload(namespace string) Owner {
	return Owner{source: SourceSavedUpload, id: namespace}
}

func Imported(id string) (Owner, error) {
	if strings.TrimSpace(id) == "" || strings.ContainsAny(id, `/\\:`) {
		return Owner{}, fmt.Errorf("imported evidence owner ID must be opaque and nonblank")
	}
	return Owner{source: SourceImported, id: id}, nil
}

func (owner Owner) Source() Source              { return owner.source }
func (owner Owner) ID() string                  { return owner.id }
func (owner Owner) TargetScope() target.ScopeID { return owner.targetScope }

func (owner Owner) Valid() bool {
	if owner.source == SourceTarget {
		return owner.id != "" && owner.targetScope != "" && owner.id == string(owner.targetScope)
	}
	if owner.source == SourceSavedUpload {
		return skillidentity.ValidNamespace(owner.id) && owner.targetScope == ""
	}
	if owner.source == SourceRetainedRun {
		return owner.id != "" && owner.targetScope == ""
	}
	return owner.source == SourceImported && owner.id != "" && owner.targetScope == ""
}
