// SPDX-License-Identifier: Apache-2.0
package allocate

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHostedJev(t *testing.T) {
	c, err := HostedJev("", "test-only")
	require.NoError(t, err)
	c.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "https://api.typesafe.ai/v1/systemone", r.URL.String())
		require.Equal(t, "Bearer test-only", r.Header.Get("Authorization"))
		var body struct {
			Model     string
			State     State
			Questions map[string]struct {
				Type, Instructions string
				Criteria           map[string]string
			}
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "jev-latest", body.Model)
		require.Equal(t, float64(2), body.State.Nodes["node-a"].GPU)
		q := body.Questions["schedule"]
		require.Equal(t, "choice", q.Type)
		require.Equal(t, instructions, q.Instructions)
		require.Contains(t, q.Criteria, Reject)
		require.Contains(t, q.Criteria, "node-a")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"answers":{"schedule":{"type":"choice","choice":"node-a"}}}`))}, nil
	})
	choice, err := c.Choose(State{Nodes: map[string]Resources{"node-a": {GPU: 2}}})
	require.NoError(t, err)
	require.Equal(t, "node-a", choice)
}

func TestLocalProviderRejectsCloud(t *testing.T) {
	_, err := LocalProvider(Jev, "", DefaultPort)
	require.Error(t, err)
}
