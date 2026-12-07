//go:build http && miniapps

package httpserver

// mergeOpenAPIMiniAppsDoc adds the optional Mini Assistants contract only when the
// binary is built with the feature tag. Keep this fragment deliberately close
// to the route registration so the lean HTTP build remains unchanged.
func mergeOpenAPIMiniAppsDoc(doc *map[string]interface{}) {
	if doc == nil {
		return
	}
	paths, _ := (*doc)["paths"].(map[string]interface{})
	if paths == nil {
		paths = make(map[string]interface{})
		(*doc)["paths"] = paths
	}
	jsonObject := func(ref string) map[string]interface{} {
		return map[string]interface{}{"$ref": "#/components/schemas/" + ref}
	}
	request := func(ref string) map[string]interface{} {
		return map[string]interface{}{"required": true, "content": map[string]interface{}{"application/json": map[string]interface{}{"schema": jsonObject(ref)}}}
	}
	response := func(description string, ref string) map[string]interface{} {
		value := map[string]interface{}{"description": description}
		if ref != "" {
			value["content"] = map[string]interface{}{"application/json": map[string]interface{}{"schema": jsonObject(ref)}}
		}
		return value
	}
	accepted := response("Asynchronous Mini Assistant operation", "MiniAppJob")
	accepted["headers"] = map[string]interface{}{"Location": map[string]interface{}{"schema": map[string]string{"type": "string"}}}
	paths["/foxxycode/capabilities"] = map[string]interface{}{"get": map[string]interface{}{
		"summary": "Report optional server capabilities", "operationId": "getFoxxyCodeCapabilities",
		"responses": map[string]interface{}{"200": response("Capability map", "Capabilities")},
	}}
	paths["/foxxycode/sessions/{id}/miniapps/distill"] = map[string]interface{}{"post": map[string]interface{}{
		"summary": "Start Mini Assistant distillation", "operationId": "startMiniAppDistillation",
		"parameters": []interface{}{miniAppsPathParameter("id", "Session id")}, "requestBody": request("MiniAppDistillRequest"),
		"responses": miniAppsResponses(accepted, response("Invalid or busy session", "ErrorEnvelope")),
	}}
	paths["/foxxycode/miniapp-distillations/{job_id}"] = map[string]interface{}{"get": map[string]interface{}{
		"summary": "Get distillation job", "operationId": "getMiniAppDistillation", "parameters": []interface{}{miniAppsPathParameter("job_id", "Distillation job id")},
		"responses": map[string]interface{}{"200": response("Distillation job", "MiniAppJob"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()},
	}}
	paths["/foxxycode/miniapp-distillations/{job_id}/events"] = miniAppsSSEPath("Stream distillation events", "streamMiniAppDistillationEvents", "job_id")
	paths["/foxxycode/miniapp-distillations/{job_id}/scenario"] = map[string]interface{}{"post": map[string]interface{}{
		"summary": "Confirm a distillation scenario", "operationId": "confirmMiniAppScenario", "parameters": []interface{}{miniAppsPathParameter("job_id", "Distillation job id")}, "requestBody": request("MiniAppScenarioRequest"),
		"responses": map[string]interface{}{"202": accepted, "400": errorResponseRef(), "404": errorResponseRef(), "409": errorResponseRef()},
	}}
	paths["/foxxycode/miniapp-distillations/{job_id}/cancel"] = miniAppsCancelPath("Cancel distillation", "cancelMiniAppDistillation", "job_id", "MiniAppJob")

	paths["/foxxycode/miniapps"] = map[string]interface{}{
		"get":  map[string]interface{}{"summary": "List Mini Assistants", "operationId": "listMiniApps", "responses": map[string]interface{}{"200": response("Mini Assistant catalog", "MiniAppCatalog")}},
		"post": map[string]interface{}{"summary": "Create a Mini Assistant draft", "operationId": "createMiniApp", "requestBody": request("MiniApp"), "responses": map[string]interface{}{"201": map[string]interface{}{"description": "Created draft", "headers": map[string]interface{}{"Location": map[string]interface{}{"schema": map[string]string{"type": "string"}, "description": "Path of the created draft"}}, "content": map[string]interface{}{"application/json": map[string]interface{}{"schema": jsonObject("MiniApp")}}}, "400": errorResponseRef(), "422": errorResponseRef()}},
	}
	paths["/foxxycode/miniapps/{id}"] = map[string]interface{}{
		"get":   map[string]interface{}{"summary": "Get a Mini Assistant draft", "operationId": "getMiniApp", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "responses": map[string]interface{}{"200": response("Mini Assistant", "MiniApp"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}},
		"patch": map[string]interface{}{"summary": "Patch Mini Assistant metadata", "operationId": "patchMiniApp", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "requestBody": request("MiniAppMetadataPatch"), "responses": map[string]interface{}{"200": response("Updated draft", "MiniApp"), "409": errorResponseRef(), "422": errorResponseRef()}},
	}
	paths["/foxxycode/miniapps/{id}/versions/{version}"] = map[string]interface{}{"get": map[string]interface{}{"summary": "Get an immutable Mini Assistant release", "operationId": "getMiniAppRelease", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id"), miniAppsPathParameter("version", "Release version")}, "responses": map[string]interface{}{"200": response("Released Mini Assistant", "MiniApp"), "400": errorResponseRef(), "404": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/draft"] = map[string]interface{}{
		"get": map[string]interface{}{"summary": "Get the current draft", "operationId": "getMiniAppDraft", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "responses": map[string]interface{}{"200": response("Mini Assistant draft", "MiniApp"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}},
		"put": map[string]interface{}{"summary": "Replace the current draft", "operationId": "replaceMiniAppDraft", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "requestBody": request("MiniApp"), "responses": map[string]interface{}{"200": response("Updated draft", "MiniApp"), "409": errorResponseRef(), "422": errorResponseRef()}},
	}
	paths["/foxxycode/miniapps/{id}/assistant"] = map[string]interface{}{"post": map[string]interface{}{
		"summary": "Ask the Mini Assistant editor assistant", "description": "Returns a validated draft proposal without saving it. The caller must review and replace the draft explicitly.",
		"operationId": "assistMiniAppDraft", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "requestBody": request("MiniAppAssistantRequest"),
		"responses": map[string]interface{}{"200": response("Assistant reply and proposed draft", "MiniAppAssistantResponse"), "400": errorResponseRef(), "404": errorResponseRef(), "409": errorResponseRef(), "422": errorResponseRef()},
	}}
	paths["/foxxycode/miniapps/{id}/authoring/source"] = map[string]interface{}{"get": map[string]interface{}{"summary": "Get private source evidence", "description": "Returns sanitized authoring evidence. Fixture file contents are omitted; `fixture_files` is a path, SHA-256, and size manifest.", "operationId": "getMiniAppSourceEvidence", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "responses": map[string]interface{}{"200": response("Source evidence", "MiniAppSourceEvidence"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/authoring/patches"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Generate repair proposals", "operationId": "createMiniAppRepairProposals", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "requestBody": request("MiniAppPatchRequest"), "responses": map[string]interface{}{"200": response("Repair proposals", "MiniAppPatchList"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/authoring/patches/{patch_id}/accept"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Accept a repair proposal", "operationId": "acceptMiniAppRepairProposal", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id"), miniAppsPathParameter("patch_id", "Repair proposal id")}, "responses": map[string]interface{}{"200": response("Updated draft", "MiniApp"), "404": errorResponseRef(), "409": errorResponseRef(), "422": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/validate"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Validate a Mini Assistant draft", "operationId": "validateMiniApp", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "responses": map[string]interface{}{"200": response("Validation report", "MiniAppValidationReport"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/sanitize"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Sanitize a Mini Assistant draft", "operationId": "sanitizeMiniApp", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "responses": map[string]interface{}{"200": response("Sanitization report", "MiniAppSanitizationReport"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/release"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Release a tested Mini Assistant", "operationId": "releaseMiniApp", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "requestBody": request("MiniAppReleaseRequest"), "responses": map[string]interface{}{"201": response("Released Mini Assistant", "MiniApp"), "409": errorResponseRef(), "422": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/commands"] = map[string]interface{}{"get": map[string]interface{}{
		"summary": "List the command profiles a Mini Assistant depends on", "description": "One row per embedded profile: declared binary, resolved path when installed, trust state on this machine, and detected package-manager install commands.",
		"operationId": "listMiniAppCommands", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")},
		"responses": map[string]interface{}{"200": response("Command profile statuses", "MiniAppCommandStatusList"), "404": errorResponseRef()},
	}}
	paths["/foxxycode/miniapps/{id}/commands/{name}/trust"] = map[string]interface{}{"post": map[string]interface{}{
		"summary": "Trust an embedded command profile on this machine", "description": "Records an approval binding the profile content hash to the binary path resolved right now. Requires the expected_hash returned by the command list. Editing the profile or moving the binary voids the approval.",
		"operationId": "trustMiniAppCommand", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id"), miniAppsPathParameter("name", "Command profile name")},
		"requestBody": request("MiniAppCommandTrustRequest"),
		"responses":   map[string]interface{}{"200": response("Updated status row", "MiniAppCommandStatus"), "400": errorResponseRef(), "404": errorResponseRef(), "409": errorResponseRef()},
	}}
	paths["/foxxycode/miniapps/{id}/commands/{name}/install"] = map[string]interface{}{"post": map[string]interface{}{
		"summary": "Install a command profile's binary via a package manager", "description": "Launches an async install using a manager DETECTED for the profile's declared coordinates; the request selects the manager id and can never name a package. Requires approved: true and the expected_hash returned by the command list.",
		"operationId": "installMiniAppCommand", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id"), miniAppsPathParameter("name", "Command profile name")},
		"requestBody": request("MiniAppCommandInstallRequest"),
		"responses":   map[string]interface{}{"202": response("Asynchronous install job", "MiniAppJob"), "400": errorResponseRef(), "404": errorResponseRef(), "409": errorResponseRef()},
	}}
	paths["/foxxycode/miniapp-command-installs/{job_id}"] = map[string]interface{}{"get": map[string]interface{}{
		"summary": "Get an install job", "operationId": "getMiniAppCommandInstall", "parameters": []interface{}{miniAppsPathParameter("job_id", "Install job id")},
		"responses": map[string]interface{}{"200": response("Install job", "MiniAppJob"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()},
	}}
	paths["/foxxycode/miniapp-command-installs/{job_id}/events"] = miniAppsSSEPath("Stream install events", "streamMiniAppCommandInstallEvents", "job_id")
	paths["/foxxycode/miniapps/{id}/runs"] = map[string]interface{}{"get": map[string]interface{}{"summary": "List Mini Assistant run history", "operationId": "listMiniAppRuns", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "responses": map[string]interface{}{"200": response("Run history", "MiniAppRunList"), "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}}}
	paths["/foxxycode/miniapps/{id}/test-runs"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Run the current draft for verification", "operationId": "startMiniAppTestRun", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id")}, "requestBody": request("MiniAppRunRequest"), "responses": miniAppsResponses(accepted, response("Invalid draft or input", "ErrorEnvelope"))}}
	paths["/foxxycode/miniapps/{id}/versions/{version}/runs"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Run an immutable Mini Assistant release", "operationId": "startMiniAppReleaseRun", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id"), miniAppsPathParameter("version", "Release version")}, "requestBody": request("MiniAppRunRequest"), "responses": miniAppsResponses(accepted, response("Invalid release or input", "ErrorEnvelope"))}}
	paths["/foxxycode/miniapp-runs/{run_id}"] = map[string]interface{}{"get": map[string]interface{}{"summary": "Get a Mini Assistant run or run job", "description": "Accepts either the persisted run_id or the async job id returned by a test/release run request. Job-shaped responses are returned until the run is persisted; use run_id for the persisted record.", "operationId": "getMiniAppRun", "parameters": []interface{}{miniAppsPathParameter("run_id", "Run or job id")}, "responses": map[string]interface{}{"200": map[string]interface{}{"description": "Run or asynchronous job status", "content": map[string]interface{}{"application/json": map[string]interface{}{"schema": map[string]interface{}{"anyOf": []interface{}{jsonObject("MiniAppRun"), jsonObject("MiniAppJob")}}}}}, "400": errorResponseRef(), "404": errorResponseRef(), "500": errorResponseRef()}}}
	runEventsPath := miniAppsSSEPath("Stream Mini Assistant run events", "streamMiniAppRunEvents", "run_id")
	if operation, ok := runEventsPath["get"].(map[string]interface{}); ok {
		operation["description"] = "Accepts either a persisted run_id or the async job id returned by a test/release run request."
	}
	paths["/foxxycode/miniapp-runs/{run_id}/events"] = runEventsPath
	paths["/foxxycode/miniapp-runs/{run_id}/confirmation"] = map[string]interface{}{"post": map[string]interface{}{"summary": "Answer a Mini Assistant confirmation", "operationId": "confirmMiniAppRun", "parameters": []interface{}{miniAppsPathParameter("run_id", "Run id")}, "requestBody": request("MiniAppConfirmationRequest"), "responses": map[string]interface{}{"202": accepted, "200": response("Cancelled run", "MiniAppJob"), "400": errorResponseRef(), "404": errorResponseRef(), "409": errorResponseRef(), "422": errorResponseRef()}}}
	paths["/foxxycode/miniapp-runs/{run_id}/cancel"] = miniAppsCancelPath("Cancel Mini Assistant run", "cancelMiniAppRun", "run_id", "MiniAppJob")

	paths["/foxxycode/miniapps/{id}/inputs/{input_id}/uploads"] = map[string]interface{}{"post": map[string]interface{}{
		"summary": "Upload one file for a declared Mini Assistant input", "operationId": "uploadMiniAppInput",
		"description": "Streams one multipart file (up to 256 MiB; 512 MiB staging quota per app). Uploads are bound to app, input, revision and optional immutable release version, expire after 24 hours, and resolve from {upload_id} values into isolated run workspace paths. Extension, sniffed media type and byte limits are enforced. Only the file part named file is accepted.",
		"parameters":  []interface{}{miniAppsPathParameter("id", "Mini Assistant id"), miniAppsPathParameter("input_id", "File input id"), map[string]interface{}{"name": "revision", "in": "query", "required": true, "schema": map[string]string{"type": "string"}}, map[string]interface{}{"name": "version", "in": "query", "schema": map[string]string{"type": "string"}}},
		"requestBody": map[string]interface{}{"required": true, "content": map[string]interface{}{"multipart/form-data": map[string]interface{}{"schema": map[string]interface{}{"type": "object", "required": []string{"file"}, "properties": map[string]interface{}{"file": map[string]string{"type": "string", "format": "binary"}}}}}},
		"responses":   map[string]interface{}{"201": response("Staged upload metadata", "MiniAppUpload"), "400": errorResponseRef(), "404": errorResponseRef(), "409": errorResponseRef(), "413": errorResponseRef(), "422": errorResponseRef()},
	}}
	paths["/foxxycode/miniapps/{id}/uploads/{upload_id}"] = map[string]interface{}{"delete": map[string]interface{}{"summary": "Remove a staged upload", "operationId": "deleteMiniAppUpload", "parameters": []interface{}{miniAppsPathParameter("id", "Mini Assistant id"), miniAppsPathParameter("upload_id", "Opaque upload id")}, "responses": map[string]interface{}{"204": map[string]string{"description": "Upload removed"}, "400": errorResponseRef(), "422": errorResponseRef()}}}
	paths["/foxxycode/miniapp-runs/{run_id}/files/{file_id}"] = map[string]interface{}{"get": map[string]interface{}{
		"summary": "Download a declared file result from a successful persisted run", "operationId": "downloadMiniAppRunFile",
		"description": "Accepts the persisted run_id and opaque file id from run.files. Confined opens and SHA-256 verification reject symlinks, changed files and arbitrary paths. Private, no-store, nosniff. Inline display is limited to sniffed audio, video and raster image content. Bearer authentication is the same as other API routes; clients may fetch an authenticated blob for previews.",
		"parameters":  []interface{}{miniAppsPathParameter("run_id", "Persisted run id"), miniAppsPathParameter("file_id", "Opaque file result id"), map[string]interface{}{"name": "inline", "in": "query", "schema": map[string]interface{}{"type": "string", "enum": []string{"1"}}}},
		"responses":   map[string]interface{}{"200": map[string]interface{}{"description": "Result file", "content": map[string]interface{}{"application/octet-stream": map[string]interface{}{"schema": map[string]string{"type": "string", "format": "binary"}}}}, "206": map[string]string{"description": "Partial result file"}, "304": map[string]string{"description": "Not modified"}, "404": errorResponseRef(), "416": map[string]string{"description": "Invalid byte range"}},
	}}

	components, _ := (*doc)["components"].(map[string]interface{})
	if components == nil {
		components = make(map[string]interface{})
		(*doc)["components"] = components
	}
	schemas, _ := components["schemas"].(map[string]interface{})
	if schemas == nil {
		schemas = make(map[string]interface{})
		components["schemas"] = schemas
	}
	for name, schema := range miniAppsSchemas() {
		schemas[name] = schema
	}
}

func miniAppsPathParameter(name, description string) map[string]interface{} {
	return map[string]interface{}{"name": name, "in": "path", "required": true, "schema": map[string]string{"type": "string"}, "description": description}
}

func miniAppsResponses(accepted, invalid map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{"202": accepted, "400": invalid, "404": errorResponseRef(), "409": errorResponseRef(), "422": errorResponseRef(), "500": errorResponseRef()}
}

func miniAppsCancelPath(summary, operationID, param, ref string) map[string]interface{} {
	// Cancelling a terminal job is idempotent: the service answers 200 with
	// the unchanged job instead of a conflict.
	return map[string]interface{}{"post": map[string]interface{}{"summary": summary, "operationId": operationID, "parameters": []interface{}{miniAppsPathParameter(param, "Identifier")}, "responses": map[string]interface{}{"200": map[string]interface{}{"description": "Cancellation accepted, or the job was already terminal", "content": map[string]interface{}{"application/json": map[string]interface{}{"schema": map[string]interface{}{"$ref": "#/components/schemas/" + ref}}}}, "400": errorResponseRef(), "404": errorResponseRef()}}}
}

func miniAppsSSEPath(summary, operationID, param string) map[string]interface{} {
	return map[string]interface{}{"get": map[string]interface{}{"summary": summary, "operationId": operationID, "description": "Server-Sent Events stream: `id:`-numbered JSON frames, an `event: done` frame with `[DONE]` data at the end, and an `event: error` frame if the stream fails mid-flight. Resume from the last seen id with the `after` query parameter or the `Last-Event-ID` header.", "parameters": []interface{}{miniAppsPathParameter(param, "Identifier"), map[string]interface{}{"name": "after", "in": "query", "schema": map[string]string{"type": "string"}, "description": "Replay only events after this frame id"}, map[string]interface{}{"name": "Last-Event-ID", "in": "header", "schema": map[string]string{"type": "string"}, "description": "Standard EventSource resume header, used when `after` is absent"}}, "responses": map[string]interface{}{"200": map[string]interface{}{"description": "Server-Sent Events stream", "content": map[string]interface{}{"text/event-stream": map[string]interface{}{"schema": map[string]string{"type": "string"}}}}, "400": errorResponseRef(), "404": errorResponseRef()}}}
}

func miniAppsSchemas() map[string]interface{} {
	anyObject := map[string]interface{}{"type": "object", "additionalProperties": true}
	capabilityMap := map[string]interface{}{"type": "object", "additionalProperties": map[string]string{"type": "boolean"}}
	return map[string]interface{}{
		"Capabilities":              map[string]interface{}{"type": "object", "properties": map[string]interface{}{"object": map[string]string{"type": "string"}, "capabilities": capabilityMap}},
		"MiniApp":                   anyObject,
		"MiniAppCatalog":            map[string]interface{}{"type": "object", "properties": map[string]interface{}{"object": map[string]string{"type": "string"}, "items": map[string]interface{}{"type": "array", "items": anyObject}, "apps": map[string]interface{}{"type": "array", "items": anyObject}}},
		"MiniAppUpload":             map[string]interface{}{"type": "object", "required": []string{"id", "name", "size_bytes", "media_type"}, "properties": map[string]interface{}{"id": map[string]string{"type": "string"}, "app_id": map[string]string{"type": "string"}, "input_id": map[string]string{"type": "string"}, "revision": map[string]string{"type": "string"}, "version": map[string]string{"type": "string"}, "name": map[string]string{"type": "string"}, "media_type": map[string]string{"type": "string"}, "size_bytes": map[string]string{"type": "integer"}, "sha256": map[string]string{"type": "string"}, "created_at": map[string]string{"type": "string", "format": "date-time"}}},
		"MiniAppJob":                anyObject,
		"MiniAppRun":                anyObject,
		"MiniAppRunList":            map[string]interface{}{"type": "object", "properties": map[string]interface{}{"items": map[string]interface{}{"type": "array", "items": anyObject}, "runs": map[string]interface{}{"type": "array", "items": anyObject}}},
		"MiniAppSourceEvidence":     anyObject,
		"MiniAppValidationReport":   anyObject,
		"MiniAppSanitizationReport": anyObject,
		"MiniAppPatchList":          map[string]interface{}{"type": "object", "properties": map[string]interface{}{"items": map[string]interface{}{"type": "array", "items": anyObject}, "patches": map[string]interface{}{"type": "array", "items": anyObject}}},
		"MiniAppDistillRequest":     anyObject, "MiniAppScenarioRequest": anyObject, "MiniAppMetadataPatch": anyObject,
		"MiniAppPatchRequest": anyObject, "MiniAppReleaseRequest": anyObject, "MiniAppRunRequest": anyObject, "MiniAppConfirmationRequest": anyObject,
		"MiniAppAssistantRequest": anyObject, "MiniAppAssistantResponse": map[string]interface{}{"type": "object", "properties": map[string]interface{}{
			"reply": map[string]string{"type": "string"}, "changes": map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}}, "draft": anyObject,
		}},
		"MiniAppCommandStatus": map[string]interface{}{"type": "object", "properties": map[string]interface{}{
			"name": map[string]string{"type": "string"}, "binary": map[string]string{"type": "string"},
			"description": map[string]string{"type": "string"}, "permission": map[string]string{"type": "string"},
			"hash": map[string]string{"type": "string"}, "resolved_path": map[string]string{"type": "string"},
			"installed": map[string]string{"type": "boolean"}, "trusted": map[string]string{"type": "boolean"},
			"source": map[string]string{"type": "string"},
			"managers": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "object", "properties": map[string]interface{}{
				"id": map[string]string{"type": "string"}, "package": map[string]string{"type": "string"}, "command": map[string]string{"type": "string"},
			}}},
		}},
		"MiniAppCommandStatusList": map[string]interface{}{"type": "object", "properties": map[string]interface{}{
			"items": map[string]interface{}{"type": "array", "items": map[string]interface{}{"$ref": "#/components/schemas/MiniAppCommandStatus"}},
		}},
		"MiniAppCommandTrustRequest": map[string]interface{}{"type": "object", "required": []interface{}{"approved", "expected_hash"}, "properties": map[string]interface{}{
			"approved": map[string]string{"type": "boolean"}, "expected_hash": map[string]string{"type": "string"},
		}},
		"MiniAppCommandInstallRequest": map[string]interface{}{"type": "object", "required": []interface{}{"manager", "approved", "expected_hash"}, "properties": map[string]interface{}{
			"manager": map[string]string{"type": "string"}, "approved": map[string]string{"type": "boolean"}, "expected_hash": map[string]string{"type": "string"},
		}},
	}
}
