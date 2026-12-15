package provider

import (
	"reflect"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/netbirdio/netbird/shared/management/http/api"
)

func Test_reverseProxyTokenAPIToTerraform(t *testing.T) {
	created := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	expires := created.Add(90 * 24 * time.Hour)
	used := created.Add(time.Hour)

	cases := []struct {
		name     string
		token    *api.ProxyToken
		in       ReverseProxyTokenModel
		expected ReverseProxyTokenModel
	}{
		{
			name:  "never expires",
			token: &api.ProxyToken{Id: "t1", Name: "proxy", CreatedAt: created},
			in:    ReverseProxyTokenModel{Token: types.StringValue("secret")},
			expected: ReverseProxyTokenModel{
				Id:        types.StringValue("t1"),
				Name:      types.StringValue("proxy"),
				ExpiresIn: types.Int64Null(),
				ExpiresAt: types.StringNull(),
				CreatedAt: types.StringValue(created.Format(time.RFC3339)),
				LastUsed:  types.StringNull(),
				// The listed object has no token, so the one from create stays.
				Token: types.StringValue("secret"),
			},
		},
		{
			// The import case: nothing but the two timestamps to work from.
			name:  "recovers the lifetime when state has none",
			token: &api.ProxyToken{Id: "t2", Name: "proxy", CreatedAt: created, ExpiresAt: &expires, LastUsed: &used},
			expected: ReverseProxyTokenModel{
				Id:        types.StringValue("t2"),
				Name:      types.StringValue("proxy"),
				ExpiresIn: types.Int64Value(90 * 24 * 3600),
				ExpiresAt: types.StringValue(expires.Format(time.RFC3339)),
				CreatedAt: types.StringValue(created.Format(time.RFC3339)),
				LastUsed:  types.StringValue(used.Format(time.RFC3339)),
			},
		},
		{
			// Storage can round the two timestamps differently by a fraction of
			// a second; the lifetime is still the whole number of seconds asked for.
			name: "rounds sub-second differences",
			token: &api.ProxyToken{Id: "t3", Name: "proxy", CreatedAt: created.Add(400 * time.Millisecond),
				ExpiresAt: &expires},
			expected: ReverseProxyTokenModel{
				Id:        types.StringValue("t3"),
				Name:      types.StringValue("proxy"),
				ExpiresIn: types.Int64Value(90 * 24 * 3600),
				ExpiresAt: types.StringValue(expires.Format(time.RFC3339)),
				CreatedAt: types.StringValue(created.Add(400 * time.Millisecond).Format(time.RFC3339)),
				LastUsed:  types.StringNull(),
			},
		},
		{
			// A configured lifetime is what the token was created with, so it is
			// kept rather than recomputed from the timestamps.
			name:  "keeps a configured lifetime",
			token: &api.ProxyToken{Id: "t4", Name: "proxy", CreatedAt: created, ExpiresAt: &expires},
			in:    ReverseProxyTokenModel{ExpiresIn: types.Int64Value(3600)},
			expected: ReverseProxyTokenModel{
				Id:        types.StringValue("t4"),
				Name:      types.StringValue("proxy"),
				ExpiresIn: types.Int64Value(3600),
				ExpiresAt: types.StringValue(expires.Format(time.RFC3339)),
				CreatedAt: types.StringValue(created.Format(time.RFC3339)),
				LastUsed:  types.StringNull(),
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := c.in
			reverseProxyTokenAPIToTerraform(c.token, &out)
			if !reflect.DeepEqual(out, c.expected) {
				t.Fatalf("Expected:\n%#v\nFound:\n%#v", c.expected, out)
			}
		})
	}
}

func Test_findReverseProxyToken(t *testing.T) {
	tokens := []api.ProxyToken{
		{Id: "active", Name: "a"},
		{Id: "revoked", Name: "r", Revoked: true},
	}
	if got := findReverseProxyToken(tokens, "active"); got == nil || got.Id != "active" {
		t.Errorf("active: expected the token, found %v", got)
	}
	if got := findReverseProxyToken(tokens, "revoked"); got != nil {
		t.Errorf("revoked: expected nil, a revoked token cannot register a proxy; found %v", got)
	}
	if got := findReverseProxyToken(tokens, "missing"); got != nil {
		t.Errorf("missing: expected nil, found %v", got)
	}
	if got := findReverseProxyToken(nil, "active"); got != nil {
		t.Errorf("empty list: expected nil, found %v", got)
	}
}
