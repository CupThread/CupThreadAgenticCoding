package api

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CupThread/CupThreadAgenticCoding/internal/output"
)

// Transient-failure retry defaults: a body-less GET/HEAD that answers
// 429/502/503/504 is retried up to DefaultMaxRetries times with capped
// exponential backoff (≈3.5 s worst-case added latency), so a mid-batch
// blip no longer aborts a whole command.
const (
	// DefaultMaxRetries is the number of retries after the initial attempt.
	DefaultMaxRetries = 3
	// DefaultRetryBaseDelay caps the first computed backoff window; the
	// window doubles every retry.
	DefaultRetryBaseDelay = 500 * time.Millisecond
	// DefaultRetryMaxDelay caps both computed backoff and a server-supplied
	// Retry-After, so a hostile or clumsy hint cannot stall the CLI.
	DefaultRetryMaxDelay = 30 * time.Second

	// DefaultMaxResponseBytes caps how many bytes of any single response
	// body the client buffers before decoding (REL-1): a response that runs
	// over the cap fails with a *ResponseTooLargeError instead of ballooning
	// memory, and a size-rejected attempt is final — it is never retried,
	// even on a retryable status. The largest legitimate payloads are
	// paginated list and `api request` passthrough JSON, orders of magnitude
	// below the cap.
	DefaultMaxResponseBytes int64 = 10 << 20 // 10 MiB
)

// Client talks to the CupThread API. It is safe for concurrent use.
type Client struct {
	// BaseURL is the API origin, e.g. https://api.cupthread.com.
	BaseURL string
	HTTP    *http.Client
	// WorkspaceID, when set, is sent as X-Workspace-Id on every request.
	// The cmd package treats it as the scope of the current command run:
	// buildClient seeds it from --workspace once, workspaceClient (the one
	// deliberate mutation point) re-scopes it up front, and per-use
	// overrides value-copy the client instead of writing it in place
	// (issue #379).
	WorkspaceID string
	// AppKey, when set, is sent as X-App-Key on every request.
	AppKey string
	// UserToken, when set, is sent as X-User-Token on every request.
	UserToken string
	// Token returns the bearer credential. It is consulted per request so
	// OAuth tokens can be refreshed transparently.
	Token func(ctx context.Context) (string, error)

	// NoRetry disables the transient-failure retry loop and restores exact
	// single-shot semantics. The CLI sets it from --no-retry or
	// $CUPTHREAD_NO_RETRY for scripted pipelines that need one request to
	// mean one request.
	NoRetry bool
	// MaxResponseBytes overrides DefaultMaxResponseBytes when positive: the
	// per-response buffering cap owned by the HTTP client (REL-1).
	MaxResponseBytes int64
	// MaxRetries overrides DefaultMaxRetries when positive.
	MaxRetries int
	// RetryBaseDelay overrides DefaultRetryBaseDelay when positive.
	RetryBaseDelay time.Duration
	// RetryMaxDelay overrides DefaultRetryMaxDelay when positive.
	RetryMaxDelay time.Duration
	// Sleeper, when set, replaces the wait between retries (tests record
	// the requested delays instead of sleeping).
	Sleeper func(time.Duration)
	// Stderr, when set, receives one human-readable line per retry; the
	// CLI leaves it nil in --json/-o yaml mode so the machine stream and
	// stdout stay parse-clean.
	Stderr io.Writer
}

// New creates a client for baseURL.
func New(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 60 * time.Second, CheckRedirect: neverFollowRedirects},
	}
}

// neverFollowRedirects hands every 3xx back to the caller instead of
// replaying the request against the Location target (issue #294). Go's
// default policy forwards custom headers — here X-User-Token, X-App-Key and
// X-Workspace-Id — verbatim to any cross-host hop, preserves the method and
// body on 307/308, and ignores the port in its credential-strip check, so a
// single redirect from the API origin would deliver caller credentials and
// request bodies to a host the user never dialed. An API origin answering
// 3xx is not a success the CLI should chase: the response flows through the
// regular decode path and surfaces as a non-2xx APIError.
func neverFollowRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// requestIDHeader is the OPS-01 correlation header: every API response
// echoes it, and the API accepts a caller-supplied value only when it
// matches ^[A-Za-z0-9._-]{8,64}$ (anything else is ignored and replaced).
const requestIDHeader = "X-Request-Id"

// requestIDPattern is the OPS-01 acceptance rule the API applies to
// caller-supplied X-Request-Id values.
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

// sanitizeRequestID validates the server's X-Request-Id echo against the
// OPS-01 acceptance rule: an echo outside ^[A-Za-z0-9._-]{8,64}$ can never
// be legitimate, because the API replaces nonconforming caller values and
// the CLI itself sends only cli-<uuid>. The raw ESC/BEL form of a forged
// header is already rejected by the transport (malformed MIME header line),
// but the UTF-8-encoded C1 form (U+009B CSI, U+009D OSC) is legal obs-text
// and would render as terminal commands on the error line — Error()
// sanitizes its display copy, but the structured `api request` payload
// carries the stored field verbatim. A conforming echo round-trips
// byte-identically so correlation does not regress; anything else is
// dropped, and Error() already omits the request-id segment when the field
// is empty.
func sanitizeRequestID(s string) string {
	if !requestIDPattern.MatchString(s) {
		return ""
	}
	return s
}

// NewRequestID returns a fresh correlation ID in the cli-<uuid> form the API
// accepts — 40 characters within the 8–64 charset budget. The time+pid
// fallback stays inside the same charset in case crypto/rand ever fails.
func NewRequestID() string {
	var b [16]byte
	if _, err := crand.Read(b[:]); err != nil {
		return fmt.Sprintf("cli-%d%d", time.Now().UnixNano(), os.Getpid())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("cli-%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// hasRequestIDHeader reports whether the caller already supplied an
// X-Request-Id in the extra-headers map (key case-insensitive).
func hasRequestIDHeader(headers map[string]string) bool {
	for k := range headers {
		if http.CanonicalHeaderKey(k) == requestIDHeader {
			return true
		}
	}
	return false
}

// APIError is a non-2xx API response.
type APIError struct {
	Status int
	// Message is the server's `error` text (or the raw body when it does not
	// parse as JSON). Both decode sites pass it through serverErrorText, so
	// it carries no terminal control characters and is capped — safe to
	// interpolate into human lines or structured payloads as-is.
	Message string
	Code    string
	// RequestID is the X-Request-Id correlation value the API echoed on the
	// failing response (OPS-01): the caller's ID when it was format-valid,
	// otherwise a server-generated UUID. Quote it in bug reports and support
	// requests so the server side can find the exact request.
	RequestID string
	// Attempts is how many wire attempts produced this error: 1 unless the
	// transient-failure retry loop ran (429/502/503/504 on idempotent
	// requests), so agents can distinguish exhausted retries from a
	// single-shot permanent failure.
	Attempts int
	// Details is the server's field-level validation payload from a 400
	// response — the zod `.flatten()` object `{"formErrors": [...],
	// "fieldErrors": {field: [reasons...]}}` — kept as raw JSON verbatim for
	// programmatic consumers. Error() renders a capped, sanitized human
	// summary; it is nil whenever the server sent no details.
	Details json.RawMessage
	// Body is the undecoded error response body, kept verbatim for callers
	// that need contract-specific fields beyond Code/Details (e.g. the
	// linked-request count on the 409 version_has_feature_requests guard).
	// It is size-capped like every response body and nil for non-JSON
	// bodies. Never print it raw: render only fields parsed out of it.
	Body json.RawMessage
	// RetryAfter is the parsed Retry-After hint of the failing response
	// (issue #435), populated by decodeResponse for every non-2xx: 0 means
	// "no usable hint". The resource_protection 503 documents the
	// header today, but any response may carry it, so the field is
	// unconditional. It is advisory — the caller applies its own pacing.
	RetryAfter time.Duration
}

// Limits for rendering APIError.Details so a large schema error cannot flood
// the single error line: at most detailsMaxGroups groups (form errors count
// as one group each), each truncated to detailsMaxRunes runes.
const (
	detailsMaxGroups = 5
	detailsMaxRunes  = 120
)

// validationDetails mirrors the server's zod `.flatten()` payload sent as
// `details` on every 400 Validation failed response.
type validationDetails struct {
	FormErrors  []string            `json:"formErrors"`
	FieldErrors map[string][]string `json:"fieldErrors"`
}

// detailsSuffix renders Details as a single `: …` line suffix: form errors
// first, then field errors in sorted key order with the field's reasons
// joined by "; ". It returns "" when there is nothing to show (no details,
// undecodable payload, or an empty flatten), which keeps Error() output
// byte-identical to the pre-details rendering.
func (e *APIError) detailsSuffix() string {
	if len(e.Details) == 0 {
		return ""
	}
	var d validationDetails
	if json.Unmarshal(e.Details, &d) != nil {
		return ""
	}
	groups := make([]string, 0, len(d.FormErrors)+len(d.FieldErrors))
	groups = append(groups, d.FormErrors...)
	keys := make([]string, 0, len(d.FieldErrors))
	for k := range d.FieldErrors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		groups = append(groups, k+": "+strings.Join(d.FieldErrors[k], "; "))
	}
	if len(groups) == 0 {
		return ""
	}
	if len(groups) > detailsMaxGroups {
		groups = append(groups[:detailsMaxGroups:detailsMaxGroups],
			fmt.Sprintf("(+%d more)", len(groups)-detailsMaxGroups))
	}
	for i, g := range groups {
		groups[i] = truncateRunes(sanitizeErrorText(g), detailsMaxRunes)
	}
	return ": " + strings.Join(groups, "; ")
}

// sanitizeErrorText strips terminal control characters (C0, DEL, and the C1
// range) from server-supplied text before it is inlined into an error
// string, so a hostile response cannot forge output lines or emit OSC/SGR
// escape sequences through validation messages. It shares the predicate with
// output's table-cell sanitizer so the two surfaces cannot diverge.
func sanitizeErrorText(s string) string {
	return output.StripTerminalControls(s)
}

// errorMessageMaxRunes caps the server-supplied message kept in
// APIError.Message: an HTML error page from a proxy or a hostile megabyte
// error string must not flood the single error line (the Details cap plays
// the same role per validation group).
const errorMessageMaxRunes = 200

// serverErrorText normalizes a server-supplied error string for
// APIError.Message: terminal controls are stripped first, then surrounding
// whitespace dropped (trimming only before the strip would let a string like
// "\x1b \x1b" sanitize to " " and pass as a message), and the result is
// capped (the same predicate as validation details and table cells). It runs
// at the two error-decode sites so both the human Error() rendering and the
// structured error payload are covered, and clean messages pass through
// byte-identical.
func serverErrorText(s string) string {
	return truncateRunes(strings.TrimSpace(output.StripTerminalControls(s)), errorMessageMaxRunes)
}

// ServerMessageText normalizes a server-supplied free-form message carried
// in a 2xx body field (issue #298) with exactly the serverErrorText
// predicate: a hostile or compromised server can aim the same
// OSC 8/SGR/CR/C1 payload at any 2xx field it knows a command renders, not
// just at the error-decode path. Commands must run every 2xx message field
// they turn into error text or human output through this before display;
// structured output keeps the field byte-faithful and never calls this.
func ServerMessageText(s string) string {
	return truncateRunes(strings.TrimSpace(output.StripTerminalControls(s)), errorMessageMaxRunes)
}

// truncateRunes shortens s to max runes, marking the cut with an ellipsis.
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func (e *APIError) Error() string {
	suffix := e.detailsSuffix()
	// Display copies only: Code drives control-flow comparisons and the
	// structured payload stays byte-faithful, so the stored fields stay raw
	// and the terminal-facing interpolation is sanitized (CodeRabbit review
	// of #287). A Code/RequestID of only controls renders as absent instead
	// of an empty code=/request-id= slot.
	code := sanitizeErrorText(e.Code)
	requestID := sanitizeErrorText(e.RequestID)
	switch {
	case code != "" && requestID != "":
		return fmt.Sprintf("%s (HTTP %d, code=%s, request-id=%s)%s", e.Message, e.Status, code, requestID, suffix)
	case code != "":
		return fmt.Sprintf("%s (HTTP %d, code=%s)%s", e.Message, e.Status, code, suffix)
	case requestID != "":
		return fmt.Sprintf("%s (HTTP %d, request-id=%s)%s", e.Message, e.Status, requestID, suffix)
	default:
		return fmt.Sprintf("%s (HTTP %d)%s", e.Message, e.Status, suffix)
	}
}

// TierLimit returns true when the error is a subscription tier limit (402).
func (e *APIError) TierLimit() bool { return e.Status == http.StatusPaymentRequired }

// RateLimited returns true when the API throttled the request (429). Public
// endpoints budgeted per client IP include the changelog subscribe/unsubscribe
// flows, the PUT /api/v1/public/apps/{appKey}/user attribute upsert, and —
// sharing that same 60/minute bucket — GET /api/v1/users/{userId}/profile.
func (e *APIError) RateLimited() bool { return e.Status == http.StatusTooManyRequests }

// ResourceProtected returns true when the API answered 503 with code
// "resource_protection" (issue #435): the deployment's optional-image
// protection is active, so an optional managed image — a GET /api/v1/files/*
// asset or a console icon upload — is temporarily unavailable, not missing
// or deleted. The degraded response always carries Cache-Control: no-store
// and Retry-After, and the availability signal lives at
// GET /api/v1/public/resource-protection.
func (e *APIError) ResourceProtected() bool {
	return e.Status == http.StatusServiceUnavailable && e.Code == "resource_protection"
}

// retryAfterSuffix renders a parsed Retry-After hint as a human-readable
// "try again in …" clause (issue #435): a plain-503 user running without
// --json otherwise never sees the timing the server asked for. Empty when
// the response carried no usable hint.
func retryAfterSuffix(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	return fmt.Sprintf(" (try again in %s)", d)
}

// tierLimitHints maps known 402 error codes to actionable remediation for
// CLI users and agents: submission endpoints (POST /api/v1/feature-requests,
// POST /api/v1/feedback) and workspace creation (POST /api/v1/console/
// workspaces, capped per developer account).
var tierLimitHints = map[string]string{
	"tier_limit_submissions":  "the workspace reached its monthly submission quota; upgrade the plan (cupthread billing show / Console → Billing) or wait for the quota to reset, then retry",
	"subscription_inactive":   "the workspace subscription is inactive or canceled; renew it in Console → Billing before submitting",
	"workspace_limit_reached": "the developer account already owns the maximum number of workspaces; delete one you own or transfer its ownership (Console → Workspaces), then retry — member/admin seats in other workspaces do not count toward the cap",
}

// forbiddenHints maps the AUTH-01 workspace RBAC 403 codes to actionable
// remediation: every /api/v1/console/workspaces/* route declares one
// capability checked against the caller's role. members.manage,
// billing.manage, integration.manage, and changelog.publish (SEC-40:
// publishing or scheduling a changelog entry, admin/owner only)
// additionally require an interactive Clerk web session — both kinds of CLI
// credential, personal access tokens and OAuth logins alike, are cpt_ tokens,
// so no CLI credential can perform these actions; only the Console web UI —
// and PRIV-12 sign-in-only changelogs reject subscribe bodies whose email is
// not the session's verified address.
var forbiddenHints = map[string]string{
	"capability_required":          "your workspace role does not include the capability this action requires; ask a workspace admin or owner to perform it, or have an owner change your role (Console → Members)",
	"interactive_session_required": "this action is Console-only: no CLI credential (personal access token or OAuth login) can perform it — open the workspace in the CupThread Console web UI",
	"email_not_verified":           "sign-in-only changelogs bind subscriptions to your account's verified email; retry with the signed-in account's own address (third-party emails are not accepted)",
}

// unauthorizedHints maps the 401 codes that mean "an end-user Clerk session
// is required": the public end-user surfaces emit these under PRIV-12
// anonymous-access enforcement (roadmap columns/versions, feature-request
// comment threads, changelog subscribe) and on inherently signed-in actions
// (voting, commenting, me/link). Console routes never carry a code on 401 —
// theirs mean "cpt_ token invalid or expired" — so the hint cannot misfire
// there.
var unauthorizedHints = map[string]string{
	"authentication_required": "this end-user surface requires a signed-in session (the app owner disabled anonymous access, or the action is signed-in-only); CLI credentials cannot satisfy it — perform the action in the CupThread web portal while signed in, or ask the app owner to re-enable anonymous access",
}

// Hint returns actionable remediation for known API error codes, e.g. 402
// tier-limit responses on submission endpoints, 429 throttling on public
// write endpoints, 401 PRIV-12 anonymous-access denials on end-user surfaces,
// and 403 AUTH-01 workspace RBAC denials. It returns "" when there is no
// specific guidance.
func (e *APIError) Hint() string {
	if hint := e.publicHint(); hint != "" {
		return hint
	}
	if e.RateLimited() {
		return "too many requests from this client IP; wait before retrying and back off exponentially on repeated 429s"
	}
	if e.ResourceProtected() {
		return "optional image protection is active on this deployment: the asset is temporarily unavailable, not deleted — treat the URL as still valid rather than cleaning it up, honor the response's Retry-After before re-requesting, poll GET /api/v1/public/resource-protection for optionalImagesDisabled=false before resuming optional image loads, and never cache the degraded 503 response"
	}
	if e.Forbidden() {
		return forbiddenHints[e.Code]
	}
	if e.Unauthorized() {
		return unauthorizedHints[e.Code]
	}
	if !e.TierLimit() {
		return ""
	}
	if hint, ok := tierLimitHints[e.Code]; ok {
		return hint
	}
	return "check the workspace subscription and plan quotas (cupthread billing show / Console → Billing)"
}

// NotFound returns true when the API answered 404 for the targeted resource,
// e.g. a comment that does not exist in the workspace.
func (e *APIError) NotFound() bool { return e.Status == http.StatusNotFound }

// Forbidden returns true when the API rejected the caller's authorization
// (403): a workspace role missing the endpoint's capability
// (capability_required), a non-interactive credential (any cpt_ token —
// personal access or OAuth) on an interactive-session-only endpoint
// (interactive_session_required), or a changelog subscribe email that is not
// the signed-in session's verified address (email_not_verified).
func (e *APIError) Forbidden() bool { return e.Status == http.StatusForbidden }

// Unauthorized returns true when the API demanded an end-user Clerk session
// (401): PRIV-12 anonymous-access enforcement on roadmap columns/versions,
// feature-request comment threads, and changelog subscribe, or inherently
// signed-in end-user actions.
func (e *APIError) Unauthorized() bool { return e.Status == http.StatusUnauthorized }

// workspaceScopedPrefix marks paths that already carry the workspace id. For
// these the API treats the path id as authoritative: X-Workspace-Id is
// optional and rejected with 400 when it disagrees with the path.
const workspaceScopedPrefix = "/api/v1/console/workspaces/"

// encodeRequestBody renders the request body into the bytes to send. A
// json.RawMessage (or *json.RawMessage) body is returned verbatim instead of
// being re-encoded: marshaling a decoded any would round-trip every number
// through float64 and silently rewrite integers that a float64 cannot
// represent exactly (issue #75). A nil body or an empty RawMessage encodes to
// nil, meaning "no body"; everything else goes through json.Marshal.
func encodeRequestBody(body any) ([]byte, error) {
	switch raw := body.(type) {
	case json.RawMessage:
		if len(raw) == 0 {
			return nil, nil
		}
		return raw, nil
	case *json.RawMessage:
		if raw == nil || len(*raw) == 0 {
			return nil, nil
		}
		return *raw, nil
	}
	if body == nil {
		return nil, nil
	}
	return json.Marshal(body)
}

// Do performs an API request. Path must start with "/" and is appended to
// BaseURL verbatim. When body is non-nil it is JSON-encoded, except a
// json.RawMessage (or *json.RawMessage) body, which is sent verbatim; when
// out is non-nil the response body is decoded into it (*json.RawMessage
// receives the undecoded bytes).
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	return c.DoWithHeaders(ctx, method, path, query, nil, body, out)
}

// DoWithHeaders performs an API request with optional extra request headers.
//
// Idempotent requests (body-less GET/HEAD) are retried with capped
// exponential backoff when the API answers 429/502/503/504, honoring a
// server Retry-After when present; Client.NoRetry restores single-shot
// semantics. Writes only retry documented pre-mutation erasure or Clerk
// liveness failures.
//
// Response bodies are buffered under the client's response-size cap
// (Client.MaxResponseBytes, default DefaultMaxResponseBytes, REL-1): a body
// that runs over fails with a *ResponseTooLargeError stating the endpoint
// and limit, and a size-rejected response is never retried.
func (c *Client) DoWithHeaders(ctx context.Context, method, path string, query url.Values, headers map[string]string, body, out any) error {
	data, err := encodeRequestBody(body)
	if err != nil {
		return fmt.Errorf("encode request body: %w", err)
	}

	// The bearer credential is resolved once per logical request: retries
	// only follow 429/5xx responses, never auth failures, so re-consulting
	// the (possibly refreshing) provider between attempts buys nothing.
	var token string
	if c.Token != nil {
		var err error
		if token, err = c.Token(ctx); err != nil {
			return err
		}
	}

	// buildRequest materializes a fresh request per attempt: a replay needs
	// an unread body, and a client-generated correlation ID is per wire
	// attempt while a caller-supplied one (e.g. one id per `api request`
	// invocation) is reused verbatim.
	buildRequest := func() (*http.Request, error) {
		var reader io.Reader
		if data != nil {
			reader = bytes.NewReader(data)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		if data != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		// The path id is authoritative on workspace-scoped endpoints; the
		// redundant header is dropped so a mismatch can never trigger a 400.
		if c.WorkspaceID != "" && !strings.HasPrefix(path, workspaceScopedPrefix) {
			req.Header.Set("X-Workspace-Id", c.WorkspaceID)
		}
		if c.AppKey != "" {
			req.Header.Set("X-App-Key", c.AppKey)
		}
		if c.UserToken != "" {
			req.Header.Set("X-User-Token", c.UserToken)
		}
		// OPS-01: send a fresh correlation ID unless the caller supplied one; the
		// server echoes the valid value back so any error can be traced.
		if !hasRequestIDHeader(headers) {
			req.Header.Set(requestIDHeader, NewRequestID())
		}
		for k, v := range headers {
			if v != "" {
				req.Header.Set(k, v)
			}
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if query != nil {
			req.URL.RawQuery = query.Encode()
		}
		return req, nil
	}

	route, _, _ := strings.Cut(path, "?")
	readOnly := idempotentAttempt(method, data != nil)
	erase := method == "POST" && route == "/api/v1/me/erase"
	liveness := token != "" && !strings.HasPrefix(token, "cpt_") && PublicLivenessRoute(method, route)
	retries := 0
	if !c.NoRetry && (readOnly || erase || liveness) {
		retries = c.maxRetries()
	}
	for attempt := 0; ; attempt++ {
		req, err := buildRequest()
		if err != nil {
			return fmt.Errorf("build request: %w", err)
		}

		resp, err := c.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("%s %s: %w", method, path, err)
		}
		respBody, err := c.readResponseBody(method, path, resp)
		resp.Body.Close()
		if err != nil {
			// A size-rejected response is final (REL-1): the error already
			// names the endpoint and limit, and the attempt must not be
			// replayed even when the status was retryable.
			var tooLarge *ResponseTooLargeError
			if errors.As(err, &tooLarge) {
				return tooLarge
			}
			return fmt.Errorf("%s %s: read response: %w", method, path, err)
		}

		// Only retry writes on the documented pre-mutation failures.
		transient := readOnly && retryableStatus(resp.StatusCode)
		if resp.StatusCode == 503 && (erase || liveness) {
			var failure struct {
				Erased *bool `json:"erased"`
			}
			if erase {
				transient = json.Unmarshal(respBody, &failure) == nil && failure.Erased != nil && !*failure.Erased
			} else if !readOnly {
				var rejection struct {
					Error string `json:"error"`
				}
				transient = parseRetryAfterHeader(resp.Header.Get("Retry-After")) > 0 && json.Unmarshal(respBody, &rejection) == nil && rejection.Error != ""
			}
		}
		if attempt < retries && transient {
			wait := c.retryWait(resp.Header.Get("Retry-After"), attempt)
			c.notifyRetry(method, path, resp.StatusCode, attempt+2, retries+1, wait)
			if err := c.sleep(ctx, wait); err != nil {
				return fmt.Errorf("%s %s: %w", method, path, err)
			}
			continue
		}
		return decodeResponse(method, path, resp, respBody, out, attempt+1)
	}
}

// idempotentAttempt reports whether a request is safe to replay when the
// server answers a generic transient failure. Only body-less GET/HEAD qualify.
func idempotentAttempt(method string, hasBody bool) bool {
	return !hasBody && (method == http.MethodGet || method == http.MethodHead)
}

// retryableStatus reports whether an HTTP status is a transient failure
// worth retrying: throttling plus the gateway/overload 5xx class.
func retryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}
	return false
}

// maxRetries resolves the retry budget.
func (c *Client) maxRetries() int {
	if c.MaxRetries > 0 {
		return c.MaxRetries
	}
	return DefaultMaxRetries
}

// retryMaxDelay resolves the ceiling applied to computed backoff and to a
// server Retry-After alike.
func (c *Client) retryMaxDelay() time.Duration {
	if c.RetryMaxDelay > 0 {
		return c.RetryMaxDelay
	}
	return DefaultRetryMaxDelay
}

// retryWait chooses the wait before a retry: the server's Retry-After when
// present (seconds or HTTP-date, capped), otherwise full-jitter exponential
// backoff so parallel agent sessions desynchronize instead of retrying in
// lockstep.
func (c *Client) retryWait(retryAfter string, attempt int) time.Duration {
	if d, ok := c.parseRetryAfter(retryAfter, time.Now()); ok {
		if ceiling := c.retryMaxDelay(); d > ceiling {
			d = ceiling
		}
		return d
	}
	return c.backoffDelay(attempt)
}

// parseRetryAfter reads a Retry-After header value in delay-seconds or
// HTTP-date form. It reports false for absent, negative, or unparseable
// values so the caller falls back to its own backoff. A parseable but
// absurd delay-seconds value is clamped to the retry ceiling before the
// time.Duration conversion: int64 nanoseconds wrap at ~292 years, and the
// wrapped negative would slip past retryWait's `d > ceiling` clamp and
// retry with zero backoff (issue #374).
func (c *Client) parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	// ParseInt keeps the clamp reachable on 32-bit targets, where Atoi
	// range-errors on values past math.MaxInt32 and the wrapped-negative
	// guard would never run.
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
		if secs < 0 {
			return 0, false
		}
		if maxSecs := int64(c.retryMaxDelay() / time.Second); secs > maxSecs {
			return c.retryMaxDelay(), true
		}
		return time.Duration(secs) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		d := t.Sub(now)
		if d < 0 {
			d = 0
		}
		return d, true
	}
	return 0, false
}

// parseRetryAfterHeader parses a Retry-After header value in delay-seconds
// or HTTP-date form for APIError.RetryAfter (issue #435): an absent,
// negative, or unparseable value yields 0 ("no usable hint"). Unlike the
// receiver's ceiling-capped parseRetryAfter, no cap is baked in here — the
// surfaced hint is advisory, and the caller applies its own pacing policy.
func parseRetryAfterHeader(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
		if secs < 0 || secs > math.MaxInt64/int64(time.Second) {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// backoffDelay returns a uniform random wait in [0, cap] where cap is
// min(RetryBaseDelay·2^attempt, RetryMaxDelay): full jitter over the
// exponential window.
func (c *Client) backoffDelay(attempt int) time.Duration {
	base := c.RetryBaseDelay
	if base <= 0 {
		base = DefaultRetryBaseDelay
	}
	ceiling := c.retryMaxDelay()
	d := base
	for i := 0; i < attempt && d < ceiling; i++ {
		d *= 2
	}
	if d > ceiling {
		d = ceiling
	}
	return time.Duration(rand.Int63n(int64(d) + 1))
}

// sleep waits out a retry delay, aborting early when the caller's context
// is canceled (Ctrl-C must not feel sluggish). An injected Sleeper replaces
// the real wait entirely (tests).
func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	if c.Sleeper != nil {
		c.Sleeper(d)
		return nil
	}
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// notifyRetry writes one human-readable line to Stderr per retry — stdout
// stays parse-clean, and structured mode leaves Stderr nil and stays silent
// on successful retries.
func (c *Client) notifyRetry(method, path string, status, attempt, total int, wait time.Duration) {
	if c.Stderr == nil {
		return
	}
	fmt.Fprintf(c.Stderr, "cupthread: %s %s got HTTP %d — retrying (attempt %d/%d, waiting %s)\n",
		method, path, status, attempt, total, wait.Round(time.Millisecond))
}

// ResponseTooLargeError reports a response body that ran over the client's
// response-size cap (REL-1): nothing beyond the cap was buffered, and the
// failed attempt is final — a size-rejected response is never retried, even
// on a retryable status.
type ResponseTooLargeError struct {
	Method string
	Path   string
	// Limit is the configured buffering cap the response ran over, in bytes.
	Limit int64
}

func (e *ResponseTooLargeError) Error() string {
	return fmt.Sprintf("%s %s: response body exceeds the %s response-size limit",
		e.Method, e.Path, formatByteLimit(e.Limit))
}

// formatByteLimit renders a byte count for an error message: whole-MiB
// values as "N MiB", anything else in bytes.
func formatByteLimit(n int64) string {
	const mib = 1 << 20
	if n >= mib && n%mib == 0 {
		return fmt.Sprintf("%d MiB", n/mib)
	}
	return fmt.Sprintf("%d bytes", n)
}

// maxResponseBytes resolves the per-response buffering cap.
func (c *Client) maxResponseBytes() int64 {
	if c.MaxResponseBytes > 0 {
		return c.MaxResponseBytes
	}
	return DefaultMaxResponseBytes
}

// readResponseBody buffers the response body under the client's size cap
// (REL-1): a Content-Length already over the limit is rejected without
// reading (a HEAD response advertises a length but carries no body, so the
// precheck skips it), and any other body is read through a one-byte-over-
// limit window so chunked responses are bounded too. The error is a
// *ResponseTooLargeError when the cap is hit; the payload beyond the cap is
// never buffered.
func (c *Client) readResponseBody(method, path string, resp *http.Response) ([]byte, error) {
	limit := c.maxResponseBytes()
	if method != http.MethodHead && resp.ContentLength > limit {
		return nil, &ResponseTooLargeError{Method: method, Path: path, Limit: limit}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, &ResponseTooLargeError{Method: method, Path: path, Limit: limit}
	}
	return body, nil
}

// decodeResponse maps a finished attempt onto the caller's contract: 2xx
// decodes into out, anything else becomes an *APIError stamped with the
// number of wire attempts spent. The response's Retry-After header is
// parsed onto APIError.RetryAfter so a degraded resource_protection 503
// can tell the caller when the asset may be re-requested (issue #435).
func decodeResponse(method, path string, resp *http.Response, data []byte, out any, attempts int) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{
			Status:   resp.StatusCode,
			Message:  strings.TrimSpace(http.StatusText(resp.StatusCode)),
			Attempts: attempts,
			Body:     data,
		}
		var parsed struct {
			Error   string          `json:"error"`
			Code    string          `json:"code"`
			Details json.RawMessage `json:"details"`
		}
		if json.Unmarshal(data, &parsed) == nil {
			if parsed.Error != "" {
				apiErr.Message = serverErrorText(parsed.Error)
			}
			apiErr.Code = parsed.Code
			apiErr.Details = parsed.Details
		}
		apiErr.RequestID = sanitizeRequestID(resp.Header.Get(requestIDHeader))
		apiErr.RetryAfter = parseRetryAfterHeader(resp.Header.Get("Retry-After"))
		if apiErr.TierLimit() {
			if hint := apiErr.Hint(); hint != "" {
				return fmt.Errorf("tier limit: %w — %s", apiErr, hint)
			}
			return fmt.Errorf("tier limit: %w", apiErr)
		}
		if hint := apiErr.publicHint(); hint != "" {
			return fmt.Errorf("%w — %s%s", apiErr, hint, retryAfterSuffix(apiErr.RetryAfter))
		}
		if apiErr.RateLimited() {
			return fmt.Errorf("rate limited: %w — %s", apiErr, apiErr.Hint())
		}
		if apiErr.ResourceProtected() {
			return fmt.Errorf("resource protected: %w — %s%s", apiErr, apiErr.Hint(), retryAfterSuffix(apiErr.RetryAfter))
		}
		if apiErr.Unauthorized() {
			if hint := apiErr.Hint(); hint != "" {
				return fmt.Errorf("authentication required: %w — %s", apiErr, hint)
			}
			return apiErr
		}
		if apiErr.Forbidden() {
			if hint := apiErr.Hint(); hint != "" {
				return fmt.Errorf("forbidden: %w — %s", apiErr, hint)
			}
			return apiErr
		}
		return apiErr
	}

	if out == nil {
		return nil
	}
	if raw, ok := out.(*json.RawMessage); ok {
		*raw = data
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s %s: decode response: %w", method, path, err)
	}
	return nil
}

// UploadAppIcon uploads an app icon through the console app-icon endpoint,
// which validates the image (SVG allowed for developer-configured icons,
// screened for active content) and updates the app record in the same
// request. It requires the app.configure capability (workspace admin or
// owner). The public feedback image endpoint cannot be used here: it expects
// an upload-session token rather than a console credential, and rejects SVG
// with 415.
func (c *Client) UploadAppIcon(ctx context.Context, workspaceID, appID, filename string, data []byte) (*AppRecord, error) {
	endpoint := fmt.Sprintf("/api/v1/console/workspaces/%s/apps/%s/icon",
		url.PathEscape(workspaceID), url.PathEscape(appID))
	var rec AppRecord
	if err := c.postMultipartFile(ctx, endpoint, filename, data, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// mimeTypeForFilename mirrors the server's extension→MIME fallback so the
// multipart part declares the type the magic-byte check expects; Go's
// CreateFormFile would label every part application/octet-stream, which the
// API rejects with 400 "Only PNG, JPEG, WebP, and GIF images are supported."
func mimeTypeForFilename(filename string) string {
	ext := strings.ToLower(filename)
	i := strings.LastIndexByte(ext, '.')
	if i < 0 {
		return "application/octet-stream"
	}
	switch ext[i+1:] {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "webp":
		return "image/webp"
	case "gif":
		return "image/gif"
	case "svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

// maxMultipartFilenameBytes caps the rendered Content-Disposition filename so
// the part header keeps a bounded length regardless of the on-disk name (the
// multipart writer imposes no limit of its own); 255 is the classic
// filename-component limit.
const maxMultipartFilenameBytes = 255

// escapeQuotes renders a filename for a multipart Content-Disposition part
// header. `"` and `\` are backslash-escaped as before, and every C0/DEL
// control character (including \r and \n) is replaced with `_`: mime/multipart
// writes header values verbatim, so a POSIX-legal on-disk name containing a
// newline would otherwise inject attacker-controlled MIME part headers into
// the request body (issue #180, CWE-93). The filename is display metadata
// only — the server keys on the uploaded content — so rewriting control bytes
// keeps weird-but-innocent names working instead of failing the upload with an
// opaque server-side 400. The rendered value is truncated to
// maxMultipartFilenameBytes, always on a rune boundary and never in the middle
// of a backslash escape; clean names render byte-identically to the old
// escaping-only behavior.
func escapeQuotes(s string) string {
	var b strings.Builder
	budget := maxMultipartFilenameBytes
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			r = '_'
		}
		// w is the rendered size: the rune plus the backslash the `"`/`\`
		// escaping prepends.
		w := utf8.RuneLen(r)
		escaped := r == '"' || r == '\\'
		if escaped {
			w++
		}
		if w > budget {
			break
		}
		if escaped {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
		budget -= w
	}
	return b.String()
}

func (c *Client) postMultipartFile(ctx context.Context, endpoint, filename string, data []byte, out any) error {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition",
		fmt.Sprintf(`form-data; name="file"; filename="%s"`, escapeQuotes(filename)))
	header.Set("Content-Type", mimeTypeForFilename(filename))
	part, err := mw.CreatePart(header)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+endpoint, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set(requestIDHeader, NewRequestID())
	if c.Token != nil {
		token, err := c.Token(ctx)
		if err != nil {
			return err
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("upload %s: %w", endpoint, err)
	}
	defer resp.Body.Close()
	body, err := c.readResponseBody(http.MethodPost, endpoint, resp)
	if err != nil {
		// A size-rejected response is final (REL-1): the error already names
		// the endpoint and limit.
		var tooLarge *ResponseTooLargeError
		if errors.As(err, &tooLarge) {
			return tooLarge
		}
		return fmt.Errorf("upload %s: read response: %w", endpoint, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{
			Status:  resp.StatusCode,
			Message: serverErrorText(string(body)),
			Body:    body,
		}
		var parsed struct {
			Error   string          `json:"error"`
			Code    string          `json:"code"`
			Details json.RawMessage `json:"details"`
		}
		if json.Unmarshal(body, &parsed) == nil && parsed.Error != "" {
			apiErr.Message = serverErrorText(parsed.Error)
			apiErr.Code = parsed.Code
			apiErr.Details = parsed.Details
		}
		apiErr.RequestID = sanitizeRequestID(resp.Header.Get(requestIDHeader))
		apiErr.RetryAfter = parseRetryAfterHeader(resp.Header.Get("Retry-After"))
		if resp.StatusCode == http.StatusUnsupportedMediaType {
			return fmt.Errorf("unsupported image type: %w", apiErr)
		}
		if apiErr.ResourceProtected() {
			return fmt.Errorf("resource protected: %w — %s%s", apiErr, apiErr.Hint(), retryAfterSuffix(apiErr.RetryAfter))
		}
		if apiErr.Forbidden() {
			if hint := apiErr.Hint(); hint != "" {
				return fmt.Errorf("forbidden: %w — %s", apiErr, hint)
			}
		}
		return apiErr
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("upload %s: decode response: %w", endpoint, err)
	}
	return nil
}
