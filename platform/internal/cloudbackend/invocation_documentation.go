package cloudbackend

import (
	"context"
	"errors"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
)

var errInvocationDocumentationUnavailable = errors.New("Invocation documentation is unavailable. Retry the request.")

func (backend *Backend) InvocationDocumentation(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string) (openAPIDocument, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, CallerPermission)
	if err != nil {
		return openAPIDocument{}, err
	}
	read, cancelRead := context.WithTimeout(ctx, engineObservationTimeout)
	defer cancelRead()
	query, cancelQuery := context.WithTimeout(read, reportSQLTimeout)
	var published bool
	err = state.DB.QueryRowContext(query, `SELECT EXISTS (SELECT 1`+confirmedPublicationOrigin+
		` AND a.history_id = $2)`, app.Namespace, app.historyID).Scan(&published)
	cancelQuery()
	if err != nil {
		return openAPIDocument{}, errInvocationDocumentationUnavailable
	}
	var catalog applicationclient.NamespaceCatalog
	if !published {
		if err := backend.checkDocumentationConsole(read); err != nil {
			return openAPIDocument{}, errInvocationDocumentationUnavailable
		}
	} else {
		catalog, err = backend.readServingCatalog(read, app.Namespace)
		if err != nil || catalog.PublicationVersion == nil {
			return openAPIDocument{}, errInvocationDocumentationUnavailable
		}
	}
	if err := state.Applications.requireSameCreation(read, app); err != nil {
		if errors.Is(err, ErrApplicationNotFound) {
			return openAPIDocument{}, err
		}
		return openAPIDocument{}, errInvocationDocumentationUnavailable
	}
	return invocationOpenAPI(app.Namespace, catalog), nil
}

type openAPIObject map[string]any

type openAPIDocument struct {
	OpenAPI            string                   `json:"openapi"`
	Info               openAPIObject            `json:"info"`
	Paths              map[string]openAPIObject `json:"paths"`
	Components         openAPIObject            `json:"components,omitempty"`
	PublicationVersion *string                  `json:"x-loomspan-publication-version,omitempty"`
}

func invocationOpenAPI(namespace string, catalog applicationclient.NamespaceCatalog) openAPIDocument {
	document := openAPIDocument{
		OpenAPI: "3.1.0", Info: openAPIObject{"title": "Loomspan Cloud invocation", "version": "1"},
		Paths: make(map[string]openAPIObject), PublicationVersion: catalog.PublicationVersion,
	}
	if catalog.PublicationVersion == nil {
		document.Info["description"] = "This application has no published skills yet."
		return document
	}
	if len(catalog.Entries) == 0 {
		document.Info["description"] = "This publication has no callable skills."
		return document
	}

	assertion := openAPIObject{
		"type": "object", "required": []string{"subject", "roles"},
		"description": "Required with an integration key. Ignored for signed-in users.",
		"properties": openAPIObject{
			"subject": openAPIObject{"type": "string", "minLength": 1},
			"roles":   openAPIObject{"type": "array", "items": openAPIObject{"type": "string"}},
		},
	}
	variants := make([]openAPIObject, 0, len(catalog.Entries))
	skills := make([]string, 0, len(catalog.Entries))
	for _, entry := range catalog.Entries {
		variant := openAPIObject{
			"type": "object", "required": []string{"skill", "input"},
			"description": entry.Description, "x-loomspan-access-policy": entry.AccessPolicy,
			"properties": openAPIObject{
				"skill": openAPIObject{"type": "string", "const": entry.LocalName},
				"input": entry.InputSchema, "caller": assertion,
			},
		}
		if entry.OutputSchema != nil {
			variant["x-loomspan-output-schema"] = entry.OutputSchema
		}
		variants = append(variants, variant)
		skills = append(skills, entry.LocalName)
	}

	path := createApplicationPath + "/" + namespace + "/invoke"
	const bearerScheme = "cloudBearer"
	document.Components = openAPIObject{
		"securitySchemes": openAPIObject{bearerScheme: openAPIObject{"type": "http", "scheme": "bearer"}},
	}
	document.Paths[path] = openAPIObject{"post": openAPIObject{
		"operationId": "invokeSkill",
		"description": "Invoke a published skill with a signed-in user credential or a key scoped to this application.",
		"security":    []openAPIObject{{bearerScheme: []string{}}},
		"requestBody": openAPIObject{
			"required": true,
			"content": openAPIObject{
				"application/json":    openAPIObject{"schema": openAPIObject{"oneOf": variants}},
				"multipart/form-data": invocationMultipartOpenAPI(skills, assertion),
			},
		},
		"responses": invocationOpenAPIResponses(),
	}}
	return document
}

func invocationMultipartOpenAPI(skills []string, assertion openAPIObject) openAPIObject {
	metadata := openAPIObject{
		"type": "object", "required": []string{"skill", "input"},
		"properties": openAPIObject{
			"skill":  openAPIObject{"type": "string", "enum": skills},
			"input":  openAPIObject{"type": "object", "description": "Ordinary arguments. Mapped files fill omitted input values."},
			"caller": assertion,
			"files": openAPIObject{
				"type": "array", "maxItems": 25,
				"items": openAPIObject{"type": "object", "required": []string{"part", "path"}, "properties": openAPIObject{
					"part": openAPIObject{"type": "string", "description": "Name of the corresponding binary part."},
					"path": openAPIObject{"type": "string", "description": "JSON Pointer relative to input."},
				}},
			},
		},
	}
	return openAPIObject{
		"schema": openAPIObject{
			"type": "object", "required": []string{"request"},
			"description": "Send one JSON request part and up to 25 binary file parts. The complete multipart body limit is 20,971,520 bytes.",
			"properties":  openAPIObject{"request": metadata},
			"additionalProperties": openAPIObject{
				"type": "string", "format": "binary",
				"description": "A named binary part with a filename and content type.",
			},
		},
		"encoding": openAPIObject{"request": openAPIObject{"contentType": "application/json"}},
	}
}

func invocationOpenAPIResponses() openAPIObject {
	return openAPIObject{
		"200": openAPIObject{
			"description": "The skill's result. Execution view is included when enabled, with null if unavailable.",
			"content": openAPIObject{"application/json": openAPIObject{"schema": openAPIObject{
				"type": "object", "required": []string{"result"},
				"properties": openAPIObject{
					"result":        openAPIObject{"type": "string"},
					"sessionId":     openAPIObject{"type": "string"},
					"executionView": openAPIObject{"type": []string{"object", "null"}},
				},
			}}},
		},
		"default": openAPIObject{
			"description": "Invocation failure. Session ID is available after a session starts. Debug and diagnosis are supplied when execution views are enabled.",
		},
	}
}
