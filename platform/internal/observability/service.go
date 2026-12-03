package observability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/loomspan/loomspan-cloud/platform/internal/diagnostics"
	"net/url"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/target"
)

const (
	defaultPageSize               = 1000
	maxPageSize                   = 5000
	collectionMaxBytes            = 16 * 1024 * 1024
	skillDetailMaxBytes           = 4 * 1024 * 1024
	activeExecutionDetailMaxBytes = 4 * 1024 * 1024
	traceDetailMaxBytes           = 1 * 1024 * 1024
	instanceMaxBytes              = 1 * 1024 * 1024
)

type Service struct{}

func New() *Service {
	return &Service{}
}

func (service *Service) GetInstance(ctx context.Context, scope target.Scope) (InstanceStatus, *consolecore.Error) {
	endpoint := scope.Target.InstanceEndpoint()
	body, domain := scope.Upstream(ctx, endpoint, instanceMaxBytes)
	if domain != nil {
		return InstanceStatus{}, domain
	}
	var status InstanceStatus
	if err := json.Unmarshal(body, &status); err != nil {
		return InstanceStatus{}, consolecore.NewError(consolecore.CodeConsoleError, "The instance status response could not be read.", string(scope.ID), consolecore.Details{}, diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: "instance"}))
	}
	if err := validateInstanceStatus(status, scope.InstanceID); err != nil {
		return InstanceStatus{}, invalidUpstreamResponse(scope.ObservationScopeID(), "instance", "instance status", err)
	}
	status.TargetScopeID = string(scope.ID)
	if domain := scope.RequireCurrent(); domain != nil {
		return InstanceStatus{}, domain
	}
	return status, nil
}

func (service *Service) ListSkills(ctx context.Context, scope target.Scope, request ListRequest) (Page[SkillSummary], *consolecore.Error) {
	pageSize, domain := clampPageSize(request.PageSize)
	if domain != nil {
		return Page[SkillSummary]{}, domain
	}
	endpoint := buildCollectionURL(scope.Target.SkillsEndpoint(), request.Cursor, pageSize)
	body, domain := scope.Upstream(ctx, endpoint, collectionMaxBytes)
	if domain != nil {
		return Page[SkillSummary]{}, domain
	}
	var page Page[SkillSummary]
	if err := json.Unmarshal(body, &page); err != nil {
		return Page[SkillSummary]{}, consolecore.NewError(consolecore.CodeConsoleError, "The skills response could not be read.", string(scope.ID), consolecore.Details{}, diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: "skills.list"}))
	}
	if err := validatePage(page, validateSkillSummary); err != nil {
		return Page[SkillSummary]{}, invalidUpstreamResponse(scope.ObservationScopeID(), "skills.list", "skills", err)
	}
	page.TargetScopeID = string(scope.ID)
	if domain := scope.RequireCurrent(); domain != nil {
		return Page[SkillSummary]{}, domain
	}
	return page, nil
}

func (service *Service) GetSkill(ctx context.Context, scope target.Scope, registeredName string) (SkillDetail, *consolecore.Error) {
	if registeredName == "" {
		return SkillDetail{}, consolecore.NewError(consolecore.CodeInvalidArgument, "A skill name is required.", string(scope.ID), consolecore.Details{}, nil)
	}
	endpoint := scope.Target.SkillEndpoint(registeredName)
	body, domain := scope.Upstream(ctx, endpoint, skillDetailMaxBytes)
	if domain != nil {
		return SkillDetail{}, domain
	}
	var detail SkillDetail
	if err := json.Unmarshal(body, &detail); err != nil {
		return SkillDetail{}, consolecore.NewError(consolecore.CodeConsoleError, "The skill detail response could not be read.", string(scope.ID), consolecore.Details{}, diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: "skills.get"}))
	}
	if err := validateSkillDetail(detail, registeredName); err != nil {
		return SkillDetail{}, invalidUpstreamResponse(scope.ObservationScopeID(), "skills.get", "skill detail", err)
	}
	detail.TargetScopeID = string(scope.ID)
	if domain := scope.RequireCurrent(); domain != nil {
		return SkillDetail{}, domain
	}
	return detail, nil
}

type ExecutionObservation interface {
	ObservationAddress() applicationclient.Address
	ObservationScopeID() string
	Upstream(context.Context, string, int64) ([]byte, *consolecore.Error)
	RequireCurrent() *consolecore.Error
}

func (service *Service) ListActiveExecutions(ctx context.Context, scope ExecutionObservation, request ListRequest) (ActivePage, *consolecore.Error) {
	pageSize, domain := clampPageSize(request.PageSize)
	if domain != nil {
		return ActivePage{}, domain
	}
	endpoint := buildCollectionURL(scope.ObservationAddress().ActiveExecutionsEndpoint(), request.Cursor, pageSize)
	body, domain := scope.Upstream(ctx, endpoint, collectionMaxBytes)
	if domain != nil {
		return ActivePage{}, domain
	}
	if err := validateActivePageJSON(body); err != nil {
		return ActivePage{}, invalidUpstreamResponse(scope.ObservationScopeID(), "executions.list", "active executions", err)
	}
	var page ActivePage
	if err := json.Unmarshal(body, &page); err != nil {
		return ActivePage{}, consolecore.NewError(consolecore.CodeConsoleError, "The active executions response could not be read.", scope.ObservationScopeID(), consolecore.Details{}, diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: "executions.list"}))
	}
	if err := validatePage(page.Page, validateActiveExecution); err != nil {
		return ActivePage{}, invalidUpstreamResponse(scope.ObservationScopeID(), "executions.list", "active executions", err)
	}
	page.TargetScopeID = scope.ObservationScopeID()
	for index := range page.Items {
		page.Items[index].TargetScopeID = page.TargetScopeID
	}
	if domain := scope.RequireCurrent(); domain != nil {
		return ActivePage{}, domain
	}
	return page, nil
}

func (service *Service) GetActiveExecution(ctx context.Context, scope ExecutionObservation, sessionId string) (ActiveExecution, *consolecore.Error) {
	if sessionId == "" {
		return ActiveExecution{}, consolecore.NewError(consolecore.CodeInvalidArgument, "A session ID is required.", scope.ObservationScopeID(), consolecore.Details{}, nil)
	}
	endpoint := scope.ObservationAddress().ActiveExecutionEndpoint(sessionId)
	body, domain := scope.Upstream(ctx, endpoint, activeExecutionDetailMaxBytes)
	if domain != nil {
		return ActiveExecution{}, domain
	}
	if err := validateActiveExecutionJSON(body); err != nil {
		return ActiveExecution{}, invalidUpstreamResponse(scope.ObservationScopeID(), "executions.get", "active execution detail", err)
	}
	var execution ActiveExecution
	if err := json.Unmarshal(body, &execution); err != nil {
		return ActiveExecution{}, consolecore.NewError(consolecore.CodeConsoleError, "The active execution detail response could not be read.", scope.ObservationScopeID(), consolecore.Details{}, diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: "executions.get"}))
	}
	if err := validateActiveExecution(execution); err != nil || execution.SessionID != sessionId {
		if err == nil {
			err = errors.New("session ID does not match the requested resource")
		}
		return ActiveExecution{}, invalidUpstreamResponse(scope.ObservationScopeID(), "executions.get", "active execution detail", err)
	}
	execution.TargetScopeID = scope.ObservationScopeID()
	if domain := scope.RequireCurrent(); domain != nil {
		return ActiveExecution{}, domain
	}
	return execution, nil
}

func (service *Service) ListTraces(ctx context.Context, scope target.Scope, request ListRequest) (Page[Trace], *consolecore.Error) {
	pageSize, domain := clampPageSize(request.PageSize)
	if domain != nil {
		return Page[Trace]{}, domain
	}
	endpoint := buildCollectionURL(scope.Target.TracesEndpoint(), request.Cursor, pageSize)
	body, domain := scope.Upstream(ctx, endpoint, collectionMaxBytes)
	if domain != nil {
		return Page[Trace]{}, domain
	}
	var page Page[Trace]
	if err := json.Unmarshal(body, &page); err != nil {
		return Page[Trace]{}, consolecore.NewError(consolecore.CodeConsoleError, "The traces response could not be read.", string(scope.ID), consolecore.Details{}, diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: "traces.list"}))
	}
	if err := validatePage(page, validateTrace); err != nil {
		return Page[Trace]{}, invalidUpstreamResponse(scope.ObservationScopeID(), "traces.list", "traces", err)
	}
	page.TargetScopeID = string(scope.ID)
	for index := range page.Items {
		page.Items[index].TargetScopeID = string(scope.ID)
	}
	if domain := scope.RequireCurrent(); domain != nil {
		return Page[Trace]{}, domain
	}
	return page, nil
}

func (service *Service) GetTrace(ctx context.Context, scope ExecutionObservation, traceId string) (Trace, *consolecore.Error) {
	if traceId == "" {
		return Trace{}, consolecore.NewError(consolecore.CodeInvalidArgument, "A trace ID is required.", scope.ObservationScopeID(), consolecore.Details{}, nil)
	}
	endpoint := scope.ObservationAddress().TraceEndpoint(traceId)
	body, domain := scope.Upstream(ctx, endpoint, traceDetailMaxBytes)
	if domain != nil {
		return Trace{}, domain
	}
	var trace Trace
	if err := json.Unmarshal(body, &trace); err != nil {
		return Trace{}, consolecore.NewError(consolecore.CodeConsoleError, "The trace detail response could not be read.", scope.ObservationScopeID(), consolecore.Details{}, diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: "traces.get"}))
	}
	if err := validateTrace(trace); err != nil || trace.TraceID != traceId {
		if err == nil {
			err = errors.New("trace ID does not match the requested resource")
		}
		return Trace{}, invalidUpstreamResponse(scope.ObservationScopeID(), "traces.get", "trace detail", err)
	}
	trace.TargetScopeID = scope.ObservationScopeID()
	if domain := scope.RequireCurrent(); domain != nil {
		return Trace{}, domain
	}
	return trace, nil
}

func clampPageSize(requested int) (int, *consolecore.Error) {
	if requested < 0 {
		return 0, consolecore.NewError(consolecore.CodeInvalidArgument, "Page size must not be negative.", "", consolecore.Details{}, nil)
	}
	if requested == 0 {
		return defaultPageSize, nil
	}
	if requested > maxPageSize {
		return maxPageSize, nil
	}
	return requested, nil
}

func buildCollectionURL(base, cursor string, pageSize int) string {
	params := url.Values{}
	params.Set("pageSize", fmt.Sprintf("%d", pageSize))
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	if strings.Contains(base, "?") {
		return base + "&" + params.Encode()
	}
	return base + "?" + params.Encode()
}

func invalidUpstreamResponse(scopeID string, endpoint, resource string, err error) *consolecore.Error {
	return consolecore.NewError(
		consolecore.CodeConsoleError,
		"The "+resource+" response was invalid.",
		scopeID,
		consolecore.Details{},
		diagnostics.Annotate(err, diagnostics.Facts{Cause: "response_decode", Endpoint: endpoint}),
	)
}

func validateInstanceStatus(status InstanceStatus, expectedInstanceID string) error {
	if status.InstanceID == "" || status.InstanceID != expectedInstanceID {
		return errors.New("instance ID is missing or does not match the response header")
	}
	if status.ConsoleCompatibilityVersion == "" || status.ObservedAt.IsZero() {
		return errors.New("compatibility version or observation time is missing")
	}
	if status.RegisteredSkillCount < 0 || status.ActiveExecutionCount < 0 || status.CatalogedTraceCount < 0 {
		return errors.New("instance counts must not be negative")
	}
	if status.TracePersistencePolicy == "" || status.CompletionGraceTtl == "" || status.TraceCatalogMetadataTtl == "" {
		return errors.New("retention metadata is missing")
	}
	return nil
}

func validatePage[T any](page Page[T], validateItem func(T) error) error {
	if page.Items == nil || page.ObservedAt.IsZero() {
		return errors.New("items or observation time is missing")
	}
	if page.HasMore {
		if page.NextCursor == nil || *page.NextCursor == "" {
			return errors.New("a continuing page must provide a next cursor")
		}
	} else if page.NextCursor != nil {
		return errors.New("a final page must not provide a next cursor")
	}
	for _, item := range page.Items {
		if err := validateItem(item); err != nil {
			return err
		}
	}
	return nil
}

func validateSkillSummary(skill SkillSummary) error {
	if !skillidentity.ValidQualified(skill.RegisteredName, skill.Namespace, skill.LocalName) {
		return errors.New("skill identity is missing")
	}
	if skill.Kind != "YAML" && skill.Kind != "JAVA" {
		return errors.New("invalid skill kind")
	}
	switch skill.Declaration {
	case "YAML":
		if strings.TrimSpace(skill.SourcePath) == "" {
			return errors.New("YAML declaration requires sourcePath")
		}
		if skill.Kind == "JAVA" {
			if strings.TrimSpace(skill.ExecutorName) == "" {
				return errors.New("executor declaration requires executorName")
			}
		} else if skill.ExecutorName != "" || skill.BeanName != "" || skill.Method != "" {
			return errors.New("model declaration forbids Java locations")
		}
	case "SKILL_METHOD":
		if skill.Kind != "JAVA" || skill.SourcePath != "" || skill.ExecutorName != "" {
			return errors.New("invalid SkillMethod declaration")
		}
	default:
		return errors.New("invalid skill declaration")
	}
	if skill.Kind == "JAVA" && (strings.TrimSpace(skill.BeanName) == "" || strings.TrimSpace(skill.Method) == "") {
		return errors.New("Java execution requires beanName and method")
	}
	return nil
}

func validateSkillDetail(skill SkillDetail, requestedName string) error {
	if skill.OutputSchema != nil {
		var schema map[string]json.RawMessage
		if err := json.Unmarshal([]byte(*skill.OutputSchema), &schema); err != nil || schema == nil {
			return errors.New("outputSchema must be JSON object text or null")
		}
	}
	if err := validateSkillSummary(SkillSummary{RegisteredName: skill.RegisteredName, Namespace: skill.Namespace, LocalName: skill.LocalName,
		Kind: skill.Kind, Declaration: skill.Declaration, ExecutorName: skill.ExecutorName, SourcePath: skill.SourcePath, BeanName: skill.BeanName, Method: skill.Method}); err != nil {
		return err
	}
	if skill.RegisteredName != requestedName {
		return errors.New("registered name does not match the requested resource")
	}
	if skill.Declaration == "YAML" && skill.Yaml == "" {
		return errors.New("skill YAML is missing")
	}
	if skill.Declaration == "SKILL_METHOD" && skill.Yaml != "" {
		return errors.New("SkillMethod declaration must not contain YAML")
	}
	return nil
}

func validateActiveExecution(execution ActiveExecution) error {
	if execution.SessionID == "" || execution.TraceID == "" || execution.EntrySkill == "" || execution.GenerationID == "" || !skillidentity.ValidCapture(execution.EntrySkill, execution.EntryNamespace, execution.GenerationID, execution.NamespaceGenerationIDs) {
		return errors.New("execution identity is missing")
	}
	if execution.StartedAt.IsZero() || execution.UpdatedAt.IsZero() ||
		execution.UpdatedAt.Before(execution.StartedAt) {
		return errors.New("execution timestamps are missing or inconsistent")
	}
	if execution.LastCanonicalSequence < 0 || execution.ElapsedMillis < 0 ||
		execution.Status == "" || execution.Phase == "" || execution.ActiveBranches == nil {
		return errors.New("execution state is incomplete or invalid")
	}
	if err := validateActiveBranches(execution.ActiveBranches); err != nil {
		return err
	}
	usage := execution.Usage
	if usage.SkillInvocations < 0 || usage.ToolInvocations < 0 || usage.LinterRetries < 0 ||
		usage.ModelCalls < 0 || usage.ProviderAttempts < 0 || usage.PromptUnits < 0 ||
		usage.CompletionUnits < 0 || usage.UsageUnits < 0 || usage.ExactModelResponses < 0 ||
		usage.HeuristicModelResponses < 0 || usage.UnavailableModelResponses < 0 {
		return errors.New("execution usage must not be negative")
	}
	limits := execution.ConfiguredLimits
	if limits.MaxSkillInvocations < 0 || limits.MaxToolInvocations < 0 || limits.MaxLinterRetries < 0 ||
		limits.MaxModelCalls < 0 || limits.MaxProviderAttempts < 0 || limits.MaxUsageUnits < 0 {
		return errors.New("execution configured limits must not be negative")
	}
	return nil
}

var requiredUsageMembers = []string{
	"skillInvocations", "toolInvocations", "linterRetries", "modelCalls", "providerAttempts",
	"promptUnits", "completionUnits", "usageUnits", "exactModelResponses", "heuristicModelResponses",
	"unavailableModelResponses",
}

var requiredLimitMembers = []string{
	"maxSkillInvocations", "maxToolInvocations", "maxLinterRetries", "maxModelCalls",
	"maxProviderAttempts", "maxUsageUnits",
}

func validateActivePageJSON(body []byte) error {
	var page struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return err
	}
	for index, item := range page.Items {
		if err := validateActiveExecutionJSON(item); err != nil {
			return fmt.Errorf("item %d: %w", index, err)
		}
	}
	return nil
}

func validateActiveExecutionJSON(body []byte) error {
	var execution map[string]json.RawMessage
	if err := json.Unmarshal(body, &execution); err != nil {
		return err
	}
	for _, legacy := range []string{"activePath", "totalFrameDepth", "activePathTruncated"} {
		if _, present := execution[legacy]; present {
			return fmt.Errorf("legacy active-execution field %s is not supported", legacy)
		}
	}
	if err := requireNonnegativeIntegerMembers(execution["usage"], "usage", requiredUsageMembers); err != nil {
		return err
	}
	if err := requireNonnegativeIntegerMembers(execution["configuredLimits"], "configuredLimits", requiredLimitMembers); err != nil {
		return err
	}
	return requireActiveBranches(execution["activeBranches"])
}

func requireActiveBranches(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return errors.New("activeBranches is missing")
	}
	var branches []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &branches); err != nil || branches == nil {
		return errors.New("activeBranches must be an array")
	}
	assignmentMembers := []string{"planId", "taskId", "stepNumber", "parallelGroup", "effectiveConcurrency"}
	for branchIndex, branch := range branches {
		if len(branch) != len(assignmentMembers)+1 {
			return fmt.Errorf("activeBranches[%d] contains non-canonical fields", branchIndex)
		}
		for _, name := range assignmentMembers {
			if _, ok := branch[name]; !ok {
				return fmt.Errorf("activeBranches[%d].%s is missing", branchIndex, name)
			}
		}
		pathRaw, ok := branch["path"]
		if !ok || string(pathRaw) == "null" {
			return fmt.Errorf("activeBranches[%d].path is missing", branchIndex)
		}
		var path []map[string]json.RawMessage
		if err := json.Unmarshal(pathRaw, &path); err != nil || path == nil {
			return fmt.Errorf("activeBranches[%d].path must be an array", branchIndex)
		}
		for pathIndex, entry := range path {
			for _, name := range []string{"frameId", "frameType", "route"} {
				value, present := entry[name]
				if !present || string(value) == "null" {
					return fmt.Errorf("activeBranches[%d].path[%d].%s is missing", branchIndex, pathIndex, name)
				}
				var text string
				if err := json.Unmarshal(value, &text); err != nil || strings.TrimSpace(text) == "" {
					return fmt.Errorf("activeBranches[%d].path[%d].%s must be a nonblank string", branchIndex, pathIndex, name)
				}
			}
			if len(entry) != 3 {
				return fmt.Errorf("activeBranches[%d].path[%d] contains non-canonical fields", branchIndex, pathIndex)
			}
		}
	}
	return nil
}

func validateActiveBranches(branches []ActiveBranch) error {
	if len(branches) == 0 {
		return nil
	}
	if len(branches[0].Path) == 0 {
		return errors.New("active branch path must not be empty")
	}
	root := branches[0].Path[0]
	if root.FrameType != "ROOT_MISSION" {
		return errors.New("active branch path must begin at the root mission")
	}
	leaves := map[string]struct{}{}
	definitions := map[string]FramePathEntry{}
	parents := map[string]string{}
	for _, branch := range branches {
		if len(branch.Path) == 0 {
			return errors.New("active branch path must not be empty")
		}
		if branch.Path[0] != root {
			return errors.New("active branches must share one identical root definition")
		}
		assigned := branch.TaskID != nil
		completeAssignment := branch.PlanID != nil && branch.TaskID != nil && branch.StepNumber != nil && branch.EffectiveConcurrency != nil
		emptyAssignment := branch.PlanID == nil && branch.TaskID == nil && branch.StepNumber == nil && branch.ParallelGroup == nil && branch.EffectiveConcurrency == nil
		if !completeAssignment && !emptyAssignment {
			return errors.New("active branch assignment metadata must be all present or all null")
		}
		if assigned {
			if strings.TrimSpace(*branch.PlanID) == "" || strings.TrimSpace(*branch.TaskID) == "" || *branch.StepNumber <= 0 {
				return errors.New("active branch assignment metadata is invalid")
			}
			if branch.ParallelGroup != nil && strings.TrimSpace(*branch.ParallelGroup) == "" {
				return errors.New("active branch parallelGroup must be nonblank when present")
			}
			if *branch.EffectiveConcurrency && branch.ParallelGroup == nil {
				return errors.New("effectiveConcurrency true requires parallelGroup")
			}
		}
		leaf := branch.Path[len(branch.Path)-1].FrameID
		if _, exists := leaves[leaf]; exists {
			return errors.New("active branch leaf frameId must be unique")
		}
		leaves[leaf] = struct{}{}
		seen := map[string]struct{}{}
		for index, entry := range branch.Path {
			if strings.TrimSpace(entry.FrameID) == "" || strings.TrimSpace(entry.FrameType) == "" || strings.TrimSpace(entry.Route) == "" {
				return errors.New("active branch path entry is incomplete")
			}
			if !knownActiveFrameType(entry.FrameType) {
				return errors.New("active branch path entry frameType is unknown")
			}
			if _, exists := seen[entry.FrameID]; exists {
				return errors.New("active branch path must not repeat a frameId")
			}
			seen[entry.FrameID] = struct{}{}
			if existing, exists := definitions[entry.FrameID]; exists && existing != entry {
				return errors.New("shared active frame definitions must be identical")
			}
			definitions[entry.FrameID] = entry
			if index > 0 {
				parent := branch.Path[index-1].FrameID
				if existing, exists := parents[entry.FrameID]; exists && existing != parent {
					return errors.New("shared active frame prefixes must be coherent")
				}
				parents[entry.FrameID] = parent
			}
		}
	}
	return nil
}

func knownActiveFrameType(value string) bool {
	switch value {
	case "ROOT_MISSION", "SKILL_EXECUTION", "MODEL_CALL", "TOOL_INVOCATION", "RETRY", "PLANNING", "STEP_EXECUTION":
		return true
	default:
		return false
	}
}

func requireNonnegativeIntegerMembers(raw json.RawMessage, objectName string, names []string) error {
	if len(raw) == 0 || string(raw) == "null" {
		return fmt.Errorf("%s is missing", objectName)
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return fmt.Errorf("%s is invalid: %w", objectName, err)
	}
	for _, name := range names {
		valueRaw, ok := members[name]
		if !ok || string(valueRaw) == "null" {
			return fmt.Errorf("%s.%s is missing", objectName, name)
		}
		var value int
		if err := json.Unmarshal(valueRaw, &value); err != nil || value < 0 {
			return fmt.Errorf("%s.%s must be a nonnegative integer", objectName, name)
		}
	}
	return nil
}

func validateTrace(trace Trace) error {
	if trace.TraceID == "" || trace.SessionID == "" || trace.EntrySkill == "" || trace.GenerationID == "" || trace.Outcome == "" || !skillidentity.ValidCapture(trace.EntrySkill, trace.EntryNamespace, trace.GenerationID, trace.NamespaceGenerationIDs) ||
		trace.PersistencePolicy == "" {
		return errors.New("trace identity or state is missing")
	}
	if trace.FinalizedAt.IsZero() || trace.ApplicationTraceExpiresAt.IsZero() ||
		trace.ApplicationTraceExpiresAt.Before(trace.FinalizedAt) || trace.SizeBytes < 0 {
		return errors.New("trace timestamps or size are invalid")
	}
	return nil
}
