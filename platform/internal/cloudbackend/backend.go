package cloudbackend

import (
	"io/fs"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/loomspan/loomspan-cloud/platform/internal/webhost"
)

// Backend owns the in-process Full Cloud components. The caller owns serving
// its handler and the process lifetime.
type Backend struct {
	api              *cloudAPI
	proxy            *consoleProxy
	placement        *placementController
	router           *invocationRouter
	runtime          atomic.Pointer[RuntimeState]
	browser          http.Handler
	diagnosticRelays diagnosticRelayAdmissions
}

func New() *Backend {
	proxy := &consoleProxy{expectedVersion: release.FrameworkCompatibilityVersion()}
	placement := &placementController{proxy: proxy}
	router := &invocationRouter{proxy: proxy}
	backend := &Backend{
		api:       &cloudAPI{routes: http.NewServeMux(), proxy: proxy, placement: placement, router: router},
		proxy:     proxy,
		placement: placement,
		router:    router,
	}
	backend.api.routes.HandleFunc("POST "+createApplicationPath, backend.createApplication)
	backend.api.routes.HandleFunc("GET "+createApplicationPath, backend.listApplications)
	backend.api.routes.HandleFunc("DELETE "+deleteApplicationPath, backend.deleteApplication)
	backend.api.routes.HandleFunc("GET "+applicationDocumentationPath, backend.readInvocationDocumentation)
	backend.api.routes.HandleFunc("POST "+savedUploadsPath, backend.importSavedUpload)
	backend.api.routes.HandleFunc("GET "+savedUploadsPath, backend.listSavedUploads)
	backend.api.routes.HandleFunc("GET "+diagnosticExecutionsPath, backend.listDiagnosticExecutions)
	backend.api.routes.HandleFunc("GET "+diagnosticExecutionPath, backend.getDiagnosticExecution)
	backend.api.routes.HandleFunc("GET "+diagnosticActivityPath, backend.getDiagnosticActivity)
	backend.api.routes.HandleFunc("POST "+diagnosticStreamPath, backend.streamDiagnosticActivity)
	backend.api.routes.HandleFunc("GET "+savedUploadItemPath, backend.inspectSavedUpload)
	backend.api.routes.HandleFunc("GET "+savedUploadRawPath, backend.downloadSavedUpload)
	backend.api.routes.HandleFunc("DELETE "+savedUploadItemPath, backend.deleteSavedUpload)
	backend.api.routes.HandleFunc("POST "+savedUploadAnalysisPath, backend.savedUploadAnalysis)
	backend.api.routes.HandleFunc("GET "+retainedRunsPath, backend.listRetainedRuns)
	backend.api.routes.HandleFunc("GET "+retainedRunPath, backend.inspectRetainedRun)
	backend.api.routes.HandleFunc("GET "+retainedRunRawPath, backend.downloadRetainedRun)
	backend.api.routes.HandleFunc("POST "+retainedRunAnalysisPath, backend.retainedRunAnalysis)
	backend.api.routes.HandleFunc("GET "+applicationMembersPath, backend.listApplicationMembers)
	backend.api.routes.HandleFunc("PUT "+applicationMembersPath, backend.setApplicationMember)
	backend.api.routes.HandleFunc("DELETE "+applicationMembersPath, backend.removeApplicationMember)
	backend.api.routes.HandleFunc("GET "+applicationSkillRolesPath, backend.listApplicationSkillRoles)
	backend.api.routes.HandleFunc("PUT "+applicationSkillRolesPath, backend.editApplicationSkillRole)
	backend.api.routes.HandleFunc("DELETE "+applicationSkillRolesPath, backend.editApplicationSkillRole)
	backend.api.routes.HandleFunc("GET "+applicationSkillRoleGrantsPath, backend.listApplicationSkillRoleGrants)
	backend.api.routes.HandleFunc("PUT "+applicationSkillRoleGrantsPath, backend.editApplicationSkillRoleGrant)
	backend.api.routes.HandleFunc("DELETE "+applicationSkillRoleGrantsPath, backend.editApplicationSkillRoleGrant)
	backend.api.routes.HandleFunc("GET "+applicationIntegrationsPath, backend.listApplicationIntegrations)
	backend.api.routes.HandleFunc("POST "+applicationIntegrationsPath, backend.createApplicationIntegration)
	backend.api.routes.HandleFunc("POST "+applicationIntegrationKeysPath, backend.issueApplicationIntegrationKey)
	backend.api.routes.HandleFunc("DELETE "+applicationIntegrationKeyPath, backend.revokeApplicationIntegrationKey)
	backend.api.routes.HandleFunc("POST "+stageApplicationPath, backend.stageApplication)
	backend.api.routes.HandleFunc("POST "+promotionApplicationPath, backend.promotePublication)
	backend.api.routes.HandleFunc("POST "+validateApplicationPath, backend.validateApplication)
	backend.api.routes.HandleFunc("POST "+publishApplicationPath, backend.publishApplication)
	backend.api.routes.HandleFunc("POST "+restartApplicationPath, backend.restartApplication)
	backend.api.routes.HandleFunc("GET "+publicationRequestPath, backend.publicationRequest)
	backend.api.routes.HandleFunc("GET "+applicationStatusPath, backend.readApplicationStatus)
	backend.api.routes.HandleFunc("GET "+applicationQuotasPath, backend.readApplicationQuotas)
	backend.api.routes.HandleFunc("GET "+latestOperationPath, backend.readLatestOperation)
	backend.api.routes.HandleFunc("GET "+packHistoryPath, backend.listRetainedPacks)
	backend.api.routes.HandleFunc("GET "+packDownloadPath, backend.downloadRetainedPack)
	backend.api.routes.HandleFunc("GET "+operationsLogPath, backend.readApplicationOperationsLog)
	backend.api.routes.HandleFunc("GET "+invocationHistoryPath, backend.readApplicationInvocationHistory)
	backend.api.routes.HandleFunc("POST "+invokeApplicationPath, backend.invokeApplication)
	backend.api.routes.HandleFunc("GET "+applicationVariablesPath, backend.listApplicationVariables)
	backend.api.routes.HandleFunc("PUT "+applicationVariablesPath, backend.setApplicationVariable)
	backend.api.routes.HandleFunc("DELETE "+applicationVariablesPath, backend.removeApplicationVariable)
	backend.api.routes.HandleFunc("PUT "+tracePolicyPath, backend.setApplicationTracePolicy)
	backend.api.routes.HandleFunc("PUT "+missionTimeoutPath, backend.setApplicationMissionTimeout)
	backend.api.routes.HandleFunc("PUT "+requestsSettingsPath, backend.setApplicationRequests)
	backend.api.routes.HandleFunc("GET "+executionViewsPath, backend.getApplicationExecutionViews)
	backend.api.routes.HandleFunc("PUT "+executionViewsPath, backend.setApplicationExecutionViews)
	backend.api.routes.HandleFunc("GET "+protectedResourcePath, backend.protectedResource)
	backend.api.routes.HandleFunc("GET "+mcpMetadataPath, backend.protectedResource)
	backend.api.routes.Handle(mcpPath, backend.newFullCloudMCP())
	backend.api.routes.HandleFunc("GET "+webhost.ProfilePath, backend.browserProfile)
	backend.api.routes.HandleFunc("GET "+browserSessionPath, backend.browserSession)
	return backend
}

// NewInCluster also owns the installed Pod watch and engine Console session.
func NewInCluster(files fs.FS) *Backend {
	backend := New()
	backend.browser = webhost.StaticHandler(files, backend.browserIssuerOrigin)
	backend.proxy.observer.source = inClusterPods
	backend.proxy.observer.newClient = backend.proxy.newMountedClient
	backend.proxy.observer.wait = waitFor
	return backend
}

func (backend *Backend) Handler() http.Handler {
	return http.HandlerFunc(backend.route)
}

type cloudAPI struct {
	routes    *http.ServeMux
	proxy     *consoleProxy
	placement *placementController
	router    *invocationRouter
}

type consoleProxy struct {
	expectedVersion string
	observer        engineObserver
	retained        atomic.Pointer[retainedRuns]
}

func (proxy *consoleProxy) newClient(address applicationclient.Address, policy applicationclient.NetworkPolicy) (*applicationclient.Client, error) {
	return applicationclient.New(address, policy, proxy.expectedVersion)
}

type placementController struct {
	proxy              *consoleProxy
	restoreMu          sync.Mutex
	restoreDiagnostics map[string]*restoreDiagnostic
}

type invocationRouter struct {
	proxy *consoleProxy
}
