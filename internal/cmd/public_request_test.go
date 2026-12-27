package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CupThread/CupThreadAgenticCoding/internal/api"
)

func TestAttributeRecovery(t *testing.T) {
	const mismatch = "user_token_identity_mismatch"
	const token = "12345678-1234-4123-8123-123456789abc"
	const path = "/api/v1/public/apps/test_key/user"
	t.Setenv("CUPTHREAD_CLERK_SESSION", "session.jwt.test")
	t.Setenv(signingEnvSecret, "test-secret")
	t.Setenv("CUPTHREAD_NO_RETRY", "")
	for _, tc := range []struct {
		name, first, terminal string
		signed                bool
		want                  string
	}{
		{"identity", mismatch, "", false, "PUT POST PUT"},
		{"multi-install", mismatch, "", true, "PUT POST PUT"},
		{"account conflict", mismatch, "already_linked", false, "PUT POST"},
		{"bounded", mismatch, mismatch, false, "PUT POST PUT"},
		{"resign", "replayed_signature", "", true, "PUT PUT"},
		{"raw replay", "replayed_signature", "replayed_signature", false, "PUT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var methods []string
			var lastStamp int64
			var lastSig string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				methods = append(methods, r.Method)
				if r.Header.Get("Authorization") != "Bearer session.jwt.test" || r.Header.Get("X-User-Token") != token {
					t.Error("missing end-user credentials")
				}
				var raw map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
					t.Error(err)
				}
				if r.Method == "POST" {
					if r.URL.Path != "/api/v1/me/link" || string(raw["appKey"]) != `"test_key"` {
						t.Errorf("bad link %v %s", r.URL, raw)
					}
					if tc.terminal != "already_linked" {
						fmt.Fprint(w, `{"linked":true}`)
						return
					}
				} else {
					if r.URL.Path != path {
						t.Errorf("unexpected PUT %s", r.URL)
					}
					if tc.signed {
						var stamp int64
						var sig string
						if json.Unmarshal(raw["timestamp"], &stamp) != nil || json.Unmarshal(raw["signature"], &sig) != nil {
							t.Error("missing signature")
						}
						_, expected, err := api.SignSDKAttributePayload("test-secret", api.SDKAttributePayload{AppKey: "test_key", UserToken: token, Timestamp: stamp, Raw: raw})
						if err != nil || sig != expected || stamp <= lastStamp || sig == lastSig || string(raw["plan"]) != `"plus"` {
							t.Errorf("invalid or repeated signature: %v", err)
						}
						lastSig, lastStamp = sig, stamp
					}
				}
				code := tc.terminal
				if len(methods) == 1 {
					code = tc.first
				}
				if code == "" {
					fmt.Fprint(w, `{"ok":true}`)
					return
				}
				w.WriteHeader(409)
				fmt.Fprintf(w, `{"error":"conflict","code":%q}`, code)
			}))
			defer server.Close()
			file := filepath.Join(t.TempDir(), "input.json")
			args := []string{"api", "request", "PUT", path, "--clerk-session", "--input", file, "--json"}
			body := `{"userToken":"` + token + `"}`
			if tc.signed {
				args = append(args, "--sign-user-attrs")
				body = `{"plan":"plus","userToken":"` + token + `"}`
			} else if tc.first == "replayed_signature" {
				body = `{"userToken":"` + token + `","signature":"old","timestamp":1,"plan":"plus"}`
			}
			if err := os.WriteFile(file, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := runRoot(t, server.URL, args...)
			if (err != nil) != (tc.terminal != "") || !strings.Contains(out, tc.terminal) || strings.Join(methods, " ") != tc.want {
				t.Fatalf("%v %s %v", methods, out, err)
			}
		})
	}
}

func TestPublicFeatureScope(t *testing.T) {
	for _, suffix := range []string{"", "/comments"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("appKey") != "a+b" || r.URL.Query().Get("cursor") != "next" || r.Header.Get("Authorization") != "" {
				t.Errorf("unexpected public request %v", r.URL)
			}
			fmt.Fprint(w, "{}")
		}))
		_, err := runRoot(t, server.URL, "api", "request", "GET", "/api/v1/feature-requests/fr"+suffix+"?cursor=next", "--app-key", "a+b", "--json")
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestRejectedPublicSession(t *testing.T) {
	t.Setenv("CUPTHREAD_CLERK_SESSION", "session.jwt.test")
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(401)
		fmt.Fprint(w, `{"error":"account locked"}`)
	}))
	defer server.Close()
	out, err := runRoot(t, server.URL, "api", "request", "GET", "/api/v1/public/columns/test_key", "--clerk-session", "--json")
	if err == nil || calls != 1 || !strings.Contains(out, clerkSessionHint) {
		t.Fatalf("calls=%d out=%s err=%v", calls, out, err)
	}
}

type signatureTransport func(*http.Request) (*http.Response, error)

func (f signatureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A virtual clock advances only when signing waits for a fresh epoch second.
func TestResignSuppliedTimestamp(t *testing.T) {
	t.Setenv(signingEnvSecret, "test-secret")
	for _, offset := range []int64{0, 1, 298, 299, 3600} {
		t.Run(fmt.Sprintf("offset_%d", offset), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const token = "12345678-1234-4123-8123-123456789abc"
				now := time.Now().Unix()
				supplied := now + offset
				raw := map[string]json.RawMessage{"plan": json.RawMessage(`"plus"`)}
				_, oldSig, err := api.SignSDKAttributePayload("test-secret", api.SDKAttributePayload{AppKey: "test_key", UserToken: token, Raw: raw, Timestamp: supplied})
				if err != nil {
					t.Fatal(err)
				}
				input := json.RawMessage(fmt.Sprintf(`{"plan":"plus","signature":%q,"timestamp":%d}`, oldSig, supplied))
				client := api.New("https://example.invalid")
				client.UserToken = token
				seen := map[int64]bool{supplied: true}
				signatures := map[string]bool{oldSig: true}
				client.HTTP.Transport = signatureTransport(func(r *http.Request) (*http.Response, error) {
					defer r.Body.Close()
					var sent struct {
						Timestamp int64
						Signature string
					}
					if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
						return nil, err
					}
					if seen[sent.Timestamp] || signatures[sent.Signature] || sent.Timestamp < now || sent.Timestamp > time.Now().Unix() || sent.Timestamp > now+2 || sent.Signature == "" {
						t.Fatalf("reused or stale signature at %d", sent.Timestamp)
					}
					seen[sent.Timestamp] = true
					signatures[sent.Signature] = true
					status, body := 200, `{}`
					if len(seen) == 2 {
						status, body = 409, `{"error":"used","code":"replayed_signature"}`
					}
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				opts := publicRequestOptions{sign: true}
				var out json.RawMessage
				if err := opts.putAttributes(t.Context(), client, "/api/v1/public/apps/test_key/user", "test_key", nil, input, &out); err != nil {
					t.Fatal(err)
				}
				if len(seen) != 3 {
					t.Fatalf("got %d attempts, want 2", len(seen)-1)
				}
			})
		})
	}
}
