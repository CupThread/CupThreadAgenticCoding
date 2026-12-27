package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/CupThread/CupThreadAgenticCoding/internal/api"
)

const clerkSessionHint = "discard the Clerk session and sign in again"

type publicRequestOptions struct {
	appKey, userToken string
	clerk, sign       bool
}

var featureReadPath = regexp.MustCompile("^/api/v1/feature-requests/[^/]+(/comments)?$")
var attributePath = regexp.MustCompile("^/api/v1/public/apps/([^/]+)/user$")

func (o publicRequestOptions) request(ctx context.Context, method, path, id string, body json.RawMessage, out *json.RawMessage) error {
	headers := map[string]string{"X-Request-Id": id}
	if o == (publicRequestOptions{}) {
		return A.client.DoWithHeaders(ctx, method, path, nil, headers, body, out)
	}
	u, err := url.ParseRequestURI(path)
	if err != nil {
		return err
	}
	client := A.unauthenticatedClient()
	client.UserToken = o.userToken
	if o.clerk {
		jwt := strings.TrimSpace(os.Getenv("CUPTHREAD_CLERK_SESSION"))
		if jwt == "" {
			return errors.New("--clerk-session requires $CUPTHREAD_CLERK_SESSION")
		}
		client.Token = func(context.Context) (string, error) { return jwt, nil }
	}
	if o.appKey != "" {
		if method != "GET" || !featureReadPath.MatchString(u.Path) {
			return errors.New("--app-key requires a public feature detail or comments GET")
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return err
		}
		q.Set("appKey", o.appKey)
		u.RawQuery = q.Encode()
		path = u.RequestURI()
	}
	if match := attributePath.FindStringSubmatch(u.Path); method == "PUT" && match != nil {
		return o.putAttributes(ctx, client, path, match[1], headers, body, out)
	}
	if o.sign {
		return errors.New("--sign-user-attrs requires PUT /api/v1/public/apps/{appKey}/user")
	}
	err = client.DoWithHeaders(ctx, method, path, nil, headers, body, out)
	var failure *api.APIError
	if o.clerk && api.PublicLivenessRoute(method, u.Path) && errors.As(err, &failure) && failure.Unauthorized() {
		return fmt.Errorf("%w — %s", err, clerkSessionHint)
	}
	return err
}

// Wait for a real epoch second distinct from the input and last attempt.
// Borrowing future seconds lets successive CLI runs exhaust both attempts
// in the same second. A future-dated input must not force a long wait.
func nextSignatureTime(ctx context.Context, previous int64, supplied json.RawMessage) (int64, error) {
	var original float64
	_ = json.Unmarshal(supplied, &original)
	for {
		now := time.Now()
		if now.Unix() != previous && float64(now.Unix()) != original {
			return now.Unix(), nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(now.Truncate(time.Second).Add(time.Second).Sub(now)):
		}
	}
}

// Keep raw requests byte-faithful unless signing was explicitly requested.
// Only one recovery is allowed, even when the second PUT fails differently.
func (o publicRequestOptions) putAttributes(ctx context.Context, c *api.Client, path, key string, headers map[string]string, body json.RawMessage, out *json.RawMessage) error {
	raw, err := api.DecodeSDKAttributeBody(body)
	if err != nil {
		return err
	}
	token, err := api.ResolveSDKUserToken(raw, c.UserToken)
	if err != nil {
		return err
	}
	if err := api.ValidateResolvedSDKToken(token); err != nil {
		return err
	}
	c.UserToken = token
	var secret string
	if o.sign {
		if err := api.ValidateSDKAttributeBody(raw); err != nil {
			return err
		}
		secret, err = resolveSigningSecret(ctx, "", "")
		if err != nil {
			return err
		}
	}
	originalTimestamp := raw["timestamp"]
	var stamp int64
	put := func() error {
		if o.sign {
			stamp, err = nextSignatureTime(ctx, stamp, originalTimestamp)
			if err != nil {
				return err
			}
			_, sig, err := api.SignSDKAttributePayload(secret, api.SDKAttributePayload{AppKey: key, UserToken: token, Raw: raw, Timestamp: stamp})
			if err != nil {
				return err
			}
			raw["timestamp"], _ = json.Marshal(stamp)
			raw["signature"], _ = json.Marshal(sig)
			body, err = json.Marshal(raw)
			if err != nil {
				return err
			}
			if int64(len(body)) > maxPublicBodyBytes {
				return errors.New("signed body exceeds 256 KB")
			}
		}
		return c.DoWithHeaders(ctx, "PUT", path, nil, headers, body, out)
	}
	err = put()
	var failure *api.APIError
	if c.NoRetry || !errors.As(err, &failure) || failure.Status != 409 {
		return err
	}
	switch failure.Code {
	case "replayed_signature":
		if !o.sign {
			return err
		}
	case "user_token_identity_mismatch":
		if !o.clerk {
			return err
		}
		if _, signed := raw["signature"]; signed && !o.sign {
			return fmt.Errorf("%w — use --sign-user-attrs for recovery", err)
		}
		if err := c.DoWithHeaders(ctx, "POST", "/api/v1/me/link", nil, headers, map[string]string{"appKey": key}, nil); err != nil {
			return err
		}
	default:
		return err
	}
	return put()
}
