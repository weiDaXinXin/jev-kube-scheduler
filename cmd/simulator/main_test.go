// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"volcano.sh/volcano/pkg/scheduler/actions/allocate"
)

func TestSimulate(t *testing.T) {
	r, err := simulate(config{provider: "replay"})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"sim/pod-01": "node-a", "sim/pod-02": "node-b", "sim/pod-04": "node-c"}, r.Bindings)
	require.Len(t, r.Steps, 5)
	for i, outcome := range []string{"bound", "bound", "rejected", "bound", "declined"} {
		require.Equal(t, outcome, r.Steps[i].Outcome)
		require.Equal(t, "sim/"+podName(i), r.Steps[i].Pod)
	}
	require.Equal(t, r.Steps[2].Before.Nodes, r.Steps[3].Before.Nodes)
	require.Equal(t, r.Steps[4].Before.Nodes, r.Remaining)
	require.Equal(t, map[string]allocate.Resources{
		"node-a": {CPU: 4, Memory: 16, GPU: 0},
		"node-b": {CPU: 12, Memory: 48, GPU: 0},
		"node-c": {CPU: 28, Memory: 112, GPU: 4},
	}, r.Remaining)
}

func TestSimulateMissingDecisions(t *testing.T) {
	_, err := simulate(config{provider: "replay", choices: "node-a"})
	require.Error(t, err)
}

func TestChooserConfig(t *testing.T) {
	t.Setenv("TYPESAFE_API_KEY", "")
	for _, tc := range []struct {
		name string
		cfg  config
	}{
		{"missing key", config{provider: "jev"}},
		{"unknown", config{provider: "other"}},
		{"choices with model", config{provider: "kev", choices: defaults}},
		{"local port with cloud", config{provider: "jev", port: 19931}},
		{"model with replay", config{provider: "replay", model: "test"}},
		{"invalid port", config{provider: "kev", port: 65536}},
		{"workbench model override", config{provider: "openjev", model: "ignore"}},
	} {
		t.Run(tc.name, func(t *testing.T) { _, err := tc.cfg.chooser(); require.Error(t, err) })
	}
}

func TestSimulateLocalProviders(t *testing.T) {
	t.Setenv("TYPESAFE_API_KEY", "never-forward")
	for _, provider := range []string{"kev", "openjev"} {
		t.Run(provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Empty(t, r.Header.Get("Authorization"))
				assert.Equal(t, "/v1/systemone", r.URL.Path)
				var req struct {
					State json.RawMessage
					Model string
				}
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&req)) {
					http.Error(w, "bad request", 400)
					return
				}
				if provider == "openjev" {
					assert.Empty(t, req.Model)
					var text string
					assert.NoError(t, json.Unmarshal(req.State, &text))
					req.State = []byte(text)
				} else {
					assert.Equal(t, "Kev-9B-Q4_K_M", req.Model)
				}
				var state allocate.State
				assert.NoError(t, json.Unmarshal(req.State, &state))
				assert.Len(t, state.Nodes, 3)
				assert.NotContains(t, string(req.State), "sim/pod")
				fmt.Fprint(w, `{"answers":{"schedule":{"type":"choice","choice":"unschedulable"}}}`)
			}))
			defer server.Close()
			result, err := simulate(config{provider: provider, port: server.Listener.Addr().(*net.TCPAddr).Port})
			require.NoError(t, err)
			require.Equal(t, provider, result.Source)
			require.Empty(t, result.Bindings)
			require.Len(t, result.Steps, len(requests))
			for _, step := range result.Steps {
				require.Equal(t, "declined", step.Outcome)
			}
		})
	}
}

func TestProviderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	_, err := simulate(config{provider: "kev", port: server.Listener.Addr().(*net.TCPAddr).Port})
	require.ErrorContains(t, err, "HTTP 307")
}
