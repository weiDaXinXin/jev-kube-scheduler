/*
Copyright 2019 The Kubernetes Authors.
Copyright 2019-2025 The Volcano Authors.

Modifications made by Volcano authors:
- Enhanced test coverage for supporting more plugin options

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package scheduler

import (
	"github.com/stretchr/testify/require"
	"testing"
	_ "volcano.sh/volcano/pkg/scheduler/actions"
)

func TestLoadSchedulerConf(t *testing.T) {
	actions, tiers, _, _, err := UnmarshalSchedulerConf(DefaultSchedulerConf)
	require.NoError(t, err)
	require.Len(t, actions, 1)
	require.Equal(t, "allocate", actions[0].Name())
	require.Empty(t, tiers)
	for _, bad := range []string{"actions: backfill", "actions: allocate\ntiers: [{plugins: [{name: gang}]}]"} {
		_, _, _, _, err = UnmarshalSchedulerConf(bad)
		require.Error(t, err)
	}
}
