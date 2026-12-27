package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestUploadFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		retry  bool
		hint   string
	}{
		{409, "upload_slot_busy", true, "backoff"},
		{503, "upload_isolate_busy", true, "Retry-After"},
		{409, "already_uploaded", false, "do not retry"},
		{409, "upload_slots_exhausted", false, "do not retry"},
		{401, "session_expired", false, "fresh upload session"},
		{429, "daily_storage_quota_exceeded", false, "24-hour"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			e := &APIError{Status: tc.status, Code: tc.code}
			if e.RetryableUpload() != tc.retry || !strings.Contains(e.Hint(), tc.hint) {
				t.Fatalf("retry=%v hint=%q", e.RetryableUpload(), e.Hint())
			}
		})
	}
}

func TestPublicWriteBackoff(t *testing.T) {
	for _, tc := range []struct {
		name, path, body string
		status           int
		retry            bool
	}{
		{"erase", "me/erase", `{"erased":false,"error":"temporarily unavailable"}`, 503, true},
		{"nothing", "me/erase", `{"erased":false}`, 404, false},
		{"unknown", "me/erase", `{"error":"proxy"}`, 503, false},
		{"ambiguous", "me/erase", `{"erased":false}`, 503, false},
		{"completed", "me/erase", `{"erased":true,"error":"unavailable"}`, 503, false},
		{"comments", "feature-requests/fr/comments", `{"error":"upstream unavailable"}`, 503, false},
		{"create", "feature-requests", `{"error":"upstream unavailable"}`, 503, false},
		{"vote", "feature-requests/fr/vote", `{"error":"unavailable"}`, 503, false},
		{"subscribe", "public/apps/key/changelog/subscribe", `{"error":"unavailable"}`, 503, false},
		{"locked", "public/apps/key/changelog/subscribe", `{"error":"locked"}`, 401, false},
		{"unrelated", "feedback", `{"error":"unavailable"}`, 503, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if calls == 1 {
					w.Header().Set("Retry-After", "5")
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.body)
					return
				}
				fmt.Fprint(w, `{"erased":true}`)
			}))
			defer server.Close()
			c := New(server.URL)
			c.Token = func(context.Context) (string, error) { return "session.jwt.test", nil }
			var waits []time.Duration
			c.Sleeper = func(d time.Duration) { waits = append(waits, d) }
			err := c.Do(t.Context(), "POST", "/api/v1/"+tc.path, nil, map[string]string{"appKey": "app_test"}, nil)
			if !tc.retry && tc.status == 503 {
				var failure *APIError
				if !errors.As(err, &failure) || failure.RetryAfter != 5*time.Second {
					t.Fatalf("lost Retry-After: %v", err)
				}
			}
			if tc.retry {
				if err != nil || calls != 2 || len(waits) != 1 || waits[0] != 5*time.Second {
					t.Fatalf("calls=%d waits=%v err=%v", calls, waits, err)
				}
			} else if err == nil || calls != 1 || len(waits) != 0 {
				t.Fatalf("unexpected retry or success: %d %v %v", calls, waits, err)
			}
		})
	}
}

func TestConsoleSessionNotices(t *testing.T) {
	for _, wire := range []string{`{}`, `{"removalConflicts":[]}`, `{"removalConflictNotice":"removed","removalConflicts":[{"invitationId":"inv","workspaceId":"ws"}]}`} {
		var me MeResponse
		if err := json.Unmarshal([]byte(wire), &me); err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(me.SessionNotices)
		if err != nil {
			t.Fatal(err)
		}
		var wantFields, gotFields map[string]any
		if err := json.Unmarshal([]byte(wire), &wantFields); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(got, &gotFields); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gotFields, wantFields) {
			t.Errorf("%s became %s", wire, got)
		}
	}
}
