/*
Copyright 2025 The bpfman Authors.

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

package crictl

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Two pods on a node may share a name when they are in different
// namespaces. The lookup returns the containers of the pod in the
// requested namespace, whatever order the runtime lists them in.
func TestProcessContainerInfoFromPodMatchesNamespace(t *testing.T) {
	victim := PodInfo{ID: "sandbox-victim", State: "SANDBOX_READY", Metadata: PodMetadata{Name: "samename", Namespace: "victim-ns", UID: "uid-victim"}}
	tenant := PodInfo{ID: "sandbox-tenant", State: "SANDBOX_READY", Metadata: PodMetadata{Name: "samename", Namespace: "tenant-a", UID: "uid-tenant"}}

	containers := []ContainerInfo{
		{ID: "ctr-victim", PodID: "sandbox-victim", State: "CONTAINER_RUNNING", Metadata: ContainerMetadata{Name: "c"}},
		{ID: "ctr-tenant", PodID: "sandbox-tenant", State: "CONTAINER_RUNNING", Metadata: ContainerMetadata{Name: "c"}},
	}
	inspect := map[string]map[string]interface{}{
		"ctr-victim": {"pid": int64(111)},
		"ctr-tenant": {"pid": int64(222)},
	}

	for name, pods := range map[string][]PodInfo{
		"victim listed first": {victim, tenant},
		"tenant listed first": {tenant, victim},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := processContainerInfoFromPod("tenant-a", "samename", nil, pods, containers, inspect)
			require.NoError(t, err)
			require.Len(t, got, 1)
			require.Equal(t, "tenant-a", got[0].Namespace)
			require.Equal(t, int32(222), got[0].PID)
		})
	}

	// A pod outside the namespace never matches, whatever else it
	// shares with the requested pod.
	t.Run("pod only in another namespace", func(t *testing.T) {
		got, err := processContainerInfoFromPod("tenant-a", "samename", nil, []PodInfo{victim}, containers, inspect)
		require.NoError(t, err)
		require.Empty(t, got)
	})
}

// A sandbox that is not ready belongs to an earlier attempt at the
// pod, or to a pod that has finished. It yields no containers and is
// not an error, so one such pod does not stop the others resolving.
func TestProcessContainerInfoFromPodSkipsSandboxNotReady(t *testing.T) {
	old := PodInfo{ID: "sandbox-old", State: "SANDBOX_NOTREADY", Metadata: PodMetadata{Name: "p", Namespace: "ns", UID: "uid-p"}}
	current := PodInfo{ID: "sandbox-current", State: "SANDBOX_READY", Metadata: PodMetadata{Name: "p", Namespace: "ns", UID: "uid-p"}}

	containers := []ContainerInfo{
		{ID: "ctr-old", PodID: "sandbox-old", State: "CONTAINER_RUNNING", Metadata: ContainerMetadata{Name: "c"}},
		{ID: "ctr-current", PodID: "sandbox-current", State: "CONTAINER_RUNNING", Metadata: ContainerMetadata{Name: "c"}},
	}
	inspect := map[string]map[string]interface{}{
		"ctr-old":     {"pid": int64(111)},
		"ctr-current": {"pid": int64(222)},
	}

	got, err := processContainerInfoFromPod("ns", "p", nil, []PodInfo{old, current}, containers, inspect)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, int32(222), got[0].PID)

	got, err = processContainerInfoFromPod("ns", "p", nil, []PodInfo{old}, containers, inspect)
	require.NoError(t, err)
	require.Empty(t, got)
}

// The runtime keeps reporting the PID of a container after it has
// exited, by which time the PID may belong to another process.
func TestProcessContainerInfoFromPodSkipsContainersNotRunning(t *testing.T) {
	pod := PodInfo{ID: "sandbox", State: "SANDBOX_READY", Metadata: PodMetadata{Name: "p", Namespace: "ns", UID: "uid-p"}}

	containers := []ContainerInfo{
		{ID: "ctr-init", PodID: "sandbox", State: "CONTAINER_EXITED", Metadata: ContainerMetadata{Name: "init"}},
		{ID: "ctr-main", PodID: "sandbox", State: "CONTAINER_RUNNING", Metadata: ContainerMetadata{Name: "main"}},
	}
	inspect := map[string]map[string]interface{}{
		"ctr-init": {"pid": int64(111)},
		"ctr-main": {"pid": int64(222)},
	}

	got, err := processContainerInfoFromPod("ns", "p", nil, []PodInfo{pod}, containers, inspect)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "main", got[0].ContainerName)
	require.Equal(t, int32(222), got[0].PID)
}
