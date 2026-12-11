// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package proxy

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/GoogleCloudPlatform/alloydb-auth-proxy/internal/log"
)

// serviceAccountJSON returns a service account key file with a freshly
// generated private key. Nothing in it is valid against a real project.
func serviceAccountJSON(t *testing.T) []byte {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     "test-project",
		"private_key_id": "test-key-id",
		"private_key":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email":   "source@test-project.iam.gserviceaccount.com",
		"client_id":      "1234567890",
		"token_uri":      "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// externalAccountJSON returns a workload identity federation configuration,
// which may not be used as the source credential for impersonation.
func externalAccountJSON(t *testing.T) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"type":               "external_account",
		"audience":           "//iam.googleapis.com/projects/1/locations/global/workloadIdentityPools/p/providers/p",
		"subject_token_type": "urn:ietf:params:oauth:token-type:jwt",
		"token_url":          "https://sts.googleapis.com/v1/token",
		"credential_source":  map[string]string{"file": "/does/not/exist"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCredentialsOptImpersonationSourceCredentialType(t *testing.T) {
	logger := log.NewStdLogger(io.Discard, io.Discard)
	const chain = "target@test-project.iam.gserviceaccount.com"

	writeFile := func(t *testing.T, b []byte) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "key.json")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	tcs := []struct {
		desc    string
		conf    func(t *testing.T) Config
		wantErr bool
	}{
		{
			desc: "service account JSON",
			conf: func(t *testing.T) Config {
				return Config{ImpersonationChain: chain, CredentialsJSON: string(serviceAccountJSON(t))}
			},
		},
		{
			desc: "service account file",
			conf: func(t *testing.T) Config {
				return Config{ImpersonationChain: chain, CredentialsFile: writeFile(t, serviceAccountJSON(t))}
			},
		},
		{
			desc: "external account JSON",
			conf: func(t *testing.T) Config {
				return Config{ImpersonationChain: chain, CredentialsJSON: string(externalAccountJSON(t))}
			},
			wantErr: true,
		},
		{
			desc: "external account file",
			conf: func(t *testing.T) Config {
				return Config{ImpersonationChain: chain, CredentialsFile: writeFile(t, externalAccountJSON(t))}
			},
			wantErr: true,
		},
	}
	for _, tc := range tcs {
		t.Run(tc.desc, func(t *testing.T) {
			_, err := credentialsOpt(tc.conf(t), logger)
			if tc.wantErr && err == nil {
				t.Fatal("credentialsOpt() succeeded, want an error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("credentialsOpt() = %v, want no error", err)
			}
		})
	}
}
