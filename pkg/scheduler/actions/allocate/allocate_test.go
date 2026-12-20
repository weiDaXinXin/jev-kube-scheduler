// SPDX-License-Identifier: Apache-2.0
package allocate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	vc "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/framework"
	"volcano.sh/volcano/pkg/scheduler/uthelper"
	"volcano.sh/volcano/pkg/scheduler/util"
)

func synthetic(nodes, requests []int) *uthelper.TestCommonStruct {
	lab := &uthelper.TestCommonStruct{Queues: []*vc.Queue{util.BuildQueue("lab", 1, nil)}}
	for i, gpu := range nodes {
		r := api.BuildResourceList("32", "128Gi")
		r[v1.ResourcePods] = resource.MustParse("110")
		r["nvidia.com/gpu"] = resource.MustParse(fmt.Sprint(gpu))
		lab.Nodes = append(lab.Nodes, util.BuildNode(fmt.Sprintf("node-%d", i), r, nil))
	}
	for i, gpu := range requests {
		name := fmt.Sprintf("task-%02d", i)
		r := api.BuildResourceList("8", "32Gi")
		r["nvidia.com/gpu"] = resource.MustParse(fmt.Sprint(gpu))
		lab.PodGroups = append(lab.PodGroups, util.BuildPodGroup(name, "sim", "lab", 1, nil, vc.PodGroupPending))
		lab.Pods = append(lab.Pods, util.BuildPod("sim", name, "", v1.PodPending, r, name, nil, nil))
	}
	return lab
}

func TestAllocate(t *testing.T) {
	for i, tc := range []struct {
		name            string
		nodes, requests []int
		answer          string
		status          int
		want            map[string]string
	}{
		{"model overrides best fit", []int{2, 8}, []int{2}, "node-1", 200, map[string]string{"sim/task-00": "node-1"}},
		{"single node rejected", []int{2}, []int{2}, Reject, 200, nil},
		{"unknown choice", []int{2, 8}, []int{2}, "node-3", 200, nil},
		{"insufficient despite alternative", []int{1, 8}, []int{2}, "node-0", 200, nil},
		{"no HTTP fallback", []int{2}, []int{2}, "node-0", 503, nil},
		{"updated capacity", []int{2}, []int{2, 1}, "node-0", 200, map[string]string{"sim/task-00": "node-0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lab := synthetic(tc.nodes, tc.requests)
			lab.ExpectBindMap = tc.want
			lab.ExpectBindsNum = len(tc.want)
			states := make(chan State, len(tc.requests)+1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ State State }
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					http.Error(w, "bad request", 400)
					return
				}
				states <- req.State
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"answers":{"schedule":{"type":"choice","choice":%q}}}`, tc.answer)
			}))
			defer server.Close()
			lab.RegisterSession(nil, nil)
			defer lab.Close()
			lab.Run([]framework.Action{NewWithChooser(newClient(server.URL, "", "jev-latest"))})
			require.NoError(t, lab.CheckBind(i))
			require.Len(t, states, len(tc.requests))
			for j, gpu := range tc.requests {
				state := <-states
				require.Len(t, state.Nodes, len(tc.nodes))
				require.Equal(t, Resources{8, 32, float64(gpu)}, state.Request)
				if j > 0 {
					require.Equal(t, Resources{24, 96, 0}, state.Nodes["node-0"])
				}
			}
		})
	}
}

func TestChooseTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(50 * time.Millisecond) }))
	defer server.Close()
	c := newClient(server.URL, "", "jev-latest")
	c.http.Timeout = 10 * time.Millisecond
	_, err := c.Choose(State{})
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
