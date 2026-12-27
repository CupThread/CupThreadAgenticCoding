package api

import (
	"net/http"
	"regexp"
)

var publicRead = regexp.MustCompile("^/api/v1/(feature-requests(/[^/]+(/comments)?)?|public/(apps/[^/]+/changelog|(columns|versions)/[^/]+))$")
var publicWrite = regexp.MustCompile("^/api/v1/(feature-requests(/[^/]+/(comments|vote))?|public/apps/[^/]+/changelog/subscribe)$")
var votePath = regexp.MustCompile("^/api/v1/feature-requests/[^/]+/vote$")

// PublicLivenessRoute identifies the public operations that check an optional
// Clerk session. Their credential-check 503 precedes any mutation.
func PublicLivenessRoute(method, path string) bool {
	switch method {
	case http.MethodGet:
		return publicRead.MatchString(path)
	case http.MethodPost:
		return publicWrite.MatchString(path)
	case http.MethodDelete:
		return votePath.MatchString(path)
	}
	return false
}

// RetryableUpload classifies claim and settle failures. The file owner must
// reopen the stream after backoff, never blindly replay a consumed body.
func (e *APIError) RetryableUpload() bool {
	return e.Status == 409 && e.Code == "upload_slot_busy" || e.Status == 503 && e.Code == "upload_isolate_busy"
}

func (e *APIError) publicHint() string {
	switch {
	case e.RetryableUpload():
		return "retry the file with backoff, honoring Retry-After"
	case e.Status == 429 && e.Code == "daily_storage_quota_exceeded":
		return "wait for capacity in the rolling 24-hour storage window or upgrade the workspace"
	case e.Status == 401 && e.Code == "session_expired":
		return "create a fresh upload session"
	case e.Status == 409:
		switch e.Code {
		case "already_uploaded", "upload_slots_exhausted":
			return "no usable upload slot remains for this operation, do not retry it"
		case "already_linked":
			return "this profile belongs to another account, do not retry the link"
		case "user_token_identity_mismatch":
			return "rebind the current X-User-Token with POST /api/v1/me/link before retrying once"
		case "replayed_signature":
			return "payload already applied, use a fresh timestamp and signature for a new write"
		}
	}
	return ""
}
