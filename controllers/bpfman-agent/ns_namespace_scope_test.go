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

package bpfmanagent

import (
	"testing"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	bpfmaniov1alpha1 "github.com/bpfman/bpfman-operator/apis/v1alpha1"
)

// nsReconcilerNamespace returns the namespace a namespaced program reconciler
// will use to scope its container/pod lookups.
func nsReconcilerNamespace(t *testing.T, rec ProgramReconciler) string {
	t.Helper()
	switch x := rec.(type) {
	case *NsUprobeProgramReconciler:
		return x.namespace
	case *NsTcProgramReconciler:
		return x.namespace
	case *NsTcxProgramReconciler:
		return x.namespace
	case *NsXdpProgramReconciler:
		return x.namespace
	default:
		t.Fatalf("unexpected reconciler type %T", rec)
		return ""
	}
}

// TestNsProgramReconcilerScopedToAppNamespace pins the namespaced/cluster-scoped
// trust boundary documented at shared_types.go:104-106: a namespaced
// BpfApplication must only ever resolve pods in its own namespace. The agent
// enforces that by passing the owning CR's namespace into GetContainers, so the
// reconciler the agent builds for each program must carry that namespace.
func TestNsProgramReconcilerScopedToAppNamespace(t *testing.T) {
	const appNamespace = "tenant-a"

	app := &bpfmaniov1alpha1.BpfApplication{
		ObjectMeta: metav1.ObjectMeta{Name: "pwn", Namespace: appNamespace},
	}
	r := &NsBpfApplicationReconciler{currentApp: app}

	for _, progType := range []bpfmaniov1alpha1.EBPFProgType{
		bpfmaniov1alpha1.ProgTypeUprobe,
		bpfmaniov1alpha1.ProgTypeUretprobe,
		bpfmaniov1alpha1.ProgTypeTC,
		bpfmaniov1alpha1.ProgTypeTCX,
		bpfmaniov1alpha1.ProgTypeXDP,
	} {
		t.Run(string(progType), func(t *testing.T) {
			prog := bpfmaniov1alpha1.BpfApplicationProgram{Type: progType}
			rec, err := r.getProgramReconciler(&prog, &bpfmaniov1alpha1.BpfApplicationProgramState{})
			require.NoError(t, err)
			require.Equal(t, appNamespace, nsReconcilerNamespace(t, rec),
				"namespaced %s reconciler must be scoped to the application namespace", progType)
		})
	}
}
