// SPDX-License-Identifier: Apache-2.0
package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"volcano.sh/volcano/pkg/scheduler/actions/allocate"
)

func TestSimulate(t *testing.T) {
	r, err := simulate(strings.Split(defaults, ","))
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
	_, err := simulate([]string{"node-a"})
	require.Error(t, err)
}
