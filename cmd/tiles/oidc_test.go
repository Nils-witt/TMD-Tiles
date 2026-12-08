package main

import (
	"slices"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/auth"
)

func TestVerifierOptions(t *testing.T) {
	t.Parallel()

	const (
		issuer   = "https://idp.example.com/application/o/tiles/"
		spa      = "https://idp.example.com/application/o/universam/"
		clientID = "tiles"
		spaAud   = "spa"
	)

	tests := []struct {
		name         string
		audiences    []string
		issuers      []string
		wantAudience string
		wantTrusted  []string
		wantErr      bool
	}{
		{name: "no access tokens", wantAudience: clientID},
		{name: "one audience", audiences: []string{spaAud}, issuers: []string{spa}, wantAudience: spaAud, wantTrusted: []string{spa}},
		{name: "login issuer listed again", audiences: []string{spaAud}, issuers: []string{issuer, spa}, wantAudience: spaAud, wantTrusted: []string{spa}},
		{name: "several audiences", audiences: []string{"a", "b"}, wantErr: true},
		{name: "issuers without an audience", issuers: []string{spa}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts, err := verifierOptions(auth.ApplicationOIDCConfig{
				IssuerURL: issuer, ClientID: clientID, AccessTokenAudiences: tc.audiences, AccessTokenIssuers: tc.issuers,
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}

			if tc.wantErr {
				return
			}

			if opts.Issuer != issuer || opts.ClientID != clientID || opts.Audience != tc.wantAudience {
				t.Fatalf("options = %+v, want issuer %q, client %q, audience %q", opts, issuer, clientID, tc.wantAudience)
			}

			if !slices.Equal(opts.TrustedIssuers, tc.wantTrusted) {
				t.Fatalf("trusted issuers = %v, want %v", opts.TrustedIssuers, tc.wantTrusted)
			}
		})
	}
}
