/*
Copyright 2026 The bpfman Authors.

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

package v1alpha1_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/bpfman/bpfman-operator/apis/v1alpha1"
)

// TestByteCodePathValidation runs the generated CRDs in a real API server.
// A namespaced BpfApplication must not load bytecode from a path on the
// node; a ClusterBpfApplication may.
func TestByteCodePathValidation(t *testing.T) {
	env := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := env.Start()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, env.Stop()) })

	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, v1alpha1.Install(scheme))
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "tenant"}}))

	image := v1alpha1.ByteCodeSelector{Image: &v1alpha1.ByteCodeImage{Url: "quay.io/bpfman-bytecode/app-test:latest"}}
	path := v1alpha1.ByteCodeSelector{Path: ptr.To("/opt/bytecode/app.o")}

	namespaced := func(name string, b v1alpha1.ByteCodeSelector) *v1alpha1.BpfApplication {
		return &v1alpha1.BpfApplication{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tenant"},
			Spec: v1alpha1.BpfApplicationSpec{
				BpfAppCommon: v1alpha1.BpfAppCommon{ByteCode: b},
				Programs: []v1alpha1.BpfApplicationProgram{{
					Name: "tc_pass", Type: v1alpha1.ProgTypeTC, TC: &v1alpha1.TcProgramInfo{},
				}},
			},
		}
	}
	cluster := func(name string, b v1alpha1.ByteCodeSelector) *v1alpha1.ClusterBpfApplication {
		return &v1alpha1.ClusterBpfApplication{
			ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: v1alpha1.ClBpfApplicationSpec{
				BpfAppCommon: v1alpha1.BpfAppCommon{ByteCode: b},
				Programs: []v1alpha1.ClBpfApplicationProgram{{
					Name: "tc_pass", Type: v1alpha1.ProgTypeTC, TC: &v1alpha1.ClTcProgramInfo{},
				}},
			},
		}
	}

	t.Run("namespaced image is accepted", func(t *testing.T) {
		require.NoError(t, c.Create(ctx, namespaced("ns-image", image)))
	})

	t.Run("namespaced path is rejected on create", func(t *testing.T) {
		err := c.Create(ctx, namespaced("ns-path", path))
		require.True(t, apierrors.IsInvalid(err), "want Invalid, got %v", err)
	})

	t.Run("namespaced path is rejected on update", func(t *testing.T) {
		app := &v1alpha1.BpfApplication{}
		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "tenant", Name: "ns-image"}, app))
		app.Spec.ByteCode = path
		err := c.Update(ctx, app)
		require.True(t, apierrors.IsInvalid(err), "want Invalid, got %v", err)
	})

	t.Run("cluster path is accepted", func(t *testing.T) {
		require.NoError(t, c.Create(ctx, cluster("cl-path", path)))
	})
}

// TestByteCodePathExistingApplication covers a BpfApplication that already
// used a node path before the path rule was added. Changes that leave the
// spec alone, such as the operator adding and removing its finalizer, must
// still be accepted so the application can be deleted; spec changes are
// rejected.
func TestByteCodePathExistingApplication(t *testing.T) {
	env := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := env.Start()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, env.Stop()) })

	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, apiextensionsv1.AddToScheme(scheme))
	require.NoError(t, v1alpha1.Install(scheme))
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "tenant"}}))

	newApp := func(name string) *v1alpha1.BpfApplication {
		return &v1alpha1.BpfApplication{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tenant"},
			Spec: v1alpha1.BpfApplicationSpec{
				BpfAppCommon: v1alpha1.BpfAppCommon{
					ByteCode: v1alpha1.ByteCodeSelector{Path: ptr.To("/opt/bytecode/app.o")},
				},
				Programs: []v1alpha1.BpfApplicationProgram{{
					Name: "tc_pass", Type: v1alpha1.ProgTypeTC, TC: &v1alpha1.TcProgramInfo{},
				}},
			},
		}
	}

	// setPathRule installs the CRD with or without the spec rules, then
	// waits until the API server enforces that version.
	crd := &apiextensionsv1.CustomResourceDefinition{}
	require.NoError(t, c.Get(ctx, client.ObjectKey{Name: "bpfapplications.bpfman.io"}, crd))
	rules := crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"].XValidations
	require.NotEmpty(t, rules)
	setPathRule := func(enabled bool) {
		require.NoError(t, c.Get(ctx, client.ObjectKey{Name: crd.Name}, crd))
		spec := crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"]
		spec.XValidations = nil
		if enabled {
			spec.XValidations = rules
		}
		crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"] = spec
		require.NoError(t, c.Update(ctx, crd))
		require.Eventually(t, func() bool {
			probe := newApp("probe")
			err := c.Create(ctx, probe, client.DryRunAll)
			return apierrors.IsInvalid(err) == enabled
		}, 30*time.Second, 200*time.Millisecond)
	}

	setPathRule(false)
	app := newApp("legacy")
	app.Finalizers = []string{"bpfman.io/operator"}
	require.NoError(t, c.Create(ctx, app))
	setPathRule(true)

	key := client.ObjectKeyFromObject(app)

	t.Run("label change is accepted", func(t *testing.T) {
		require.NoError(t, c.Get(ctx, key, app))
		app.Labels = map[string]string{"touched": "true"}
		require.NoError(t, c.Update(ctx, app))
	})

	t.Run("spec change is rejected", func(t *testing.T) {
		require.NoError(t, c.Get(ctx, key, app))
		app.Spec.NodeSelector = metav1.LabelSelector{MatchLabels: map[string]string{"a": "b"}}
		err := c.Update(ctx, app)
		require.True(t, apierrors.IsInvalid(err), "want Invalid, got %v", err)
	})

	t.Run("status update is accepted", func(t *testing.T) {
		require.NoError(t, c.Get(ctx, key, app))
		app.Status.Conditions = []metav1.Condition{{
			Type: "Success", Status: metav1.ConditionTrue, Reason: "Loaded",
			LastTransitionTime: metav1.Now(),
		}}
		require.NoError(t, c.Status().Update(ctx, app))
	})

	t.Run("delete completes when the finalizer is removed", func(t *testing.T) {
		require.NoError(t, c.Get(ctx, key, app))
		require.NoError(t, c.Delete(ctx, app))
		require.NoError(t, c.Get(ctx, key, app))
		require.NotNil(t, app.DeletionTimestamp)
		app.Finalizers = nil
		require.NoError(t, c.Update(ctx, app))
		err := c.Get(ctx, key, app)
		require.True(t, apierrors.IsNotFound(err), "want NotFound, got %v", err)
	})
}
