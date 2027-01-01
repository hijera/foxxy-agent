//go:build http

package httpserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/hijera/foxxycode-agent/internal/session"
	"github.com/hijera/foxxycode-agent/internal/version"
	"gopkg.in/yaml.v3"
)

// openAPISpec builds the OpenAPI 3 document for the FoxxyCode HTTP gateway.
// Keep this in sync with routes registered in New.
func openAPISpec() map[string]interface{} {
	ver := version.Get()
	doc := map[string]interface{}{
		"openapi": "3.0.3",
		"info": map[string]interface{}{
			"title": "FoxxyCode HTTP API",
			"description": "OpenAI-compatible endpoints backed by FoxxyCode sessions and agents. **`GET /v1/models`** returns one list: **agent**, **plan**, **docs**, **ask**, and **debug** first (**`owned_by`**: **`foxxycode`**), then every configured **`models[].model`** row (**`id`** is the YAML selector, **`owned_by`** is the provider prefix). " +
				"Classify POST **model** values: **agent** / **plan** / **docs** / **ask** / **debug** run the ReAct agent; a selector with **provider/rest** form (see config) that appears in **`models`** triggers a single direct LLM completion (no tools). " +
				"**`metadata.model`** may appear only on agent/plan/docs/ask/debug requests to set the session **`SelectedModelID`**; it is **not** allowed on direct completion. " +
				"**metadata.toolset** sets a preset by name or **default** on a session profile. **`metadata.reasoning`** (optional, agent/plan/docs/ask/debug only) sets the reasoning level; it must be one of the effective model's **`reasoning_levels`** (or null/empty to clear). Levels map to provider controls (**`reasoning_effort`**; hybrid Qwen3 models on OpenAI-compatible providers also pin **`chat_template_kwargs.enable_thinking`** on). " +
				"JSON and SSE responses include **`metadata`** with the effective YAML model selector (**`metadata.model`**); streamed runs over **`POST /v1/responses`** emit a final **`event: foxxycode_meta`** JSON payload with the same map before **`data: [DONE]`**, while **`POST /v1/chat/completions`** streams the plain OpenAI contract (see that operation). " +
				"A superseded check of an interrupted goal turn adds the string-valued metadata fields **goal_interruption_stop_reason**, **goal_interruption_reason**, and **goal_interruption_queue_allowed**. The final **stop_reason** describes the last turn to run. For an agent turn, **`metadata.settingsVersion`** fences stale mode, model and reasoning selections from another tab. A prompt beginning with settings commands applies them before the turn; a command-only prompt produces a notice without running the model. " +
				"Optional header **X-FoxxyCode-Session-ID** continues an existing session; omit it to create one according to project docs.",
			"version": ver,
		},
		"servers": []interface{}{
			map[string]interface{}{
				"url":         "/",
				"description": "Server root (same host/port as foxxycode http). **`GET /`**, **`/index.html`**, **`/app.js`**, **`/events-worker.js`** (the SharedWorker that holds **`GET /foxxycode/events`** for every tab of one environment), **`/styles.css`**, favicon paths (**`/foxxycode-favicon.svg`**, **`/favicon-32.png`**, **`/favicon.ico`**, **`/apple-touch-icon.png`**), and what makes the web UI an installable app - the web app manifest **`/manifest.webmanifest`** (**`application/manifest+json`**), its icons **`/icon-192.png`**, **`/icon-512.png`**, **`/icon-maskable-512.png`** and the service worker **`/sw.js`**, which caches nothing and shows the notifications - set **`Cache-Control: no-cache`**. The renderers the page loads on demand live under **`/chunks/`** with content-hashed names and **`Cache-Control: public, max-age=31536000, immutable`**.",
			},
		},
		// Optional auth: an empty requirement plus the two schemes means requests may be
		// unauthenticated (default), carry a token when httpserver.auth_token is configured,
		// or carry the session cookie a browser gets from POST /foxxycode/auth/login.
		"security": []interface{}{
			map[string]interface{}{},
			map[string]interface{}{"bearerAuth": []interface{}{}},
			map[string]interface{}{"cookieAuth": []interface{}{}},
		},
		"paths": map[string]interface{}{
			"/v1/models": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List models (profiles and configured LLM backends)",
					"description": "Returns **agent**, then **plan**, then **docs**, then **ask**, then **debug** (**`owned_by`**: **`foxxycode`**), then each **`models[].model`** from configuration (**`owned_by`**: provider segment of **`id`**). " +
						"The backend row a session with no selected model runs on carries **`default: true`**, using the same model resolution as the session. The web UI keeps its remembered model or the alphabetically first model. " +
						"Choose any returned **`id`** as the HTTP **`model`** on **`POST /v1/chat/completions`** or **`POST /v1/responses`**.",
					"operationId": "listModels",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Model list",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/ModelList",
									},
								},
							},
						},
					},
				},
			},
			"/v1/chat/completions": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Create chat completion",
					"description": "Chat completion in OpenAI-compatible shape. **`model`** must match an **`id`** from **`GET /v1/models`**: **`agent`** / **`plan`** / **`docs`** / **`ask`** / **`debug`** (ReAct) or a configured **`models[].model`** YAML selector (single direct completion). " +
						"A direct **`models[].model`** id sends the request's **`max_tokens`** (or **`max_completion_tokens`**), **`temperature`** and **`reasoning_effort`** for that one request in place of the configured values (the model's **`reasoning_default`** when no level is given), and refuses with **400**, before a session is created or the provider is contacted, a value its provider or model cannot take as asked; Anthropic accepts only temperature 1 on adaptive models at any effort and on older models with thinking enabled. " +
						"Optional **`metadata.model`** on agent/plan/docs/ask/debug only: it sets the backed LLM (**`models[].model`**); omit it or omit metadata to use session defaults. " +
						"**`metadata`** must not carry **`model`** for direct-completion **`model`** values. Direct completion accepts and ignores **`metadata.lang`**; on a profile an omitted or unsupported locale leaves the documentation language to the prompt. " +
						"When **stream** is true the response is **text/event-stream** in the strict OpenAI **`chat.completion.chunk`** contract a third-party client parses literally (VS Code Copilot, the openai SDKs): a first chunk with **`delta.role`** `assistant`, **`delta.content`**, **`delta.reasoning_content`** and **`delta.tool_calls`** deltas with **`finish_reason: null`**, a final chunk whose **`finish_reason`** is **`stop`** (**`length`** when the turn hit **`max_turns`** / **`max_tokens`**, **`tool_calls`** when a direct model called one of the client's tools, **`content_filter`** when the provider's content filter cut a direct answer short), a usage chunk with an empty **`choices`** array when **`stream_options.include_usage`** is true, then **`data: [DONE]`**. No named **`event:`** frame is sent here (each leaves an SSE comment in its place, so the connection stays busy through a tool phase); the FoxxyCode events (**`tool_call`**, **`token_usage`**, **`foxxycode_meta`**, ...) are the **`POST /v1/responses`** stream and the composer relay. Otherwise JSON. " +
						"A non-streaming JSON completion includes **`usage`** with **`prompt_tokens`**, **`completion_tokens`** and **`total_tokens`** when the provider reported token counts, summing the model calls of a turn's own loop in any mode - agent, plan, ask, docs or debug (a spawned subagent, a compaction and the memory run are not counted); **`prompt_tokens_details.cached_tokens`** is included when positive. If no counts were reported, **`usage`** is omitted rather than invented as zero. " +
						"For direct Claude tool results, reuse **`X-FoxxyCode-Session-ID`**, the same model and unchanged message history (including call IDs and argument strings) so FoxxyCode can restore signed thinking blocks. " +
						"A direct **`models[].model`** id is FoxxyCode standing in for the provider: the client's **`tools`** are offered to the model as they are (**`tool_choice`** `none` withholds them, any other value leaves the choice to the model), a call the model makes comes back as **`delta.tool_calls`** chunks (streamed) or **`message.tool_calls`** (JSON) with **`finish_reason`** **`tool_calls`**, the client replays the assistant's **`tool_calls`** and answers with **`tool`** messages, which may end the request, and **`content`** parts of type **`image_url`** reach a model configured **`multimodal`** as images (dropped otherwise; an https address is handed to the provider, never fetched). Bounds: 128 tools, 256 KiB of **`parameters`** per tool, 16 images per message, 20 MiB per image URL string, else **400**. The **agent** / **plan** / **docs** / **ask** / **debug** profiles run FoxxyCode's own tools, never read the client's, and take no trailing **`tool`** message. " +
						"**409** when **X-FoxxyCode-Session-ID** names a child session spawned by **spawn_agent**: those transcripts are read-only for every model kind, and the error names the parent session to prompt instead. " +
						"A streamed response that has produced no frame for 15s sends an SSE comment keepalive, so an idle-timeout proxy does not drop a turn whose model is answering slowly. " +
						"This **`stream`** field selects the response shape for the client; **`models[].stream`** in **config.yaml** separately selects the transport FoxxyCode uses to reach the LLM. " +
						"Every **agent**/**plan**/**docs**/**ask**/**debug** turn is published to the session's composer relay whatever **`stream`** is set to, so other clients can watch it live over **GET /foxxycode/sessions/{id}/composer-stream**; with **`stream: false`** this response body is unchanged. A session already running a turn answers **409** for both shapes. " +
						"The last entry in **messages** must have role **user**." +
						" A failure of the model provider keeps its status: a provider **4xx** is answered with the same status (**429** with **Retry-After** when the provider named a pause), a **5xx** with **502** (with the pause of a **503** that named one) and a **504** or a timeout with **504**, and the error object carries **`type: upstream_error`** and **`upstream_status`**; a streamed request carries the same error object in its error frame. **500** is left for failures of foxxycode itself.",
					"operationId": "createChatCompletion",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Existing session id. If absent, the server may create a new session.",
						},
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-Origin", "in": "header", "required": false,
							"schema":      map[string]interface{}{"type": "string", "enum": []string{"print"}},
							"description": "Where a session this request creates comes from. **`print`** marks the run of one-shot print mode (a remote **`foxxycode -p`** sends it), which **GET /foxxycode/sessions** and the session pickers leave out unless asked. Recorded only when this request creates the session, never on one that exists already; any other value is a **400**.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"$ref": "#/components/schemas/ChatCompletionRequest",
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Completion JSON with `usage` when provider token counts are known, or the strict OpenAI SSE stream: `chat.completion.chunk` lines only, every choice carrying `finish_reason`, exactly one of them non-null (`stop`, `length` for a turn cut by `max_turns` / `max_tokens`, `tool_calls`, or `content_filter`), an optional usage chunk, then `data: [DONE]`. A provider stream cut before its terminal event is an error, not a finished choice.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/ChatCompletionResponse",
									},
								},
								"text/event-stream": map[string]interface{}{
									"schema": map[string]interface{}{
										"type":        "string",
										"format":      "binary",
										"description": "Server-Sent Events stream of OpenAI `chat.completion.chunk` lines; no foxxycode-specific `event:` frames.",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": sessionBusyResponseRef(),
						"429": errorResponseRef(),
						"500": errorResponseRef(),
						"502": errorResponseRef(),
						"504": errorResponseRef(),
					},
				},
			},
			"/v1/responses": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Create response",
					"description": "Responses-style call with **`model`**, **`input`** text, optional **`stream`** (SSE). **`model`** is any **`id`** from **`GET /v1/models`**. " +
						"**`metadata.model`** applies only when **`model`** is **`agent`**, **`plan`**, **`docs`**, **`ask`**, or **`debug`**. **`attachments`** (workspace-relative **`path`** rows) hydrate text file bodies from session **cwd** on **`agent`** / **`plan`** / **`docs`** / **`ask`** / **`debug`** only; a file stored in another detected encoding (Windows-1251 and other legacy charsets) is converted to UTF-8, while directories and non-regular files are rejected with **400** for non-streamed responses; with **`stream:true`**, the usual HTTP **200** SSE stream carries the error frame instead. A missing persisted bundle is **404** before attachment errors or SSE. Attachment validation precedes busy-turn admission; the session cwd is rechecked under the lock, and a workspace change during hydration returns a retryable **409**. Every **agent**/**plan**/**docs**/**ask**/**debug** turn is published to the session's composer relay whatever **`stream`** is set to, so other clients can watch it live over **GET /foxxycode/sessions/{id}/composer-stream**; with **`stream: false`** this response body is unchanged. A session already running a turn answers **409** for both shapes. **409** when **X-FoxxyCode-Session-ID** names a child session spawned by **spawn_agent**: those transcripts are read-only for every model kind, and the error names the parent session to prompt instead. A turn started with **`stream: false`** is cancelled when its HTTP request is dropped; a streamed one keeps running. A streamed response that has produced no frame for 15s sends an SSE comment keepalive, so an idle-timeout proxy does not drop a turn whose model is answering slowly. This **`stream`** field selects the response shape for the client; **`models[].stream`** in **config.yaml** separately selects the transport FoxxyCode uses to reach the LLM. " +
						"Optional **Idempotency-Key** reserves a logical submission before any session or model mutation. Keys are opaque strings after trimming; JSON escaping and internal whitespace remain significant. Reuse the key with the same JSON payload, session header and session-origin header (including absence) to replay the original status, headers and JSON/SSE body, including errors; responses set **Idempotency-Replayed: true**. The key is scoped by session origin, so a print run and a local submission with the same key do not replay each other. Keys persist without automatic expiry. Different payload/session returns **409**. Unfinished requests, including empty legacy claims, return **202** with their status and never run again. A new claim is published only after its receipt is saved. Older receipts retain their former key matching conservatively. Keyed requests require a filesystem store (**503** if unavailable) and a readable body no larger than 32 MiB (**413** otherwise)." +
						" A failure of the model provider keeps its status: a provider **4xx** is answered with the same status (**429** with **Retry-After** when the provider named a pause), a **5xx** with **502** (with the pause of a **503** that named one) and a **504** or a timeout with **504**, and the error object carries **`type: upstream_error`** and **`upstream_status`**; a streamed request carries the same error object in its error frame. **500** is left for failures of foxxycode itself.",
					"operationId": "createResponse",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "Idempotency-Key", "in": "header", "required": false,
							"schema":      map[string]interface{}{"type": "string", "minLength": 1, "maxLength": 128},
							"description": "Unique logical submission key (maximum 128 bytes after trimming). Reuse for network retries; generate a new key for each intentional new submission. Blank behaves as omitted.",
						},
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Existing session id. If absent, the server creates a session for this turn.",
						},
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-Origin", "in": "header", "required": false,
							"schema":      map[string]interface{}{"type": "string", "enum": []string{"print"}},
							"description": "Where a session this request creates comes from. **`print`** marks the run of one-shot print mode (a remote **`foxxycode -p`** sends it), which **GET /foxxycode/sessions** and the session pickers leave out unless asked. Recorded only when this request creates the session, never on one that exists already; any other value is a **400**.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"$ref": "#/components/schemas/ResponsesCreateRequest",
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Completed JSON or streamed SSE (when **stream** is true). SSE default lines are OpenAI-style `data: { ... chat.completion.chunk ... }`. Named events: **tool_call**, **tool_call_update** (pending file-writing calls may include `_meta.foxxycode.toolInputProgress`: `path`, decoded `bytes` and `lines`, raw `argumentBytes`, and a bounded draft `preview`; at most five updates per second per call plus a final flush; this never authorizes execution; a completed call that showed the model a picture, **read** on an image file, carries `_meta.foxxycode.images` with each picture's `name`, `mime_type`, `asset`, `url` and `preview_url`), **plan**, **token_usage** (provider counters accumulated over the turn so far, so `inputTokens` + `outputTokens` == `totalTokens`), **usage_update** (`used` / `size` for the current context window), **turn_progress** (the running turn's clock and generated tokens: **`startedAt`**, **`elapsedMs`**, **`outputTokens`**, **`estimated`**; the first one, sent as soon as the turn is taken and before it brings in its MCP servers and waits for its model's context window, also carries **`phase: \"preparing\"`**; then sent when the loop starts, at most once a second while a model call streams and after every call), **mcp_phase** (`{\"phase\":\"connecting\"}` then `{\"phase\":\"ready\"}`, emitted only when the turn has to wait for the session's configured MCP servers to finish connecting — transient status, not a transcript row), **llm_retry** (`{\"phase\":\"waiting\",\"attempt\":1,\"delayMs\":60000}` then `{\"phase\":\"retrying\"}`, emitted only while a turn is parked between two attempts at the same model call because the provider produced no output — transient status, not a transcript row), **background_wake** (background tasks finished with **notify_on_finish**, enabled by default, and the server started a new agent turn carrying their outcomes), **session_goal** (the session goal whenever it changes during the stream: **`{goal, version, notice}`** in the shape of **GET /foxxycode/sessions/{id}/goal**), **goal_turn** (the first frame of a supervisor-started turn: **`kind`**, **`index`** of **`limit`**, **`objective`**, **`reason`**, **`remaining`**; the persisted user row carries the same marker), **`foxxycode_meta`** (effective **`metadata`** map last; for agent/plan/docs/ask/debug turns it also carries **`stop_reason`** - `end_turn`, `cancelled`, `max_turns`, ... - so remote clients recover the ACP stop reason, and **`stop_notice`** when the turn stopped before its answer: the notice the answer has already streamed; a superseded check of an interrupted goal turn adds **`goal_interruption_stop_reason`**, **`goal_interruption_reason`** and **`goal_interruption_queue_allowed`**, while **`stop_reason`** then describes the last turn to run), then **`[DONE]`**.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/ResponsesCreateResponse",
									},
								},
								"text/event-stream": map[string]interface{}{
									"schema": map[string]interface{}{
										"type":        "string",
										"format":      "binary",
										"description": "SSE including optional `event:` lines",
									},
								},
							},
						},
						"202": map[string]interface{}{
							"description": "Duplicate of an unfinished request. No model call is started. Reconcile saved messages and attach to the composer stream if active. Interrupted requests require an intentional new submission. An id can be empty when the session was not yet recorded. Ownership in a different server process is conservatively reported as interrupted.",
							"content": map[string]interface{}{"application/json": map[string]interface{}{"schema": map[string]interface{}{
								"type": "object", "required": []string{"id", "object", "status"},
								"properties": map[string]interface{}{
									"id":     map[string]string{"type": "string"},
									"object": map[string]interface{}{"type": "string", "enum": []string{"response"}},
									"status": map[string]interface{}{"type": "string", "enum": []string{"in_progress", "interrupted"}},
								},
							}}},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": sessionBusyResponseRef(),
						"413": errorResponseRef(),
						"429": errorResponseRef(),
						"500": errorResponseRef(),
						"503": errorResponseRef(),
						"502": errorResponseRef(),
						"504": errorResponseRef(),
					},
				},
			},
			"/v1/responses/{id}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Get response/session by id (MVP)",
					"description": "Returns metadata when **id** is an active session id in this process.",
					"operationId": "getResponse",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id (same as stored server-side for the conversation).",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Response metadata",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/ResponsesGetResponse",
									},
								},
							},
						},
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List persisted chat sessions",
					"description": "Rows are ordered by **session.json** **updatedAt** (newest first), then **id** when timestamps tie. If Windows keeps session metadata locked beyond the read retries, the request returns **500** instead of a successful partial listing; clients should retain their last successful rows. With include_activity=true, backgroundRunning counts the session's running non-system background tasks even after its turn has ended." +
						"The envelope's **active_count** is the global number of currently active turns in History's normal eligible scope (not the page or active filters), so it excludes archived and scheduler sessions; active child subagent turns are counted even though History keeps their rows hidden. " +
						"**updatedAt** advances when session state is persisted (messages, titles, etc.); loading a snapshot into memory for HTTP does not rewrite it. " +
						"Scheduler job sessions carry **schedulerRun** metadata, and historical top-level **sched_** run bundles remain readable; both are **hidden** from this list unless **include_scheduler=true**. Child run sessions stay under their job session. " +
						"Child sessions of subagent runs (**subagentRun** metadata, stored inside the parent's bundle) are hidden unless **include_subagents=true**; an included child row carries **subagent** **`{parentSessionId, name, taskId}`** so a client can route back to the parent chat and to the task in its drawer. " +
						"The runs of one-shot print mode (**`foxxycode -p`**, **origin** **`print`**) are hidden unless **include_print=true** or **origin=print**, and the children they spawned with them. " +
						"Sessions the operator **archived** are hidden unless **archived** says otherwise, and a row carries **tags**, **archived** / **archivedAt**, **origin** and **pinned** / **pinnedAt** when it has them. " +
						"A session that holds no message - opened and left without a prompt - is not listed unless it is pinned or its first turn is running; the **all** and **archived** scopes of **POST /foxxycode/sessions/bulk-delete** still remove it. " +
						"A **pinned** session leads the listing whatever **sort** says - a pin that worked in one order only would not be one - and the pins are ordered among themselves by **pinnedRank**, the order the operator dragged them into, newest pin first until one is dragged. " +
						"A row inside a git checkout also carries **repoRoot**, the main checkout path shared by its worktrees, so clients can group conversations by project. " +
						"**sort** and **order** replace the default ordering; they are applied to the whole filtered listing before paging, so page two of a sorted listing continues page one.",
					"parameters": append(foxxycodePagingParams(), map[string]interface{}{
						"name":        "include_scheduler",
						"in":          "query",
						"schema":      map[string]string{"type": "boolean"},
						"description": "When true, include scheduler job sessions and historical top-level sched_ run bundles in the list.",
					}, map[string]interface{}{
						"name":        "include_subagents",
						"in":          "query",
						"schema":      map[string]string{"type": "boolean"},
						"description": "When true, include child sessions spawned by **spawn_agent**; each such row carries **subagent** **`{parentSessionId, name, taskId}`** read from its bundle. The default listing hides them and opens no child bundle.",
					}, map[string]interface{}{
						"name":        "include_print",
						"in":          "query",
						"schema":      map[string]string{"type": "boolean"},
						"description": "When true, include the runs of one-shot print mode (**`foxxycode -p`**, **origin** **`print`**), which the default listing leaves out like scheduler runs and subagent children.",
					}, map[string]interface{}{
						"name":        "archived",
						"in":          "query",
						"schema":      map[string]interface{}{"type": "string", "enum": []string{"exclude", "only", "all"}},
						"description": "Which side of the archive to list: **`exclude`** (the default, the working list), **`only`** (the archive) or **`all`**. An unknown value is a **400** rather than a silent default.",
					}, map[string]interface{}{
						"name":   "tags",
						"in":     "query",
						"schema": map[string]string{"type": "string"},
						"description": "Comma separated tags; a session is kept when it carries **any** of them. Values are normalized the same way stored tags are (lower case, inner whitespace as a hyphen), " +
							"so **`Backend`** finds what was stored as **`backend`**.",
					}, map[string]interface{}{
						"name":   "origin",
						"in":     "query",
						"schema": map[string]interface{}{"type": "string", "enum": []string{"local", "gateway", "print"}},
						"description": "Keeps the sessions of one surface: **`local`** for the ones a person opened on this host, **`gateway`** for the chats a messenger gateway is holding, **`print`** for the runs of one-shot print mode (it lists them without **include_print**; **`local`** never does). " +
							"Omit it for every surface but print runs. A row a gateway started carries **`origin`** (**`gateway:telegram`**), a print run **`print`**, written once by the surface that created the session. An unknown value is a **400**.",
					}, map[string]interface{}{
						"name":   "sort",
						"in":     "query",
						"schema": map[string]interface{}{"type": "string", "enum": []string{"updated", "created", "title", "messages", "tokens"}},
						"description": "The column the listing is ordered by; **`updated`** by default. A session the column says nothing about (no creation stamp, no title) sorts **last in both directions**, and ties break by id so paging is stable. " +
							"**`tokens`** reads each bundle's **stats.json**, so it costs one extra small file read per session and only when it is the column asked for. An unknown key is a **400**.",
					}, map[string]interface{}{
						"name":        "order",
						"in":          "query",
						"schema":      map[string]interface{}{"type": "string", "enum": []string{"desc", "asc"}},
						"description": "Direction of **sort**; **`desc`** by default. An unknown value is a **400**.",
					}, map[string]interface{}{
						"name":   "include_activity",
						"in":     "query",
						"schema": map[string]string{"type": "boolean"},
						"description": "When true, each session row includes **turnActive**, **activitySeq**, **readActivitySeq**, **lastErrorSeq**, **unreadComplete**, **permissionPending**, **questionPending** and **backgroundRunning** for composer UI. **questionPending** is process-local: it is reported only by the FoxxyCode server process that owns the interactive wait. " +
							"**backgroundRunning** is how many of the session's background tasks are still in flight - detached work outlives the turn that started it, so it can be above zero while **turnActive** is false. " +
							"System tasks (the per-turn memory run) and finished tasks are not counted.",
					}, map[string]interface{}{
						"name":   "cwd",
						"in":     "query",
						"schema": map[string]string{"type": "string"},
						"description": "Absolute directory. Keeps only sessions whose **cwd** is that directory or sits beneath it, " +
							"compared as folders rather than strings (cleaned, symlinks resolved, case-insensitive on Windows and macOS), " +
							"so a session the console stored under the logical path of a symlinked checkout is listed for the physical path an editor sends. " +
							"Applied before **q** and paging. Used by the IntelliJ / VS Code plugins to scope History to the open project.",
					}, map[string]interface{}{
						"name":   "include_stats",
						"in":     "query",
						"schema": map[string]string{"type": "boolean"},
						"description": "When true, each row also carries what the session management table renders: **messageCount** (persisted transcript rows of every role), **tokenUsage** " +
							"(**`{inputTokens, outputTokens, totalTokens}`** from the bundle's **stats.json**, zeroes when the session never completed a model call), **createdAt** and **model**. " +
							"**createdAt** is omitted for a bundle stored before the field existed - the moment it was started is not recoverable and is not invented - and **model** is omitted for a session " +
							"that never overrode **`agent.model`**, so a client renders those as unknown rather than as a value. The listing itself reads only each bundle's **session.json**; " +
							"**messageCount** and **tokenUsage** are read for the rows of the returned page alone, one transcript and one **stats.json** per row.",
					}),
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Paged session identifiers with a global active turn count",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":       map[string]string{"type": "string"},
											"sessions":     map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "object"}},
											"nextCursor":   map[string]interface{}{"type": "string", "nullable": true},
											"hasMore":      map[string]string{"type": "boolean"},
											"active_count": map[string]string{"type": "integer", "minimum": "0", "description": "Currently active turns in the normal History scope, independent of pagination and filters."},
										},
									},
								},
							},
						},
						"500": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/pins/reorder": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Write the order of the pinned sessions",
					"description": "Rewrites **pinnedRank** across the pinned sessions so they list in the order given. The **whole** order is sent, not the id that moved: a list rewritten from what the client was looking at cannot interleave with a concurrent change into an order nobody asked for. " +
						"Every id is checked before anything is written - it must be a valid id, name a stored session, be **pinned**, and appear once - so a refused request leaves every pin exactly where it was. " +
						"A session pinned afterwards goes **above** them all; unpinning forgets the placement, so pinning again is a new pin rather than a return to an old seat.",
					"operationId": "foxxycodeSessionPinsReorder",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"ids": map[string]interface{}{
											"type":        "array",
											"items":       map[string]string{"type": "string"},
											"description": "The pinned session ids, top first.",
										},
									},
									"required": []string{"ids"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "The order that was written"},
						"400": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/bulk-delete": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Delete many sessions in one request",
					"description": "Removes several session trees with the same semantics as **DELETE /foxxycode/sessions/{id}** applied to each id: background tasks and subagent children stopped, bundles removed deepest first. " +
						"The body names either an explicit **ids** list, **scope** **`all`**, or **scope** **`archived`**, either of the two scopes with an optional **except** list of ids to keep. The scopes are resolved on the server against the session listing " +
						"(scheduler runs excluded, subagent children going with their parents), so they mean the whole stored history rather than the page a client happens to have loaded. " +
						"**`all`** reaches into the archive as well - a scope that left sessions behind because they were put aside would not be the whole history - while **`archived`** empties the archive and touches nothing else. " +
						"An **except** entry is a promise that the session survives, so it is checked before anything is removed: a malformed id, or one with no bundle on disk, is a **400** and nothing is deleted - a misspelt exception would otherwise turn *keep this one* into *delete everything*. " +
						"Sparing a session spares its **ancestors** too, because the delete takes a whole tree: excepting a child keeps the parent it hangs from, which the listing names and the child does not. **except** is refused beside an **ids** list, where nothing would consult it. " +
						"One id that cannot be removed does not abandon the rest: every id is attempted and the answer lists **deleted** and **failed** separately, so a table can drop the rows that went and keep the others with their reason. " +
						"A **failed** entry carries the retryable conflict verbatim (a turn that would not settle, an unstable tree) and a generic **`delete failed`** for anything else, which is logged rather than returned. " +
						"A duplicate id is deleted once, and an id with no bundle on disk counts as deleted, exactly as the single-session route answers **200** for it. " +
						"With **cwd** the request stays inside one workspace: **`all`** resolves against the sessions whose **cwd** is that directory or sits beneath it, and an **ids** entry naming a stored session elsewhere is a **400** before anything is removed. " +
						"The IntelliJ / VS Code plugins send the open project, so a session table in one project cannot reach the chats of another one stored in the same home.",
					"operationId": "foxxycodeSessionsBulkDelete",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"scope": map[string]interface{}{
											"type":        "string",
											"enum":        []string{"ids", "all", "archived"},
											"description": "**`ids`** (the default) deletes exactly the **ids** list; **`all`** deletes every stored session minus **except**, the archive included; **`archived`** deletes only the sessions in the archive.",
										},

										"ids": map[string]interface{}{
											"type":        "array",
											"items":       map[string]string{"type": "string"},
											"description": "Session ids to remove. Required and non-empty for scope **`ids`**; rejected together with scope **`all`** or **`archived`**.",
										},
										"except": map[string]interface{}{
											"type":        "array",
											"items":       map[string]string{"type": "string"},
											"description": "Session ids to keep, for the **`all`** and **`archived`** scopes only (a **400** beside an **ids** list). Each one must be a valid id **and** name a stored bundle, or the whole request is a **400** and nothing is removed. Keeping a session keeps its ancestors as well.",
										},
										"cwd": map[string]interface{}{
											"type": "string",
											"description": "Absolute directory confining the request, compared like the **cwd** filter of **GET /foxxycode/sessions** (the directory or beneath it, as folders rather than strings). " +
												"Scope **`all`** removes only sessions inside it; an **ids** entry naming a stored session outside it refuses the whole request with a **400**. A relative path is a **400**.",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "What went and what stayed",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":    map[string]string{"type": "string", "example": "foxxycode.sessions_bulk_deleted"},
											"requested": map[string]string{"type": "integer"},
											"deleted": map[string]interface{}{
												"type":  "array",
												"items": map[string]string{"type": "string"},
											},
											"failed": map[string]interface{}{
												"type": "array",
												"items": map[string]interface{}{
													"type": "object",
													"properties": map[string]interface{}{
														"id":    map[string]string{"type": "string"},
														"error": map[string]string{"type": "string"},
													},
												},
											},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"500": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/describe": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Generate a short text description",
					"description": "Accepts arbitrary text and returns a short phrase describing what it is about, plus the **tags** the model proposed for filing the conversation. " +
						"If the model reports a missing attachment instead of suggesting a title, the server falls back to the user's words. " +
						"The tags ride on the call that already names a new chat, so a session is filed without a second request to the model; a model that ignores the instruction answers the phrase alone and **tags** is empty. " +
						"Every text is asked about, however short: a first message of two words is the one that needs the labels most, and echoing it back would leave the shortest conversations unfiled. " +
						"A **/name** word that names a skill or a built-in action of the workspace is described to the model (the catalog row of that command), so a first message such as **/rpa-init** is named by what the command does; a phrase that is only a command name is not taken as the title, which falls back to the user's own words around the command, or to the command as typed when it was typed alone. " +
						"Settings commands at the start of the text (**/model**, **/plan**, ...) are taken off it; a text made of nothing else names nothing and answers an empty **short** without asking the model. " +
						"The workspace is the session in **X-FoxxyCode-Session-ID** when the server holds it, else the folder in **cwd**, else the server's default; an unknown session or an unusable folder falls back instead of failing the call.",
					"operationId": "foxxycodeDescribe",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose workspace supplies the command catalog. Ignored when the server does not hold the session.",
						},
						map[string]interface{}{
							"name": "cwd", "in": "query", "required": false,
							"schema": map[string]string{"type": "string"},
							"description": "Absolute path of the folder whose command catalog is read when no session is behind the request: the folder a new chat picked before its session exists. " +
								"A relative path or a missing folder falls back to the server's default workspace.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"text": map[string]string{"type": "string"},
									},
									"required": []string{"text"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Description payload",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object": map[string]string{"type": "string", "example": "foxxycode.describe"},
											"short": map[string]interface{}{
												"type":        "string",
												"description": "The phrase that names the text; empty when the text was only settings commands.",
											},
											"tags": map[string]interface{}{
												"type":        "array",
												"items":       map[string]string{"type": "string"},
												"description": "Normalized topic labels, empty when the model proposed none.",
											},
										},
										"required": []string{"object", "short"},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"502": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/enhance-prompt": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Enhance a draft prompt",
					"description": "Rewrites a user's draft prompt into a clearer, more specific, and more effective prompt. The draft is treated only as source text to improve, never as a request to answer. " +
						"The rewrite runs on the model the session in **X-FoxxyCode-Session-ID** currently has selected, so it matches the model the chat uses; without a usable session it falls back to **`agent.model`**, then to the first configured **`models[]`** row. " +
						"Returns **503** when no model is configured.",
					"operationId": "foxxycodeEnhancePrompt",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Existing session id, used to pick the rewrite model. Unknown or invalid ids fall back to the configured default; no session is created.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"text": map[string]string{"type": "string"},
									},
									"required": []string{"text"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Enhanced prompt payload",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object": map[string]string{"type": "string", "example": "foxxycode.enhance_prompt"},
											"text":   map[string]string{"type": "string"},
										},
										"required": []string{"object", "text"},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"502": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/slash-commands": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List slash commands (paginated)",
					"description": "Returns slash command **`name`** and **`description`** rows: settings commands (**`/model`**, **`/reasoning`**, **`/think`**, **`/nothink`**, **`/agent`**, **`/plan`**, **`/ask`**, **`/debug`**, **`/permissions`**) first with optional **`hint`**, then deterministic actions (**`/compact`**, **`/export`**, **`/plugin`**), then skill-derived commands. **`/docs`** is the client-side documentation reader. " +
						"**`page`** (1-based) and **`page_size`** (1 to 200) are required. Optional **`prefix`** filters by case-insensitive name prefix. " +
						"When **X-FoxxyCode-Session-ID** names a session (a persisted one is loaded on demand), listing uses that session **cwd** when resolving **`${CWD}`** in configured skill directories; otherwise the folder in **`cwd`** applies (a new chat's picked folder), else the server default cwd.",
					"operationId": "listSlashCommands",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Optional session whose cwd scopes skill path expansion.",
						},
						listingCWDParam(),
						map[string]interface{}{
							"name": "page", "in": "query", "required": true,
							"schema":      map[string]interface{}{"type": "integer", "minimum": 1},
							"description": "Page index (1-based).",
						},
						map[string]interface{}{
							"name": "page_size", "in": "query", "required": true,
							"schema": map[string]interface{}{
								"type": "integer", "minimum": 1, "maximum": 200,
							},
							"description": "Rows per page.",
						},
						map[string]interface{}{
							"name": "prefix", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Case-insensitive filter on command name.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Paged slash command rows",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/FoxxyCodeSlashCommandsPage",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/commands": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List built-in slash commands",
					"description": "Returns session settings commands with **`kind`**, **`setting`**, **`hint`**, **`choices`** and **`value`**, followed by deterministic actions (**`/compact`**, **`/goal`**, **`/export`**, **`/plugin`**). **GET /foxxycode/slash-commands** includes the same command names ahead of skills. " +
						"**`compact`** appears only while **`compaction.enable`** is true; **`goal`**, **`export`** and **`plugin`** are always present. " +
						"Optional **`prefix`** filters by case-insensitive name prefix.",
					"operationId": "listBuiltinCommands",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "prefix", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Case-insensitive filter on command name.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Built-in command rows",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object": map[string]string{"type": "string", "example": "foxxycode.commands"},
											"items": map[string]interface{}{
												"type": "array",
												"items": map[string]interface{}{
													"type": "object",
													"properties": map[string]interface{}{
														"name":        map[string]string{"type": "string"},
														"description": map[string]string{"type": "string"},
														"kind":        map[string]interface{}{"type": "string", "enum": []string{"setting", "action"}},
														"setting":     map[string]interface{}{"type": "string", "enum": []string{"model", "reasoning", "mode", "permission_mode"}},
														"hint":        map[string]string{"type": "string"},
														"aliases":     map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
														"choices":     map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
														"value":       map[string]string{"type": "string"},
														"duringTurn":  map[string]string{"type": "boolean"},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			"/foxxycode/workspace/files": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List workspace files under session cwd (paginated)",
					"description": "**`page`** (1-based) and **`page_size`** (1 to 200) are required. **Case-insensitive** **`prefix`** substring filter over **`path_rel`** (non-empty substring required; omit or blank **`prefix`** yields an empty **`items`** page without scanning). " +
						"Optional **`dirs=true`** adds **`kind`** **`dir`** rows with **`path_rel`** ending in **`/`** for navigation-only rows. Responses are sorted **`path_rel`** ascending. Paths never escape session **cwd**.",
					"operationId": "listWorkspaceFiles",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose **cwd** is the listing root.",
						},
						map[string]interface{}{
							"name": "page", "in": "query", "required": true,
							"schema":      map[string]interface{}{"type": "integer", "minimum": 1},
							"description": "Page index (1-based).",
						},
						map[string]interface{}{
							"name": "page_size", "in": "query", "required": true,
							"schema": map[string]interface{}{
								"type": "integer", "minimum": 1, "maximum": 200,
							},
							"description": "Rows per page.",
						},
						map[string]interface{}{
							"name": "prefix", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Case-insensitive substring filter applied to **`path_rel`**. When empty, **`items`** is empty.",
						},
						map[string]interface{}{
							"name": "dirs", "in": "query", "required": false,
							"schema": map[string]interface{}{
								"type": "string",
								"enum": []interface{}{"", "true", "false", "1", "0", "yes"},
							},
							"description": "Include directory rows (**`dirs=true`** / **`yes`**). File-only attachments still require non-folder paths.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Paged workspace file rows relative to cwd",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/FoxxyCodeWorkspaceFilesPage",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/workspace/relativize": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Relativize absolute paths to session cwd",
					"description": "Converts absolute filesystem **`paths`** and/or **`file://`** / **`vscode-file://`** **`uris`** into workspace-relative POSIX paths under the session **cwd**. Backs IDE drag-and-drop. An existing directory has a trailing slash in **`path_rel`**. Each result carries **`ok`**; paths outside the workspace (or the cwd root itself) return **`ok:false`**. Session **cwd** is selected by **X-FoxxyCode-Session-ID** (default session cwd otherwise).",
					"operationId": "foxxycodeWorkspaceRelativize",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose **cwd** is the relativization root.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"paths": map[string]interface{}{
											"type":        "array",
											"items":       map[string]string{"type": "string"},
											"description": "Absolute filesystem paths.",
										},
										"uris": map[string]interface{}{
											"type":        "array",
											"items":       map[string]string{"type": "string"},
											"description": "file:// / vscode-file:// URIs.",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Relativized rows (order matches paths then uris)",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object": map[string]string{"type": "string"},
											"items": map[string]interface{}{
												"type": "array",
												"items": map[string]interface{}{
													"type": "object",
													"properties": map[string]interface{}{
														"path_rel": map[string]string{"type": "string", "description": "POSIX path relative to cwd (empty when ok is false)."},
														"ok":       map[string]string{"type": "boolean", "description": "False when the path is outside the workspace or cannot be resolved."},
													},
												},
											},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/onboarding/dismissed": map[string]interface{}{
				"put": map[string]interface{}{
					"summary":     "Remember dismissal of provider setup for this FoxxyCode home",
					"operationId": "foxxycodeOnboardingDismiss",
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "Dismissal recorded or already present. Configuration is unchanged."},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/onboarding/status": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "First-run onboarding status",
					"description": "Reports whether any model has a configured provider. The SPA opens the picker automatically only when none does and the user has not already dismissed setup.",
					"operationId": "foxxycodeOnboardingStatusGet",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Onboarding status",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeOnboardingStatus"},
								},
							},
						},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/project": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Current project folder",
					"description": "Returns the current project directory used as the working directory for new sessions. **`source`** is `project` when a project was opened explicitly, `default` when falling back to the process cwd. **`native_picker`** reports whether **POST** `/foxxycode/project/pick-folder` can open a native OS dialog (desktop app only).",
					"operationId": "foxxycodeProjectGet",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Current project",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeProject"},
								},
							},
						},
					},
				},
				"put": map[string]interface{}{
					"summary":     "Open a project folder",
					"description": "Sets the current project directory. New sessions created afterwards use it as their working directory; existing sessions keep their own cwd. The path must name an existing directory. Also bumps the recent-projects list.",
					"operationId": "foxxycodeProjectPut",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"path"},
									"properties": map[string]interface{}{
										"path": map[string]string{"type": "string", "description": "Absolute path to an existing directory"},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Updated current project",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeProject"},
								},
							},
						},
						"400": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/projects/recent": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Recently opened project folders",
					"description": "Most recently opened first, capped at 15 entries. Entries whose directory no longer exists are kept with **`exists: false`** so clients can flag them.",
					"operationId": "foxxycodeProjectsRecentGet",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Recent projects",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeRecentProjects"},
								},
							},
						},
					},
				},
			},
			"/foxxycode/project/last-session": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Session to reopen for the current project",
					"description": "Returns the session the user last had open in the current project, for editor plugins that reopen their panel on a fresh random port each launch. **`session_id`** is empty when nothing was recorded, or when the recorded session was deleted, is a scheduler run, or no longer lives under **`path`**.",
					"operationId": "foxxycodeProjectLastSessionGet",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Last opened session for the current project",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeProjectLastSession"},
								},
							},
						},
					},
				},
				"put": map[string]interface{}{
					"summary":     "Record the session to reopen for the current project",
					"description": "Stores **`session_id`** against the current project in `~/.foxxycode/projects.json`. An empty **`session_id`** clears the record, so the next launch starts on a new chat. Existing recent entries keep their order; an unlisted directory is appended and, at the 15-entry cap, the oldest entry is dropped.",
					"operationId": "foxxycodeProjectLastSessionPut",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"session_id"},
									"properties": map[string]interface{}{
										"session_id": map[string]string{"type": "string", "description": "Session id, or empty to clear the record"},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Updated record",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeProjectLastSession"},
								},
							},
						},
						"400": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/project/pick-folder": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Open the native folder dialog (desktop only)",
					"description": "Opens the OS folder picker owned by the desktop window and returns the chosen path. Does **not** change the current project - confirm with **PUT** `/foxxycode/project`. Responds **501** outside the desktop app and **409** while another dialog is already open.",
					"operationId": "foxxycodeProjectPickFolder",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Dialog result",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeProjectPick"},
								},
							},
						},
						"409": errorResponseRef(),
						"500": errorResponseRef(),
						"501": errorResponseRef(),
					},
				},
			},
			"/foxxycode/docs": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Contents of the built-in documentation",
					"description": "Every group of **`docs/nav.yaml`** with its pages, as this binary carries them: the documentation is embedded at build time, so **`version`** is the binary's and no page is fetched from a site. " +
						"A page's **`slug`** is its path under **`docs/`** without **`.md`**, published at **`https://hijera.github.io/foxxy-agent/<slug>.md`** and referenced in prompts as **`@foxxycode:<slug>`**. Pages the map keeps outside **`docs/`** (the contributing guide, the design contract, the agent notes) are not carried. " +
						"The documentation exists in English and Russian (**`docs/ru/`**); **`lang`** picks the language, and the response says which one it is.",
					"operationId": "getDocsContents",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "lang", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string", "example": "ru"},
							"description": "The language of the documentation, any spelling of a locale (**`ru`**, **`ru-RU`**, **`ru_RU.UTF-8`**): **`en`** or **`ru`**. Omitted, or a language the documentation is not translated into, is English.",
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("The contents", "#/components/schemas/FoxxyCodeDocs"),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/docs/page": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "One page of the built-in documentation",
					"description": "The page **`ref`** names, whole, with its headings and its neighbours in map order. **`ref`** takes a slug (**`features/mentions`**), the file path with or without **`docs/`** and **`.md`**, a **`foxxycode:`** link, an **`@foxxycode:`** mention, a GitHub Pages address, a file name only one page has, or a title; a **`#section`** is returned as **`anchor`** for the reader to scroll to. " +
						"In **`markdown`** a link to another page is written **`foxxycode:<slug>#<anchor>`**, and an image or a repository file is an address on GitHub at the release the binary was built from (**`main`** for a development build). " +
						"A section has one anchor in every language, the one GitHub gives its English heading: a Russian page answers to it (and to the anchor of its Russian heading, which **`ref`** may name as well), and its **`headings`** carry the Russian text under the shared **`anchor`**. **`lang`** of the response is the language of the page's text: English for a page the translation lacks.",
					"operationId": "getDocsPage",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "ref", "in": "query", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "The page, optionally with **`#section`**.",
						},
						map[string]interface{}{
							"name": "lang", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string", "example": "ru"},
							"description": "The language of the documentation, any spelling of a locale (**`ru`**, **`ru-RU`**, **`ru_RU.UTF-8`**): **`en`** or **`ru`**. Omitted, or a language the documentation is not translated into, is English.",
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("The page", "#/components/schemas/FoxxyCodeDocsPage"),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/docs/search": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Search the built-in documentation",
					"description": "Sections of the documentation in **`lang`** ranked against **`q`** with BM25 over the page title, the section heading and the text (the title and the heading weigh more). Words match case-insensitively after stemming (a light English one, the Snowball stemmer for Russian words, **ё** read as **е**), and a word of three letters or more also finds the words it begins, so a query typed letter by letter finds pages before it is finished. " +
						"At most three sections of one page are returned. A hit without **`anchor`** is the part of a page above its first section. **`snippet`** is the run of the section's text holding the most matched words, split into fragments with **`hit`** set on the matched ones. An empty **`q`** answers no hits.",
					"operationId": "searchDocs",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "q", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "The words to look for.",
						},
						map[string]interface{}{
							"name": "limit", "in": "query", "required": false,
							"schema":      map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 50, "default": 10},
							"description": "Most sections to return.",
						},
						map[string]interface{}{
							"name": "lang", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string", "example": "ru"},
							"description": "The language of the documentation, any spelling of a locale (**`ru`**, **`ru-RU`**, **`ru_RU.UTF-8`**): **`en`** or **`ru`**. Omitted, or a language the documentation is not translated into, is English.",
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Ranked sections", "#/components/schemas/FoxxyCodeDocsSearch"),
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mentions": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Candidates for an \"@\" mention in a draft",
					"description": "What the **`@`** picker offers for **`q`**, the text after **`@`** (a leading **`\"`** opens a quoted path). " +
						"Without a scheme it ranks the files and folders of the session **cwd** against **`q`** (fuzzy: the file name first, then path segments, then letters in order; inside a git checkout the index follows **`.gitignore`** and keeps dotfiles) and merges in the rules, subagents and plans whose names match. " +
						"**`q`** starting with **`/`**, **`~`**, **`./`**, **`../`** or a drive letter browses the folder typed so far, filtered by the name after its last separator. " +
						"**`session:`**, **`rule:`** and **`agent:`** list that kind; **`foxxycode:`** lists the pages of the documentation built into the binary, finds pages by slug or title and sections by their words, and after **`<page>#`** the sections of that page. An empty **`q`** offers the four scheme hints and the top of the workspace, and a **`q`** that starts a scheme's name puts that scheme's hint first. " +
						"**`refresh=1`** rebuilds the workspace index even when the last build is fresh (the picker just opened). **`total`** counts every match before the cut to **`limit`**; **`indexing`** says the first index of the workspace is still being built.",
					"operationId": "searchMentions",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session the draft belongs to: its **cwd**, rules and plans answer. Without it the folder in **`cwd`** is searched, else the server's default cwd.",
						},
						listingCWDParam(),
						map[string]interface{}{
							"name": "q", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "The text after **`@`**.",
						},
						map[string]interface{}{
							"name": "limit", "in": "query", "required": false,
							"schema":      map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 200, "default": 50},
							"description": "Most candidates to return.",
						},
						map[string]interface{}{
							"name": "refresh", "in": "query", "required": false,
							"schema":      map[string]interface{}{"type": "string", "enum": []interface{}{"", "1", "true", "yes", "0", "false"}},
							"description": "Rebuild the workspace index before answering.",
						},
						map[string]interface{}{
							"name": "lang", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string", "example": "ru"},
							"description": "The language of the surface: **`foxxycode:`** pages and sections are named in it (**`detail`**), the inserted address is the same in every language. Omitted, or a language the documentation is not written in, the language of **`q`** (Cyrillic means Russian); where **`q`** finds nothing in that language, the other one is searched too.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Ranked candidates",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeMentions"},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mentions/check": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Which \"@\" mentions of a draft resolve",
					"description": "The composer highlights a mention only once the server says sending would attach it. **`text`** is read with the grammar and the resolver a sent prompt goes through, run dry: a file is looked at and never read, a folder is not listed, a session is found and not summarised, a page is not fetched. " +
						"**`mentions`** lists every **`@`** token of the draft in document order (one in a fenced block, an inline code span or a quoted line is prose and is left out). **`token`** is the whole token as the grammar reads it; **`typed`** is the part that resolves - **`@src/a.go`** of **`@src/a.go b.go`** - and **`kind`** what it names. Both are absent for a token that names nothing, such as **`@google/genai`** in **`npm install @google/genai`**. " +
						"A draft over 256 KiB yields **413**.",
					"operationId": "checkMentions",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session the draft would be sent to: its **cwd**, rules, plans and scope answer. Without it the server's default cwd is used, as for a first message.",
						},
						listingCWDParam(),
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"text": map[string]string{"type": "string"},
										"lang": map[string]string{"type": "string", "description": "Composer locale, matching metadata.lang when sending the prompt."},
									},
									"required": []string{"text"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "The mentions of the draft",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeMentionCheck"},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"413": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/workspace/file": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Read one workspace text file as display lines",
					"description": "Backs the composer's line-range picker, the panel that opens while typing **`@path:`** so a ranged mention (**`@path:21-31`**) can be pointed at. " +
						"**`path_rel`** is workspace-relative and never escapes session **cwd**. Legacy encodings are decoded to UTF-8 and files over 512 KiB are refused. " +
						"A trailing newline adds no empty last line and CRLF files lose the stray **`\\r`**. **`max_lines`** (1 to 5000, default 2000) caps **`lines`**; **`total_lines`** always counts the whole file and **`truncated`** says whether the cap applied. " +
						"A directory, a binary or otherwise undecodable file, and a traversing path yield **400**; a missing file yields **404**.",
					"operationId": "foxxycodeWorkspaceFileGet",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose **cwd** is the read root.",
						},
						listingCWDParam(),
						map[string]interface{}{
							"name": "path_rel", "in": "query", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Workspace-relative file path.",
						},
						map[string]interface{}{
							"name": "max_lines", "in": "query", "required": false,
							"schema": map[string]interface{}{
								"type": "integer", "minimum": 1, "maximum": 5000, "default": 2000,
							},
							"description": "Cap on returned lines.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "File content split into display lines",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/FoxxyCodeWorkspaceFile",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/workspace/context": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Workspace context for the composer chips (folder, git branch, worktree, svn branch)",
					"description": "Describes the workspace of the session in **`X-FoxxyCode-Session-ID`** (or the server default cwd without the header). " +
						"A loaded ordinary session whose managed worktree was removed falls back to the main checkout under the turn lock, refreshing workspace catalogs while preserving its persisted path. This read does not start MCP connections. " +
						"With **`path`** the given folder is described instead (pre-session preview); a missing folder yields **400**. " +
						"Inside a git repository the payload adds **`repo_root`** (the main checkout path), **`base_branch`** (the branch named by origin/HEAD, when available), **`branch`**, **`branches`** (local), **`remote_branches`** (branches that exist on a configured remote and not locally, named as a local branch would be, each once, as the last fetch left them; **POST /foxxycode/workspace/fetch** refreshes them), **`remote_branch_refs`** (the exact ref to submit for each remote-only display name), and **`worktrees`** (from `git worktree list`); **`is_worktree`** is true when the workspace is a linked (non-main) worktree. **`shell`** is the interpreter `run_command` executes through on the server host. " +
						"Subversion is detected independently of git, so a branch folder that also holds a git repository reports both: **`is_svn_repo`** plus an **`svn`** object with **`available`**, **`wc_root`**, **`url`**, **`relative_url`**, **`repository_root`**, **`revision`**, **`branch`** (`trunk`, `branches/<name>`), **`branches`** (when `vcs.svn.branch_lookup` is on), and **`nested`** (the working copy root sits above the folder). " +
						"With **`vcs.svn.enable: false`** or no svn client installed, **`is_svn_repo`** is false.",
					"operationId": "foxxycodeWorkspaceContextGet",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose **cwd** is described (ignored when **`path`** is set).",
						},
						map[string]interface{}{
							"name": "path", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Absolute folder to describe instead of the session cwd.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Workspace context",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/FoxxyCodeWorkspaceContext",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/workspace/fetch": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Refresh the remote branches when the branch list opens",
					"description": "Fetches every configured remote of the workspace's git repository, the way `git fetch --all --prune` does, and answers with the workspace context read afterwards plus a **`fetch`** block. " +
						"Only remote-tracking refs move: the working tree, the index, HEAD, local branches and tags are never touched (tags are not fetched, a remote whose fetch refspec writes outside `refs/remotes/` is left out and reported, remotes with `skipFetchAll` are left out). " +
						"Credentials come from the repository's own git configuration (credential helpers, the ssh agent); nothing is prompted for, no askpass program included. Without the git binary (the go-git fallback) only remotes that need no credentials, or take ssh keys from the agent, can be refreshed. Concurrent calls for one repository share a single fetch; the whole refresh is bounded to 20 seconds. " +
						"**`fetch.status`** is **`ok`** (with **`remotes`** and **`fetched_at`**), **`failed`** (with **`remotes`** it set out to fetch and **`error`**, credentials in URLs masked; the branches in the context are the cached ones and must not be presented as fresh), or **`skipped`** (with **`reason`**: **`not a git repository`**, or **`no remotes to fetch`** when there is none or every one is marked **`skipFetchAll`**). A failed fetch is still **200**. " +
						"The folder is chosen like **GET /foxxycode/workspace/context**: **`path`** when given (a new chat before its session exists), else the session in **`X-FoxxyCode-Session-ID`**, else the server default cwd. A missing folder yields **400**.",
					"operationId": "foxxycodeWorkspaceFetchPost",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose **cwd** is refreshed (ignored when **`path`** is set).",
						},
						map[string]interface{}{
							"name": "path", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Absolute folder to refresh instead of the session cwd.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Workspace context after the refresh, with the **`fetch`** outcome",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/FoxxyCodeWorkspaceContext",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/workspace/folders": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List subfolders for the workspace folder picker",
					"description": "Lists direct subfolders of **`path`** (default: session cwd via **`X-FoxxyCode-Session-ID`**, else the server default cwd). " +
						"Hidden folders are included only with **`show_hidden=true`** and **`node_modules`** is always skipped; rows are sorted by name. Directory symlinks carry their resolved target and non-directory symlinks are skipped. A missing folder yields **400**. " +
						"**`path=:drives:`** lists the machine's drive roots instead (Windows only; **400** elsewhere), and the **`parent`** " +
						"of a drive root is **`:drives:`** so the picker can walk up out of a volume.",
					"operationId": "foxxycodeWorkspaceFoldersGet",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose **cwd** is the default listing root.",
						},
						map[string]interface{}{
							"name": "path", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Absolute folder to list, or **`:drives:`** for the drive level.",
						},
						map[string]interface{}{
							"name": "show_hidden", "in": "query", "required": false,
							"schema":      map[string]interface{}{"type": "boolean", "default": false},
							"description": "Include hidden direct subfolders. **`node_modules`** remains excluded.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Folder listing",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object": map[string]interface{}{"type": "string", "example": "foxxycode.workspace_folders"},
											"path":   map[string]interface{}{"type": "string"},
											"parent": map[string]interface{}{"type": "string"},
											"drives": map[string]interface{}{
												"type":        "boolean",
												"description": "Present and **`true`** only on the **`:drives:`** level, whose rows are drive roots rather than folders.",
											},
											"folders": map[string]interface{}{
												"type": "array",
												"items": map[string]interface{}{
													"type": "object",
													"properties": map[string]interface{}{
														"name": map[string]interface{}{"type": "string"},
														"path": map[string]interface{}{"type": "string"},
														"hidden": map[string]interface{}{
															"type":        "boolean",
															"description": "Present and true for a hidden folder when requested.",
														},
														"symlink": map[string]interface{}{
															"type":        "boolean",
															"description": "Present and true when the folder row is a directory symlink.",
														},
														"target": map[string]interface{}{
															"type":        "string",
															"description": "Resolved target of a directory symlink.",
														},
													},
												},
											},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
				"post": map[string]interface{}{
					"summary": "Create a subfolder for the workspace folder picker",
					"description": "Creates **`name`** inside **`path`** (default: session cwd via **`X-FoxxyCode-Session-ID`**, else the server default cwd) and answers with the " +
						"**listing of the folder just created**, so the picker can step into it and open it as the workspace. " +
						"**`name`** must be a single new entry: an empty name, **`.`**, **`..`**, a volume name, or anything containing **`/`** or **`\\`** yields **400**, and so does a " +
						"parent that does not exist (the chain is never created) or the **`:drives:`** level, which has no directory behind it. " +
						"An existing folder of that name yields **409**.",
					"operationId": "foxxycodeWorkspaceFoldersPost",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Session whose **cwd** is the default parent folder.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"name"},
									"properties": map[string]interface{}{
										"path": map[string]interface{}{
											"type":        "string",
											"description": "Absolute folder the new one is created in. Defaults to the session **cwd**.",
										},
										"name": map[string]interface{}{
											"type":        "string",
											"description": "Name of the new folder: one entry, no path separators.",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Listing of the folder that was created (empty **`folders`**)",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":  map[string]interface{}{"type": "string", "example": "foxxycode.workspace_folders"},
											"path":    map[string]interface{}{"type": "string"},
											"parent":  map[string]interface{}{"type": "string"},
											"folders": map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "object"}},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/config/schema": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "JSON Schema for FoxxyCode YAML configuration (UI)",
					"description": "Returns a JSON Schema document describing the JSON shape accepted by **PUT** `/foxxycode/config` and returned by **GET** `/foxxycode/config`. Includes **`providers[].name`** pattern, optional **`x-foxxycode-provider-api-key-env-placeholder`** on **`providers[].api_key`**, and other UI hints. A section whose feature needs a Go build tag carries **`x-foxxycode-requires-build-tag`** (e.g. `browser`) in every build; the responding process adds **`x-foxxycode-build-tag-missing: true`** when its own binary was compiled without that tag, so an editor can show the section read-only instead of offering a switch that cannot take effect. Exposes **api_key**, optional per-provider **proxy**, and other secrets when combined with **GET** - use only on trusted networks.",
					"operationId": "foxxycodeConfigSchemaGet",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "JSON Schema (draft 2020-12)",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"type": "object"},
								},
							},
						},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/config/reasoning-levels": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Reasoning levels a model id offers (UI)",
					"description": "Resolves the reasoning levels a logical model id would offer with **no** **`models[].reasoning_levels`** override configured, so the settings form can fill that field instead of relying on the operator knowing each family's tiers. Detection is model-id based (**`gpt-5*`** -> **`minimal,low,medium,high`**; OpenAI **`o`**-series, **`gpt-oss*`**, hybrid Qwen3 models, and Claude extended-thinking models -> **`low,medium,high`**). The provider type decides the Codex remap (**`minimal`** becomes **`none`**): **`provider_type`**, when sent, is the type currently chosen in the settings form and wins over the saved config, so an unsaved or just-retyped provider row is honoured; without it the **`model`** provider prefix is looked up in the active config. A model id with no reasoning support is **not** an error: it answers **`{\"ok\":true,\"levels\":[],\"detected\":false}`**. A malformed id (the form is mid-edit) answers **200** with **`ok:false`** and an **`error`** for inline display; only a missing **`model`** parameter is **400**, reported as the flat **`{\"ok\":false,\"error\":...}`** the other **`/foxxycode/config`** routes use.",
					"operationId": "foxxycodeConfigReasoningLevelsGet",
					"parameters": []interface{}{
						map[string]interface{}{
							"name":        "model",
							"in":          "query",
							"required":    true,
							"description": "Logical model id in the form **`provider_name/api_model_id`**. It need not be saved in **`models[]`** yet.",
							"schema":      map[string]interface{}{"type": "string"},
							"example":     "valera/qwen3.8-27b",
						},
						map[string]interface{}{
							"name":        "provider_type",
							"in":          "query",
							"required":    false,
							"description": "Wire type of the provider currently chosen for this model in the settings form (**`openai`**, **`anthropic`**, **`neuraldeep`**, **`codex`**). Overrides the saved provider's type for the Codex remap so an unsaved or just-retyped provider row resolves correctly; omit to use the saved config.",
							"schema":      map[string]interface{}{"type": "string"},
							"example":     "codex",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Resolved levels, or `ok:false` with `error` for a malformed model id",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeReasoningLevelsResponse"},
								},
							},
						},
						"400": foxxycodeConfigErrorResponse("Missing `model` query parameter"),
						"500": foxxycodeConfigErrorResponse("Configuration unavailable"),
					},
				},
			},
			"/foxxycode/info": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Which build serves this API, and where",
					"description": "Names the version of the foxxycode binary serving this API, the same string `foxxycode -v` prints, the host name of the machine it runs on, and the permission mode a new session starts under (the one chosen last on any surface, **`ask`** until one is chosen - the **configuredPermissionMode** of every settings snapshot). The web UI shows the version in the start screen's footer, for the server the page is talking to (the local one, a remote or a node reached through a relay), and names the machine the page runs on by its host name on the swarm map. Its start screen has no session yet, so its permission chip shows **permissionMode** and sends a mode picked there with the first message (as **`/permissions <mode>`**) when it differs from this one; it reads the answer again after every reload of the configuration (**event: config_reloaded** on **GET /foxxycode/events**), and a session switched anywhere moves it at once through that session's **event: session_settings**, whose snapshot names the same mode as **configuredPermissionMode**.",
					"operationId": "foxxycodeInfoGet",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "The build and the machine",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type":     "object",
										"required": []string{"object", "version", "hostname", "permissionMode", "toolsets", "requireInlineFiles"},
										"properties": map[string]interface{}{
											"object":             map[string]interface{}{"type": "string", "enum": []string{"foxxycode.info"}},
											"version":            map[string]interface{}{"type": "string", "example": "1.2.35"},
											"hostname":           map[string]interface{}{"type": "string", "description": "The machine's host name; empty when the system does not say."},
											"toolsets":           map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "Configured toolset names, empty when none are configured."},
											"requireInlineFiles": map[string]interface{}{"type": "boolean", "description": "The server honors require_inline_files on prompts and queued messages."},
											"permissionMode": map[string]interface{}{
												"type":        "string",
												"enum":        []string{"ask", "accept_edits", "bypass"},
												"description": "The permission mode a new session starts under: the one chosen last on any surface (a session switched to it), `ask` until one is chosen.",
											},
										},
									},
								},
							},
						},
						"401": errorResponseRef(),
					},
				},
			},
			"/foxxycode/config": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Get current configuration as JSON",
					"description": "Returns the active process configuration (including **api_key** and optional **proxy** fields on providers, and the **token** of an **`httpserver.remotes`** entry that carries one: the page presents it to that remote). Per-session path fields (**`skills.dirs`**, **`subagents.dirs`**, **`hooks.files`**, **`prompts.dir`**) are returned as written in **config.yaml**, including a **`${CWD}`** placeholder, which each session resolves against its own workspace; **`${FOXXYCODE_HOME}`** and the process-scoped directories are returned expanded. The document carries a **`revision`** naming the configuration it was read from; send it back with a **PUT**.",
					"operationId": "foxxycodeConfigGet",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Configuration JSON (ConfigJSON)",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeConfigJSON"},
								},
							},
						},
						"500": errorResponseRef(),
					},
				},
				"put": map[string]interface{}{
					"summary":     "Replace configuration from JSON",
					"description": "Validates the body, writes **config.yaml** atomically over its current content - comments, commented-out keys, the existing key order and the spelling of every value the body did not change survive the save (a **`${VAR}`** reference, **`${FOXXYCODE_HOME}`**, **`~`**, quotes, a list written on one line), a file with no **`# yaml-language-server: $schema=`** header gets the published one (**`https://hijera.github.io/foxxy-agent/config.schema.json`**), and a header naming another schema is left alone - and reloads in-process config. A value sent back as the client read it keeps what the file says now: what the process runs differently from the file (a command-line flag, the relay address **foxxycode serve** fills in, a pairing token from the environment) is not written into it by an unrelated save, and a value another save changed after the client's **GET** is not put back. \"As the client read it\" is measured against the configuration the body's **`revision`** names, else against the one live when the **PUT** arrives. A list is one value: an edited list is written as sent. **`agent.model`** is optional and stored as sent: calls that need a default model (`foxxycode -p`, `foxxycode acp`, **`POST /v1/responses`** without **`metadata.model`**) report a missing model when it is empty. Keys the file never had appear only when their value differs from the built-in defaults and from what the file loads them as: unset optional fields are omitted rather than written as **`null`**, so commented-out sections stay out of the file, and an entry of a list (a provider, a model) keeps only the fields it named plus the ones the body set. MCP servers are not part of this document (they live in **`<home>/mcp.json`** and the project's **`.foxxycode/mcp.json`**, see `/foxxycode/mcp`); a changed **`mcp.project_trust`** reconnects them in active sessions, re-running the workspace trust gate so unapproved project declarations stay cold; a session with a turn in flight is reconnected when that turn ends, not mid-turn, while ACP client-provided session servers stay connected. On reload failure after write, restores **config.yaml.bak** to the primary path. Every on/off switch is named **`enable`**; legacy **`enabled`** remains accepted.",
					"operationId": "foxxycodeConfigPut",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeConfigJSON"},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "`{\"ok\":true,\"config\":{...}}` on success. config is the merged configuration with write-only secrets redacted with its new revision, captured in the save transaction. Clients rebase edits made during the request onto this document before saving again.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type":     "object",
										"required": []string{"ok", "config"},
										"properties": map[string]interface{}{
											"ok":     map[string]interface{}{"type": "boolean"},
											"config": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeConfigJSON"},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/config/validate": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Validate configuration JSON without writing",
					"description": "Runs the same validation as **PUT** `/foxxycode/config` without persisting.",
					"operationId": "foxxycodeConfigValidatePost",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeConfigJSON"},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "`{\"ok\":true}`",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeConfigValidateResponse"},
								},
							},
						},
						"400": map[string]interface{}{
							"description": "`{\"ok\":false,\"error\":\"...\"}`",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeConfigValidateResponse"},
								},
							},
						},
					},
				},
			},
			"/foxxycode/sessions/{id}/activity": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Composer activity for a session",
					"description": "Returns **turnActive** (turn in flight in this process or holding the exclusive turn lock), **activitySeq**, **readActivitySeq**, **lastErrorSeq**, **questionPending**, **unreadComplete**, and **permissionPending** (a persisted permission gate is awaiting the user) for multi-surface UI. A session live in this process also reports **messageSeq**, the number of messages in its transcript: unlike **activitySeq**, which advances once per *completed* turn, it moves **within** a turn, so a client polling a long one can tell whether a transcript reload would return anything new. It is absent for a session only on disk, because this route stays a cheap disk probe and does not load a bundle. For a turn running in this process the payload also carries **turnStartedAt**, **turnElapsedMs**, **turnOutputTokens** and **turnTokensEstimated**, so a client joining late restores its clock and generated-token count.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Activity payload; pendingQuestion is present only while this process owns a live unanswered question, including when its SSE frame was missed. It disappears on answer or cancellation and is not restored from stale tool records after restart.",
							"content": map[string]interface{}{"application/json": map[string]interface{}{"schema": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"object":            map[string]string{"type": "string", "example": "foxxycode.session_activity"},
									"sessionId":         map[string]string{"type": "string"},
									"turnActive":        map[string]string{"type": "boolean"},
									"activitySeq":       map[string]string{"type": "integer"},
									"readActivitySeq":   map[string]string{"type": "integer"},
									"lastErrorSeq":      map[string]string{"type": "integer"},
									"questionPending":   map[string]string{"type": "boolean"},
									"unreadComplete":    map[string]string{"type": "boolean"},
									"permissionPending": map[string]string{"type": "boolean"},
									// Live-session fields: messageSeq only for a session
									// this process owns, the turn* quartet and backgroundWake
									// only while it runs the turn.
									"messageSeq":          map[string]string{"type": "integer"},
									"turnStartedAt":       map[string]string{"type": "string", "format": "date-time"},
									"turnElapsedMs":       map[string]string{"type": "integer"},
									"turnOutputTokens":    map[string]string{"type": "integer"},
									"turnTokensEstimated": map[string]string{"type": "boolean"},
									"backgroundWake": map[string]interface{}{"type": "object", "properties": map[string]interface{}{
										"tasks": map[string]interface{}{"type": "array", "items": map[string]interface{}{
											"type": "object",
											"properties": map[string]interface{}{
												"id":         map[string]string{"type": "string"},
												"kind":       map[string]string{"type": "string"},
												"label":      map[string]string{"type": "string"},
												"agent":      map[string]string{"type": "string"},
												"status":     map[string]string{"type": "string"},
												"exitCode":   map[string]string{"type": "integer"},
												"durationMs": map[string]string{"type": "integer"},
												"error":      map[string]string{"type": "string"},
											},
										}},
									}},
									"pendingQuestion": map[string]string{"$ref": "#/components/schemas/QuestionRequest"},
								},
							}}},
						},
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/debug": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Debug trace for a session",
					"description": "Returns the persisted debug-trace events (**object** `foxxycode.session_debug`, **sessionId**, **events**) collected while **debug.enable** is on: one record per turn start, LLM request/response, and tool start/finish boundary. Raw LLM HTTP bodies go to the process log; this endpoint surfaces the lightweight structured timeline. A session with no trace returns **events: null**.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Debug trace payload"},
						"404": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/stats": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Token and context statistics for a session",
					"description": "Returns **tokenUsageTotal** (provider tokens **cumulative for the session**, not for the running turn), **tokenUsageByTurn** (the most recent turns; whatever the cap drops is folded into **tokenUsageTrimmed** so the total stays whole) and **contextBreakdown** (live estimate of the current model window, overlaid from the in-memory session when it is loaded, so it reflects compaction immediately). A client that renders a running total adds the live **token_usage** SSE of the current turn on top of the **tokenUsageTotal** it read **before** that turn started; re-reading this route mid-turn to reseed that baseline counts the turn twice. **stats** is **null** when the session has no statistics file yet.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Session stats payload"},
						"404": errorResponseRef(),
						"500": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/assets/{name}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Serve a session asset file",
					"description": "Returns the raw bytes of a file from the session assets directory (browser-tool screenshots, pasted images, etc.). **name** must be a bare file name; path separators and traversal segments are rejected. Referenced by browser-tool transcript cards and full-size attachment previews. Only regular files are served; symlinks are refused. Content-Type is sniffed from the bytes and nosniff is set.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
						map[string]interface{}{
							"name": "name", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Asset file name (no path separators).",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Asset bytes"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/queue": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Follow-ups queued for the running turn",
					"description": "Lists messages waiting in this process: each row carries **id**, **text**, **mode** (**steer** or **after_turn**), optional **imageParts** (each image's **name**, **mimeType**, **sizeBytes** and **encodedBytes** (the full data URL length) - never its bytes, which come back only to **DELETE**), and **createdAt**. The answer carries the same **version** as **message_queue** SSE updates. Steer rows enter the running turn at its next ReAct step. After-turn rows start separate prompts after an answer or a model output-token cap. An output cap delivers unread steer rows first, then after-turn rows, and keeps its notice in the transcript. Stop, step limits, refusals and provider errors retain after-turn rows without auto-starting, so an idle session can have waiting rows.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "The queue as it stands"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
				"post": map[string]interface{}{
					"summary":     "Queue a follow-up for the running turn",
					"description": "Adds a message to the queue of the turn in flight and answers **201** with the stored **message** and whole **messages** list. **mode** is **steer** (default, read at the next ReAct step) or **after_turn** (a new prompt after the current answer or model output-token cap; provider/context errors and Stop leave it waiting). A **/goal** command is stored as **after_turn**, including when it has images. **inline_files** accepts images and documents as **data:&lt;media type&gt;;base64,...** URIs. An invalid data URI, an empty file, malformed base64 or a marker other than a positive integer returns **400 invalid_request**. At the output cap, unread **steer** messages go first. If saving an attachment fails while reading the queue, the turn stops and unread messages retain their originals in **after_turn**. When the model cannot accept files, **require_inline_files** or a files-only message causes **400 model_not_multimodal**. Otherwise the server queues the text alone and reports **images_dropped**. The server may resize a copy for the model. Pictures that cannot fit return **400 picture_budget_exceeded** before insertion. Settings commands at the start of **text** apply at once and only the rest is queued, with what they changed answered as **notice** beside the message; a command-only request without images answers **200**, and one with images queues the images. A **`--once`** or **`--count=N`** command followed by a message answers **409** with code **turn_scoped_follow_up**. A turn owned by another process answers **409** with **session_busy**. No active turn answers **409** with **no_active_turn**; past " + strconv.Itoa(session.MaxQueuedMessages) + " messages answers **queue_full**; a child session answers **subagent_read_only**. Stop drops steer messages but leaves after_turn messages waiting without auto-starting them.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"ifSettingsRevision":   map[string]interface{}{"type": "integer", "minimum": 0, "description": "Guard leading settings commands with the revision from GET messages. A conflict returns 409 settings_changed without queuing the message."},
										"text":                 map[string]interface{}{"type": "string", "description": "What the operator wrote. May be empty when inline_files is non-empty."},
										"lang":                 map[string]string{"type": "string", "description": "Documentation locale of the message: the documentation its mentions attach is read in it, whatever the mode. A deferred prompt's run reads the documentation its tools find in the same language; a steer message keeps the answering turn's own. Omitted, or a language the documentation is not written in, is inferred from the message's text."},
										"mode":                 map[string]interface{}{"type": "string", "enum": []interface{}{"steer", "after_turn"}, "description": "When the message is read: **steer** (default) at the next step of the running turn, **after_turn** as a prompt of its own after the answer."},
										"require_inline_files": map[string]interface{}{"type": "boolean", "default": false, "description": "If the model cannot take the files, reject the whole request with 400 model_not_multimodal."},
										"inline_files":         map[string]interface{}{"type": "array", "description": "Files sent with the message, each a base64 **data:&lt;media type&gt;;base64,...** URI - an image or a document.", "items": map[string]interface{}{"type": "object", "required": []string{"data_url"}, "properties": map[string]interface{}{"name": map[string]string{"type": "string"}, "data_url": map[string]string{"type": "string"}, "marker": map[string]interface{}{"type": "integer", "minimum": 1, "description": "Number of the [image #N] marker in this message. Returned with the file on DELETE."}}}},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"201": map[string]interface{}{"description": "The queued message and the queue"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Drop every queued follow-up",
					"description": "Empties the queue of the running turn and answers with the (now empty) **messages** list.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "The empty queue"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/goal": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "The session goal",
					"description": "Answers **{object: \"foxxycode.session_goal\", sessionId, goal, version, notice}**: **goal** is null without one, else **id**, **objective**, **status** (**active**, **paused**, **blocked**, **complete**, **limited**), **statusReason**, **setAt**, **updatedAt**, **continuations** of **maxContinuations**, **checks**, **activeMs**, **tokensUsed** and **tokenBudget** (0 for none), **lastCheck** (**verdict** met / not_met / needs_user / impossible, **reason**, **remaining**, **verified**, **at**, **model**) and **checklist** (**text**, **status** met / not_met / unverified, **evidence**), and **model** / **reasoning**, the checker **/goal --model** and **--reasoning** chose (absent when the goal follows the configuration), and **checkModel** / **checkReasoning**, what the next check runs on: **model**, else **supervisor.model**, else the session's model, at **reasoning**, else that model's **reasoning_default** (**default** when the model offers levels but configures none, absent when it offers none). **version** orders it against the **session_goal** frames of **GET /foxxycode/events** and of a turn's stream; **notice** is empty here and carries what a change answered on those frames. A notice answered by a queued command also includes **queueMessageId** on both event streams. Setting a goal and starting work on it is a prompt, **/goal <objective>**, sent through **POST /v1/responses**; so is **/goal resume**.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}, "description": "Session id."},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "The goal and its version"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
				"patch": map[string]interface{}{
					"summary":     "Pause the goal or set its objective",
					"description": "Send exactly one of **status** or **objective**. **status: \"paused\"** stops automatic continuations and keeps the goal. A working turn finishes its step. Pausing a missing or complete goal answers **409 no_goal**. **objective** sets a fresh active goal for the next prompt without starting a turn. Invalid input answers **400 invalid_request**. A child transcript answers **409 session_read_only**. A missing or concurrently deleted session answers **404**. Answers like **GET**.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}, "description": "Session id."},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"status":    map[string]interface{}{"type": "string", "enum": []interface{}{"paused"}},
										"objective": map[string]interface{}{"type": "string", "maxLength": 4000},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "The goal and its version"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Clear the goal",
					"description": "Removes the goal. A working turn finishes its step and gets no continuation. Answers like **GET** with **goal: null**. A child transcript answers **409 session_read_only** and a missing session answers **404**.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}, "description": "Session id."},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "The goal (null) and its version"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/queue/{message_id}": map[string]interface{}{
				"patch": map[string]interface{}{
					"summary":     "Change a queued message's mode",
					"description": "Switches a message the agent has not read yet between **steer** and **after_turn** and answers with the whole queue and its **version**. Another mode or moving a **/goal** command to **steer** is a **400** with code **invalid_request**. A message the turn read a moment ago answers **404** with code **not_found**.",
					"parameters":  []interface{}{map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}, map[string]interface{}{"name": "message_id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"mode"},
									"properties": map[string]interface{}{
										"mode": map[string]interface{}{"type": "string", "enum": []interface{}{"steer", "after_turn"}},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{"200": map[string]interface{}{"description": "Updated queue"}, "400": errorResponseRef(), "404": errorResponseRef()},
				},
				"delete": map[string]interface{}{
					"summary":     "Take one queued follow-up back",
					"description": "Removes a message the agent has not read yet and answers with the rest of the queue, plus **message**: the message taken back, with its original files under **inline_files** (**[{name, data_url, marker?}]**, the shape POST takes), so a client can put it back into its draft. A message the turn read a moment ago is gone from the queue and answers **404** with code **not_found** - losing that race is ordinary, and the message is already part of the conversation. With max_response_bytes the server checks the full response before removing the message. A response over budget returns 413 and a concurrent queue change returns 409.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "max_response_bytes", "in": "query", "schema": map[string]interface{}{"type": "integer", "minimum": 1}, "description": "Budget for the uncompressed JSON response, including room for a 20-digit version. Supply a single positive integer. An empty or invalid value returns 400 invalid_request without removing the message."},
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
						map[string]interface{}{
							"name": "message_id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Queued message id (for example **q_3**).",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "The queue without that message"},
						"400": errorResponseRef(),
						"409": errorResponseRef(),
						"413": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/background-tasks": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Background tasks of a session",
					"description": "Lists the tasks of the session: commands the agent started with **run_command** **`background: true`** (**kind** **command**) and subagent runs started with **spawn_agent** (**kind** **agent**, with **agent** **`{name, session_id, model, reasoning, input_tokens, output_tokens}`** naming the definition, the child session whose transcript **GET /foxxycode/sessions/{session_id}/messages** serves, the model the child runs on, the reasoning level it calls that model with (absent for a model that offers none) and what its model calls have spent so far: the input every call sent, summed, and the output generated, the call in flight estimated until the provider reports it; a system run also has **system** **true**) and preview servers started with **preview_server** (**kind** **server**, with **url**: the address the static file server answers at; such a row has no process, **timeout_seconds** **0** means it runs until it is stopped). Each row carries **id**, **kind**, **label**, **command**, **status** (**queued**, **running**, **succeeded**, **failed**, **timed_out**, **stopped**, **orphaned**), **started_at**, **finished_at**, **exit_code**, **expected_seconds** (the model's own estimate), **timeout_seconds** (the hard limit), **notify_on_finish** (the task wakes the agent when it ends; recorded only where a wake can happen - a process that runs no waker, a subagent and a scheduled run never set it), **woke_agent** (the task's end started a turn: set when that turn begins, kept in the record, and what the web UI's bell on a finished card stands for), plus the server-computed **elapsed_seconds**, **overdue**, and **running**. A running **agent** row also carries **pending_permission** while a **detached** child - one whose spawning turn has ended - is blocked on a permission prompt: the payload of the SSE **permission** event (**sessionId** is the *child* session, **toolCall**, **options**) plus **parent_session_id**, **task_id**, **agent_name** and **asked_at**. The web UI shows it in the chat of the parent session; it is answered through **POST /foxxycode/sessions/{child}/permission**, announced on **GET /foxxycode/events** as **subagent_permission**, and never persisted. The task pool lives in the running **foxxycode** process; tasks recorded by an earlier process are merged in from the session bundle with status **orphaned**. Poll this endpoint for the status ticker: background tasks outlive the SSE stream of the turn that started them.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Task list with a **running** count"},
						"404": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Clear the finished background tasks of a session",
					"description": "Drops every terminal task of the session, in memory and from the session bundle, and answers with **cleared**. Running tasks are left alone. History accumulates on its own and is deleted with the session, so this is the operator's explicit way to throw it away early.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Number of cleared tasks"},
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/background-tasks/{task_id}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "One background task with its captured output",
					"description": "Returns the task row plus **output**, the combined stdout and stderr captured so far. Works while the task is still running. A task the pool no longer holds is answered from the session bundle log.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
						map[string]interface{}{
							"name": "task_id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Background task id (for example **bg_1**).",
						},
						map[string]interface{}{
							"name": "tail", "in": "query", "required": false,
							"schema":      map[string]string{"type": "integer"},
							"description": "Return only the last N lines of output. Omit for everything retained. A non-integer or negative value is a **400**. A log read back from the session bundle is capped at its last 256 KiB and flags the truncation.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Task with output"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/background-tasks/{task_id}/stop": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Stop a running background task",
					"description": "Terminates the task and the whole process group it started, then returns the final row and its output. Stopping a task that already finished changes nothing and still returns **200**. An unknown id is a **404**; a task that exists but could not be terminated is a **500**, never a 404.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
						map[string]interface{}{
							"name": "task_id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Background task id (for example **bg_1**).",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Stopped task with output"},
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/subagents": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Subagent definitions visible from a workspace",
					"description": "Lists the subagent definitions a session with this **cwd** would see: the embedded built-ins (**general**, **explore**, and the hidden orchestrator **crossreview**), user-scope files under **`~/.agents/agents`** and **`${FOXXYCODE_HOME}/agents`**, project-scope files under the workspace's **`.agents/agents`** and **`.foxxycode/agents`**, then the extra directories of **`subagents.dirs`**, later directories overriding earlier ones by name. " +
						"Each item carries **name**, **description**, **scope** (**builtin**, **user**, **project**), **path**, **digest** (SHA-256 of the file), **model**, **mode**, **builtin**, **hidden**, the bounds the definition declares (**tools**, **disallowed_tools**, **permission_mode**, **timeout_seconds**, **max_turns**, **background**, **spawns**, **role_bytes**; a bound the file does not declare is absent, which means it inherits) so an approval surface can show what it is approving, and the trust decision for this workspace: **trust** (**trusted** or **needs_approval**), mirrored as the booleans **trusted** and **needs_approval**. The role body itself is never served. Errors are **`{\"error\":{\"message\"}}`** JSON. " +
						"Under **`subagents.project_trust: ask`** a project-scope file needs a receipt for its current content; under **allow** it is trusted; under **deny** project directories are not read at all. **workspace** is the canonical path the receipts are keyed by and **policy** the effective project trust policy.",
					"operationId": "listSubagents",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "cwd", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Absolute workspace path. Defaults to the cwd a new session would get: the current project when one is set, else the server's default cwd. A relative path is a **400**.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Catalog for the workspace",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":    map[string]string{"type": "string", "example": "foxxycode.subagent_list"},
											"workspace": map[string]string{"type": "string", "description": "Canonical workspace path the receipts are keyed by."},
											"policy":    map[string]interface{}{"type": "string", "enum": []string{"ask", "allow", "deny"}},
											"items": map[string]interface{}{
												"type":  "array",
												"items": map[string]interface{}{"$ref": "#/components/schemas/SubagentCatalogEntry"},
											},
										},
										"required": []string{"object", "workspace", "policy", "items"},
									},
								},
							},
						},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/subagents/{name}/trust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Approve a project subagent definition for a workspace",
					"description": "Records a receipt in **`<home>/subagents-trust.json`** binding the workspace, the definition name and the digest of its current file content, so **spawn_agent** may run it under **`subagents.project_trust: ask`**. Rewriting the file changes the digest and withdraws the approval. " +
						"Optional body **`{\"cwd\": ..., \"digest\": ...}`** selects the workspace (default: the server's default cwd) and names the content the operator was shown: a file rewritten since is refused with **409**. **404** when no definition of that name is visible from the workspace; **400** for a built-in or user-scope definition (nothing to approve), a malformed body, or a relative **cwd**. Answers with the refreshed catalog entry. Settings -> Subagents approves through this route.",
					"operationId": "trustSubagent",
					"parameters":  []interface{}{subagentNameParam()},
					"requestBody": subagentTrustRequestBody(),
					"responses": map[string]interface{}{
						"200": subagentEntryResponse("Approval recorded; the entry now reports **trusted**."),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/subagents/{name}/untrust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Withdraw a project subagent approval",
					"description": "Removes the receipt of the named definition for the workspace (optional body **`{\"cwd\": ...}`**, default: the server's default cwd). Withdrawing an approval that was never on file, or naming a built-in or user-scope definition, changes nothing and still answers with the current entry. **404** when no definition of that name is visible from the workspace; **400** for a malformed body or a relative **cwd**.",
					"operationId": "untrustSubagent",
					"parameters":  []interface{}{subagentNameParam()},
					"requestBody": subagentTrustRequestBody(),
					"responses": map[string]interface{}{
						"200": subagentEntryResponse("Approval withdrawn (or none was on file); the entry reports its current trust state."),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/auth/me": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Whether this server wants a sign-in, and whether the caller has one",
					"description": "Public: this is how the bundled UI decides between the sign-in screen and the app, so it answers without a credential. " +
						"**login_required** is true when a password account is configured (in `httpserver.login` or in FOXXYCODE_HTTP_USER / FOXXYCODE_HTTP_PASSWORD) and not switched off with `httpserver.login.enable: false`. " +
						"**auth_required** is true when any credential gates the API, including a bearer-only server the browser cannot sign in to. " +
						"**authenticated** reports this request: a live session cookie, or a valid bearer token. **user** and **expires_at** are present only for a signed-in browser. See https://github.com/hijera/foxxy-agent/blob/main/docs/operate/remote.md.",
					"operationId": "getAuthState",
					"security":    []interface{}{map[string]interface{}{}},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Sign-in state",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"login_required": map[string]string{"type": "boolean", "description": "A password sign-in form is configured."},
											"auth_required":  map[string]string{"type": "boolean", "description": "Some credential gates /v1/* and /foxxycode/*."},
											"authenticated":  map[string]string{"type": "boolean", "description": "This request carries a valid session cookie or bearer token."},
											"mode":           map[string]interface{}{"type": "string", "enum": []string{"password"}, "description": "How a browser signs in. Absent when no form is configured."},
											"user":           map[string]string{"type": "string", "description": "Signed-in account; absent otherwise."},
											"expires_at":     map[string]string{"type": "string", "format": "date-time", "description": "When the session ends; absent otherwise."},
											"telegram_login": map[string]string{"type": "boolean", "description": "A page opened as the Telegram bot's Mini App can sign in with its launch data (POST /foxxycode/auth/telegram), the bot's admins only."},
										},
										"required": []string{"login_required", "auth_required", "authenticated"},
									},
								},
							},
						},
					},
				},
			},
			"/foxxycode/auth/login": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Sign a browser in with the configured account",
					"description": "Public: it is the way through the gate. On success sets an HttpOnly, SameSite=Strict `" + sessionCookieBaseName + "_<host digest>` cookie (Secure when the request arrived over TLS or through a proxy sending `X-Forwarded-Proto: https`), valid for `httpserver.login.session_ttl_hours`; when that is 0 the cookie is dropped as the browser closes and the server expires its own record after 30 days. " +
						"A wrong password and an unknown user get the same **401** and the same body; repeated failures from one non-loopback address are answered progressively more slowly. **400** when no sign-in is configured, **403** for a cross-site attempt, **503** when `httpserver.login.enable` is true with no account behind it. " +
						"API clients do not use this route: they present `Authorization: Bearer <token>` instead.",
					"operationId": "authLogin",
					"security":    []interface{}{map[string]interface{}{}},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"user":     map[string]string{"type": "string"},
										"password": map[string]string{"type": "string", "format": "password"},
									},
									"required": []string{"user", "password"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Signed in; the session cookie is set",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"ok":         map[string]string{"type": "boolean"},
											"user":       map[string]string{"type": "string"},
											"expires_at": map[string]string{"type": "string", "format": "date-time"},
										},
										"required": []string{"ok", "user"},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"401": errorResponseRef(),
						"403": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/auth/telegram": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Sign a Telegram Mini App in with its launch data (the bot's admins only)",
					"description": "Public: the way through the gate for the web UI opened as the Telegram bot's Mini App. `init_data` is the launch data Telegram signed with the bot's token (`tgWebAppData`); the server checks the signature as Telegram documents for Mini Apps, refuses launch data older than an hour or used before, and signs in only a user listed in `gateways.telegram.admins`. " +
						"On success sets an HttpOnly, SameSite=Strict `" + tgSessionCookieBaseName + "_<host digest>` cookie that opens what the sign-in form's cookie opens, also behind a token-only gate; it ends when the bot's token changes, the bot is disabled or the person is no longer an admin. " +
						"**400** without an enabled Telegram bot with a token or with a body that is not valid JSON, **401** for bad, stale or replayed launch data, **403** for somebody who is not an admin or a cross-site attempt.",
					"operationId": "authTelegram",
					"security":    []interface{}{map[string]interface{}{}},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":       "object",
									"properties": map[string]interface{}{"init_data": map[string]string{"type": "string"}},
									"required":   []string{"init_data"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Signed in; the Mini App session cookie is set",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"ok":         map[string]string{"type": "boolean"},
											"user":       map[string]string{"type": "string", "description": "`telegram:<user id>`"},
											"expires_at": map[string]string{"type": "string", "format": "date-time"},
										},
										"required": []string{"ok", "user"},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"401": errorResponseRef(),
						"403": errorResponseRef(),
					},
				},
			},
			"/foxxycode/auth/logout": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "End the browser session on the server",
					"description": "Drops the session server-side and expires the cookie - the sign-in form's and, when the browser holds one, the Telegram Mini App's (`" + tgSessionCookieBaseName + "_<host digest>`) - so a copy of it taken elsewhere stops working too. Idempotent: a request with no cookie, or with one this server no longer knows, still answers **200**. **403** for a cross-site attempt.",
					"operationId": "authLogout",
					"security":    []interface{}{map[string]interface{}{}},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Signed out",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type":       "object",
										"properties": map[string]interface{}{"ok": map[string]string{"type": "boolean"}},
										"required":   []string{"ok"},
									},
								},
							},
						},
						"403": errorResponseRef(),
					},
				},
			},
			"/foxxycode/hooks": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Hook definition files visible from a workspace",
					"description": "Lists the hook definition files a session with this **cwd** would load, in load order (**`hooks.files`**: the operator's **`${FOXXYCODE_HOME}/hooks.json`**, then the workspace's **`.claude/settings.json`**, **`.claude/settings.local.json`** and **`.foxxycode/hooks.json`**). " +
						"Each item carries **file** (the name receipts use: the workspace-relative path for project scope, the absolute path otherwise), **path**, **scope** (**user**, **project**), **digest** (SHA-256 of the file), the trust decision for this workspace (**trust**, mirrored as **trusted** and **needs_approval**), **error** for a file that does not parse, **warnings**, and **hooks**: one row per handler with its event, matcher, command and flags. " +
						"Under **`hooks.project_trust: ask`** a project-scope file needs a receipt for its current content before any of its hooks runs; under **allow** it is trusted; under **deny** project files are not read at all. **workspace** is the canonical path the receipts are keyed by and **policy** the effective project trust policy. See https://github.com/hijera/foxxy-agent/blob/main/docs/features/hooks.md.",
					"operationId": "listHooks",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "cwd", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Absolute workspace path. Defaults to the server's default cwd. A relative path is a **400**.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Catalog for the workspace",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":    map[string]string{"type": "string", "example": "foxxycode.hook_list"},
											"workspace": map[string]string{"type": "string", "description": "Canonical workspace path the receipts are keyed by."},
											"policy":    map[string]interface{}{"type": "string", "enum": []string{"ask", "allow", "deny"}},
											"items": map[string]interface{}{
												"type":  "array",
												"items": map[string]interface{}{"$ref": "#/components/schemas/HookCatalogEntry"},
											},
										},
										"required": []string{"object", "workspace", "policy", "items"},
									},
								},
							},
						},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/hooks/trust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Approve a project hooks file for a workspace",
					"description": "Records a receipt in **`<home>/hooks-trust.json`** binding the workspace, the file and the digest of its current content, so its hooks run under **`hooks.project_trust: ask`** from the next turn. Rewriting the file changes the digest and withdraws the approval. " +
						"Body **`{\"cwd\": ..., \"file\": ...}`**: **cwd** selects the workspace (default: the server's default cwd; it must be the session's server-side workspace, since receipts are keyed by that path) and **file** names the file as **GET /foxxycode/hooks** lists it. **404** when no such file is visible from the workspace; **400** for a user-scope file (nothing to approve), a file that does not parse, a missing **file**, a malformed body, or a relative **cwd**. Answers with the refreshed catalog entry.",
					"operationId": "trustHooksFile",
					"requestBody": hookTrustRequestBody(),
					"responses": map[string]interface{}{
						"200": hookEntryResponse("Approval recorded; the entry now reports **trusted**."),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/hooks/untrust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Withdraw a project hooks file approval",
					"description": "Removes the receipt of the named file for the workspace (same body as the trust route). Withdrawing an approval that was never on file changes nothing and still answers with the current entry. **404** when no such file is visible from the workspace; **400** for a missing **file**, a malformed body or a relative **cwd**.",
					"operationId": "untrustHooksFile",
					"requestBody": hookTrustRequestBody(),
					"responses": map[string]interface{}{
						"200": hookEntryResponse("Approval withdrawn (or none was on file); the entry reports its current trust state."),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}": map[string]interface{}{
				"patch": map[string]interface{}{
					"summary": "Patch session composer metadata",
					"description": "Set **title** (pinned title), **tags** (the session's labels), **archived** (put the session aside or take it back), **pinned** (hold it at the top of every listing), **selectedModelId** (YAML **`models[].model`** selector for this session, empty to go back to the configured agent model), **selectedToolset** (preset name or **default**), **selectedReasoning** (reasoning level; one of the effective model's **`reasoning_levels`**, **`off`** where the provider can turn thinking off, empty to clear), **mode** (**agent**, **plan**, **docs**, **ask**, **debug**), **permissionMode** (**ask**, **accept_edits**, **bypass**; persisted as **`session.json.sessionPermissionMode`**, so it survives a restart; a change for the session also becomes the mode new sessions start in unless **sessionOnly** is true), and/or **markActivityRead** (boolean) to advance the read cursor for **activitySeq**. " +
						"With **turns** > 0 the settings of the request change for that many turns instead of for the session (the **`--count=N`** of a command). Settings go through the same setter as every other surface: the answer carries the whole **settings** snapshot, and every client watching the session hears **event: session_settings**. " +
						"**tags** replaces the whole set rather than merging into it, so an empty array clears them; omitting the field leaves them alone. Values are normalized (lower case, inner whitespace as a hyphen, duplicates dropped, at most 8 of at most 32 characters). " +
						"**titleIfUnpinned** marks **title** as a suggestion rather than a rename: the describe call that names a new chat sends it, and the title is then stored only while the session has no pinned title of its own, so a name written during that first turn (in the chat header, or by the agent's **session_describe** tool) is not overwritten by an answer that was already in flight. The response reports the title the session kept. " +
						"**markActivityRead** updates only activity counters in **session.json** and does not change **updatedAt** (history order stays stable until new chat content is saved).",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"title": map[string]string{"type": "string"},
										"tags": map[string]interface{}{
											"type":  "array",
											"items": map[string]string{"type": "string"},
										},
										"archived":           map[string]string{"type": "boolean"},
										"pinned":             map[string]string{"type": "boolean"},
										"selectedModelId":    map[string]string{"type": "string"},
										"selectedReasoning":  map[string]string{"type": "string"},
										"selectedToolset":    map[string]string{"type": "string", "description": "A toolset preset name or default."},
										"ifSettingsRevision": map[string]interface{}{"type": "integer", "minimum": 0, "description": "Use settingsRevision from GET /foxxycode/sessions/{id}/messages or a successful conditional PATCH. A mismatch returns 409 settings_changed without writing."},
										"mode":               map[string]interface{}{"type": "string", "enum": []string{"agent", "plan", "docs", "ask", "debug"}},
										"permissionMode":     map[string]interface{}{"type": "string", "enum": []string{"ask", "accept_edits", "bypass"}},
										"sessionOnly":        map[string]string{"type": "boolean"},
										"turns":              map[string]interface{}{"type": "integer", "minimum": 0, "maximum": session.MaxOverrideTurns},
										"titleIfUnpinned":    map[string]string{"type": "boolean"},
										"markActivityRead":   map[string]string{"type": "boolean"},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Patched session"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary": "Delete a persisted session",
					"description": "Removes the whole session directory (messages, **`tool_calls/`**, **`stats.json`**, assets, background task logs) and the in-memory MCP clients, after stopping anything the session left running. " +
						"The delete covers the session tree: every child session spawned by **spawn_agent** (found by **parentSessionId**, nested descendants included) goes with it. The task representing each child run is stopped and awaited first, root to leaf, then every remaining task of every node, and only then are the bundles removed deepest first, so nothing writes into a removed directory. Deleting a child session directly removes that child and its own descendants and stops its task in the parent's tasks drawer. " +
						"Deleting an id with no bundle on disk still answers **200**. With **`if_empty=true`**, deletion proceeds only while the root has no messages, children or active turn; otherwise it answers **409** without cancelling work or removing anything. A damaged or unreadable transcript read required by that check is preserved and answers **500**; an unconditional delete does not require the transcript to be readable for that check. Conditional deletion of a linked session directory removes only the symlink or Windows junction and preserves its target. Values other than true or false (ASCII case-insensitive), or a repeated parameter, answer **400**.",
					"operationId": "foxxycodeSessionDelete",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
						map[string]interface{}{
							"name": "if_empty", "in": "query", "required": false,
							"schema":      map[string]string{"type": "boolean"},
							"description": "Delete only a session that still has no messages, children or active turn.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Session deleted",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object": map[string]string{"type": "string"},
											"id":     map[string]string{"type": "string"},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"409": map[string]interface{}{
							"description": "Nothing was removed: a conditional delete found content or active work, a cancelled turn of the session tree was still running after the settle timeout, or descendants kept appearing while the tree was being marked. Retry settle/rescan conflicts once the tree is quiet; messages make a conditional delete inapplicable until the client chooses another operation.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/ErrorEnvelope"},
								},
							},
						},
						"500": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/rewind": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Rewind the session history to a user message",
					"description": "Truncates the conversation **in place**: the user message at **userMessageIndex** (0-based over the **`user`** rows that are **not** compaction summaries - the numbering **`turnsBefore`** reports - a background wake counting as one) and everything after it are dropped, so resending an edited version of that message continues the same session rather than forking a new one. The body must be **`application/json`**: any other content type (the kinds a cross-site page can send without a preflight) gets **`415`**, because truncating history is work a page on another site must not be able to start. " +
						"The truncation bumps **messagesRev**, removes legacy **branches.json** and **diffs/** artifacts from the bundle, clears a pending permission prompt whose tool call left the transcript, moves the **`tool_calls/`** entries and **`ui_log`** rows of the dropped turns into the bundle's undo snapshot, which **POST /foxxycode/sessions/{id}/rewind/undo** restores. " +
						"A **`session_rewound`** event is published on **`GET /foxxycode/events`** so other watchers of the session refetch their transcript. The session must be idle: a turn in flight is refused.",
					"operationId": "foxxycodeRewind",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"userMessageIndex"},
									"properties": map[string]interface{}{
										"userMessageIndex": map[string]interface{}{
											"type": "integer", "minimum": 0,
											"description": "0-based index of the user message the history rewinds to (the message itself is dropped). Counts the `user` rows that are not compaction summaries, so a client adds `turnsBefore` to the position of the prompt inside its page; a background wake counts as one.",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "History truncated in place",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":      map[string]string{"type": "string"},
											"sessionId":   map[string]string{"type": "string"},
											"messagesRev": map[string]string{"type": "integer"},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": map[string]interface{}{
							"description": "The session is a read-only transcript (a subagent child or the session of a scheduler job), or a turn is in flight.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/ErrorEnvelope"},
								},
							},
						},
						"415": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/changes": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List working copy changes for the session's folder",
					"description": "List changes whoever made them: the agent, a shell command or an editor next to it. Git uses **`HEAD`** (including staged changes) and SVN uses the working copy's local **`BASE`** revision. The closest checkout takes precedence, with Git winning a tie. " +
						"When the session runs in a subfolder of a repository only that folder is reported, by paths relative to it. Without the git binary on PATH the server answers through its built-in implementation, which does not detect renames (a staged rename reads as a deletion plus an addition). " +
						"SVN uses the configured client, lists file entries reported by local status, and excludes directory operations, replacements, conflicts, and externals. Both backends honor ignored paths. " +
						"**`status`** is **`added`**, **`modified`**, or **`deleted`**; a **`binary`** file carries no line counts and no patch. " +
						"By default only stats are returned - **`include=patch`** adds the unified diff and **`include=content`** the decoded before/after sides (both may be combined, comma separated). " +
						"A patch cut short at 256 KB sets **`truncated`**; **`additions`** and **`deletions`** still describe the whole file. " +
						"Unversioned files are read up to 500 of them and 2 MB each. **`skipped`** counts unversioned entries omitted by the backend's review limits. In a Git repository with no commit yet, every file of the index is an addition. **`vcs`** is **`git`**, **`svn`**, or empty when the list has no VCS. " +
						"This is what the SPA's edits window and the count above the composer read.",
					"operationId": "foxxycodeSessionChangesList",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
						map[string]interface{}{
							"name": "include", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Comma-separated extras: `patch`, `content`.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Working copy changes",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":    map[string]string{"type": "string"},
											"sessionId": map[string]string{"type": "string"},
											"vcs": map[string]interface{}{
												"type":        "string",
												"enum":        []interface{}{"git", "svn", ""},
												"description": "Version control for the working copy, empty for a plain folder.",
											},
											"skipped": map[string]interface{}{
												"type":        "integer",
												"description": "Unversioned entries omitted by the backend's review limits.",
											},
											"files": map[string]interface{}{
												"type":  "array",
												"items": sessionChangeFileSchema(),
											},
											"totals": map[string]interface{}{
												"type": "object",
												"properties": map[string]interface{}{
													"files":     map[string]string{"type": "integer"},
													"additions": map[string]string{"type": "integer"},
													"deletions": map[string]string{"type": "integer"},
												},
											},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/changes/file": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Read one changed file of the session's folder",
					"description": "One file of **GET .../changes**, always carrying **`patch`**, **`before`** and **`after`**; only that file is read. " +
						"**`path`** is matched against the working copy change set. An unchanged, ignored, unknown or traversing path yields **404**. Either separator names the same file on Windows.",
					"operationId": "foxxycodeSessionChangeFile",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
						map[string]interface{}{
							"name": "path", "in": "query", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Path relative to the session's folder, as listed by GET .../changes.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "One changed file",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": sessionChangeFileSchema(),
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/changes/open-in-ide": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Open a working-copy diff in the local editor",
					"description": "Broadcasts an open_diff event with both text snapshots through the local IDE stream. The path must be in the session's working copy changes.",
					"operationId": "foxxycodeSessionChangeOpenInIDE",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object", "required": []string{"path"},
									"properties": map[string]interface{}{"path": map[string]string{"type": "string"}},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]string{"description": "Native diff dispatched"},
						"400": errorResponseRef(), "403": errorResponseRef(), "404": errorResponseRef(),
						"409": errorResponseRef(), "415": errorResponseRef(), "422": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/changes/revert": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Discard uncommitted changes of the session's folder",
					"description": "Restores the selected files or all reviewable files. Git restores tracked content and index entries from **`HEAD`** and cleans up empty folders left by deleted additions. SVN restores tracked files through a file-scoped revert to **`BASE`**. Both delete selected additions and leave ignored paths in place. " +
						"The body says what it means: **`{\"paths\":[...]}`** with at least one path as **GET .../changes** lists them, or **`{\"all\":true}`**; an empty, malformed or ambiguous body (both keys, an empty or null list, an unknown key, anything after the object) is **400** and nothing is discarded. **`all`** also clears index entries that differ from **`HEAD`** where the disk does not. " +
						"For one path, pass its **revision** to reject only the reviewed contents. A different revision or a path outside the current review set yields **409** and nothing of the request is applied. A folder with no supported working copy is **400**. " +
						"While a turn runs in this session, or in any other session of this process whose folder is this one or lies inside or around it, the request yields **409**; the discard holds the session turn lock. " +
						"A **`session_changes`** event is published on **`GET /foxxycode/events`** so every watcher of the session reads its working copy again.",
					"operationId": "foxxycodeSessionChangesRevert",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"paths": map[string]interface{}{
											"type":        "array",
											"items":       map[string]string{"type": "string"},
											"minItems":    1,
											"description": "Files to discard, relative to the session's folder. Not with `all`.",
										},
										"revision": map[string]string{
											"type": "string", "description": "Optional revision from the reviewed file. Requires exactly one path.",
										},
										"all": map[string]interface{}{
											"type":        "boolean",
											"description": "Discard every change git reports for the folder.",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Changes discarded",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":    map[string]string{"type": "string"},
											"sessionId": map[string]string{"type": "string"},
											"at":        map[string]string{"type": "string"},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/rewind/undo": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Undo the last rewind of the session",
					"operationId": "foxxycodeRewindUndo",
					"description": "Restores the specific rewind identified by **rewindUndo.snapshotId** from **GET /foxxycode/sessions/{id}/messages**. The server stops the edited prompt if it is still running and restores the cut messages, **uiLog** rows and tool-call detail. A later prompt, a replacement rewind, or a rewritten prefix expires the snapshot. File changes made during the edit stay on disk. Publishes **session_rewound** on **GET /foxxycode/events**.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []string{"snapshotId"},
									"properties": map[string]interface{}{
										"snapshotId": map[string]interface{}{"type": "string", "minLength": 1, "description": "The rewindUndo.snapshotId from the transcript."},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Requested rewind taken back",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":      map[string]string{"type": "string"},
											"sessionId":   map[string]string{"type": "string"},
											"messagesRev": map[string]string{"type": "integer"},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": map[string]interface{}{
							"description": "The snapshot expired, the session is busy, or the transcript is read-only.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/ErrorEnvelope"},
								},
							},
						},
						"415": errorResponseRef(),
						"500": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/workspace": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Switch the session workspace folder, git branch, worktree, or svn branch",
					"description": "Body **`{\"path\": dir}`** switches the session cwd to an existing folder — validated before the session exists, so a fresh session is created straight in the target workspace — and re-derives workspace-scoped state: skills, project rules, slash commands, the SessionStart hook context (re-fired with source `workspace`), and the configured MCP servers, which are re-dialed for the new cwd through the trust gate (the new workspace's `.foxxycode/mcp.json` is merged and freshly gated) while the previous workspace's configured clients are closed and ACP client-supplied servers are preserved. " +
						"Body **`{\"branch\": b}`** checks the branch out in place and runs the same workspace-scoped reload; when the branch is already checked out in another worktree (including the main one) the session cwd jumps there instead. " +
						"Body **`{\"branch\": b, \"worktree\": true}`** ensures a dedicated worktree for the branch (created on demand under **`<repo>/.foxxycode/worktrees/<branch>/`**, below a self-ignoring folder) and moves the session cwd into it. " +
						"A **`b`** that exists only on a remote (an entry of **`remote_branches`**) creates the local branch tracking the remote one, **origin**'s when origin has it, else that of the first remote by name. A **`b`** written as a remote-tracking branch (`<remote>/<branch>`) with no local branch of that name means the local **`<branch>`** tracking that remote: created when it does not exist, the existing one when it already tracks that remote branch, and **409** when an unrelated local **`<branch>`** is in the way. The full reference from **`remote_branch_refs`** selects that exact remote branch and returns **409** if it disappeared. The same in-place or worktree rules apply to the resolved local branch. " +
						"**`vcs`** selects the version control system: **`git`** (default) or **`svn`**. With **`{\"vcs\": \"svn\", \"branch\": b}`** the working copy is switched in place (`svn switch`); " +
						"Subversion has no worktrees, so **`{\"vcs\": \"svn\", \"branch\": b, \"worktree\": true}`** checks the branch out into its own folder under **`<home>/worktrees/<wc>/`** and moves the session cwd there. An existing checkout of that branch is reused. " +
						"The workspace is chosen **once per session**: as soon as the conversation has messages or a turn is running, switching yields **409** (`workspace is locked once the conversation starts`). " +
						"A missing folder or a branch switch outside the corresponding repository yields **400**; git checkout/worktree and svn switch/checkout failures yield **409**, as does an svn switch with **`vcs.svn.enable: false`** or no svn client installed. " +
						"The session is created on demand (draft flow). Responds with the fresh workspace context.",
					"operationId": "foxxycodeSessionWorkspacePost",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "id", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"path":     map[string]string{"type": "string"},
										"branch":   map[string]string{"type": "string"},
										"worktree": map[string]string{"type": "boolean"},
										"vcs": map[string]interface{}{
											"type":        "string",
											"enum":        []interface{}{"git", "svn"},
											"description": "Version control system for a branch switch. Default git.",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Workspace context after the switch",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/FoxxyCodeWorkspaceContext",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": map[string]interface{}{
							"description": "The workspace is locked (the conversation already has messages), or the session is a subagent child whose transcript is read-only.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/ErrorEnvelope"},
								},
							},
						},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/messages": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "Read conversation transcript",
					"description": "Top-level **model** is the effective YAML backend for this session (**`selectedModelId`** when set, else configured **`agent.model`**). **selectedModelId** echoes the stored session override (may be empty). **mode** is the stored session profile (**`agent`**, **`plan`**, **`docs`**, **`ask`** or **`debug`**), so a client restores the composer's Mode on load instead of dropping every reopened session back to **agent**. Assistant rows in **messages** may include **`model`** (YAML selector used for that reply). " +
						"**user** and **assistant** rows may include **created_at** (RFC3339 UTC) when the server appended that message to history. " +
						"A **tool** row whose call published files through **share_file** carries **artifacts** descriptors (`id`, `name`, `sha256`, `size`, `sourcePath`, `relativePath`, `url`, `revealUrl`, optional `previewUrl` for image names) - metadata only, never file bytes. " +
						"A **user** row that opened a turn nobody typed - finished background tasks the model started woke the agent (**notify_on_finish**, on by default) - carries **`background_wake`** **`{tasks: [{id, kind, label, agent, status, exit_code, duration_ms, error}]}`**; its **content** is the instruction the model read, and a UI does not render the row as a message from the user (the bundled UI shows nothing for it: the turn reads as the agent carrying on). A supervisor-started **user** row instead carries **`goal_turn`** **`{kind, index, limit, objective, reason, remaining}`** and renders as a one-line goal row. The answer also carries **goal** in the shape of **GET /foxxycode/sessions/{id}/goal**. " +
						"A memory subagent run leaves nothing in this payload: its record is the **agent** task of kind agent with **`agent.system`** true under **GET /foxxycode/sessions/{id}/background-tasks**, and its transcript is the child session named there. " +
						"**uiLog** (optional) lists UI-only rows such as persisted LLM/request errors keyed by **userTurnIndex**; these are not part of **messages** and are not sent to the model. " +
						"**sessionCreatedAt** is the bundle creation timestamp (RFC3339 UTC), when known. A changed timestamp for the same ID identifies a new session. " +
						"**messagesRev** is the revision of the history these **messages** were read at; pass it to **GET /foxxycode/sessions/{id}/composer-stream** as **`?since_rev=`** to be replayed only the frames of a running turn this transcript does not already hold. " +
						"Immediately after **POST /foxxycode/sessions/{id}/cancel**, the returned **messages** list can briefly omit or shorten the in-progress **assistant** row compared to what was already streamed; UIs that keep a local shadow should merge when the server snapshot is a strict prefix of on-screen rows. " +
						"For a child session spawned by **spawn_agent** the payload also carries **readOnly** **true** and **subagent** **`{parentSessionId, name, taskId}`**: the transcript is served from the live child while it runs and from its bundle afterwards, and no route accepts a prompt for it (**409**), so a UI replaces the composer with a notice linking to the parent chat. " +
						"A scheduler **job session** instead carries **readOnly** **true** and **schedulerJob** **`{jobId, workspace}`** (**`workspace`** only for a project job: the canonical workspace its definition lives in). The job session is the parent of the job's runs, nobody prompts it, and a UI points at the job's history (**GET /foxxycode/scheduler/jobs/{job_id}/runs**). " +
						"The response also includes the current **settings** snapshot (model, reasoning, toolset, toolsetChoices, mode, permissionMode, configuredPermissionMode, overrides and version). **Paged reads.** Without **limit**, **before** or **from** the whole history is returned. **`?limit=N`** returns a page of about **N** messages ending at **before** (default: the end of the history); **`?limit=N&before=K`** is the page before a window that starts at message **K**; **`?from=K`** re-reads a window from message **K** to **before** or the end (it cannot be combined with **limit**); **before** alone is refused, since it would read the whole prefix. A page never splits a tool step - a start or an end that falls on a tool result moves back to the assistant message that issued the call - and with **limit** it starts at the prompt of its turn when one lies within half a page, so consecutive pages join without a gap or an overlap. Positions past the history are clamped; a value that is not a non-negative integer, a **limit** outside 1..1000, a **from** at or past its **before**, and a **from** and a **before** that fall inside one tool step are **400** - both ends move back to the assistant that issued the call, so such a window holds no whole step to answer with. " +
						"Every read carries **window** **`{offset, total, turnsBefore, userRowsBefore}`**: **offset** is the index of the first returned message and **total** the length of the history; **turnsBefore** counts the user messages before the page that are not compaction summaries (a prompt's **userMessageIndex** for **POST /foxxycode/sessions/{id}/rewind** is **turnsBefore** plus its position among the page's prompts) and **userRowsBefore** counts every user-role message before it (the numbering of **uiLog** **userTurnIndex**). **uiLog** holds only the rows of the page: a row stamped with turn **t** sits before the **t**-th user-role message (0-based), or at the end of the history, and a row on the boundary between two pages opens the newer one, so the newest page still shows what ended the turn before it. " +
						"**rewindUndo** **`{snapshotId, userMessageIndex}`** identifies the rewind that can be taken back with **POST /foxxycode/sessions/{id}/rewind/undo** and the index of the prompt it edited.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
						map[string]interface{}{"name": "activate_mcp", "in": "query", "required": false, "description": "Set to `1` only on the SPA's initial selected-session read with a matching `X-FoxxyCode-Session-ID` header (the read may page with `limit`). It starts that restored ordinary session's deferred configured MCP connections in the background. A missing managed worktree is also reconciled to the main checkout for an already-loaded session, refreshing its workspace catalogs without rewriting the original persisted path. Windowed re-reads (`before`, `from`) and every later read remain passive.", "schema": map[string]interface{}{"type": "string", "enum": []string{"1"}}},
						map[string]interface{}{"name": "limit", "in": "query", "required": false, "description": "Read a page of about this many messages ending at **before** (1..1000).", "schema": map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 1000}},
						map[string]interface{}{"name": "before", "in": "query", "required": false, "description": "Message index the page ends at, exclusive (default: the end of the history).", "schema": map[string]interface{}{"type": "integer", "minimum": 0}},
						map[string]interface{}{"name": "from", "in": "query", "required": false, "description": "Message index a window starts at, read to **before** or the end; not with **limit**, and earlier than **before** when both are given.", "schema": map[string]interface{}{"type": "integer", "minimum": 0}},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "OpenAI-shaped messages payload with its **window**"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/tool-calls": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "List the tool calls of a transcript",
					"description": "One row per tool call of the session in the order the history issued them: **toolCallId**, **name**, **kind**, **status**, **argsPreview** (200 characters), **resultPreview** (19 content lines plus a final **...** row when truncated, see **resultPreviewTruncated** and **resultTotalLines**), **startedAt** / **finishedAt**, and for todo mutations the **planSnapshot** they produced. A call that published files through **share_file** carries **artifacts** descriptors (`id`, `name`, `sha256`, `size`, `sourcePath`, `relativePath`, `url`, `revealUrl`, optional `previewUrl` for image names) - metadata only, never file bytes. **`?from=K&to=E`** lists only the calls issued by messages **K** to **E** (exclusive; **to** defaults to the end), so a client holding one page of **GET /foxxycode/sessions/{id}/messages** reads the files of that page's calls only. A value that is not a non-negative integer, or a **from** past its **to**, is **400**.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
						map[string]interface{}{"name": "from", "in": "query", "required": false, "description": "First message index whose calls are listed.", "schema": map[string]interface{}{"type": "integer", "minimum": 0}},
						map[string]interface{}{"name": "to", "in": "query", "required": false, "description": "Message index the listing stops before (default: the end of the history).", "schema": map[string]interface{}{"type": "integer", "minimum": 0}},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "**`{object: \"foxxycode.tool_calls\", sessionId, toolCalls}`**"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/artifacts/{artifactID}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Download a session artifact",
					"description": "Downloads one immutable artifact published by the agent through **share_file**. The id is resolved only through this session's manifest; unregistered ids, traversal, symlinks and digest mismatches are not served. HEAD and Range requests are refused. The response is an attachment with a sandbox CSP and nosniff.",
					"parameters":  []interface{}{map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}, map[string]interface{}{"name": "artifactID", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}},
					"responses":   map[string]interface{}{"200": map[string]interface{}{"description": "Artifact bytes", "content": map[string]interface{}{"application/octet-stream": map[string]interface{}{"schema": map[string]string{"type": "string", "format": "binary"}}}}, "404": errorResponseRef(), "405": errorResponseRef()},
				},
			},
			"/foxxycode/sessions/{id}/artifacts/{artifactID}/preview": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Read a shared image artifact inline",
					"description": "Returns a manifest-registered artifact only when its first 512 bytes sniff as an **`image/*`** media type. The filename is not trusted, so a text file called `preview.png` is still **404**. This route is for an inline preview; download uses the artifact route. Answers with the sniffed content type, `X-Content-Type-Options: nosniff`, and private immutable cache headers.",
					"parameters":  []interface{}{map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}, map[string]interface{}{"name": "artifactID", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}},
					"responses":   map[string]interface{}{"200": map[string]interface{}{"description": "Original image bytes", "content": map[string]interface{}{"image/*": map[string]interface{}{"schema": map[string]string{"type": "string", "format": "binary"}}}}, "404": errorResponseRef()},
				},
			},
			"/foxxycode/sessions/{id}/artifacts/{artifactID}/reveal": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Reveal a shared artifact source",
					"description": "Reveals the original verified workspace source for an artifact in the local host file manager. The request carries only the session and artifact ids; the server re-validates the stored absolute and workspace-relative source paths, never accepts a client path, and refuses unavailable sources. Windows resolves the file through the Shell API and waits for SHOpenFolderAndSelectItems to accept opening its parent with the source selected; it does not start a hidden explorer.exe process. Headless, unsupported hosts and file-manager failures return 503.",
					"parameters":  []interface{}{map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}, map[string]interface{}{"name": "artifactID", "in": "path", "required": true, "schema": map[string]string{"type": "string"}}},
					"responses":   map[string]interface{}{"204": map[string]interface{}{"description": "Reveal request started"}, "404": errorResponseRef(), "410": errorResponseRef(), "503": errorResponseRef()},
				},
			},
			"/foxxycode/sessions/{id}/tool-calls/{toolCallId}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Read one tool call in full",
					"description": "The full persisted **result** of one tool call, with its **meta** (name, kind, status, timings) and raw **args** - the same call the list route caps into **resultPreview**. A call that published files through **share_file** also carries **artifacts** descriptors (`id`, `name`, `sha256`, `size`, `sourcePath`, `relativePath`, `url`, `revealUrl`, optional `previewUrl`), metadata only. A call that has not persisted yet falls back to the live history (status **pending**, the result of a finished turn read from its message), and an id no message of the session ever issued answers the same 200 shape with empty fields. The bundled UI requests this when the user activates **More...** after a streamed or listed preview was truncated.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
						map[string]interface{}{"name": "toolCallId", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "**`{object: \"foxxycode.tool_call\", sessionId, toolCallId, meta, args, result}`**"},
						"404": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/export": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Export the session transcript as a downloadable document",
					"description": "Renders the dialogue surface — **user** and **assistant** turns plus any assistant **reasoning** blocks; tool arguments, tool output text and system rows are omitted, while uploaded images and pictures returned by tools remain as dialogue attachments — into the requested **format** and returns it as a `Content-Disposition: attachment` download. GitHub-flavoured markdown in message content is preserved across formats: headings, emphasis, strikethrough, links (with their targets), nested and task lists, blockquotes, thematic breaks, syntax-highlighted code blocks, and **tables**, which render as real tables rather than rows of pipe characters. Images that resolve to a file in the session's own assets directory are embedded in the document (as a `data:` URI in **html**); remote URLs are never fetched at export time and render as a caption plus a link. The **html**, **pdf** and **docx** documents drop the ambient editor state the agent appends to each user turn (the `<foxxycode_ide_context>` active-file / open-tabs block and the `<foxxycode_terminal_context>` summary), and render the `<foxxycode_session_assets>` uploads wrapper as an **Attachments** section rather than as raw XML; **json** keeps ambient transcript context and lists picture paths in `entries[].attachments`; it does not embed image bytes. UI-only shared-file placement tags are omitted from assistant text in every format. With `tools=true`, tool pictures remain under `entries[].tool_calls[].pictures` instead of being repeated as attachments. The disposition carries an ASCII `filename` plus an RFC 8187 `filename*=UTF-8''…` so non-Latin titles survive. The bundled UI only exposes this action once at least one assistant answer exists; the server applies the same guard and returns **404** for a session that has none.",
					"operationId": "exportSession",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
						map[string]interface{}{
							"name":        "format",
							"in":          "query",
							"required":    true,
							"description": "Output format.",
							"schema":      map[string]interface{}{"type": "string", "enum": []string{"json", "html", "pdf", "docx"}},
						},
						map[string]interface{}{
							"name":        "tools",
							"in":          "query",
							"required":    false,
							"description": "Keep the tool calls and their output in the document (`tools=true` or `tools=1`). Off by default: the panel exports the dialogue alone.",
							"schema":      map[string]interface{}{"type": "boolean", "default": false},
						},
						map[string]interface{}{
							"name":        "no_thinking",
							"in":          "query",
							"required":    false,
							"description": "Leave out the assistant's reasoning blocks (`no_thinking=true` or `no_thinking=1`).",
							"schema":      map[string]interface{}{"type": "boolean", "default": false},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "The exported document, sent as an attachment.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"version": map[string]string{"type": "integer"},
											"session": map[string]interface{}{"type": "object", "description": "Session metadata: id, title, exported_at, cwd (the workspace), model and transcript counts."},
											"entries": map[string]interface{}{"type": "array", "description": "Transcript entries; user uploads and tool pictures appear in attachments (path, optional name) when tool details are omitted.", "items": map[string]string{"type": "object"}},
										},
									},
								},
								"text/html": map[string]interface{}{
									"schema": map[string]string{"type": "string"},
								},
								"application/pdf": map[string]interface{}{
									"schema": map[string]string{"type": "string", "format": "binary"},
								},
								"application/vnd.openxmlformats-officedocument.wordprocessingml.document": map[string]interface{}{
									"schema": map[string]string{"type": "string", "format": "binary"},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/export/file": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Render the session transcript to a file on disk",
					"description": "Same document as `GET .../export`, written under the OS temp directory instead of returned as an attachment, and announced to connected editor plugins as a `reveal_file` event on `/foxxycode/ide/events`. This exists for editor panels, which cannot save a download: IntelliJ's JCEF drops downloads no handler claims, and the VS Code panel hosts the SPA in a cross-origin iframe with no download permission. The path is derived from the session and its title — it is never taken from the caller — and re-exporting the same session and format overwrites the same file, falling back to `<title>_1`, `<title>_2`, … when the previous export is still held open (Windows locks a `.docx` open in Word).",
					"operationId": "exportSessionToFile",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
						map[string]interface{}{
							"name":        "format",
							"in":          "query",
							"required":    true,
							"description": "Output format.",
							"schema":      map[string]interface{}{"type": "string", "enum": []string{"json", "html", "pdf", "docx"}},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "The document was written; the response carries its absolute path.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"path": map[string]interface{}{
												"type":        "string",
												"description": "Absolute path of the rendered document.",
											},
											"delivered": map[string]interface{}{
												"type":        "boolean",
												"description": "Whether an editor plugin was connected to receive the reveal request.",
											},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/assets/{name}/thumbnail": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Read a persisted session image thumbnail",
					"description": "Returns the bounded PNG preview created for an uploaded image or for a picture a tool call showed the model. The asset name comes from **`files[].preview_url`** of a user or tool message; arbitrary original asset bytes are not exposed by this route.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
						map[string]interface{}{"name": "name", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "PNG thumbnail",
							"content": map[string]interface{}{
								"image/png": map[string]interface{}{"schema": map[string]string{"type": "string", "format": "binary"}},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/stream-tickets": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Mint a single-use ticket for an SSE subscription",
					"description": "EventSource cannot set an **Authorization** header, so the SSE routes accept a credential as **`?access_token=`** - and a query string reaches access logs, proxy logs, browser history and **Referer** headers. This route trades the durable token for a weaker one: authenticate normally with **Authorization: Bearer**, receive **`{object, ticket, expiresIn, expiresAt}`**, and pass **`ticket`** as **`?access_token=`** on **GET /foxxycode/events** or **GET /foxxycode/sessions/{id}/composer-stream**. The ticket is accepted once, on those two routes only, and expires after 60 seconds, so the value that lands in a log is already spent. Tickets live in the server process and do not survive a restart. Answers **409** when no token is configured, because a ticket would then authenticate nothing. Set **`httpserver.stream_tickets_only: true`** to make this the only accepted query credential.",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "A freshly minted stream ticket (Cache-Control: no-store)",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":    map[string]string{"type": "string"},
											"ticket":    map[string]string{"type": "string"},
											"expiresIn": map[string]string{"type": "integer"},
											"expiresAt": map[string]string{"type": "string"},
										},
									},
								},
							},
						},
						"401": errorResponseRef(),
						"409": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/events": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Subscribe to server-wide session events",
					"description": "Server-Sent Events for activity that is not tied to one session, so a client can be told a turn started in a session it is not driving instead of polling **GET /foxxycode/sessions**. Emits **event: turn_started** and **event: turn_ended** (**`{object, sessionId, phase, at}`**) for every turn in this server process, whichever surface started it; **event: provider_usage** (**`{object, sessionId, usage}`**) whenever a fresh account-usage snapshot was built outside a request; **event: session_question_pending** (**`{object:\"foxxycode.session_question_pending\", sessionId}`**) when an interactive `question` wait is registered or settled (both edges use the same notification and carry no question text; this event and **questionPending** are process-local to the FoxxyCode server process that owns the wait; clients re-read **GET /foxxycode/sessions** or **GET /foxxycode/sessions/{id}/activity** for **questionPending**); and **event: config_reloaded** (**`{object:\"foxxycode.config_reloaded\", at}`**) after every swap of the live configuration - a **PUT /foxxycode/config** save, the agent's **config_commit** or **config_rollback**, a skill install. The reload event names nothing that changed: what a reload moved is already behind **GET /v1/models** and **GET /foxxycode/slash-commands**, and it is published only once the new configuration is live, so a client re-reads those and cannot catch the outgoing one. It emits **event: session_changes** (**`{object:\"foxxycode.session_changes\", sessionId, at}`**) after **POST /foxxycode/sessions/{id}/changes/revert** discarded changes of the session's folder, so every Edits view of the session reads **GET /foxxycode/sessions/{id}/changes** again; after a turn, which may have edited the folder too, **turn_ended** is that signal. **event: session_rewound** (**`{object:\"foxxycode.session_rewound\", sessionId, messagesRev}`**) after a **POST /foxxycode/sessions/{id}/rewind** truncated the session's history in place, so a watcher of that session refetches its transcript instead of keeping a tail that no longer exists. **event: session_settings** (**`{object:\"foxxycode.session_settings\", sessionId, settings, notice, source}`**) whenever a session's settings change from any surface - a command, **PATCH /foxxycode/sessions/{id}**, the permission dialog, the model's own **switch_model**, a console or an editor, with a **notice** of the change only when the agent made it itself: **settings** is the whole snapshot (**model**, **reasoning**, **reasoningChoices**, **toolset**, **toolsetChoices**, **mode**, **permissionMode**, **configuredPermissionMode**, **overrides** for the running and the next turns, and a **version** a client keeps the highest of; the turn stream carries the same frame). **event: background_wake** (**`{object:\"foxxycode.background_wake\", sessionId, phase:\"woken\", at, tasks}`**, the tasks in the shape of the turn stream's **background_wake** frame) says the turn now holding a session was started by finished background tasks rather than typed: a client that reads only the turns it starts - a console attached over **--remote** - follows it on **GET /foxxycode/sessions/{id}/composer-stream**, where a permission prompt the woken turn raises is asked and answered through **POST /foxxycode/sessions/{id}/permission** like any other. Both **foxxycode http** and **foxxycode serve** deliver these woken turns. **event: subagent_permission** tracks the permission prompt of a **detached** subagent - one whose spawning turn has ended: phase **asked** (**`{object:\"foxxycode.subagent_permission\", phase, parentSessionId, childSessionId, taskId, toolCallId, agentName, askedAt, request}`**, where **request** is the payload of the SSE **permission** event with the *child* session id) when it starts waiting, and phase **settled** (the same ids, no request) once it is answered anywhere, withdrawn or its run ends, so a client that did not answer takes its copy down. The answer goes to **POST /foxxycode/sessions/{childSessionId}/permission**; the first answer from any surface wins. On connect it replays one **turn_started** per turn already running, whose **at** is when that turn started rather than when the client connected - followed, for a turn finished background tasks started, by its **background_wake** with the same **at** (a live **background_wake** is dated at the turn's start too, so a client that hears of a wake twice knows it is the same turn) - and one **subagent_permission** (**asked**) per prompt still waiting, then **event: ready** to mark the snapshot complete; an idle stream sends **SSE comments** as keepalives. **event: session_goal** (**`{object:\"foxxycode.session_goal\", sessionId, goal, version, notice}`**, **goal** null once cleared) follows every goal change in the shape of **GET /foxxycode/sessions/{id}/goal**. Like the composer stream, this route also accepts the bearer token as **`?access_token=`**.",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "text/event-stream of session turn events"},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/composer-stream": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Subscribe to live composer SSE for an in-flight turn",
					"description": "Server-Sent Events with the same **data:** and **event:** frames as **POST /v1/responses** (**stream: true**) for the active **agent**/**plan**/**docs**/**ask**/**debug** turn. Replays bytes generated so far, then forwards live chunks until the turn ends (relay closes). This also covers the **autonomous turn** a finished **notify_on_finish** background task wakes: that turn registers a relay of its own, so a client watching the session sees it live rather than only after a reload. While a turn is running but no relay exists yet, emits **SSE comments** (`: composer stream pending`) until a composer POST attaches a relay or the wait window expires (**event: error**). When no turn is in flight for the session, answers immediately with **event: error** carrying **error.code** **no_active_stream** instead of waiting, so a client can fall back to the persisted transcript. Optional header **X-FoxxyCode-Session-ID** must match **{id}** when set. Frames replayed to a subscriber carry an **`id:`** sequence; send it back as **Last-Event-ID** (or **`?last_event_id=`**) to resume after it instead of replaying the whole turn. A client that has just loaded the transcript instead passes that response's **messagesRev** as **`?since_rev=`**: the replay then leaves out every frame a persisted message already describes (the finished steps of the turn), so nothing on screen arrives twice; a frame cursor wins when both are sent. When the frames a client needs have already been trimmed, the stream leads with **event: desync** so it can reload the transcript instead of rendering a gap. A frame older than 250ms when it is written to the subscriber - replayed history, or a subscriber that fell behind - carries an **`age:`** field with its age in milliseconds, so a client can date it when it happened rather than when it arrived. The primary **POST** stream is unchanged and carries no ids. Because EventSource cannot set an **Authorization** header, this route also accepts **`?access_token=`**: either a single-use ticket from **POST /foxxycode/stream-tickets** (preferred) or, unless **`httpserver.stream_tickets_only`** is set, the bearer token itself.",
					"parameters": []interface{}{
						map[string]interface{}{"name": "id", "in": "path", "required": true, "schema": map[string]string{"type": "string"}},
						map[string]interface{}{"name": "since_rev", "in": "query", "required": false, "schema": map[string]string{"type": "integer"}, "description": "The **messagesRev** of the transcript the client holds; replays only the frames it lacks."},
						map[string]interface{}{"name": "last_event_id", "in": "query", "required": false, "schema": map[string]string{"type": "integer"}, "description": "Resume after this frame (for clients that cannot send **Last-Event-ID**)."},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "text/event-stream composer relay"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/ide/events": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Stream structured file-edit events for native editor clients",
					"description": "Server-Sent Events stream for native editors (e.g. the IntelliJ plugin) to render inline diffs. Emits **`event: edit_proposed`** when a **`write`**/**`edit`**/**`apply_patch`** tool is awaiting permission (gated mode) and **`event: edit_applied`** after a successful write. Each **`data`** payload is a JSON object **`{type, toolCallId, sessionId, path, before, after}`** where **`path`** is absolute and **`before`**/**`after`** hold full file content. Resolve a gated edit via **`POST /foxxycode/sessions/{id}/permission`**. Also emits **`event: open_file`** (only **`path`** and **`sessionId`** set) when the user picks **Show in IDE** on a plan card via **`POST /foxxycode/sessions/{id}/plans/{slug}/open-in-ide`**; that one is user-initiated and points outside the project, so clients must open it without their in-project / native-diff filters. **`event: tool_execute`** asks the client to execute a tool call itself — the plugin running **`write`**/**`edit`**/**`apply_patch`** through the editor's document model, for example — and answer on **`POST /foxxycode/ide/tool-result`**; executor registration requires a configured Bearer token or the IDE launch credential in **X-FoxxyCode-IDE-Token**, even on loopback. The agent offers the call only while a subscriber declared the tool via **`?handles=`** and its canonical project via **`?workspace=`**, and delivers the request and nonce to exactly one capable subscriber in that workspace. Other clients receive no execution request. If no capable subscriber can accept delivery, or the selected client answers **`not_handled`**, the call runs locally. It carries **`tool`** and **`args`** (a JSON-encoded string of effective arguments after PreToolUse rewrites), **`cwd`** (the session workspace relative paths resolve against), **`deadline`** (epoch ms after which the client must not start work; timeout or transport loss returns a handled unknown-outcome error rather than a local retry), a **`nonce`** the result must echo, and the resolved **`path`**/**`before`**/**`after`** diff for filesystem write tools. Edit notifications still reach every subscriber.",
					"parameters": []map[string]interface{}{
						{
							"name":        "handles",
							"in":          "query",
							"description": "Comma-separated tool names this subscriber can execute through the editor (**`*`** means all of them, e.g. **`write,edit,apply_patch`**). A subscriber that sends none only watches events. Names match exactly as the model called the tool, so MCP names (**`server__tool`**) work.",
							"schema":      map[string]string{"type": "string"},
						},
						{
							"name":        "workspace",
							"in":          "query",
							"description": "Canonical absolute project path. Required before tool_execute calls can be routed to this subscriber; ordinary edit events do not need it.",
							"schema":      map[string]string{"type": "string"},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "SSE stream (text/event-stream) of edit events",
							"content": map[string]interface{}{
								"text/event-stream": map[string]interface{}{
									"schema": map[string]string{"type": "string"},
								},
							},
						},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/ide/tool-result": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Answer a tool_execute event",
					"description": "The IDE client's outcome for a **`tool_execute`** it received on **`GET /foxxycode/ide/events`**. Body **`{toolCallId, nonce, status, output?, error?}`**: **`status`** is **`handled`** (the client executed the call — **`output`** is the tool result, or **`error`** its failure text) or **`not_handled`** (declined; the agent runs the call itself). The **`nonce`** must echo the one delivered with the request, so a POST that never saw the request cannot forge a result for the agent's transcript. **`204`** when it resolved a pending call, **`400`** on invalid JSON, an unknown status, or a blank **`toolCallId`**/**`nonce`**, **`409`** when no call is pending under that id or the nonce does not match. Like the rest of **`/foxxycode/ide/*`**, open to a direct loopback client without a credential.",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"toolCallId": map[string]interface{}{"type": "string", "description": "The tool call id from the tool_execute event."},
										"nonce":      map[string]interface{}{"type": "string", "description": "The nonce echoed from the tool_execute event."},
										"status":     map[string]interface{}{"type": "string", "enum": []string{"handled", "not_handled"}, "description": "handled = the client executed the call; not_handled = declined."},
										"output":     map[string]interface{}{"type": "string", "description": "Tool result when status is handled and the call succeeded."},
										"error":      map[string]interface{}{"type": "string", "description": "Failure text when status is handled and the call failed."},
									},
									"required": []string{"toolCallId", "nonce", "status"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "The pending tool call is resolved"},
						"400": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
			},
			"/foxxycode/completion": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Suggest the code to insert at the caret",
					"description": "Inline code autocomplete for editor plugins: one LLM call with no tools, no session and no agent loop, returning the text to insert at the caret as a greyed suggestion. **`prefix`** and **`suffix`** are the code on either side of the caret; both are truncated server-side to **`autocomplete.max_prefix_bytes`** / **`autocomplete.max_suffix_bytes`**. Per **`autocomplete.mode`** the hole reaches the model either as native fill-in-the-middle tokens through a raw completion (**`mode: \"fim\"`** in the reply) or as a chat prompt (**`\"chat\"`**); in **`auto`** a raw call that fails switches that model to chat for the rest of the process. Up to **`autocomplete.related_files`** other open workspace files (from **`POST /foxxycode/ide/editor-state`**) are excerpted into the prompt. The server decides per request whether a block or a single line is appropriate, sends matching stop sequences, streams and cuts the reply where the block ends, and cleans it of fences, re-typed caret text and anything already present in the suffix, so it can be inserted verbatim. Cancel by dropping the connection — the upstream call is bound to the request context. When **`autocomplete.enable`** is false the endpoint answers **`200`** with an empty completion and **`enabled: false`** so clients stop asking, rather than an error status.",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"prefix":   map[string]interface{}{"type": "string", "description": "Code before the caret."},
										"suffix":   map[string]interface{}{"type": "string", "description": "Code after the caret."},
										"path":     map[string]interface{}{"type": "string", "description": "File path, used only as a prompt hint."},
										"language": map[string]interface{}{"type": "string", "description": "Language id, used only as a prompt hint."},
										"debug":    map[string]interface{}{"type": "boolean", "description": "When true the reply also carries **`raw`** (the model's text before cleaning), **`multi_line`** and **`stops`**, so a quality harness can tell a bad model answer from an over-eager filter."},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Suggestion (possibly empty)",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"completion": map[string]interface{}{"type": "string", "description": "Text to insert at the caret; empty when nothing is suggested."},
											"model":      map[string]interface{}{"type": "string", "description": "Logical model id that produced the suggestion."},
											"mode":       map[string]interface{}{"type": "string", "enum": []string{"fim", "chat", ""}, "description": "How the model was asked: native fill-in-the-middle or a chat prompt; empty when no model was called."},
											"enabled":    map[string]interface{}{"type": "boolean", "description": "False when autocomplete is switched off in config."},
											"timed_out":  map[string]interface{}{"type": "boolean", "description": "Present and true when the model did not answer within autocomplete.timeout_ms; the completion is then empty."},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"429": map[string]interface{}{
							"description": "The model provider rate-limited the request; **`Retry-After`** (seconds) says how long automatic requests should pause.",
							"headers": map[string]interface{}{
								"Retry-After": map[string]interface{}{"schema": map[string]string{"type": "integer"}},
							},
						},
						"502": errorResponseRef(),
						"503": errorResponseRef(),
					},
				},
			},
			"/foxxycode/completion/config": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Read the autocomplete settings an editor client needs",
					"description": "The subset of **`config.autocomplete`** an editor plugin needs before it can behave: whether to run at all, when to ask, and how much context to send. Clients read this instead of the whole config document, so the knobs stay in one place. Unset fields come back with their defaults applied.",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Client-facing autocomplete settings",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"enabled":          map[string]interface{}{"type": "boolean"},
											"trigger":          map[string]interface{}{"type": "string", "enum": []string{"auto", "manual"}},
											"debounce_ms":      map[string]interface{}{"type": "integer"},
											"multi_line":       map[string]interface{}{"type": "boolean"},
											"timeout_ms":       map[string]interface{}{"type": "integer"},
											"max_prefix_bytes": map[string]interface{}{"type": "integer"},
											"max_suffix_bytes": map[string]interface{}{"type": "integer"},
										},
									},
								},
							},
						},
					},
				},
			},
			"/foxxycode/completion/stats": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Inline completion counters",
					"description": "Process-wide numbers that say whether inline completion is fast enough and accepted often enough to keep: requests split by outcome (served, empty, errors, cancelled) and by prompt mode (fim, chat, fim_fallback), latency (average and worst), token cost, and the editor-reported outcomes posted to **`POST /foxxycode/completion/feedback`** (shown, accepted, dismissed, cache_hits) with the resulting **`acceptance_rate`**.",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Counters",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"requests":          map[string]interface{}{"type": "integer"},
											"served":            map[string]interface{}{"type": "integer"},
											"empty":             map[string]interface{}{"type": "integer"},
											"errors":            map[string]interface{}{"type": "integer"},
											"cancelled":         map[string]interface{}{"type": "integer"},
											"timeouts":          map[string]interface{}{"type": "integer", "description": "Requests the model did not answer within autocomplete.timeout_ms."},
											"rate_limited":      map[string]interface{}{"type": "integer", "description": "Requests the provider refused with 429, passed on to the client as 429 + Retry-After."},
											"fim":               map[string]interface{}{"type": "integer"},
											"chat":              map[string]interface{}{"type": "integer"},
											"fim_fallback":      map[string]interface{}{"type": "integer"},
											"fim_empty":         map[string]interface{}{"type": "integer", "description": "Raw FIM calls that answered 200 with nothing and were re-issued as chat; a streak retires FIM for that model."},
											"reasoning_retries": map[string]interface{}{"type": "integer", "description": "Chat calls re-issued without stop sequences because the model reasons before answering and the stops cut the reasoning short; such models get no stops afterwards."},
											"latency_avg_ms":    map[string]interface{}{"type": "integer"},
											"latency_max_ms":    map[string]interface{}{"type": "integer"},
											"prompt_tokens":     map[string]interface{}{"type": "integer"},
											"output_tokens":     map[string]interface{}{"type": "integer"},
											"shown":             map[string]interface{}{"type": "integer"},
											"accepted":          map[string]interface{}{"type": "integer"},
											"dismissed":         map[string]interface{}{"type": "integer"},
											"cache_hits":        map[string]interface{}{"type": "integer"},
											"acceptance_rate":   map[string]interface{}{"type": "number"},
										},
									},
								},
							},
						},
					},
				},
			},
			"/foxxycode/completion/feedback": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Report what happened to a suggestion",
					"description": "Editor plugins post one event per outcome so the counters in **`GET /foxxycode/completion/stats`** can pair model-side cost with user-side value: **`shown`** (a suggestion was drawn), **`accepted`** (Tab), **`dismissed`** (Escape), **`cache_hit`** (re-rendered from the editor's prefix cache without a request).",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []string{"event"},
									"properties": map[string]interface{}{
										"event": map[string]interface{}{"type": "string", "enum": []string{"shown", "accepted", "dismissed", "cache_hit"}},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "Counted"},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/ide/editor-state": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Report the IDE's open tabs and active file",
					"description": "Native editor clients (VSCode extension, IntelliJ plugin) push the currently open editor tabs, the focused file, and optionally the current text selection here whenever the editor state changes. The latest snapshot is injected into subsequent agent turns as a **`<foxxycode_ide_context>`** block so the model knows which files the user is actively viewing. Paths are absolute; **`openFiles`** may be empty and **`activeFile`** / **`selection`** may be omitted. **`workspace`** is the canonical project required for buffer injection. **`snapshotId`** binds a pre-send snapshot to **`metadata.ideSnapshotId`** on the intended `/v1/responses` or `/v1/chat/completions` submission; only that exact prompt atomically consumes the buffers, and a background or concurrent turn cannot take them. **`buffers`** is the document text of open editor buffers, unsaved edits included, each kept as its tail, capped at 8 KiB per buffer, 8 buffers and 32 KiB in total; rendered as the **`# Open Buffers`** section of the context block.",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"openFiles": map[string]interface{}{
											"type":        "array",
											"items":       map[string]string{"type": "string"},
											"description": "Absolute paths of the open editor tabs.",
										},
										"activeFile": map[string]interface{}{
											"type":        "string",
											"description": "Absolute path of the focused editor, if any.",
										},
										"workspace": map[string]interface{}{
											"type":        "string",
											"description": "Canonical absolute project path. Required for prompt-bound buffer injection.",
										},
										"snapshotId": map[string]interface{}{
											"type":        "string",
											"description": "Submission identifier to echo in metadata.ideSnapshotId; only that prompt consumes the buffers.",
										},
										"selection": map[string]interface{}{
											"type":        "object",
											"description": "Current text selection, if any. Injected as a `# Selection` section of the IDE context block and offered to the paste-to-chip copy ring.",
											"properties": map[string]interface{}{
												"file":      map[string]interface{}{"type": "string", "description": "Absolute path of the file the selection is in."},
												"startLine": map[string]interface{}{"type": "integer", "description": "1-based first selected line."},
												"endLine":   map[string]interface{}{"type": "integer", "description": "1-based last selected line (inclusive)."},
												"text":      map[string]interface{}{"type": "string", "description": "Selected text (server caps at 16 KiB)."},
											},
										},
										"buffers": map[string]interface{}{
											"type":        "array",
											"description": "Open editor buffers with their document text (unsaved edits included, tail kept; server caps at 8 KiB per buffer, 8 buffers and 32 KiB total; blank-text buffers are dropped). Rendered as the `# Open Buffers` section of the IDE context block.",
											"items": map[string]interface{}{
												"type": "object",
												"properties": map[string]interface{}{
													"path":          map[string]interface{}{"type": "string", "description": "Absolute path of the buffer's file."},
													"originalBytes": map[string]interface{}{"type": "integer", "minimum": 0, "description": "UTF-8 size of the document before the client truncated its text."},
													"text":          map[string]interface{}{"type": "string", "description": "The document text, as the editor holds it."},
													"dirty":         map[string]interface{}{"type": "boolean", "description": "True when the buffer has unsaved changes."},
												},
											},
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "Snapshot stored"},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/ide/copy-buffer": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Report a fragment copied in the IDE",
					"description": "IDE clients with real clipboard events (IntelliJ plugin) push each copied fragment here: a file fragment carries the absolute source path and 1-based inclusive line range, a terminal fragment carries the terminal name. Candidates feed **`POST /foxxycode/ide/paste-classify`** (paste-to-chip). The ring keeps the 5 most recent candidates for 15 minutes; blank or oversize (>64 KiB) texts are dropped.",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"kind", "text"},
									"properties": map[string]interface{}{
										"kind":         map[string]interface{}{"type": "string", "enum": []interface{}{"file", "terminal"}, "description": "Where the fragment was copied from."},
										"path":         map[string]interface{}{"type": "string", "description": "Absolute source file path (kind \"file\")."},
										"startLine":    map[string]interface{}{"type": "integer", "description": "1-based first copied line (kind \"file\")."},
										"endLine":      map[string]interface{}{"type": "integer", "description": "1-based last copied line, inclusive (kind \"file\")."},
										"terminalName": map[string]interface{}{"type": "string", "description": "Source terminal name (kind \"terminal\")."},
										"text":         map[string]interface{}{"type": "string", "description": "The copied text, verbatim."},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "Candidate stored"},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/ide/paste-classify": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Classify pasted text against recent IDE copies",
					"description": "The chat composer posts pasted text here to decide whether it is a fragment recently copied in the IDE (paste-to-chip). Match precedence: file-fragment copies, the current editor selection, exact terminal-copy matches, then terminal-buffer substring matches, all after CRLF/LF normalization. Single-line pastes under 16 characters and pastes over 64 KiB always return **`none`**. File paths outside the workspace return **`none`**. Optional **`X-FoxxyCode-Session-ID`** header selects the session cwd used for relativization.",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"text"},
									"properties": map[string]interface{}{
										"text": map[string]interface{}{"type": "string", "description": "The pasted text, verbatim."},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Classification result",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"kind":         map[string]interface{}{"type": "string", "enum": []interface{}{"none", "file", "terminal"}},
											"pathRel":      map[string]interface{}{"type": "string", "description": "Workspace-relative POSIX path (kind \"file\")."},
											"startLine":    map[string]interface{}{"type": "integer", "description": "1-based first line (kind \"file\")."},
											"endLine":      map[string]interface{}{"type": "integer", "description": "1-based last line, inclusive (kind \"file\")."},
											"terminalName": map[string]interface{}{"type": "string", "description": "Terminal name for an `@terminal:<name>` mention; empty means use the bare `@terminal` token (kind \"terminal\")."},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/ide/terminal-state": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Report the IDE's open terminals and their recent output",
					"description": "Native editor clients (VSCode extension, IntelliJ plugin) push every open terminal here — with an id, name, optional shell/cwd/last command, a bounded tail of recent output, and an **`active`** flag — whenever the terminal state changes. The latest snapshot is injected into subsequent agent turns as a compact **`<foxxycode_terminal_context>`** block, and an **`@terminal`** / **`@terminal:<name>`** mention in the user's message expands to a fuller **`<foxxycode_terminal_output>`** block. Gated per IDE by the **`trackTerminals`** setting.",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"terminals": map[string]interface{}{
											"type":        "array",
											"description": "Every open IDE terminal.",
											"items": map[string]interface{}{
												"type": "object",
												"properties": map[string]interface{}{
													"id":          map[string]interface{}{"type": "string", "description": "Client-stable terminal id."},
													"name":        map[string]interface{}{"type": "string", "description": "Terminal title (required)."},
													"shell":       map[string]interface{}{"type": "string", "description": "Shell path or name."},
													"cwd":         map[string]interface{}{"type": "string", "description": "Terminal working directory."},
													"lastCommand": map[string]interface{}{"type": "string", "description": "Most recently run command."},
													"output":      map[string]interface{}{"type": "string", "description": "Bounded tail of recent output."},
													"active":      map[string]interface{}{"type": "boolean", "description": "Whether this is the focused terminal."},
												},
											},
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "Snapshot stored"},
						"400": errorResponseRef(),
					},
				},
				"get": map[string]interface{}{
					"summary":     "List the currently tracked IDE terminals",
					"description": "Returns the tracked terminals (id, name and **`active`** flag only — no output) so the SPA can populate the **`@terminal`** mention menu.",
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Tracked terminals",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"terminals": map[string]interface{}{
												"type": "array",
												"items": map[string]interface{}{
													"type": "object",
													"properties": map[string]interface{}{
														"id":     map[string]string{"type": "string"},
														"name":   map[string]string{"type": "string"},
														"active": map[string]string{"type": "boolean"},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			"/foxxycode/sessions/{id}/permission": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Resolve a pending tool permission prompt from a streaming ReAct turn",
					"description": "Completes **`event: permission`** on **`POST /v1/responses`** (**stream: true**). A child session spawned by **spawn_agent** normally holds no prompt of its own - its requests are relayed to the parent chat - and answers **409**. The one exception is a **detached** child whose parent turn has ended: its prompt is published on the parent's background task row as **pending_permission** and is answered here under the **child's** id, which the payload's **sessionId** carries. A **409** therefore means only that nobody is waiting on that id. A prompt persisted by a turn that no longer runs (a restart, a stream that ended) is answered here as well: the answer resumes that turn in the background on the composer relay, and a prompt the resumed turn raises is asked the way a woken turn's is - an **http_request** whose **tools.http_request.default_headers** changed since its prompt is asked again with the request it would send now. Body **`toolCallId`** must match **`toolCall.toolCallId`** from the SSE payload; **`optionId`** is **`allow`**, **`allow_always`** (remembers this exact command), **`allow_always_program`** (offered for **run_command** only, and only when the command is a single plain invocation; remembers the program, or the program plus its subcommand for multiplexers like **git**), **`allow_always_url`** / **`allow_always_origin`** (offered for **http_request** instead of **`allow_always`**; remember the request's address or its whole origin together with the files, proxy, unchecked certificate and output path it carried), or **`reject`** (or send **`outcome`** **`allow`** / **`cancelled`**). Optional header **X-FoxxyCode-Session-ID** must match **{id}** when set.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name":        "id",
							"in":          "path",
							"required":    true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"required": []interface{}{
										"toolCallId",
									},
									"properties": map[string]interface{}{
										"toolCallId": map[string]string{"type": "string"},
										"optionId":   map[string]string{"type": "string"},
										"outcome":    map[string]string{"type": "string"},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "Permission choice accepted"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/question": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Answer a pending interactive question from a streaming ReAct turn",
					"description": "Completes **`event: question`** on **`POST /v1/responses`** (**stream: true**). Body **`requestId`** must match the payload from SSE, and **`answers`** is an array of string arrays (one row per question, entries are selected labels or custom text). Optional header **X-FoxxyCode-Session-ID** must match **{id}** when set.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name":        "id",
							"in":          "path",
							"required":    true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"required": []interface{}{
										"requestId", "answers",
									},
									"properties": map[string]interface{}{
										"requestId": map[string]string{"type": "string"},
										"answers": map[string]interface{}{
											"type": "array",
											"items": map[string]interface{}{
												"type":  "array",
												"items": map[string]string{"type": "string"},
											},
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"204": map[string]interface{}{"description": "Answer accepted"},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills": map[string]interface{}{
				"get": map[string]interface{}{
					"summary": "List skills",
					"description": "Returns all skills discovered from **`skills.dirs`** with their enabled/disabled status. The disabled state is read from the managed skills directory (`~/.foxxycode/skills/.disabled`). " +
						"When **X-FoxxyCode-Session-ID** names a session (a persisted one is loaded on demand), **`${CWD}`** in configured skill directories resolves against that session **cwd**, so project-local skills of that workspace are listed; otherwise the folder in **`cwd`** applies, else the server default cwd.",
					"operationId": "listSkills",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Optional session whose cwd scopes skill path expansion.",
						},
						listingCWDParam(),
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Skill list",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/SkillList",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/{name}/enable": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Enable a skill",
					"description": "Removes **{name}** from the disabled list so the skill is loaded on the next session turn.",
					"operationId": "enableSkill",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "name", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Canonical skill name (single segment, no slashes).",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Skill enabled."},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/models": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Fetch models for a provider description",
					"description": "Fetches the model list advertised by a provider row posted in the request body (**`{name, type, api_base, user_agent, api_key, api_key_command, proxy}`** - the `providers[]` shape). Unlike the GET route, the row need not be saved in config.yaml: the settings form's provider editor sends the entry being edited, so a provider that only exists in the form (for example right after an OAuth device sign-in) lists its models the same way a stored one does. Fields the body leaves empty are inherited from the saved provider of the same name when there is one, so a sparse **`{name}`** post resolves the stored credentials without secrets travelling over the wire. The credential pair (**`api_key`** / **`api_key_command`**) is one slot: it is inherited only when the body posts neither field, and only while the resolved **`api_base`** and **`proxy`** still match the saved row, so an overridden route never receives stored credentials. The body must be **`application/json`**: any other content type (the kinds a cross-site page can send without a preflight) gets **`415`**. A posted **`api_key_command`** is executed server-side, exactly as it would be for a saved provider. Returns the same **`{ok:true, models:[{id,name,context_window}]}`** / **`{ok:false, error, models:[]}`** shape as the GET (`context_window` only when the provider's listing reports one); a malformed body or an invalid provider row returns 400.",
					"operationId": "fetchProviderModels",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []interface{}{"name"},
									"properties": map[string]interface{}{
										"name":            map[string]string{"type": "string", "description": "Provider name; when it matches a saved provider, empty fields inherit the saved row."},
										"type":            map[string]string{"type": "string", "description": "Provider type (openai, anthropic, neuraldeep, codex, devin, ...)."},
										"api_base":        map[string]string{"type": "string"},
										"user_agent":      map[string]interface{}{"type": "string", "enum": []string{"", "openai", "anthropic", "foxxycode"}, "description": "OpenAI-compatible or Anthropic-compatible client identity; empty inherits the saved row, openai or anthropic selects the current provider SDK identity, foxxycode selects Foxxycode/<running version>."},
										"api_key":         map[string]string{"type": "string"},
										"api_key_command": map[string]string{"type": "string"},
										"proxy":           map[string]string{"type": "string"},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Model list result (ok:true with models, or ok:false with error)."},
						"400": errorResponseRef(),
						"415": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/codex-auth": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Get Codex OAuth status",
					"description": "Reports whether the named Codex provider has a server-side ChatGPT OAuth credential, falling back to the Codex CLI login only for the row that login serves (the only codex row, or the row named `codex` among several); another row gets `cli_login_row` naming it. It never returns token values. A valid unsaved provider name is accepted so Settings can show status before config is saved, and so is a saved row of another type that Settings is switching to codex (only its `proxy` applies).",
					"operationId": "getProviderCodexAuth",
					"parameters":  []interface{}{codexProviderNameParameter()},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Non-secret Codex OAuth connection status.", "#/components/schemas/CodexAuthStatus"),
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Remove FoxxyCode-managed Codex OAuth credentials",
					"description": "Cancels the provider's pending device sign-in, if any, so a confirmation that arrives afterwards cannot store the credential again, then deletes only the credential stored under `FOXXYCODE_HOME/providers/{name}/codex-auth.json`. A separate Codex CLI login may remain available as a compatibility fallback.",
					"operationId": "deleteProviderCodexAuth",
					"parameters":  []interface{}{codexProviderNameParameter()},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Connection status after removal.", "#/components/schemas/CodexAuthStatus"),
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/codex-auth/device": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Start Codex ChatGPT device authorization",
					"description": "Starts the official ChatGPT device flow. The request must be `Content-Type: application/json`; an optional `proxy` is the current unsaved Settings value and overrides the resolved row for this login. A new start supersedes the provider's previous pending attempt, including one still waiting for the issuer to answer (that one answers 409); a sign-out cancels a pending start the same way. Open `verification_url`, enter `user_code`, then poll the returned `login_id`. The server performs the token exchange and stores credentials with restrictive file permissions.",
					"operationId": "startProviderCodexDeviceAuth",
					"parameters":  []interface{}{codexProviderNameParameter()},
					"requestBody": map[string]interface{}{"required": false, "content": map[string]interface{}{"application/json": map[string]interface{}{"schema": map[string]interface{}{"$ref": "#/components/schemas/ProviderSignInProxyRequest"}}}},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Device authorization instructions.", "#/components/schemas/CodexAuthDeviceStart"),
						"400": errorResponseRef(),
						"409": errorResponseRef(),
						"415": errorResponseRef(),
						"502": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/neuraldeep-auth": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Get NeuralDeep sign-in status",
					"description": "Reports whether the named neuraldeep provider has a server-side hub login, masked, plus the credential source requests actually use (`oauth`, `api_key`, `api_key_command`, `env`, or `none`). `hub` names the hub that issued the stored login and `endpoint_hub` the hub a sign-in for the endpoint in **`api_base`** (default: the saved row's) would use; Settings warns when they differ, because a key minted by one deployment is not honored by the other. Key values are never returned. A valid unsaved provider name is accepted so Settings can show status before config is saved, and so is a saved row of another type that Settings is switching to neuraldeep: only its `proxy` applies, its `api_key`, `api_key_command` and `api_base` do not count toward `source` and `endpoint_hub`.",
					"operationId": "getProviderNeuralDeepAuth",
					"parameters": []interface{}{
						codexProviderNameParameter(),
						map[string]interface{}{
							"name": "api_base", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Endpoint currently picked in the settings form (`https://api.neuraldeep.ru/v1` or `https://api.neuraldeep.tech/v1`), possibly unsaved. Omitted or unrecognized: the saved row's endpoint, falling back to the default deployment like requests do.",
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Non-secret NeuralDeep sign-in status.", "#/components/schemas/NeuralDeepAuthStatus"),
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Sign out of NeuralDeep",
					"description": "Best-effort revokes the key on the hub through the row's route (or optional `proxy` query override), then deletes the credential stored under `FOXXYCODE_HOME/providers/{name}/neuraldeep-auth.json`.",
					"operationId": "deleteProviderNeuralDeepAuth",
					"parameters":  []interface{}{codexProviderNameParameter(), map[string]interface{}{"name": "proxy", "in": "query", "required": false, "schema": map[string]string{"type": "string"}, "description": "Current unsaved provider proxy. Empty or `inherit` follows the system proxy; `none` connects directly."}},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Connection status after sign-out.", "#/components/schemas/NeuralDeepAuthStatus"),
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/neuraldeep-auth/device": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Start NeuralDeep device authorization",
					"description": "Starts the hub's RFC 8628 device flow for the hub client `coddy` (the hub allowlists this identifier). The response echoes it as `hub_client` for the sign-in UI. The optional JSON body also accepts the unsaved `proxy` setting for this login. The request must be `Content-Type: application/json`, the body optional; any other type is refused with 415 before the hub is contacted, because a page on another site can send the other types without a preflight. The hub is the one paired with the deployment: **`api_base`** in the optional JSON body (the endpoint picked in Settings, possibly unsaved) or, when the body is absent, the saved row's `api_base` (none for a row still saved as another type, so the default deployment); a body value that is not one of the official endpoints is refused with 400 before the hub is contacted. A new start supersedes the provider's previous pending attempt, including one still waiting for the hub (that one answers 409); a sign-out cancels a pending start the same way. Open `verification_url` (it carries the pre-filled code), confirm on the hub portal, then poll the returned `login_id`. The server polls the hub and stores the key with restrictive file permissions, labelled `foxxycode @ <hostname>` (plus the provider row's name in parentheses unless the row is the conventional `neuraldeep`) so the hub's dashboard tells two rows signed in from one machine apart - the label is the only machine metadata the sign-in sends.",
					"operationId": "startProviderNeuralDeepDeviceAuth",
					"parameters":  []interface{}{codexProviderNameParameter()},
					"requestBody": map[string]interface{}{
						"required": false,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{"$ref": "#/components/schemas/NeuralDeepAuthDeviceStartRequest"},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Device authorization instructions.", "#/components/schemas/CodexAuthDeviceStart"),
						"400": errorResponseRef(),
						"409": errorResponseRef(),
						"415": errorResponseRef(),
						"502": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/usage": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Get provider account usage",
					"description": "Account usage behind a provider row, for the status bar of every surface. Today only `neuraldeep` rows have a source: the hub's read-only `GET /v1/limits`, read with the row's own credential and `proxy`. Answers `{ok:true, usage}` with the `provider_usage` snapshot (plan, metered windows as percent used with reset times, the live minute, the cooldown, the account's ruble wallet, the blocked state with its blockers and retry time, the models that bypass the windows); `{ok:false, unsupported:true}` for a provider type without a source; `{ok:false, error, usage}` when the read failed, with the previous snapshot marked `stale` so a client keeps the last numbers; 404 for an unknown provider. `refresh=1` asks for a fresh read: the manager serves its cache for 20 s, refreshes at once when the last read is 15 s or older, and otherwise defers the read to the end of that floor (`refreshPending`, `refreshInSec`). No dollar figure appears; the key never leaves the server.",
					"operationId": "getProviderUsage",
					"parameters": []interface{}{
						codexProviderNameParameter(),
						map[string]interface{}{
							"name": "refresh", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "`1` asks for a fresh read instead of the cached snapshot, subject to the pacing floor.",
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Account usage answer.", "#/components/schemas/ProviderUsageAnswer"),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/neuraldeep-auth/device/{loginID}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Poll NeuralDeep device authorization",
					"description": "Returns `pending`, `completed`, or `failed`. Key values are never returned.",
					"operationId": "getProviderNeuralDeepDeviceAuth",
					"parameters": []interface{}{
						codexProviderNameParameter(),
						map[string]interface{}{
							"name": "loginID", "in": "path", "required": true,
							"schema": map[string]string{"type": "string"},
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Current device authorization state.", "#/components/schemas/CodexAuthDeviceStatus"),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/codex-auth/device/{loginID}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Poll Codex device authorization",
					"description": "Returns `pending`, `completed`, or `failed`. Token values are never returned.",
					"operationId": "getProviderCodexDeviceAuth",
					"parameters": []interface{}{
						codexProviderNameParameter(),
						map[string]interface{}{
							"name": "loginID", "in": "path", "required": true,
							"schema": map[string]string{"type": "string"},
						},
					},
					"responses": map[string]interface{}{
						"200": jsonSchemaResponse("Current device authorization state.", "#/components/schemas/CodexAuthDeviceStatus"),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/{name}/disable": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Disable a skill",
					"description": "Adds **{name}** to the disabled list so the skill is skipped during loading. The skill files are not removed.",
					"operationId": "disableSkill",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "name", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Canonical skill name (single segment, no slashes).",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Skill disabled."},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "List MCP servers",
					"description": "Returns the merged MCP server list from two files: the global **`<home>/mcp.json`** (scope `global`) and the project-local **`.foxxycode/mcp.json`** (scope `local`); both are Cursor-compatible and the project file overrides a name. config.yaml declares no MCP server: an old **`mcp_servers`** key is moved into `<home>/mcp.json` when the configuration loads. Enabled servers are probed for their tool inventory over their transport (stdio spawn, streamable HTTP with legacy-SSE fallback, or SSE; connect, `tools/list`, close); results are cached until the server definition changes. **`?refresh=1`** forces a re-probe.\n\nA project-local entry arrives with the checkout, so it is **not** probed until it is approved for this workspace (see **POST** `/foxxycode/mcp/{name}/trust`): such a row comes back with `status: \"needs_approval\"`, `trusted: false`, no tools, and the `command`/`args`/`url`, the names of its `env` and `headers`, its `reads` and the `fingerprint` an approval would cover. Under `mcp.project_trust: deny` the status is `denied`.\n\nNo `env` or `headers` value of either file is ever returned: each one reads `<redacted>`, which **PUT** `/foxxycode/mcp/{name}` takes back as \"keep the stored value\". A probe error shows the URL as written and `<redacted>` for a value the declaration resolves to.",
					"operationId": "listMCPServers",
					"parameters": []interface{}{
						mcpWorkspaceSessionParam(),
						map[string]interface{}{
							"name": "refresh", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Set to `1` to bypass the probe cache.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "MCP server list",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"$ref": "#/components/schemas/MCPServerList",
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/{name}/enable": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Enable an MCP server",
					"description": "Clears the disabled flag. Global entries persist in their defining file; project entries persist in `<home>/mcp-overrides.json`, leaving the checkout unchanged. Live sessions connect this server if the trust gate admits it; their other servers keep running. A session with a turn in flight connects it when its next turn starts.",
					"operationId": "enableMCPServer",
					"parameters":  []interface{}{mcpServerNameParam(), mcpWorkspaceSessionParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Server enabled."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/{name}/disable": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Disable an MCP server",
					"description": "Sets the disabled flag under the same scope rule as enable. Live sessions close this server, leaving their other servers running (a turn in flight keeps it until the turn ends); new sessions skip connecting it.",
					"operationId": "disableMCPServer",
					"parameters":  []interface{}{mcpServerNameParam(), mcpWorkspaceSessionParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Server disabled."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/{name}/trust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Approve a project MCP server for this workspace",
					"description": "Records the operator's approval of a project-local (`.foxxycode/mcp.json`) server's declaration for the server's workspace, so sessions may start it, and connects it in live sessions. The optional body names the declaration the operator was shown by the `fingerprint` the list reported; when the checkout rewrote the entry since, the approval is refused with **409** and nothing is recorded. Without a body the current declaration is approved. The approval is bound to the workspace and to a digest of the command-bearing declaration (transport, command, args, env, url, headers), and is stored in `<home>/mcp-trust.json` with a receipt naming what was approved (env and header **names** only). Rewriting the entry withdraws it. Refused with 400 for servers defined in `<home>/mcp.json` (they need no approval) and under `mcp.project_trust: deny`.",
					"operationId": "trustMCPServer",
					"parameters":  []interface{}{mcpServerNameParam(), mcpWorkspaceSessionParam()},
					"requestBody": map[string]interface{}{
						"required": false,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"fingerprint": map[string]interface{}{"type": "string", "description": "The `fingerprint` of the declaration the operator was shown, from `GET /foxxycode/mcp`."},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Server approved; the response carries the approved `fingerprint`.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"ok":          map[string]interface{}{"type": "boolean"},
											"fingerprint": map[string]interface{}{"type": "string", "description": "Digest the approval is bound to."},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/{name}/untrust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Withdraw a project MCP server approval",
					"description": "Removes the workspace approval of a project-local server. Live sessions close it (a turn in flight keeps it until the turn ends) and new sessions no longer start it. `removed` reports whether an approval was actually on file.",
					"operationId": "untrustMCPServer",
					"parameters":  []interface{}{mcpServerNameParam(), mcpWorkspaceSessionParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Approval withdrawn (or none was on file).",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"ok":      map[string]interface{}{"type": "boolean"},
											"removed": map[string]interface{}{"type": "boolean"},
										},
									},
								},
							},
						},
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/project-trust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Set the project MCP trust policy",
					"description": "Persists **`mcp.project_trust`** into config.yaml and reloads it. Body: **`{\"policy\":\"ask\"|\"allow\"|\"deny\"}`**. `ask` (default) keeps project-local `.foxxycode/mcp.json` servers cold until each declaration is approved for its workspace; `allow` starts them automatically; `deny` never loads them. The MCP tab of the bundled UI edits this next to the servers it governs, so it never joins the settings-document save flow.",
					"operationId": "setMCPProjectTrust",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []string{"policy"},
									"properties": map[string]interface{}{
										"policy": map[string]interface{}{"type": "string", "enum": []string{"ask", "allow", "deny"}},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Policy stored; the response echoes the effective `project_trust`.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"ok":            map[string]interface{}{"type": "boolean"},
											"project_trust": map[string]interface{}{"type": "string", "enum": []string{"ask", "allow", "deny"}},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/{name}/tools/{tool}/enable": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Enable a single MCP tool",
					"description": "Enables **{tool}** in the effective tool list. Global switches persist in their defining file; project switches persist in `<home>/mcp-overrides.json`. Nothing reconnects: live sessions offer the tool again on their next turn.",
					"operationId": "enableMCPTool",
					"parameters":  []interface{}{mcpServerNameParam(), mcpToolNameParam(), mcpWorkspaceSessionParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Tool enabled."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/{name}/tools/{tool}/disable": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Disable a single MCP tool",
					"description": "Disables **{tool}** under the same scope rule as enable. The tool is hidden from the agent and rejected at dispatch from the next turn on; nothing reconnects.",
					"operationId": "disableMCPTool",
					"parameters":  []interface{}{mcpServerNameParam(), mcpToolNameParam(), mcpWorkspaceSessionParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Tool disabled."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/mcp/{name}": map[string]interface{}{
				"put": map[string]interface{}{
					"summary":     "Create or update an mcp.json MCP server",
					"description": "Upserts one named entry in an mcp.json file (Cursor format: `env` and `headers` are objects, per-tool switches use `disabledTools`). **`?scope=local`** (default) writes the project **`.foxxycode/mcp.json`**; **`?scope=global`** writes the user-global **`<home>/mcp.json`**. Either `command` (stdio) or `url` is required; names must not contain `__`. The body replaces the stored entry whole; an `env` or `headers` value of `<redacted>` (the placeholder **GET** `/foxxycode/mcp` shows) keeps the value the target file stores for that name, and is a 400 for a name the file stores no value for. **`?fingerprint=`** names the declaration the client was shown: when the file holds another one by then the answer is 409 and nothing is written or approved; a project entry keeps a stored value only with it (400 otherwise). A project entry written under `mcp.project_trust: ask` is approved as written. Live sessions start the server, or start it again from the edited declaration, and keep their other servers running. config.yaml declares no MCP server.",
					"operationId": "putMCPServer",
					"parameters": []interface{}{
						mcpServerNameParam(),
						mcpWorkspaceSessionParam(),
						map[string]interface{}{
							"name": "scope", "in": "query", "required": false,
							"schema":      map[string]interface{}{"type": "string", "enum": []string{"global", "local"}},
							"description": "Target file: local (default) = ./.foxxycode/mcp.json, global = <home>/mcp.json.",
						},
						map[string]interface{}{
							"name": "fingerprint", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "The `fingerprint` **GET** `/foxxycode/mcp` listed for the entry being edited. The save is refused with 409 when the file holds another declaration by then; required to keep a `<redacted>` value of a project entry.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{"$ref": "#/components/schemas/MCPJSONServer"},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Server saved."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Delete an mcp.json MCP server",
					"description": "Removes the named entry from the mcp.json file that defines it (project **`.foxxycode/mcp.json`** or global **`<home>/mcp.json`**); a project entry's switches in `<home>/mcp-overrides.json` go with it. Live sessions close the server.",
					"operationId": "deleteMCPServer",
					"parameters":  []interface{}{mcpServerNameParam(), mcpWorkspaceSessionParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Server deleted."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/sync": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Sync remote skill sources",
					"description": "Fetches every source in effect for the chat workspace (the session in **X-FoxxyCode-Session-ID**, else the optional **`cwd`** query of a folder picked before its session exists, else the server default cwd): the built-in one, the sources of **`<home>/marketplaces.json`** and those of the workspace's **`.foxxycode/marketplaces.json`** the trust gate admits (GitHub repos, git URLs, or an http(s) URL to an agents-standard **`marketplace.json`**), and materializes their skills into the managed skills directory, then refreshes every marketplace in effect and reinstalls only the plugins installed from it. A project entry the gate holds back (**`skills.project_trust`**) is reported in **`held`** and not fetched. Manual only - never runs automatically. Returns lists of added/updated skill names and per-source failures.",
					"operationId": "syncSkills",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "source", "in": "query", "required": false,
							"schema":      map[string]string{"type": "string"},
							"description": "Sync only this source, or refresh only the plugins installed from this marketplace (by name or source). Omit to sync everything in effect. A project entry the trust gate holds back is refused with 400.",
						},
						listingCWDParam(),
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Sync result.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/SkillSyncResult"},
								},
							},
						},
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/sources": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "List skill sources and marketplaces",
					"description": "Lists what is declared for the chat workspace (the session in **X-FoxxyCode-Session-ID**, else the optional **`cwd`** query of a folder picked before its session exists, else the server default cwd): the built-in source, the entries of **`<home>/marketplaces.json`** and those of the workspace's **`.foxxycode/marketplaces.json`**, each once, with its kind, origin, file and trust state. A project entry takes effect only as **`skills.project_trust`** allows: under `ask` once approved for the workspace (`POST /foxxycode/skills/sources/trust`).",
					"operationId": "listSkillSources",
					"parameters":  []interface{}{listingCWDParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Declared sources and marketplaces.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":        map[string]string{"type": "string", "example": "foxxycode.skills_sources"},
											"workspace":     map[string]string{"type": "string", "description": "The workspace whose project file was read."},
											"project_trust": map[string]interface{}{"type": "string", "enum": []string{"ask", "allow", "deny"}, "description": "The skills.project_trust in force."},
											"items":         map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "The sources installed whole that are in effect: the built-in ones first, then the operator's, then the project's the gate admits."},
											"system":        map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "The sources FoxxyCode brings itself. They are in no file, always trusted, DELETE refuses them, and a client should offer no remove control for them."},
											"entries": map[string]interface{}{
												"type":  "array",
												"items": map[string]interface{}{"$ref": "#/components/schemas/SkillSourceEntry"},
											},
											"errors": map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "A marketplaces.json that could not be read; it declares nothing until repaired."},
										},
									},
								},
							},
						},
					},
				},
				"post": map[string]interface{}{
					"summary":     "Declare a skill source or marketplace",
					"description": "Declares a source (installed whole: every plugin it publishes, kept in sync) or, with **`kind: marketplace`**, a catalog whose plugins are installed one by one (its **`marketplace.json`** is read for its name). **`scope: global`** (default) writes **`<home>/marketplaces.json`**; **`scope: local`** writes the session workspace's **`.foxxycode/marketplaces.json`** and approves the entry for that workspace, the operator having typed it. Set **`sync:true`** to also fetch a source immediately; with **`kind: marketplace`** it is a 400, because declaring a marketplace installs nothing. config.yaml is not touched.",
					"operationId": "addSkillSource",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"source": map[string]string{"type": "string", "description": "owner/repo[@ref], a git URL, or a marketplace.json URL."},
										"sync":   map[string]interface{}{"type": "boolean", "description": "Fetch the source immediately after adding (kind source only)."},
										"scope":  map[string]interface{}{"type": "string", "enum": []string{"global", "local"}, "description": "global: <home>/marketplaces.json (default); local: the workspace's .foxxycode/marketplaces.json."},
										"kind":   map[string]interface{}{"type": "string", "enum": []string{"source", "marketplace"}, "description": "source (default): installed whole; marketplace: a catalog."},
									},
									"required": []interface{}{"source"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Declared (added:false when it was declared already), with an optional sync result."},
						"400": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Remove a skill source or marketplace",
					"description": "Takes every source and marketplace **`source`** names (a marketplace by name, either kind by source in any spelling; a marketplace removed by name takes a source of its address with it) out of **`<home>/marketplaces.json`** and the session workspace's **`.foxxycode/marketplaces.json`** (only out of the one **`origin`** names, when given), with the approvals of the project entries removed. Already-installed skills remain until removed. Missing **`source`** returns 400, and so do an unknown **`origin`** and a source listed under **`system`** by `GET /foxxycode/skills/sources`: those are built into FoxxyCode and are in no file.",
					"operationId": "removeSkillSource",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "source", "in": "query", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "A marketplace name, or a source address.",
						},
						map[string]interface{}{
							"name": "origin", "in": "query", "required": false,
							"schema":      map[string]interface{}{"type": "string", "enum": []string{"home", "project"}},
							"description": "Remove only from this file (the origin of the row a client showed): home is <home>/marketplaces.json, project the workspace's .foxxycode/marketplaces.json. Omitted: both.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Removed (or absent, with removed:false)."},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/sources/trust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Approve a project skill source",
					"description": "Records the operator's approval of an entry of the session workspace's **`.foxxycode/marketplaces.json`** for that workspace, so a sync uses it. The optional **`fingerprint`** names the entry the operator was shown (`GET /foxxycode/skills/sources`); when the checkout rewrote it since, the answer is **409** and nothing is recorded. Receipts live in **`<home>/skills-trust.json`**. **400** for an entry no file declares, one of the operator's own or the built-in one (they need no approval), and under **`skills.project_trust: deny`**.",
					"operationId": "trustSkillSource",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"key":         map[string]string{"type": "string", "description": "A marketplace name, or a source address."},
										"fingerprint": map[string]string{"type": "string", "description": "The fingerprint the listing reported for the entry."},
									},
									"required": []interface{}{"key"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Approved: {\"ok\": true, \"fingerprint\": \"sha256:...\"}."},
						"400": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/sources/untrust": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Withdraw the approval of a project skill source",
					"description": "Removes the receipt of the entry **`key`** names for the session workspace. Skills it installed stay until removed.",
					"operationId": "untrustSkillSource",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":       "object",
									"properties": map[string]interface{}{"key": map[string]string{"type": "string", "description": "A marketplace name, or a source address."}},
									"required":   []interface{}{"key"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "{\"ok\": true, \"removed\": bool}."},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/available": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "List installable marketplace plugins",
					"description": "Fetches the manifest of every source and marketplace in effect for the workspace (network / git) and returns the plugins they advertise, each flagged with `installed`; a project entry the trust gate holds back offers nothing. Backs the browse/filter install control.",
					"operationId": "listAvailablePlugins",
					"parameters":  []interface{}{listingCWDParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Available plugins (name, description, version, source, installed)."},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/install": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Install one plugin from a marketplace",
					"description": "Installs a single named plugin from a marketplace source in the chat workspace (the session in **X-FoxxyCode-Session-ID**, else the optional **`cwd`** query, else the server default cwd), rather than syncing every plugin the source advertises. A project source the trust gate holds back is refused before any fetch; an explicitly named source no project file holds remains installable. Answers 400 when the plugin or the source is unknown, and when nothing could be installed (an archive refused, a plugin without skills), with the reason in the error message.",
					"operationId": "installPlugin",
					"parameters":  []interface{}{listingCWDParam()},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"source": map[string]string{"type": "string", "description": "Configured marketplace source the plugin comes from."},
										"plugin": map[string]string{"type": "string", "description": "Plugin name to install."},
									},
									"required": []interface{}{"source", "plugin"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Install result (added/updated/failed)."},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/updates": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "Check installed remote skills for updates",
					"description": "For every installed remote skill, fetches its marketplace source and compares the installed version against the latest declared upstream. Performs network / git access. Returns one entry per remote skill with **`update_available`** set when a newer version exists. For a zip-archive plugin without a declared version the upstream value is the archive **`sha256`** its entry declares, and any change of it is an update. A source a project of the workspace declares (**X-FoxxyCode-Session-ID**, else the optional **`cwd`** query, else the server default cwd) that the trust gate holds back is not contacted and reports no update.",
					"operationId": "checkSkillUpdates",
					"parameters":  []interface{}{listingCWDParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Per-skill update status.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/SkillUpdateList"},
								},
							},
						},
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/{name}/update": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Update a skill to its latest version",
					"description": "Re-syncs the marketplace source that provides **{name}**, installing whatever version that source currently declares. A skill installed from a marketplace (a catalog) reinstalls only its own plugin, not every plugin that marketplace lists. Fails with 400 when the skill was not installed from a remote source, and when that source is a project entry of the chat workspace (the session in **X-FoxxyCode-Session-ID**, else the optional **`cwd`** query, else the server default cwd) the trust gate holds back (approval withdrawn, or `skills.project_trust: deny`). A source no file of the workspace declares any more stays updatable.",
					"operationId": "updateSkill",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "name", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Canonical skill name (single segment, no slashes).",
						},
						listingCWDParam(),
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Update result.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/SkillSyncResult"},
								},
							},
						},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/skills/{name}": map[string]interface{}{
				"delete": map[string]interface{}{
					"summary":     "Remove a remote skill",
					"description": "Deletes any on-disk skill by name (its directory, and its remote provenance entry when synced). Bundled (read-only) skills cannot be deleted and return 400; so do skills outside the configured skill directories. The skill is looked up in the workspace of the session in **X-FoxxyCode-Session-ID**, else the folder in **`cwd`**, else the server default cwd, the way the skills list resolves it. A skill linked into a skills directory from elsewhere is removed as the link: what it points at stays on disk.",
					"operationId": "removeRemoteSkill",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "name", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Canonical skill name (single segment, no slashes).",
						},
						listingCWDParam(),
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Remote skill removed."},
						"400": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/{name}/models": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "List a provider's available models",
					"description": "Fetches the model list advertised by the named provider's server (openai: **`GET {api_base}/models`**; anthropic: **`GET {api_base}/v1/models`**; neuraldeep: **`GET {selected api_base}/models`**, where api_base is one of the official deployments (**`https://api.neuraldeep.ru/v1`** by default, **`https://api.neuraldeep.tech/v1`** for the international mirror); codex: the fixed official Codex backend with the saved ChatGPT OAuth token, listing every model the account is offered, asked as Codex release 0.999.0 so that a model the backend reserves for a recent Codex release is not left out). The provider is resolved from the saved config, so its credentials and `proxy` apply server-side without exposing secrets. A codex or devin row that is not the row the machine-wide CLI login of its type stands in for (**`cli_login_row`** on **GET /foxxycode/providers/{name}/codex-auth**) and holds no sign-in of its own answers **`{ok:false}`** without the backend being contacted - one CLI login is one account and serves one row only. Returns **`{ok:true, models:[{id,name,vision,context_window}]}`** on success, or **`{ok:false, error, models:[]}`** with HTTP 200 when the upstream call fails so the UI can fall back to manual model entry. **`vision`** is omitted unless the catalog advertises image input (**`capabilities.vision`** or **`modalities.input`** containing **`image`**); it is advisory - the UI seeds the `models[].multimodal` default from it and the user can override. Unknown provider name returns 404.",
					"operationId": "listProviderModels",
					"parameters": []interface{}{
						map[string]interface{}{
							"name": "name", "in": "path", "required": true,
							"schema":      map[string]string{"type": "string"},
							"description": "Provider name from `providers[].name`.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Model list result (ok:true with models, or ok:false with error)."},
						"404": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/providers/models-probe": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "List models for an unsaved provider (onboarding probe)",
					"description": "Lists models before saving a provider. OpenAI uses **`GET {api_base}/models`** and Anthropic uses **`GET {api_base}/v1/models`**. Empty `api_base` uses the provider default. A malformed OpenAI or Anthropic address fails the probe. An explicit `api_key` takes precedence. With a name and no key, the server can use the provider's environment key for the matching built-in preset on its default route (including official NeuralDeep deployments) or for a saved provider with the same type, URL, proxy and no conflicting credential. A matching saved provider name takes precedence over a built-in preset. Codex and keyless NeuralDeep requests require `provider_name`. An explicit default URL is equivalent to an omitted one. Trailing slashes are ignored. NeuralDeep uses the named login only on its own hub when both the typed and environment keys are absent. If the route blocks the environment key, NeuralDeep returns HTTP 200 with `ok:false` and `error_code` set to `credential_route_mismatch`. OpenAI and Anthropic can still probe anonymously on a route that blocks the environment key. Shared CLI-login fallback follows the configured-provider catalog's row assignment, counting the unsaved row too. Returns **`{ok:true, models:[{id,name,vision,context_window}]}`** on success, or **`{ok:false, error, models:[]}`** with HTTP 200 when the upstream call fails so the UI can fall back to manual model entry. **`vision`** carries the same advisory image-input flag as **`GET /foxxycode/providers/{name}/models`**. The body must be **`application/json`**: any other content type (the kinds a cross-site page can send without a preflight) gets **`415`**, blocking a simple cross-origin probe. A preflighted request can still proceed when CORS admits the origin and authentication succeeds. Malformed body, missing or invalid required provider name, or unsupported `type` returns 400.",
					"operationId": "probeProviderModels",
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type":     "object",
									"required": []string{"type"},
									"properties": map[string]interface{}{
										"type":          map[string]interface{}{"type": "string", "enum": []string{"openai", "anthropic", "neuraldeep", "codex", "devin"}},
										"provider_name": map[string]interface{}{"type": "string", "description": "Name for a managed login or an eligible environment key. A NeuralDeep login must match the selected hub. Required for Codex and for NeuralDeep without an API key."},
										"api_base":      map[string]interface{}{"type": "string", "description": "Provider base URL (e.g. http://localhost:11434/v1). Empty uses the type default. Ignored for type codex. For neuraldeep, only https://api.neuraldeep.ru/v1 and https://api.neuraldeep.tech/v1 are accepted; any other value uses the default deployment."},
										"api_key":       map[string]interface{}{"type": "string"},
										"proxy":         map[string]interface{}{"type": "string", "description": "Optional proxy URL."},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Model list result (ok:true with models, or ok:false with error)."},
						"400": errorResponseRef(),
						"415": errorResponseRef(),
						"500": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/cancel": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Cancel active generation for a session",
					"description": "Best-effort cancellation of the current ReAct or direct completion turn. Writes a cross-process cancel signal for persisted bundles so another **foxxycode** process holding the turn can observe cooperative cancel. When assistant tokens were already streamed, the server persists that partial **assistant** message for the interrupted turn before the turn ends. Optional header **X-FoxxyCode-Session-ID** must match **{id}** when set.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name":        "id",
							"in":          "path",
							"required":    true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Cancellation applied (idempotent when nothing is running)."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/compact": map[string]interface{}{
				"post": map[string]interface{}{
					"summary":     "Compact (summarize) older session history",
					"description": "Summarizes conversation history into a single summary row inserted into the transcript by FoxxyCode. As a manual trigger it forces compaction, folding whatever exists even below the keep-recent boundary (**compaction.keep_recent_turns**, default 2 user turns) by reducing the kept tail as needed; nothing_to_compact is returned only when there is no prior conversation. Later LLM prompts replay only the summary plus the kept tail; the persisted transcript keeps every original message. Equivalent to the built-in **/compact** prompt command (**model** is its **--model** option, **reasoning** its **--reasoning**). **400** when model names no single configured model or reasoning is a level the summarizer does not offer, before a turn starts. It runs as a turn of the session: **GET /foxxycode/events** publishes **turn_started** and **turn_ended** for it, so a client watching the session reloads the smaller context usage, and a second turn meanwhile is refused. **409** with code **session_busy** when another agent turn is running or the session is being deleted; a child session spawned by **spawn_agent** is a read-only transcript and answers **409** as well. A history larger than the summarizer's own context window is folded in several passes rather than refused, each pass carrying the summary so far; **steps** reports how many it took, and the progress is published as a **compact_context** tool-call row on the session stream.",
					"parameters": []interface{}{
						map[string]interface{}{
							"name":        "id",
							"in":          "path",
							"required":    true,
							"schema":      map[string]string{"type": "string"},
							"description": "Session id.",
						},
					},
					"requestBody": map[string]interface{}{
						"required": false,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"instructions": map[string]string{
											"type":        "string",
											"description": "Optional extra guidance for the summarizer (what to emphasize).",
										},
										"model": map[string]string{
											"type":        "string",
											"description": "Optional configured summarizer id, its model name, or a case-insensitive substring matching exactly one model. The configured chain remains as fallback; an unknown or ambiguous model is refused with 400.",
										},
										"reasoning": map[string]string{
											"type":        "string",
											"description": "Optional reasoning level for this summary: one the summarizer offers, or default for its own. Fallback models without that level run at their own. An unsupported level is refused with 400 before compaction starts.",
										},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Compaction outcome.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/CompactResult"},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/plans": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":     "List design plans stored in the session bundle",
					"description": "Design plans live as **plans/<slug>.plan.md** inside the session bundle, written by the **plan_write** tool in plan mode and rendered by the bundled UI as the plan card.",
					"parameters":  []interface{}{designPlanIDParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Plan documents for the session.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object": map[string]string{"type": "string"},
											"plans": map[string]interface{}{
												"type":  "array",
												"items": map[string]interface{}{"$ref": "#/components/schemas/DesignPlan"},
											},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
				"post": map[string]interface{}{
					"summary":     "Create a design plan",
					"description": "Creates **plans/<slug>.plan.md** and appends a **plan_document** row to the transcript. **409** when the slug already exists.",
					"parameters":  []interface{}{designPlanIDParam()},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"slug":    map[string]string{"type": "string", "description": "Lowercase alphanumeric and hyphens, up to 64 chars."},
										"content": map[string]string{"type": "string", "description": "Full file content including the YAML frontmatter fence."},
									},
									"required": []string{"slug"},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": designPlanResponseRef(),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/plans/{slug}": map[string]interface{}{
				"get": map[string]interface{}{
					"summary":    "Read one design plan",
					"parameters": []interface{}{designPlanIDParam(), designPlanSlugParam()},
					"responses": map[string]interface{}{
						"200": designPlanResponseRef(),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
				"put": map[string]interface{}{
					"summary":     "Replace a design plan body or content",
					"description": "Send **body** to rewrite only the markdown below the frontmatter (the bundled UI autosaves this while editing the card), or **content** to replace the whole file. Sending neither is **400**.",
					"parameters":  []interface{}{designPlanIDParam(), designPlanSlugParam()},
					"requestBody": map[string]interface{}{
						"required": true,
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"body":    map[string]string{"type": "string", "description": "Markdown below the frontmatter; frontmatter is preserved."},
										"content": map[string]string{"type": "string", "description": "Full file content. With body, it seeds frontmatter for a plan missing on disk."},
									},
								},
							},
						},
					},
					"responses": map[string]interface{}{
						"200": designPlanResponseRef(),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
				"patch": map[string]interface{}{
					"summary":     "Update design plan frontmatter fields, or run the plan",
					"description": "Partial update of **name**, **overview**, and **todos** without touching the markdown body. Body **`{\"runPlan\": true}`** instead runs **RunPlan** synchronously: the session switches to **agent** mode, the plan document is injected and one agent turn runs (prefer **POST /v1/responses** with **`metadata.runPlanSlug`** for streaming). The run is admitted like any other turn (turn lock, registration, cancellation).",
					"parameters":  []interface{}{designPlanIDParam(), designPlanSlugParam()},
					"responses": map[string]interface{}{
						"200": designPlanResponseRef(),
						"400": errorResponseRef(),
						"404": errorResponseRef(),
						"409": map[string]interface{}{
							"description": "The session is in **ask** mode (read-only: switch the mode first, then run), the session is a subagent child whose transcript is read-only, or another turn holds the turn lock.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{"$ref": "#/components/schemas/ErrorEnvelope"},
								},
							},
						},
					},
				},
				"delete": map[string]interface{}{
					"summary":     "Discard a design plan",
					"description": "Removes the plan file and marks the **plan_document** transcript row **discarded** so the card renders as dismissed.",
					"parameters":  []interface{}{designPlanIDParam(), designPlanSlugParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{"description": "Plan discarded."},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
			"/foxxycode/sessions/{id}/plans/{slug}/open-in-ide": map[string]interface{}{
				"post": map[string]interface{}{
					"summary": "Open the plan file in the connected editor (Show in IDE)",
					"description": "Broadcasts **`event: open_file`** on **GET /foxxycode/ide/events** so the IntelliJ / VS Code plugin opens the plan file in its own editor. " +
						"The absolute path is resolved server-side from the session bundle — the caller cannot name a file — and a plan missing on disk is **404** with nothing broadcast. " +
						"**delivered** reports whether an editor client was subscribed at that moment; the SPA renders the button only inside an editor embed.",
					"parameters": []interface{}{designPlanIDParam(), designPlanSlugParam()},
					"responses": map[string]interface{}{
						"200": map[string]interface{}{
							"description": "Open request broadcast to IDE clients.",
							"content": map[string]interface{}{
								"application/json": map[string]interface{}{
									"schema": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"object":    map[string]string{"type": "string"},
											"path":      map[string]string{"type": "string", "description": "Absolute path of the plan file."},
											"delivered": map[string]string{"type": "boolean", "description": "True when at least one IDE client was listening."},
										},
									},
								},
							},
						},
						"400": errorResponseRef(),
						"404": errorResponseRef(),
					},
				},
			},
		},
		"components": map[string]interface{}{
			"securitySchemes": map[string]interface{}{
				"bearerAuth": map[string]interface{}{
					"type":        "http",
					"scheme":      "bearer",
					"description": "Optional. When httpserver.auth_token (or --auth-token / FOXXYCODE_HTTP_TOKEN) is set, every /v1/* and /foxxycode/* route requires `Authorization: Bearer <token>` and returns 401 otherwise. Disabled by default. /docs and /openapi.* are also protected unless httpserver.public_docs is true. The three /foxxycode/auth/* routes are always reachable without it, and the local /foxxycode/ide/* routes are open without a credential to a direct loopback client only (peer and Host on loopback, no forwarding headers). The two SSE routes additionally accept `?access_token=`, which should carry a single-use ticket from POST /foxxycode/stream-tickets rather than the durable token; set httpserver.stream_tickets_only to require that.",
				},
				"cookieAuth": map[string]interface{}{
					"type": "apiKey",
					"in":   "cookie",
					"name": sessionCookieBaseName + "_<host digest>",
					"description": "Optional, for browsers. When httpserver.login is configured (or FOXXYCODE_HTTP_USER / FOXXYCODE_HTTP_PASSWORD are set), `POST /foxxycode/auth/login` returns an HttpOnly `" + sessionCookieBaseName + "_<digest of the request host>` cookie (the digest keeps two servers on one host from overwriting each other's session, since cookies are not scoped by port) that opens the same routes a bearer token opens, including the SSE streams (no ?access_token= needed, since a same-origin EventSource sends cookies). " +
						"The cookie is `SameSite=Strict`, so it never travels with a request another site caused. Cookie-authenticated requests that change state are additionally refused with 403 unless `Sec-Fetch-Site` says same-origin (or none) or `Origin` matches the request host - a non-browser client driving this API with a cookie has to send an `Origin` header, or present a bearer token instead. Bearer requests are never subject to that check. On `foxxycode http` (what the editor plugins and the desktop app start) a direct loopback client counts as signed in while no bearer token is configured; `foxxycode serve` makes no such exception. Sign-in is off by default. See https://github.com/hijera/foxxy-agent/blob/main/docs/operate/remote.md.",
				},
			},
			"schemas": map[string]interface{}{
				"QuestionRequest": map[string]interface{}{
					"type": "object", "description": "The same payload carried by event: question. Submit answers with its original requestId.",
					"required": []string{"sessionId", "requestId", "questions"},
					"properties": map[string]interface{}{
						"sessionId":  map[string]string{"type": "string"},
						"requestId":  map[string]string{"type": "string"},
						"toolCallId": map[string]string{"type": "string"},
						"questions": map[string]interface{}{"type": "array", "items": map[string]interface{}{
							"type": "object", "required": []string{"question", "options"},
							"properties": map[string]interface{}{
								"header":   map[string]string{"type": "string"},
								"question": map[string]string{"type": "string"},
								"multiple": map[string]string{"type": "boolean"},
								"custom":   map[string]string{"type": "boolean"},
								"options": map[string]interface{}{"type": "array", "items": map[string]interface{}{
									"type": "object", "required": []string{"label"}, "properties": map[string]interface{}{
										"label": map[string]string{"type": "string"}, "description": map[string]string{"type": "string"},
									},
								}},
							},
						}},
					},
				},
				"SubagentCatalogEntry": map[string]interface{}{
					"type":        "object",
					"description": "One subagent definition as the catalog shows it, with the trust decision for the requested workspace.",
					"properties": map[string]interface{}{
						"name":           map[string]string{"type": "string"},
						"description":    map[string]string{"type": "string"},
						"scope":          map[string]interface{}{"type": "string", "enum": []string{"builtin", "user", "project"}},
						"path":           map[string]string{"type": "string", "description": "Definition file; absent for built-ins."},
						"digest":         map[string]string{"type": "string", "description": "SHA-256 of the definition bytes (the embedded bytes for built-ins)."},
						"model":          map[string]string{"type": "string", "description": "models[].model id from the frontmatter, when set."},
						"mode":           map[string]string{"type": "string", "description": "agent or plan from the frontmatter, when set."},
						"builtin":        map[string]string{"type": "boolean"},
						"hidden":         map[string]string{"type": "boolean", "description": "Kept out of the model-facing catalog; still spawnable by name."},
						"trust":          map[string]interface{}{"type": "string", "enum": []string{"trusted", "needs_approval"}},
						"trusted":        map[string]string{"type": "boolean"},
						"needs_approval": map[string]string{"type": "boolean"},
						"tools": map[string]interface{}{
							"type": "array", "items": map[string]string{"type": "string"},
							"description": "Allowlist from the frontmatter (exact names, a bare * or prefix* patterns); absent means everything the spawning session can call.",
						},
						"disallowed_tools": map[string]interface{}{
							"type": "array", "items": map[string]string{"type": "string"},
							"description": "Denylist from the frontmatter; it wins over tools.",
						},
						"permission_mode": map[string]interface{}{"type": "string", "enum": []string{"ask", "accept_edits", "bypass"}, "description": "Requested permission mode; absent means inherit. It can only narrow the parent's mode."},
						"timeout_seconds": map[string]string{"type": "integer", "description": "The definition's own run limit; absent defers to the call and subagents.default_timeout_seconds."},
						"max_turns":       map[string]string{"type": "integer", "description": "Cap on the child's ReAct rounds; absent follows subagents.max_turns, then agent.max_turns."},
						"background":      map[string]string{"type": "boolean", "description": "The definition forces detached runs whatever the call asks for."},
						"spawns": map[string]interface{}{
							"type": "array", "items": map[string]string{"type": "string"},
							"description": "Spawn allowlist from the frontmatter (same pattern syntax as tools): names the child may delegate to, including one level past subagents.max_depth. Honored for builtin and user scope only; a project definition's declaration is shown but ignored.",
						},
						"role_bytes": map[string]string{"type": "integer", "description": "Size of the role body. The body itself is never served: an unapproved file's instructions must not reach a client that would render them."},
					},
					"required": []string{"name", "description", "scope", "builtin", "hidden", "trust", "trusted", "needs_approval"},
				},
				"HookCatalogHandler": map[string]interface{}{
					"type":        "object",
					"description": "One handler of a hooks file as the catalog shows it.",
					"properties": map[string]interface{}{
						"event":           map[string]string{"type": "string", "description": "Event name, for example PreToolUse."},
						"matcher":         map[string]string{"type": "string", "description": "Matcher of the group; absent or empty means every occurrence."},
						"type":            map[string]string{"type": "string", "description": "Handler type; only command runs."},
						"command":         map[string]string{"type": "string"},
						"args":            map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "Present for the exec form."},
						"timeout_seconds": map[string]string{"type": "integer"},
						"async":           map[string]string{"type": "boolean"},
						"fail_closed":     map[string]string{"type": "boolean"},
						"unsupported":     map[string]string{"type": "string", "description": "Why the handler never runs (an unsupported type)."},
					},
					"required": []string{"event", "type"},
				},
				"HookCatalogEntry": map[string]interface{}{
					"type":        "object",
					"description": "One hook definition file as the catalog shows it, with the trust decision for the requested workspace.",
					"properties": map[string]interface{}{
						"file":           map[string]string{"type": "string", "description": "The name receipts and the CLI use: the workspace-relative path for project scope, the absolute path otherwise."},
						"path":           map[string]string{"type": "string", "description": "Absolute file path."},
						"scope":          map[string]interface{}{"type": "string", "enum": []string{"user", "project"}},
						"digest":         map[string]string{"type": "string", "description": "SHA-256 of the file bytes."},
						"trust":          map[string]interface{}{"type": "string", "enum": []string{"trusted", "needs_approval"}},
						"trusted":        map[string]string{"type": "boolean"},
						"needs_approval": map[string]string{"type": "boolean"},
						"error":          map[string]string{"type": "string", "description": "Parse or read error of an invalid file."},
						"warnings":       map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
						"hooks": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/HookCatalogHandler"},
						},
					},
					"required": []string{"file", "path", "scope", "trust", "trusted", "needs_approval", "hooks"},
				},
				"DesignPlan": map[string]interface{}{
					"type":        "object",
					"description": "A design plan file (plans/<slug>.plan.md) inside the session bundle.",
					"properties": map[string]interface{}{
						"slug":     map[string]string{"type": "string"},
						"name":     map[string]string{"type": "string", "description": "Frontmatter name, falling back to the slug."},
						"overview": map[string]string{"type": "string", "description": "Frontmatter overview; omitted when empty."},
						"content":  map[string]string{"type": "string", "description": "Full file content including the frontmatter fence."},
						"body":     map[string]string{"type": "string", "description": "Markdown below the frontmatter."},
						"todos": map[string]interface{}{
							"type":        "array",
							"description": "Frontmatter todo steps; omitted when empty.",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"content":  map[string]string{"type": "string"},
									"status":   map[string]string{"type": "string"},
									"priority": map[string]string{"type": "string"},
								},
							},
						},
						"updatedAt": map[string]string{"type": "string", "format": "date-time"},
					},
				},
				"CompactResult": map[string]interface{}{
					"type":        "object",
					"description": "Result of POST /foxxycode/sessions/{id}/compact.",
					"properties": map[string]interface{}{
						"compacted":          map[string]string{"type": "boolean", "description": "Whether history was compacted."},
						"reason":             map[string]string{"type": "string", "description": "Present when compacted is false (e.g. nothing_to_compact)."},
						"summary":            map[string]string{"type": "string", "description": "Generated summary text (without the transcript preamble)."},
						"compacted_messages": map[string]string{"type": "integer", "description": "How many history messages were folded into the summary."},
						"kept_messages":      map[string]string{"type": "integer", "description": "How many messages after the summary stayed verbatim."},
						"model":              map[string]string{"type": "string", "description": "models[].model that produced the summary."},
						"steps":              map[string]string{"type": "integer", "description": "How many summarization calls the fold took: 1 while the history fits one request, more when it was folded in passes because it did not."},
					},
				},
				"ErrorEnvelope": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"error": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"message":         map[string]string{"type": "string"},
								"type":            map[string]string{"type": "string", "description": "upstream_error when the model provider failed."},
								"upstream_status": map[string]string{"type": "integer", "description": "The HTTP status returned by the model provider."},
								"code":            map[string]string{"type": "string", "description": "Machine-readable error kind when the server has one; `session_busy` for a 409 raised by a live agent turn."},
								"sessionId":       map[string]string{"type": "string", "description": "Session the error refers to (sent with `session_busy`)."},
								"turnActive":      map[string]string{"type": "boolean", "description": "True when the named session has an agent turn in flight (sent with `session_busy`)."},
							},
						},
					},
				},
				"SkillRow": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name":        map[string]string{"type": "string", "description": "Canonical skill name."},
						"description": map[string]string{"type": "string"},
						"file_path":   map[string]string{"type": "string"},
						"enabled":     map[string]interface{}{"type": "boolean", "description": "False when the skill is in the disabled list."},
						"version":     map[string]string{"type": "string", "description": "Installed version: the marketplace-declared version for synced skills, else `sha256:` and the first 12 hex digits of the archive for a plugin installed from a zip archive, else the SKILL.md frontmatter version. Absent when unknown."},
						"source":      map[string]string{"type": "string", "description": "The source the skill was installed from (as a marketplaces.json declares it, or as an install named it); absent for local/bundled skills."},
						"readonly":    map[string]interface{}{"type": "boolean", "description": "True for bundled skills, which cannot be deleted."},
					},
				},
				"SkillSyncResult": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"ok":      map[string]interface{}{"type": "boolean"},
						"added":   map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
						"updated": map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
						"failed": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"source": map[string]string{"type": "string"},
									"error":  map[string]string{"type": "string"},
								},
							},
						},
						"held": map[string]interface{}{
							"type":        "array",
							"description": "Project entries the workspace trust gate kept out of the sync.",
							"items":       map[string]interface{}{"$ref": "#/components/schemas/SkillSourceEntry"},
						},
					},
				},
				"SkillSourceEntry": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"kind":        map[string]interface{}{"type": "string", "enum": []string{"source", "marketplace"}, "description": "source: installed whole; marketplace: a catalog whose plugins are installed one by one."},
						"name":        map[string]string{"type": "string", "description": "A marketplace's name, what <plugin>@<name> uses."},
						"source":      map[string]string{"type": "string", "description": "owner/repo, a git URL or a marketplace.json URL."},
						"origin":      map[string]interface{}{"type": "string", "enum": []string{"system", "home", "project"}, "description": "Built into FoxxyCode, <home>/marketplaces.json, or the workspace's .foxxycode/marketplaces.json."},
						"source_path": map[string]string{"type": "string", "description": "The file it is declared in; absent for the built-in source."},
						"gated":       map[string]interface{}{"type": "boolean", "description": "True for a project entry, the kind the trust gate decides on."},
						"trusted":     map[string]interface{}{"type": "boolean"},
						"status":      map[string]interface{}{"type": "string", "enum": []string{"ready", "needs_approval", "denied"}},
						"fingerprint": map[string]string{"type": "string", "description": "The digest an approval of a project entry binds to."},
					},
				},
				"SkillUpdateList": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.skills_updates"},
						"items": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"name":             map[string]string{"type": "string", "description": "Installed remote skill name."},
									"source":           map[string]string{"type": "string", "description": "Configured source it was installed from."},
									"version":          map[string]string{"type": "string", "description": "Installed version."},
									"latest":           map[string]string{"type": "string", "description": "Latest version declared by the source."},
									"update_available": map[string]interface{}{"type": "boolean", "description": "True when latest is newer than the installed version, or, when either is an archive digest (`sha256:` and 12 hex digits), different from it."},
								},
							},
						},
					},
				},
				"SkillList": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.skills_list"},
						"items": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/SkillRow"},
						},
					},
				},
				"FoxxyCodeOnboardingStatus": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"first_run":             map[string]string{"type": "boolean"},
						"has_config":            map[string]string{"type": "boolean"},
						"has_providers":         map[string]string{"type": "boolean"},
						"has_models":            map[string]string{"type": "boolean"},
						"has_agent_model":       map[string]string{"type": "boolean"},
						"dismissed":             map[string]string{"type": "boolean", "description": "Setup was previously skipped or saved in this FoxxyCode home."},
						"has_configured_model":  map[string]string{"type": "boolean", "description": "At least one model names a provider with a credential source or a custom HTTP(S) api_base for an OpenAI or Anthropic compatible server. The official API hosts require credentials. Stored NeuralDeep logins must match the selected hub when recorded. No connection is attempted."},
						"has_agent_credentials": map[string]string{"type": "boolean", "description": "The provider named by agent.model has a credential source (api_key, api_key_command, NAME_API_KEY, or a stored NeuralDeep, ChatGPT or Devin login). Codex requires a ChatGPT login and ignores API keys."},
						"missing_api_keys":      map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "Providers with no credential source at all. Informational; the picker is not gated on it."},
						"suggested_defaults":    map[string]interface{}{"type": "object"},
					},
				},
				"FoxxyCodeProject": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.project"},
						"path":   map[string]string{"type": "string", "description": "Current project directory (working directory for new sessions)"},
						"source": map[string]interface{}{
							"type": "string",
							"enum": []interface{}{"project", "default"},
						},
						"native_picker": map[string]string{"type": "boolean", "description": "Whether the native OS folder dialog is available (desktop app)"},
					},
				},
				"FoxxyCodeRecentProjects": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "list"},
						"data": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"path":           map[string]string{"type": "string"},
									"name":           map[string]string{"type": "string", "description": "Folder basename for compact display"},
									"last_opened_at": map[string]string{"type": "string", "format": "date-time"},
									"exists":         map[string]string{"type": "boolean"},
								},
							},
						},
					},
				},
				"FoxxyCodeProjectLastSession": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":     map[string]string{"type": "string", "example": "foxxycode.project_last_session"},
						"path":       map[string]string{"type": "string", "description": "Project directory the record belongs to (same value as **GET** `/foxxycode/project`)"},
						"session_id": map[string]string{"type": "string", "description": "Session to reopen; empty when there is none or the recorded one is no longer usable"},
					},
				},
				"FoxxyCodeProjectPick": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":    map[string]string{"type": "string", "example": "foxxycode.project_pick"},
						"cancelled": map[string]string{"type": "boolean"},
						"path":      map[string]string{"type": "string", "description": "Chosen directory; empty when cancelled"},
					},
				},
				"MCPToolRow": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name":        map[string]string{"type": "string", "description": "Tool name as advertised by the server."},
						"description": map[string]string{"type": "string"},
						"enabled":     map[string]interface{}{"type": "boolean", "description": "False when the tool is in the server's disabled-tools list."},
					},
				},
				"MCPServerRow": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name":        map[string]string{"type": "string", "description": "Server name (unique across the merged list)."},
						"source":      map[string]interface{}{"type": "string", "enum": []string{"global", "local"}, "description": "Scope: global (<home>/mcp.json) or local (./.foxxycode/mcp.json)."},
						"origin":      map[string]interface{}{"type": "string", "enum": []string{"home", "project"}, "description": "File that owns the definition: <home>/mcp.json or ./.foxxycode/mcp.json."},
						"transport":   map[string]string{"type": "string", "description": "Effective transport: stdio, http (streamable, with legacy-SSE fallback), or sse."},
						"command":     map[string]string{"type": "string"},
						"args":        map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
						"url":         map[string]string{"type": "string"},
						"env":         map[string]interface{}{"type": "object", "additionalProperties": map[string]string{"type": "string"}, "description": "Names of the environment variables the declaration sets; every value is `<redacted>`."},
						"headers":     map[string]interface{}{"type": "object", "additionalProperties": map[string]string{"type": "string"}, "description": "Names of the HTTP headers sent to http/sse servers; every value is `<redacted>`."},
						"reads":       map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "Names of the environment variables of the FoxxyCode process the declaration's values read (${NAME}), shown by an approval since header values are not."},
						"enabled":     map[string]interface{}{"type": "boolean", "description": "False when the server-level disabled switch is set."},
						"status":      map[string]interface{}{"type": "string", "enum": []string{"connected", "error", "disabled", "unsupported", "needs_approval", "denied"}, "description": "Probe result: connected (tools listed), error (probe failed), disabled (switched off), unsupported (unknown transport type), needs_approval (project entry awaiting workspace approval; not probed), denied (project entries switched off by mcp.project_trust)."},
						"error":       map[string]string{"type": "string", "description": "Probe error message when status is error or unsupported (the URL as written, `<redacted>` for a value the declaration resolves to), or why the trust gate refused the entry."},
						"source_path": map[string]string{"type": "string", "description": "File the declaration was read from."},
						"trusted":     map[string]interface{}{"type": "boolean", "description": "False only for a project entry the workspace trust gate holds back."},
						"gated":       map[string]interface{}{"type": "boolean", "description": "True for project-local entries, the ones the trust gate applies to."},
						"fingerprint": map[string]string{"type": "string", "description": "Digest of the command-bearing declaration; an approval binds to this value."},
						"tools": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/MCPToolRow"},
						},
						"disabled_tools": map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
					},
				},
				"MCPServerList": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":        map[string]string{"type": "string", "example": "foxxycode.mcp_list"},
						"workspace":     map[string]string{"type": "string", "description": "Workspace the rows were merged for; approvals are recorded against it."},
						"project_trust": map[string]interface{}{"type": "string", "enum": []string{"ask", "allow", "deny"}, "description": "Effective mcp.project_trust policy."},
						"items": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/MCPServerRow"},
						},
					},
				},
				"MCPJSONServer": map[string]interface{}{
					"type":        "object",
					"description": "One mcp.json entry (global <home>/mcp.json or project .foxxycode/mcp.json; Cursor-compatible).",
					"properties": map[string]interface{}{
						"type":               map[string]interface{}{"type": "string", "enum": []string{"stdio", "http", "sse"}, "description": "Transport; empty means stdio. Inferred as http for url-only entries."},
						"command":            map[string]string{"type": "string", "description": "Executable for stdio transport."},
						"args":               map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
						"env":                map[string]interface{}{"type": "object", "additionalProperties": map[string]string{"type": "string"}, "description": "Environment of a stdio server; on PUT a value of `<redacted>` keeps the stored one."},
						"url":                map[string]string{"type": "string", "description": "Remote endpoint for http/sse transports."},
						"headers":            map[string]interface{}{"type": "object", "additionalProperties": map[string]string{"type": "string"}, "description": "HTTP headers of an http/sse server; on PUT a value of `<redacted>` keeps the stored one."},
						"insecureSkipVerify": map[string]interface{}{"type": "boolean", "description": "Contact this http/sse server without verifying its TLS certificate (self-signed or expired certificates). Removes the protection against a man in the middle; setting it changes the declaration digest, so a project entry needs approving again."},
						"disabled":           map[string]interface{}{"type": "boolean"},
						"disabledTools":      map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}},
					},
				},
				"FoxxyCodeConfigJSON": map[string]interface{}{
					"type":        "object",
					"description": "FoxxyCode configuration as JSON (same logical fields as **config.yaml**). See **GET** `/foxxycode/config/schema` for the machine-readable JSON Schema.",
					"properties": map[string]interface{}{
						"models": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"max_screenshots": map[string]interface{}{
										"type": "integer", "minimum": 0, "nullable": true,
										"description": "Image budget for browser screenshot delivery per request to this model. User image attachments reserve slots. Zero disables the cap. Omit or send null to inherit the legacy browser-wide limit.",
									},
								},
							},
						},
						"revision": map[string]interface{}{
							"type":        "string",
							"description": "The configuration a **GET** document was read from; not a setting. Sent back unchanged with a **PUT**, it makes the save measure the values a client left alone against what that client read, so a save does not put back what another save changed in between.",
						},
					},
				},
				"FoxxyCodeConfigValidateResponse": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"ok":    map[string]string{"type": "boolean"},
						"error": map[string]string{"type": "string"},
					},
				},
				"ProviderSignInProxyRequest": map[string]interface{}{"type": "object", "properties": map[string]interface{}{"proxy": map[string]string{"type": "string"}}},
				"NeuralDeepAuthDeviceStartRequest": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"proxy": map[string]interface{}{"type": "string", "description": "Unsaved provider proxy; absent keeps the saved setting."},
						"api_base": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"https://api.neuraldeep.ru/v1", "https://api.neuraldeep.tech/v1"},
							"description": "Deployment to sign in against; decides which hub mints the key. Empty or absent: the saved provider row's `api_base`, else the default deployment.",
						},
					},
				},
				"NeuralDeepAuthStatus": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"connected": map[string]string{"type": "boolean"},
						"masked": map[string]interface{}{
							"type":        "string",
							"description": "Display mask of the stored key (`sk-ab…1234`); never the key itself.",
						},
						"key_name": map[string]string{"type": "string"},
						"source": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"oauth", "api_key", "api_key_command", "env", "none"},
							"description": "Credential requests actually use. An explicit api_key / command / env var wins over a stored hub login.",
						},
						"hub": map[string]interface{}{
							"type":        "string",
							"format":      "uri",
							"description": "Hub that issued the stored login, as recorded in the credential file. Omitted when there is no stored login.",
						},
						"endpoint_hub": map[string]interface{}{
							"type":        "string",
							"format":      "uri",
							"description": "Hub a sign-in for the queried endpoint (`api_base`, default: the saved row's) would use. Differs from `hub` when the stored login belongs to the other deployment.",
						},
					},
					"required": []string{"connected", "source"},
				},
				"FoxxyCodeReasoningLevelsResponse": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"ok":    map[string]string{"type": "boolean"},
						"error": map[string]string{"type": "string"},
						"model": map[string]string{"type": "string"},
						"levels": map[string]interface{}{
							"type":        "array",
							"items":       map[string]string{"type": "string"},
							"description": "Levels detected for this model id, in the order the composer offers them. Empty for a model without reasoning support.",
						},
						"detected": map[string]interface{}{
							"type":        "boolean",
							"description": "False when the model id matches no reasoning family, so the UI can say so instead of writing an override.",
						},
					},
					"required": []string{"ok", "levels", "detected"},
				},
				"CodexAuthStatus": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"connected": map[string]string{"type": "boolean"},
						"source": map[string]interface{}{
							"type": "string", "enum": []string{"foxxycode", "codex_cli"},
						},
						"account_id": map[string]string{"type": "string"},
						"cli_login_row": map[string]interface{}{
							"type":        "string",
							"description": "Set when this row is not signed in while a Codex CLI login exists on the server that it may not use: the row that login serves. The Codex CLI login is one account and stands in for one codex row - the only one, or the row named `codex` among several.",
						},
					},
					"required": []string{"connected"},
				},
				"CodexAuthDeviceStart": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"login_id":         map[string]string{"type": "string"},
						"verification_url": map[string]interface{}{"type": "string", "format": "uri"},
						"user_code":        map[string]string{"type": "string"},
						"status":           map[string]string{"type": "string", "example": "pending"},
						"connected":        map[string]string{"type": "boolean"},
						"hub_client": map[string]string{
							"type":        "string",
							"example":     "coddy",
							"description": "What the hub's own sign-in page calls this agent, when that differs from the product name. Present on the NeuralDeep start; absent on the Codex one.",
						},
					},
					"required": []string{"login_id", "verification_url", "user_code", "status", "connected"},
				},
				"CodexAuthDeviceStatus": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"status": map[string]interface{}{
							"type": "string", "enum": []string{"pending", "completed", "failed"},
						},
						"connected": map[string]string{"type": "boolean"},
						"error":     map[string]string{"type": "string"},
					},
					"required": []string{"status", "connected"},
				},
				"ModelList": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "list"},
						"data": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"id":       map[string]string{"type": "string"},
									"object":   map[string]string{"type": "string", "example": "model"},
									"created":  map[string]string{"type": "integer", "format": "int64"},
									"owned_by": map[string]string{"type": "string", "example": "foxxycode"},
									"max_context_tokens": map[string]string{
										"type":        "integer",
										"description": "Context window a session on this model measures its context usage and its automatic compaction threshold against: `models[].max_context_tokens`, else the window the provider's model listing reports, else 128000. The `agent`, `plan` and `ask` rows carry the window of `agent.model`.",
									},
									"multimodal": map[string]string{"type": "boolean"},
									"reasoning_levels": map[string]interface{}{
										"type":        "array",
										"items":       map[string]string{"type": "string"},
										"description": "Reasoning levels offered for this model (e.g. minimal, low, medium, high). Models served by a `type: codex` provider report `none` instead of `minimal`, which the Codex backend rejects. `off` joins the choices only when that logical model sets `allow_reasoning_off: true`. Omitted for non-reasoning models.",
									},
									"toolset": map[string]string{"type": "string", "description": "Toolset preset selected by this model for new sessions."},
									"reasoning_default": map[string]string{
										"type":        "string",
										"description": "Reasoning level pre-selected for new chats with this model. Omitted when none is configured.",
									},
									"default": map[string]string{
										"type":        "boolean",
										"description": "True on the one backend row a session that selects no model runs on: configured `agent.model`, or the first `models[]` row when `agent.model` names a model the configuration does not list. Omitted elsewhere, and on every row while `agent.model` is empty. The embedded UI keeps its own pick; the remote console shows this model.",
									},
								},
							},
						},
					},
				},
				"OpenAIMessage": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"role": map[string]interface{}{
							"type": "string",
							"enum": []interface{}{"system", "user", "assistant", "tool"},
						},
						"content": map[string]interface{}{
							"description": "A string, null, or an array of OpenAI content parts: `text` parts are joined, `image_url` parts (`{url}` object or a bare string, data URL or https) reach a multimodal direct model as images and are accepted on user messages only, refused with 400 on any other role, as is any other part type.",
							"oneOf": []interface{}{
								map[string]string{"type": "string"},
								map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "object", "additionalProperties": true}},
								map[string]string{"type": "null"},
							},
						},
						"tool_calls": map[string]interface{}{
							"type":        "array",
							"description": "On an assistant message: the calls it made, replayed by a client that runs the tools itself (`id`, `type: function`, `function.name`, `function.arguments`).",
							"items":       map[string]interface{}{"type": "object", "additionalProperties": true},
						},
						"reasoning": map[string]interface{}{
							"type":        "string",
							"description": "FoxxyCode transcript extension persisted model reasoning alongside assistant replies.",
						},
						"reasoning_duration_ms": map[string]interface{}{
							"type":        "integer",
							"format":      "int64",
							"description": "Wall-clock thinking span (ms). FoxxyCode persists this for UI restores.",
						},
						"segments": map[string]interface{}{
							"type":        "array",
							"readOnly":    true,
							"description": "FoxxyCode transcript extension: the reasoning and content runs of an assistant message in the order the stream produced them (`kind` is `reasoning` or `content`). Concatenating the runs of one kind reproduces `reasoning` / `content`. Present only when that order is not the trivial one the flat fields already reconstruct - nothing, one run, or reasoning then content - so a client rebuilds the rows the way the model wrote them (a code fence opened in the answer and closed in the thinking channel, for example).",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"kind": map[string]interface{}{"type": "string", "enum": []interface{}{"reasoning", "content"}},
									"text": map[string]string{"type": "string"},
								},
								"required": []string{"kind", "text"},
							},
						},
						"model": map[string]interface{}{
							"type":        "string",
							"description": "YAML `models[].model` selector persisted on assistant replies (FoxxyCode extension).",
						},
						"files": map[string]interface{}{
							"type":        "array",
							"readOnly":    true,
							"description": "FoxxyCode transcript extension: the files uploaded with a user row, and on a tool row the pictures its call showed the model (read on an image file), which the bundled UI previews on the call's row.",
							"items":       map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeMessageFile"},
						},
						"tool_call_id":            map[string]string{"type": "string"},
						"name":                    map[string]string{"type": "string"},
						"compaction_prompt_bytes": map[string]interface{}{"type": "integer", "description": "Byte length of the opening prompt in an in-turn compaction summary, when known."},
						"compaction_summary": map[string]interface{}{
							"type":        "boolean",
							"description": "FoxxyCode transcript extension: this row is a generated summary of earlier history (context compaction). Rows before the last summary are excluded from LLM prompts but stay in the transcript.",
						},
						"background_wake": map[string]interface{}{
							"type":                 "object",
							"readOnly":             true,
							"description":          "FoxxyCode transcript extension on a user row nobody typed: background tasks the model started ended with their wake on (notify_on_finish, on by default) and the server woke the agent. `tasks` lists each with `id`, `kind`, `label`, `agent`, `status`, `exit_code`, `duration_ms` and `error`. The row's content is the instruction the model read.",
							"additionalProperties": true,
						},
					},
					"required": []string{"role"},
				},
				"FoxxyCodeMessageFile": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name":      map[string]string{"type": "string"},
						"mime_type": map[string]string{"type": "string"},
						"preview_url": map[string]interface{}{
							"type":        "string",
							"description": "Session-scoped URL for a bounded PNG preview; present only when the backend persisted a decodable image thumbnail.",
						},
						"url": map[string]interface{}{
							"type":        "string",
							"description": "Session-scoped URL of the original bytes (GET /foxxycode/sessions/{id}/assets/{name}); present while the asset is still in the session's bundle.",
						},
					},
					"required": []string{"name", "mime_type"},
				},
				"ChatCompletionRequest": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"model": map[string]interface{}{
							"type":        "string",
							"description": "Any `id` from `GET /v1/models` (agent, plan, docs, ask, debug, or `models[].model`).",
						},
						"messages": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/OpenAIMessage"},
						},
						"stream": map[string]string{"type": "boolean"},
						"stream_options": map[string]interface{}{
							"type":        "object",
							"description": "OpenAI stream options. `include_usage: true` appends a chunk with an empty `choices` array and the turn's `usage` (`prompt_tokens`, `completion_tokens`, `total_tokens`, summed over the model calls of the turn by the same rule as the JSON answer - a spawned subagent, a compaction and the memory run are not counted - zero when the provider reported none, plus `prompt_tokens_details.cached_tokens` only when it reported cached input) after the choice finishes. Streamed responses only.",
							"properties": map[string]interface{}{
								"include_usage": map[string]string{"type": "boolean"},
							},
						},
						"tools": map[string]interface{}{
							"type":        "array",
							"description": "The client's function tools in OpenAI shape (`type: function`, `function.name`, `function.description`, `function.parameters` JSON Schema). Offered as they are to a direct `models[].model`; ignored by agent, plan and ask, which run foxxycode's own tools. Any other tool type is refused with 400.",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"type": map[string]interface{}{"type": "string", "enum": []interface{}{"function"}},
									"function": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"name":        map[string]string{"type": "string"},
											"description": map[string]string{"type": "string"},
											"parameters":  map[string]interface{}{"type": "object", "additionalProperties": true},
										},
										"required": []string{"name"},
									},
								},
							},
						},
						"tool_choice": map[string]interface{}{
							"description": "OpenAI tool_choice. `none` withholds the tools from the model; `auto`, `required` and a named function leave the choice to the model, since the providers take no forcing parameter.",
							"oneOf": []interface{}{
								map[string]string{"type": "string"},
								map[string]interface{}{"type": "object", "additionalProperties": true},
							},
						},
						"max_tokens": map[string]interface{}{
							"type":        "integer",
							"minimum":     1,
							"description": "Output cap of this request for a direct `models[].model` id, replacing the model's configured `max_tokens`; omitted, the configured value applies. **400** below 1 and on a `codex` model, whose backend takes no cap. The agent/plan/ask profiles do not read it: their turn runs on the profile model's configured values.",
						},
						"max_completion_tokens": map[string]interface{}{
							"type":        "integer",
							"minimum":     1,
							"description": "OpenAI's newer name for `max_tokens`, with the same meaning. A request may carry both only when they agree, else **400**.",
						},
						"temperature": map[string]interface{}{
							"type":        "number",
							"format":      "float",
							"minimum":     0,
							"maximum":     2,
							"description": "Temperature of this request for a direct `models[].model` id, overriding the configured value even at `0`. OpenAI-compatible requests omit the configured temperature with `reasoning_effort` and retain a positive configured value with an aggregator's `reasoning` object. **400** outside 0-2 (0-1 for an `anthropic` provider), when it differs from 1 on an adaptive Anthropic model or with extended thinking enabled (including via `reasoning_default`), and on a `codex` model, whose backend takes no temperature. The agent/plan/ask profiles do not read it.",
						},
						"reasoning_effort": map[string]interface{}{
							"type":        "string",
							"description": "Reasoning level of this request for a direct `models[].model` id: one of the `reasoning_levels` `GET /v1/models` lists for that id, else **400**. Omitted, `null` or empty, the model's `reasoning_default` applies, and a model without one gets no reasoning parameter at all, which is not the same request as the level `none` a `codex` model offers. The level the provider was asked for is echoed as `metadata.reasoning_effort`. Mapped to OpenAI `reasoning_effort`, Anthropic extended thinking (a `max_tokens` of this request that leaves no room above the thinking budget is **400**) or Codex `reasoning.effort`. The agent/plan/ask profiles take `metadata.reasoning` instead.",
						},
						"metadata": map[string]interface{}{
							"type":                 "object",
							"description":          "Optional. For agent/plan/docs/ask/debug only, `model` key selects `models[].model`; `runPlanSlug` runs the named design plan (switches the session to agent) and is answered with **409** when `model` is `ask`. `surface: \"webui\"` (what the bundled web UI sends with every turn) adds a system prompt block for that turn telling the model the web UI draws `mermaid` and `svg` fences as pictures and typesets LaTeX; any other value, or none, adds nothing. `lang` (the web UI sends its locale, e.g. `\"ru\"`) is the language of the turn: FoxxyCode's documentation that the turn's `@foxxycode:` mentions attach and the agent's documentation tools read is in it. Direct completion `model` values accept and ignore it. For a profile, an omitted or unsupported locale leaves the choice to the prompt's language.",
							"additionalProperties": true,
						},
					},
					"required": []string{"model", "messages"},
				},
				"ChatCompletionResponse": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"id":      map[string]string{"type": "string"},
						"object":  map[string]string{"type": "string", "example": "chat.completion"},
						"created": map[string]string{"type": "integer", "format": "int64"},
						"model":   map[string]string{"type": "string"},
						"usage": map[string]interface{}{
							"type":        "object",
							"description": "Provider-reported counters for this request; omitted when the provider returned no counts.",
							"properties": map[string]interface{}{
								"prompt_tokens":     map[string]string{"type": "integer"},
								"completion_tokens": map[string]string{"type": "integer"},
								"total_tokens":      map[string]string{"type": "integer"},
								"prompt_tokens_details": map[string]interface{}{
									"type":       "object",
									"properties": map[string]interface{}{"cached_tokens": map[string]string{"type": "integer"}},
								},
							},
							"required": []string{"prompt_tokens", "completion_tokens", "total_tokens"},
						},
						"metadata": map[string]interface{}{
							"type":                 "object",
							"description":          "Effective YAML model selector under `model`, optional `api_model`, and for a direct completion that reasoned, the level the provider was asked for under `reasoning_effort`.",
							"additionalProperties": map[string]string{"type": "string"},
						},
						"choices": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"index": map[string]string{"type": "integer"},
									"message": map[string]interface{}{
										"type": "object",
										"properties": map[string]interface{}{
											"role": map[string]string{"type": "string"},
											"content": map[string]interface{}{
												"description": "The answer text; null when the answer is made of tool calls, as OpenAI renders it.",
												"oneOf":       []interface{}{map[string]string{"type": "string"}, map[string]string{"type": "null"}},
											},
											"tool_calls": map[string]interface{}{
												"type":        "array",
												"description": "Present when a direct model called one of the client's tools: `id`, `type: function`, `function.name`, `function.arguments`.",
												"items":       map[string]interface{}{"type": "object", "additionalProperties": true},
											},
										},
									},
									"finish_reason": map[string]interface{}{"type": "string", "enum": []interface{}{"stop", "length", "tool_calls", "content_filter"}},
								},
							},
						},
					},
				},
				"ResponsesCreateRequest": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"model": map[string]interface{}{
							"type":        "string",
							"description": "Any `id` from `GET /v1/models`.",
						},
						"input": map[string]string{"type": "string"},
						"stream": map[string]interface{}{
							"type":        "boolean",
							"description": "Emit **text/event-stream** when true.",
						},
						"metadata": map[string]interface{}{
							"type":                 "object",
							"description":          "Optional. For agent/plan/docs/ask/debug only, `ifSettingsRevision` checks the session revision before processing a retry (409 settings_changed on mismatch). The `model` key selects `models[].model`; `runPlanSlug` runs the named design plan (switches the session to agent) and is answered with **409** when `model` is `ask`. `surface: \"webui\"` (what the bundled web UI sends with every turn) adds a system prompt block for that turn telling the model the web UI draws `mermaid` and `svg` fences as pictures and typesets LaTeX; any other value, or none, adds nothing. `lang` (the web UI sends its locale, e.g. `\"ru\"`) is the language of the turn: FoxxyCode's documentation that the turn's `@foxxycode:` mentions attach and the agent's documentation tools read is in it. Direct completion `model` values accept and ignore it. For a profile, an omitted or unsupported locale leaves the choice to the prompt's language.",
							"additionalProperties": true,
						},
						"attachments": map[string]interface{}{
							"type":        "array",
							"description": "Allowed only when **model** is **`agent`**, **`plan`**, **`docs`**, **`ask`**, or **`debug`**. Hydrated text file bodies from session **cwd** **path** fields, converted to UTF-8 when the file uses another detected encoding.",
							"items":       map[string]interface{}{"$ref": "#/components/schemas/ResponsesPromptAttachment"},
						},
						"require_inline_files": map[string]interface{}{"type": "boolean", "default": false, "description": "If the model cannot take the files, reject the whole request with 400 model_not_multimodal."},
						"inline_files": map[string]interface{}{
							"type":        "array",
							"description": "Supported for all modes when the effective YAML model has **`multimodal: true`**. For a model that cannot receive files, require_inline_files returns 400 model_not_multimodal. Otherwise that model receives only the text. An invalid required data URI, empty file or malformed base64 returns 400 invalid_request before settings change. For a session prompt with inline files, an invalid setting in metadata or a command returns 400 invalid_picture_settings or the same code in an SSE error frame before any profile changes take effect. If a plan cannot start with the attached files, the server returns 400 picture_plan_refused or the same code over SSE. Prompt settings take effect only when the files are accepted. A write failure before generation reports attachment_save_failed in the HTTP error or SSE frame. Required pictures can be resized for the model. If they cannot fit (20 pictures, 20 MiB in total, 5 MiB base64 per picture), the request returns 400 picture_budget_exceeded before streaming. Each accepted file is saved to `~/.foxxycode/sessions/<id>/assets/` with read-only permissions (0o444); decodable images also get a bounded PNG thumbnail for transcript history. For **`agent`** / **`plan`** / **`docs`** / **`ask`** / **`debug`**, the model receives a `<foxxycode_session_assets>` annotation with the on-disk paths. For direct YAML model, each entry also becomes an image content part sent inline to the provider.",
							"items":       map[string]interface{}{"$ref": "#/components/schemas/ResponsesInlineFile"},
						},
					},
					"required": []string{"model", "input"},
				},
				"ResponsesPromptAttachment": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]string{
							"type":        "string",
							"description": "Relative path within session **cwd** (no traversal). Folder paths (**trailing slash**) are rejected.",
						},
						"source": map[string]interface{}{
							"type": "object",
							"description": "How the attachment body is sourced. **`literal`** supplies it directly; **`start`**/**`end`** are byte offsets into the decoded file; " +
								"**`startLine`**/**`endLine`** are a 1-based inclusive line range, which is what a ranged mention (**`@path:21-31`**) sends. " +
								"A literal wins over byte offsets, which win over the line range; only a body that really is the line slice is labelled, so the model sees **`lines=\"21-31\"`** for a sliced file and no label for a literal or byte-offset body. " +
								"A range the file cannot honour (zero, inverted, or starting past the last line) is answered with **400**; an end past the last line clamps.",
							"properties": map[string]interface{}{
								"literal":   map[string]string{"type": "string"},
								"start":     map[string]string{"type": "integer"},
								"end":       map[string]string{"type": "integer"},
								"startLine": map[string]interface{}{"type": "integer", "minimum": 1},
								"endLine":   map[string]interface{}{"type": "integer", "minimum": 1},
							},
						},
						"kind": map[string]interface{}{
							"type": "string",
							"enum": []string{"stdin"},
							"description": "What a **`source.literal`** body is when it is not a file's text. **`stdin`** is what was piped into a one-shot run under a typed prompt " +
								"(**`git diff | foxxycode -p \"review\" --remote ...`**): the model reads it as **`<foxxycode_attachment path=\"stdin\" kind=\"stdin\">`**, nothing in it is resolved as a mention or run as a command, " +
								"and a transcript shows **`[stdin]`** in its place. Any other value, or **`stdin`** without **`source.literal`**, is answered with **400**.",
						},
					},
					"required": []string{"path"},
				},
				"ResponsesInlineFile": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]string{
							"type":        "string",
							"description": "Original file name (e.g. `photo.png`). Informational only.",
						},
						"data_url": map[string]string{
							"type":        "string",
							"description": "Use `data:<mime>;base64,<bytes>` with lowercase `data:` and `;base64`. An HTTPS image URL is allowed only when `require_inline_files` is false.",
						},
					},
					"required": []string{"data_url"},
				},
				"ResponsesCreateResponse": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"id":     map[string]string{"type": "string"},
						"object": map[string]string{"type": "string", "example": "response"},
						"status": map[string]string{"type": "string", "example": "completed"},
						"model":  map[string]string{"type": "string"},
						"metadata": map[string]interface{}{
							"type":                 "object",
							"additionalProperties": map[string]string{"type": "string"},
						},
						"output": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"type": map[string]string{"type": "string", "example": "text"},
									"text": map[string]string{"type": "string"},
								},
							},
						},
					},
				},
				"ResponsesGetResponse": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"id":     map[string]string{"type": "string"},
						"object": map[string]string{"type": "string", "example": "response"},
						"status": map[string]string{"type": "string", "example": "completed"},
					},
				},
				"FoxxyCodeSlashCommandRow": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name":        map[string]string{"type": "string", "description": "Slash command id (text after `/`)."},
						"description": map[string]string{"type": "string", "description": "Short summary for pickers."},
						"hint":        map[string]string{"type": "string", "description": "Optional argument hint for a settings command."},
					},
					"required": []string{"name", "description"},
				},
				"FoxxyCodeSlashCommandsPage": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.slash_commands_page"},
						"items": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeSlashCommandRow"},
						},
						"total":     map[string]string{"type": "integer", "description": "Row count after prefix filter."},
						"has_more":  map[string]string{"type": "boolean"},
						"page":      map[string]string{"type": "integer"},
						"page_size": map[string]string{"type": "integer"},
					},
					"required": []string{"object", "items", "total", "has_more", "page", "page_size"},
				},
				"FoxxyCodeWorkspaceFileRow": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]string{"type": "string"},
						"path_rel": map[string]string{
							"type":        "string",
							"description": "POSIX-style relative segment from cwd. Directory rows end with **/** when **dirs=true**.",
						},
						"kind": map[string]interface{}{
							"type": "string",
							"enum": []interface{}{"file", "dir"},
						},
					},
					"required": []string{"name", "path_rel", "kind"},
				},
				"FoxxyCodeWorkspaceFilesPage": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.workspace_files_page"},
						"items": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeWorkspaceFileRow"},
						},
						"total":     map[string]string{"type": "integer"},
						"has_more":  map[string]string{"type": "boolean"},
						"page":      map[string]string{"type": "integer"},
						"page_size": map[string]string{"type": "integer"},
					},
					"required": []string{"object", "items", "total", "has_more", "page", "page_size"},
				},
				"FoxxyCodeDocsPageRef": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"slug":    map[string]string{"type": "string", "example": "features/mentions"},
						"title":   map[string]string{"type": "string"},
						"summary": map[string]string{"type": "string"},
					},
					"required": []string{"slug", "title"},
				},
				"FoxxyCodeDocs": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":  map[string]string{"type": "string", "example": "foxxycode.docs"},
						"version": map[string]string{"type": "string", "description": "The version of the binary, which is the version of its documentation."},
						"lang":    map[string]string{"type": "string", "description": "The language of the contents, en or ru.", "example": "ru"},
						"groups": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"id":      map[string]string{"type": "string"},
									"title":   map[string]string{"type": "string"},
									"summary": map[string]string{"type": "string"},
									"pages": map[string]interface{}{
										"type":  "array",
										"items": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeDocsPageRef"},
									},
								},
								"required": []string{"id", "title", "summary", "pages"},
							},
						},
					},
					"required": []string{"object", "version", "lang", "groups"},
				},
				"FoxxyCodeDocsPage": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":       map[string]string{"type": "string", "example": "foxxycode.docs_page"},
						"version":      map[string]string{"type": "string"},
						"lang":         map[string]string{"type": "string", "description": "The language of the page's text: the one asked for, or en for a page its translation lacks."},
						"source_title": map[string]string{"type": "string", "description": "The original English title, also accepted as a page reference."},
						"slug":         map[string]string{"type": "string"},
						"title":        map[string]string{"type": "string"},
						"summary":      map[string]string{"type": "string"},
						"group": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"id":    map[string]string{"type": "string"},
								"title": map[string]string{"type": "string"},
							},
						},
						"anchor":   map[string]string{"type": "string", "description": "The section the reference named, empty for the page."},
						"markdown": map[string]string{"type": "string"},
						"headings": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"level":  map[string]string{"type": "integer"},
									"text":   map[string]string{"type": "string", "description": "The heading without its inline markup."},
									"anchor": map[string]string{"type": "string", "description": "The fragment GitHub generates for the English heading at this position: the section's address in every language."},
								},
								"required": []string{"level", "text", "anchor"},
							},
						},
						"prev": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeDocsPageRef", "nullable": true},
						"next": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeDocsPageRef", "nullable": true},
						"url":  map[string]string{"type": "string", "description": "The public address of the page in its language, https://hijera.github.io/foxxy-agent/<slug>.md or https://hijera.github.io/foxxy-agent/ru/<slug>.md."},
					},
					"required": []string{"object", "version", "lang", "slug", "title", "source_title", "markdown", "headings", "url"},
				},
				"FoxxyCodeDocsSearch": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":  map[string]string{"type": "string", "example": "foxxycode.docs_search"},
						"version": map[string]string{"type": "string"},
						"lang":    map[string]string{"type": "string", "description": "The language searched, en or ru."},
						"query":   map[string]string{"type": "string"},
						"hits": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"slug":    map[string]string{"type": "string"},
									"title":   map[string]string{"type": "string"},
									"group":   map[string]string{"type": "string"},
									"anchor":  map[string]string{"type": "string"},
									"heading": map[string]string{"type": "string"},
									"snippet": map[string]interface{}{
										"type": "array",
										"items": map[string]interface{}{
											"type": "object",
											"properties": map[string]interface{}{
												"text": map[string]string{"type": "string"},
												"hit":  map[string]string{"type": "boolean"},
											},
											"required": []string{"text"},
										},
									},
								},
								"required": []string{"slug", "title", "group", "snippet"},
							},
						},
					},
					"required": []string{"object", "version", "lang", "query", "hits"},
				},
				"FoxxyCodeMentionCandidate": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"kind": map[string]interface{}{
							"type": "string",
							"enum": []interface{}{"file", "directory", "session", "rule", "agent", "plan", "doc", "scheme"},
						},
						"insert": map[string]interface{}{
							"type":        "string",
							"description": "Text that replaces **`@`** plus the query in the draft, **`@`** included; add a space after it unless **`continue`** is set.",
						},
						"label":  map[string]string{"type": "string"},
						"detail": map[string]string{"type": "string"},
						"continue": map[string]interface{}{
							"type":        "boolean",
							"description": "Choosing the row keeps the picker open: a folder to look into, or a scheme hint.",
						},
					},
					"required": []string{"kind", "insert", "label"},
				},
				"FoxxyCodeMentions": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.mentions"},
						"items": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"$ref": "#/components/schemas/FoxxyCodeMentionCandidate"},
						},
						"total":           map[string]string{"type": "integer"},
						"indexing":        map[string]string{"type": "boolean"},
						"index_truncated": map[string]string{"type": "boolean"},
					},
					"required": []string{"object", "items", "total", "indexing", "index_truncated"},
				},
				"FoxxyCodeMentionCheck": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.mention_check"},
						"mentions": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"token": map[string]string{"type": "string", "description": "The whole token, \"@\" included."},
									"typed": map[string]string{"type": "string", "description": "The part of the token that resolves; absent when it names nothing."},
									"kind": map[string]interface{}{
										"type":        "string",
										"enum":        []interface{}{"file", "directory", "session", "rule", "agent", "plan", "doc", "url"},
										"description": "What **`typed`** names; absent when the token names nothing.",
									},
								},
								"required": []string{"token"},
							},
						},
					},
					"required": []string{"object", "mentions"},
				},
				"FoxxyCodeWorkspaceFile": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":    map[string]string{"type": "string", "example": "foxxycode.workspace_file"},
						"path_rel":  map[string]string{"type": "string"},
						"mime_type": map[string]string{"type": "string", "example": "text/plain; charset=utf-8"},
						"lines": map[string]interface{}{
							"type":        "array",
							"items":       map[string]string{"type": "string"},
							"description": "Display lines without their terminators.",
						},
						"total_lines": map[string]string{"type": "integer"},
						"truncated":   map[string]string{"type": "boolean"},
					},
					"required": []string{"object", "path_rel", "lines", "total_lines", "truncated"},
				},
				"FoxxyCodeWorkspaceContext": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object":      map[string]string{"type": "string", "example": "foxxycode.workspace_context"},
						"path":        map[string]string{"type": "string"},
						"name":        map[string]string{"type": "string"},
						"is_git_repo": map[string]string{"type": "boolean"},
						"is_worktree": map[string]string{"type": "boolean"},
						"shell": map[string]string{
							"type":        "string",
							"description": "Path of the interpreter run_command executes through on the server host.",
							"example":     "/usr/bin/bash",
						},
						"repo_root":   map[string]string{"type": "string"},
						"base_branch": map[string]string{"type": "string"},
						"branch":      map[string]string{"type": "string"},
						"branches": map[string]interface{}{
							"type":        "array",
							"items":       map[string]string{"type": "string"},
							"description": "Local branches.",
						},
						"remote_branches": map[string]interface{}{
							"type":        "array",
							"items":       map[string]string{"type": "string"},
							"description": "Branches that exist on a configured remote and not locally, named as a local branch would be (feature/x, not origin/feature/x), each once however many remotes have it, sorted, as the last fetch left them. Picking one in POST /foxxycode/sessions/{id}/workspace creates the local branch tracking the remote one (origin's when origin has it).",
							"example":     []string{"feature/search", "fix/typo"},
						},
						"remote_branch_refs": map[string]interface{}{
							"type":                 "object",
							"additionalProperties": map[string]string{"type": "string"},
							"description":          "Exact refs/remotes/ names keyed by remote-only display name. Submit the full ref to require that exact remote branch.",
							"example":              map[string]string{"feature/search": "refs/remotes/origin/feature/search"},
						},
						"fetch": map[string]interface{}{
							"type":        "object",
							"description": "Present on POST /foxxycode/workspace/fetch answers only: the outcome of the refresh of the remote branches.",
							"properties": map[string]interface{}{
								"status": map[string]interface{}{"type": "string", "enum": []string{"ok", "failed", "skipped"}},
								"remotes": map[string]interface{}{
									"type":        "array",
									"items":       map[string]string{"type": "string"},
									"description": "The remotes fetched (ok), or the ones it set out to fetch (failed): after a timeout some of them may not have been tried.",
								},
								"fetched_at": map[string]interface{}{"type": "string", "format": "date-time", "description": "When the refresh finished (ok only)."},
								"error":      map[string]string{"type": "string", "description": "Why the refresh failed, credentials in URLs masked (failed only)."},
								"reason":     map[string]string{"type": "string", "description": "Why nothing was fetched: `not a git repository`, or `no remotes to fetch` (skipped only)."},
							},
							"required": []string{"status"},
						},
						"worktrees": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"path":   map[string]string{"type": "string"},
									"branch": map[string]string{"type": "string"},
									"main":   map[string]string{"type": "boolean"},
								},
							},
						},
						"is_svn_repo": map[string]interface{}{
							"type":        "boolean",
							"description": "The folder is an svn working copy. Detected independently of git: a branch folder holding a git repository reports both.",
						},
						"svn": map[string]interface{}{
							"type":        "object",
							"description": "Subversion state; present whenever vcs.svn.enable is on, with available:false when no client is installed. Absent when Subversion support is disabled.",
							"properties": map[string]interface{}{
								"available":       map[string]string{"type": "boolean"},
								"wc_root":         map[string]string{"type": "string"},
								"url":             map[string]string{"type": "string"},
								"relative_url":    map[string]string{"type": "string"},
								"repository_root": map[string]string{"type": "string"},
								"revision":        map[string]string{"type": "integer"},
								"branch": map[string]interface{}{
									"type":        "string",
									"description": "trunk, branches/<name>, or tags/<name>; empty for an unrecognised layout.",
								},
								"branches": map[string]interface{}{
									"type":  "array",
									"items": map[string]string{"type": "string"},
								},
								"nested": map[string]interface{}{
									"type":        "boolean",
									"description": "The folder itself is unversioned; the working copy root sits above it.",
								},
							},
						},
						"id": map[string]interface{}{
							"type":        "string",
							"description": "Session id (present on POST /foxxycode/sessions/{id}/workspace responses).",
						},
					},
					"required": []string{"object", "path", "name", "is_git_repo", "is_worktree", "is_svn_repo", "shell"},
				},
			},
		},
	}
	mergeOpenAPISchedulerDoc(&doc)
	mergeOpenAPIMemoryDoc(&doc)
	mergeWorkspaceViewerOpenAPI(doc)
	return doc
}

// sessionBusyResponseRef documents the 409 raised while another agent turn holds the
// session: the body carries `code: session_busy` plus `sessionId`/`turnActive` so a client
// can re-attach to the running turn via GET /foxxycode/sessions/{id}/composer-stream.
func sessionBusyResponseRef() map[string]interface{} {
	out := errorResponseRef()
	out["description"] = "Session busy - another agent turn is in progress. `error.code` is `session_busy`, `error.sessionId` names the busy session, `error.turnActive` is true. Requests with either response shape wait up to 3s for the lock first, so a send issued right after `POST /foxxycode/sessions/{id}/cancel` succeeds while the cancelled turn unwinds. For `/v1/responses` profile turns, a missing bundle and attachment validation happen before this wait; a workspace change during attachment hydration also returns 409 with a request to retry."
	return out
}

// foxxycodeConfigErrorResponse documents the flat {"ok":false,"error":...} body that
// writeFoxxyCodeConfigErr emits for the /foxxycode/config routes, as opposed to the
// OpenAI-style nested ErrorEnvelope used by the /v1 surface.
func foxxycodeConfigErrorResponse(description string) map[string]interface{} {
	return map[string]interface{}{
		"description": description,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{
					"$ref": "#/components/schemas/FoxxyCodeConfigValidateResponse",
				},
			},
		},
	}
}

func errorResponseRef() map[string]interface{} {
	return map[string]interface{}{
		"description": "Error",
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{
					"$ref": "#/components/schemas/ErrorEnvelope",
				},
			},
		},
	}
}

// sessionChangeFileSchema describes one file in a session change set. Patch,
// before and after are absent unless the caller asked for them via `include`.
func sessionChangeFileSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]string{
				"type":        "string",
				"description": "Workspace-relative path.",
			},
			"status": map[string]interface{}{
				"type":        "string",
				"enum":        []string{"added", "modified", "deleted"},
				"description": "How the working copy differs from HEAD: added (HEAD does not hold it), modified, or deleted.",
			},
			"additions": map[string]string{"type": "integer"},
			"deletions": map[string]string{"type": "integer"},
			"binary": map[string]string{
				"type":        "boolean",
				"description": "No line diff exists; additions, deletions and patch are empty.",
			},
			"revision": map[string]string{"type": "string", "description": "Opaque revision of both raw file snapshots."},
			"truncated": map[string]string{
				"type":        "boolean",
				"description": "The patch was cut short at 256 KB; the line counts still cover the whole file.",
			},
			"patch": map[string]string{
				"type":        "string",
				"description": "Unified diff. Present with include=patch.",
			},
			"before": map[string]string{
				"type":        "string",
				"description": "Decoded content at HEAD. Present with include=content.",
			},
			"after": map[string]string{
				"type":        "string",
				"description": "Decoded content in the working copy. Present with include=content.",
			},
		},
	}
}

func codexProviderNameParameter() map[string]interface{} {
	return map[string]interface{}{
		"name":        "name",
		"in":          "path",
		"required":    true,
		"schema":      map[string]string{"type": "string"},
		"description": "Provider name. The sign-in routes also accept a valid unsaved name and a saved row of another type, which Settings may be switching before the save.",
	}
}

func jsonSchemaResponse(description, ref string) map[string]interface{} {
	return map[string]interface{}{
		"description": description,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{"$ref": ref},
			},
		},
	}
}

func mcpServerNameParam() map[string]interface{} {
	return map[string]interface{}{
		"name": "name", "in": "path", "required": true,
		"schema":      map[string]string{"type": "string"},
		"description": "MCP server name (no `__`, spaces, or path separators).",
	}
}

func mcpWorkspaceSessionParam() map[string]interface{} {
	return map[string]interface{}{
		"name": "X-FoxxyCode-Session-ID", "in": "header", "required": false,
		"schema":      map[string]string{"type": "string"},
		"description": "Optional session whose workspace selects project-local MCP declarations and switches. Without it, the server default workspace is used. A malformed ID is 400; an unknown session is 404.",
	}
}

func mcpToolNameParam() map[string]interface{} {
	return map[string]interface{}{
		"name": "tool", "in": "path", "required": true,
		"schema":      map[string]string{"type": "string"},
		"description": "Tool name as advertised by the server.",
	}
}

func foxxycodePagingParams() []interface{} {
	return []interface{}{
		map[string]interface{}{
			"name": "limit", "in": "query", "schema": map[string]string{"type": "string"},
			"description": "Maximum rows (default 50, capped at 100).",
		},
		map[string]interface{}{
			"name": "cursor", "in": "query", "schema": map[string]string{"type": "string"},
			"description": "Numeric offset for the next results page.",
		},
		map[string]interface{}{
			"name":        "q",
			"in":          "query",
			"schema":      map[string]string{"type": "string"},
			"description": `Optional substring filter over session title OR the first persisted user message content only (case-insensitive). Other messages are not searched.`,
		},
	}
}

func designPlanIDParam() map[string]interface{} {
	return map[string]interface{}{
		"name": "id", "in": "path", "required": true,
		"schema":      map[string]string{"type": "string"},
		"description": "Session id.",
	}
}

func designPlanSlugParam() map[string]interface{} {
	return map[string]interface{}{
		"name": "slug", "in": "path", "required": true,
		"schema":      map[string]string{"type": "string"},
		"description": "Plan slug (lowercase alphanumeric and hyphens).",
	}
}

func designPlanResponseRef() map[string]interface{} {
	return map[string]interface{}{
		"description": "Design plan document.",
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{"$ref": "#/components/schemas/DesignPlan"},
			},
		},
	}
}

func encodeOpenAPIYAML() ([]byte, error) {
	doc := openAPISpec()
	data, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func (s *Server) handleOpenAPIYAML(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	data, err := encodeOpenAPIYAML()
	if err != nil {
		s.log.Error("openapi yaml", "error", err)
		http.Error(w, "failed to build OpenAPI document", http.StatusInternalServerError)
		return
	}
	// Inline + text-ish type so browsers show the document instead of forcing download (application/yaml often saves a file).
	w.Header().Set("Content-Type", "text/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="openapi.yaml"`)
	_, _ = w.Write(data)
}

func (s *Server) handleOpenAPIJSON(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(openAPISpec()); err != nil {
		s.log.Error("openapi json", "error", err)
		http.Error(w, "failed to build OpenAPI document", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="openapi.json"`)
	_, _ = w.Write(buf.Bytes())
}

// subagentNameParam is the {name} path parameter of the subagent trust routes.
func subagentNameParam() map[string]interface{} {
	return map[string]interface{}{
		"name": "name", "in": "path", "required": true,
		"schema":      map[string]string{"type": "string"},
		"description": "Subagent definition name as listed by **GET /foxxycode/subagents**.",
	}
}

// subagentTrustRequestBody is the optional body of the trust routes: the
// workspace the receipt is written for.
func subagentTrustRequestBody() map[string]interface{} {
	return map[string]interface{}{
		"required": false,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"cwd":    map[string]string{"type": "string", "description": "Absolute workspace path. Defaults to the cwd a new session would get: the current project when one is set, else the server's default cwd. A relative path is a **400**."},
						"digest": map[string]string{"type": "string", "description": "trust only: the digest the catalog reported for the definition the operator was shown; a file rewritten since is refused with **409** and nothing is recorded."},
					},
				},
			},
		},
	}
}

// hookTrustRequestBody is the body of the hooks trust routes.
func hookTrustRequestBody() map[string]interface{} {
	return map[string]interface{}{
		"required": true,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"cwd":  map[string]string{"type": "string", "description": "Absolute workspace path. Defaults to the server's default cwd; a relative path is a **400**."},
						"file": map[string]string{"type": "string", "description": "The file as **GET /foxxycode/hooks** names it (workspace-relative for project scope)."},
					},
					"required": []string{"file"},
				},
			},
		},
	}
}

// hookEntryResponse describes a 200 carrying one refreshed hooks catalog entry.
func hookEntryResponse(description string) map[string]interface{} {
	return map[string]interface{}{
		"description": description,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.hook_source"},
						"item":   map[string]interface{}{"$ref": "#/components/schemas/HookCatalogEntry"},
					},
					"required": []string{"object", "item"},
				},
			},
		},
	}
}

// subagentEntryResponse describes a 200 carrying one refreshed catalog entry.
func subagentEntryResponse(description string) map[string]interface{} {
	return map[string]interface{}{
		"description": description,
		"content": map[string]interface{}{
			"application/json": map[string]interface{}{
				"schema": map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"object": map[string]string{"type": "string", "example": "foxxycode.subagent"},
						"item":   map[string]interface{}{"$ref": "#/components/schemas/SubagentCatalogEntry"},
					},
					"required": []string{"object", "item"},
				},
			},
		},
	}
}

// listingCWDParam is the cwd query of the read-only listings the composer asks
// for while the user types: the folder a new chat picked before its session
// exists (resolveListingCWD).
func listingCWDParam() map[string]interface{} {
	return map[string]interface{}{
		"name": "cwd", "in": "query", "required": false,
		"schema": map[string]string{"type": "string"},
		"description": "Absolute path of an existing folder that names the workspace when no session is behind the request " +
			"(X-FoxxyCode-Session-ID absent, or naming a session the server does not have yet): the folder a new chat picked before its first message. " +
			"Ignored next to a session the server has. 400 for a relative path or a missing folder.",
	}
}
