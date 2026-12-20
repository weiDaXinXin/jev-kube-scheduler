// SPDX-License-Identifier: Apache-2.0
// Modified Volcano allocate action for Jev-only node selection.
package allocate

import (
	"fmt"
	"sort"

	"k8s.io/klog/v2"
	"volcano.sh/apis/pkg/apis/scheduling"
	"volcano.sh/volcano/pkg/scheduler/api"
	"volcano.sh/volcano/pkg/scheduler/framework"
)

// Chooser receives a fresh snapshot for each Pod and returns a node or Reject.
type Chooser interface{ Choose(State) (string, error) }

type Action struct{ chooser Chooser }

func New() *Action                           { return NewWithChooser(LocalClient()) }
func NewWithChooser(chooser Chooser) *Action { return &Action{chooser: chooser} }
func (*Action) Name() string                 { return "allocate" }
func (*Action) Initialize()                  {}
func (*Action) UnInitialize()                {}

// One model decision per pending task. No predicate, scoring or fallback branch.
func (a *Action) Execute(s *framework.Session) {
	var pending []*api.TaskInfo
	for _, j := range s.Jobs {
		if j.PodGroup == nil || j.PodGroup.Spec.MinMember > 1 {
			continue
		}
		if j.IsPending() {
			j.PodGroup.Status.Phase = scheduling.PodGroupInqueue
		}
		for _, t := range j.TaskStatusIndex[api.Pending] {
			if len(t.Pod.Spec.SchedulingGates) == 0 && t.Pod.DeletionTimestamp == nil {
				pending = append(pending, t)
			}
		}
	}
	sort.Slice(pending, func(i, j int) bool {
		x, y := pending[i].Pod, pending[j].Pod
		if !x.CreationTimestamp.Equal(&y.CreationTimestamp) {
			return x.CreationTimestamp.Before(&y.CreationTimestamp)
		}
		return x.Namespace+"/"+x.Name < y.Namespace+"/"+y.Name
	})
	if len(s.Nodes) == 0 {
		return
	}
	for _, task := range pending {
		state := State{Pod: task.Namespace + "/" + task.Name, Request: Snapshot(task.InitResreq), Nodes: map[string]Resources{}}
		for name, n := range s.Nodes {
			state.Nodes[name] = Snapshot(n.Idle)
		}
		choice, err := a.chooser.Choose(state)
		if err != nil {
			klog.ErrorS(err, "Chooser unavailable; stopping this scheduling cycle")
			return
		}
		if choice == Reject {
			klog.InfoS("Chooser declined placement", "pod", task.Name)
			continue
		}
		node := s.Nodes[choice]
		if err := validate(task, node); err != nil {
			klog.Warningf("Node choice %q rejected for %s: %v", choice, task.Name, err)
			continue
		}
		stmt := framework.NewStatement(s)
		if err := stmt.Allocate(task, node); err != nil {
			klog.ErrorS(err, "Allocation failed", "pod", task.Name)
			continue
		}
		stmt.Commit()
		klog.InfoS("Chooser selected node", "pod", task.Name, "node", choice)
	}
}

// Post-decision invariants only. Never substitute a different node.
func validate(t *api.TaskInfo, n *api.NodeInfo) error {
	if n == nil || n.Node == nil || !n.Ready() || n.Node.Spec.Unschedulable {
		return fmt.Errorf("node unavailable")
	}
	if !t.InitResreq.LessEqual(n.Idle, api.Zero) || (n.Allocatable.MaxTaskNum > 0 && len(n.Tasks) >= n.Allocatable.MaxTaskNum) {
		return fmt.Errorf("insufficient capacity: request %v idle %v", t.InitResreq, n.Idle)
	}
	for k, v := range t.Pod.Spec.NodeSelector {
		if value, ok := n.Node.Labels[k]; !ok || value != v {
			return fmt.Errorf("node selector mismatch")
		}
	}
	return nil
}
