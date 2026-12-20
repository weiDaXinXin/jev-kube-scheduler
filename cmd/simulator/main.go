// SPDX-License-Identifier: Apache-2.0
// Command simulator runs one Volcano session against a fake cache and binder.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	vc "volcano.sh/apis/pkg/apis/scheduling/v1beta1"
	"volcano.sh/volcano/pkg/scheduler/actions/allocate"
	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/framework"
	"volcano.sh/volcano/pkg/scheduler/uthelper"
	"volcano.sh/volcano/pkg/scheduler/util"
)

const defaults = "node-a,node-b,node-a,node-c,unschedulable"

var requests = []int{2, 4, 1, 4, 9}

type step struct {
	ElapsedMS int64          `json:"elapsedMs"`
	Outcome   string         `json:"outcome"`
	Pod       string         `json:"pod"`
	Before    allocate.State `json:"before"`
	Choice    string         `json:"choice"`
}
type report struct {
	Source    string                        `json:"source"`
	Steps     []step                        `json:"steps"`
	Bindings  map[string]string             `json:"fakeBindings"`
	Remaining map[string]allocate.Resources `json:"remaining"`
}

func podName(i int) string { return fmt.Sprintf("pod-%02d", i+1) }

func simulate(cfg config) (report, error) {
	result := report{Source: cfg.provider}
	chooser, err := cfg.chooser()
	if err != nil {
		return result, err
	}
	trace := &recorder{chooser: chooser, result: &result}
	lab := uthelper.TestCommonStruct{Name: "offline", Queues: []*vc.Queue{util.BuildQueue("lab", 1, nil)}}
	for i, gpus := range []int{2, 4, 8} {
		r := api.BuildResourceList(fmt.Sprint(4*gpus), fmt.Sprintf("%dGi", 16*gpus))
		r[v1.ResourcePods] = resource.MustParse("110")
		r["nvidia.com/gpu"] = resource.MustParse(fmt.Sprint(gpus))
		lab.Nodes = append(lab.Nodes, util.BuildNode(fmt.Sprintf("node-%c", 'a'+i), r, nil))
	}
	for i, gpus := range requests {
		name := podName(i)
		r := api.BuildResourceList("4", "16Gi")
		r["nvidia.com/gpu"] = resource.MustParse(fmt.Sprint(gpus))
		lab.PodGroups = append(lab.PodGroups, util.BuildPodGroup(name, "sim", "lab", 1, nil, vc.PodGroupPending))
		lab.Pods = append(lab.Pods, util.BuildPod("sim", name, "", v1.PodPending, r, name, nil, nil))
	}
	session := lab.RegisterSession(nil, nil)
	defer lab.Close()
	lab.Run([]framework.Action{allocate.NewWithChooser(trace)})
	if trace.err != nil {
		return result, trace.err
	}
	if len(result.Steps) != len(requests) {
		return result, fmt.Errorf("incomplete decision sequence")
	}
	// Compare the session's committed placements with the actual asynchronous fake binder.
	lab.ExpectBindMap = map[string]string{}
	for _, job := range session.Jobs {
		for _, task := range job.TaskStatusIndex[api.Binding] {
			lab.ExpectBindMap[task.Namespace+"/"+task.Name] = task.NodeName
		}
	}
	lab.ExpectBindsNum = len(lab.ExpectBindMap)
	if err := lab.CheckBind(0); err != nil {
		return result, err
	}
	result.Bindings = lab.ExpectBindMap
	for i, step := range result.Steps {
		switch {
		case step.Choice == allocate.Reject:
			result.Steps[i].Outcome = "declined"
		case result.Bindings[step.Pod] != "":
			result.Steps[i].Outcome = "bound"
		default:
			result.Steps[i].Outcome = "rejected"
		}
	}
	result.Remaining = map[string]allocate.Resources{}
	for name, n := range session.Nodes {
		result.Remaining[name] = allocate.Snapshot(n.Idle)
	}
	return result, nil
}

func main() {
	var cfg config
	flag.StringVar(&cfg.provider, "provider", "replay", "replay, kev, openjev, or jev (paid TypeSafe API)")
	flag.IntVar(&cfg.port, "local-port", 0, "Loopback port for kev or openjev (default 19931)")
	flag.StringVar(&cfg.model, "model", "", "Kev model alias or hosted Jev version")
	flag.StringVar(&cfg.choices, "choices", "", "Replay only: one node name or unschedulable per Pod")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(2)
	}
	result, err := simulate(cfg)
	if err == nil {
		out := json.NewEncoder(os.Stdout)
		out.SetIndent("", "  ")
		err = out.Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
