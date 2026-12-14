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

package internal

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	bpfmaniov1alpha1 "github.com/bpfman/bpfman-operator/apis/v1alpha1"
)

// dockerConfigJSONSecret builds a kubernetes.io/dockerconfigjson pull Secret
// whose auths map carries a single registry entry.
func dockerConfigJSONSecret(name, namespace, registry, user, pass string) *v1.Secret {
	auth := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
	cfg := map[string]any{
		"auths": map[string]any{
			registry: map[string]any{"auth": auth},
		},
	}
	raw, _ := json.Marshal(cfg)
	return &v1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Type:       v1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{v1.DockerConfigJsonKey: raw},
	}
}

// A namespaced BpfApplication that names a pull Secret in another namespace
// is rejected, and the error names both namespaces.
func TestGetNamespacedBytecodeRejectsPullSecretInAnotherNamespace(t *testing.T) {
	const registry = "reg.example.com"

	// The same-named Secret exists in both namespaces, so a lookup in either
	// would succeed.
	cl := fake.NewClientBuilder().
		WithObjects(
			dockerConfigJSONSecret("pull", "tenant-a", registry, "tenant-user", "p1"),
			dockerConfigJSONSecret("pull", "victim-ns", registry, "victim-user", "p2"),
		).
		Build()

	bc := &bpfmaniov1alpha1.ByteCodeSelector{
		Image: &bpfmaniov1alpha1.ByteCodeImage{
			Url: registry + "/x/y:latest",
			ImagePullSecret: &bpfmaniov1alpha1.ImagePullSecretSelector{
				Name:      "pull",
				Namespace: "victim-ns",
			},
		},
	}

	loc, err := GetNamespacedBytecode(cl, bc, "tenant-a")
	require.Nil(t, loc)
	require.ErrorContains(t, err, "victim-ns")
	require.ErrorContains(t, err, "tenant-a")
}

func TestGetNamespacedBytecodeUsesPullSecretInOwnNamespace(t *testing.T) {
	const registry = "reg.example.com"

	cl := fake.NewClientBuilder().
		WithObjects(
			dockerConfigJSONSecret("pull", "tenant-a", registry, "tenant-user", "p1"),
		).
		Build()

	bc := &bpfmaniov1alpha1.ByteCodeSelector{
		Image: &bpfmaniov1alpha1.ByteCodeImage{
			Url: registry + "/x/y:latest",
			ImagePullSecret: &bpfmaniov1alpha1.ImagePullSecretSelector{
				Name:      "pull",
				Namespace: "tenant-a",
			},
		},
	}

	loc, err := GetNamespacedBytecode(cl, bc, "tenant-a")
	require.NoError(t, err)
	require.Equal(t, "tenant-user", loc.GetImage().GetUsername())
}

// A ClusterBpfApplication may name a pull Secret in any namespace.
func TestGetBytecodeHonoursPullSecretNamespace(t *testing.T) {
	const registry = "reg.example.com"

	cl := fake.NewClientBuilder().
		WithObjects(
			dockerConfigJSONSecret("pull", "openshift-config", registry, "admin-user", "p"),
		).
		Build()

	bc := &bpfmaniov1alpha1.ByteCodeSelector{
		Image: &bpfmaniov1alpha1.ByteCodeImage{
			Url: registry + "/x/y:latest",
			ImagePullSecret: &bpfmaniov1alpha1.ImagePullSecretSelector{
				Name:      "pull",
				Namespace: "openshift-config",
			},
		},
	}

	loc, err := GetBytecode(cl, bc)
	require.NoError(t, err)
	require.Equal(t, "admin-user", loc.GetImage().GetUsername())
}
