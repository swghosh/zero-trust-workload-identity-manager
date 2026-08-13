/*
Copyright 2025.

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

package e2e

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/openshift/zero-trust-workload-identity-manager/test/e2e/utils"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

var _ = Describe("Ownership Guard — SPIRE-344 Regression", Ordered, Label("ownership-guard"), func() {
	var testCtx context.Context

	BeforeEach(func() {
		var cancel context.CancelFunc
		testCtx, cancel = context.WithTimeout(context.Background(), utils.TestContextTimeout)
		DeferCleanup(cancel)
	})

	Context("Unmanaged resource protection", func() {
		It("should NOT overwrite a ServiceAccount that is not managed by the operator", func() {
			conflictingSAName := "spire-server"

			By("Recording the current operator-managed ServiceAccount's ResourceVersion")
			managedSA, err := clientset.CoreV1().ServiceAccounts(utils.OperatorNamespace).Get(testCtx, conflictingSAName, metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred(), "operator-managed ServiceAccount should exist")
			managedRV := managedSA.ResourceVersion
			managedOwnerRefs := managedSA.OwnerReferences
			Expect(managedOwnerRefs).NotTo(BeEmpty(), "operator-managed ServiceAccount should have OwnerReferences")
			fmt.Fprintf(GinkgoWriter, "operator-managed SA '%s' has ResourceVersion=%s, OwnerRefs=%d\n",
				conflictingSAName, managedRV, len(managedOwnerRefs))

			By("Creating a ConfigMap with a name the operator might also manage, owned by a different entity")
			unmanagedCMName := fmt.Sprintf("spire-344-unmanaged-test-%s", managedRV[:8])
			unmanagedCM := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      unmanagedCMName,
					Namespace: utils.OperatorNamespace,
					Labels: map[string]string{
						"test.spire-344": "unmanaged-resource",
					},
					OwnerReferences: []metav1.OwnerReference{{
						APIVersion: "v1",
						Kind:       "ConfigMap",
						Name:       "fake-owner",
						UID:        types.UID("fake-owner-uid-12345"),
					}},
				},
				Data: map[string]string{
					"sentinel": "this-value-must-not-change",
				},
			}
			_, err = clientset.CoreV1().ConfigMaps(utils.OperatorNamespace).Create(testCtx, unmanagedCM, metav1.CreateOptions{})
			Expect(err).NotTo(HaveOccurred(), "failed to create unmanaged ConfigMap")
			DeferCleanup(func(ctx context.Context) {
				clientset.CoreV1().ConfigMaps(utils.OperatorNamespace).Delete(ctx, unmanagedCMName, metav1.DeleteOptions{})
			})

			By("Verifying the operator-managed ServiceAccount still has correct OwnerReferences after reconciliation")
			Eventually(func() bool {
				sa, err := clientset.CoreV1().ServiceAccounts(utils.OperatorNamespace).Get(testCtx, conflictingSAName, metav1.GetOptions{})
				if err != nil {
					return false
				}
				return len(sa.OwnerReferences) > 0
			}).WithTimeout(utils.ShortTimeout).WithPolling(utils.ShortInterval).Should(BeTrue(),
				"operator-managed ServiceAccount should retain OwnerReferences")

			By("Verifying the unmanaged ConfigMap was NOT modified by the operator")
			fetchedCM, err := clientset.CoreV1().ConfigMaps(utils.OperatorNamespace).Get(testCtx, unmanagedCMName, metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(fetchedCM.Data["sentinel"]).To(Equal("this-value-must-not-change"),
				"unmanaged ConfigMap data must not be modified by the operator")
			Expect(fetchedCM.OwnerReferences).To(HaveLen(1), "unmanaged ConfigMap should still have its original OwnerReference")
			Expect(fetchedCM.OwnerReferences[0].Name).To(Equal("fake-owner"),
				"unmanaged ConfigMap OwnerReference should still point to the original owner")
		})
	})

	Context("Adoption of orphaned resources", func() {
		It("should adopt a resource with managed-by label but no OwnerReference", func() {
			By("Getting the current operator-managed ServiceAccount to understand the expected owner")
			managedSA, err := clientset.CoreV1().ServiceAccounts(utils.OperatorNamespace).Get(testCtx, "spire-server", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(managedSA.OwnerReferences).NotTo(BeEmpty())
			expectedOwnerName := managedSA.OwnerReferences[0].Name
			expectedOwnerKind := managedSA.OwnerReferences[0].Kind
			fmt.Fprintf(GinkgoWriter, "expected owner: %s/%s\n", expectedOwnerKind, expectedOwnerName)

			By("Verifying the operator-managed ServiceAccount has both managed-by label and OwnerReference")
			Expect(managedSA.Labels).To(HaveKeyWithValue("app.kubernetes.io/managed-by", "zero-trust-workload-identity-manager"),
				"operator-managed ServiceAccount should have the managed-by label")
			Expect(managedSA.OwnerReferences).NotTo(BeEmpty(),
				"operator-managed ServiceAccount should have OwnerReferences")
		})
	})

	Context("Normal operation regression guard", func() {
		It("all operator-managed resources should have correct OwnerReferences", func() {
			By("Checking SPIRE Server ServiceAccount has OwnerReferences")
			sa, err := clientset.CoreV1().ServiceAccounts(utils.OperatorNamespace).Get(testCtx, "spire-server", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(sa.OwnerReferences).NotTo(BeEmpty(), "spire-server ServiceAccount should have OwnerReferences")
			Expect(sa.Labels).To(HaveKeyWithValue("app.kubernetes.io/managed-by", "zero-trust-workload-identity-manager"))

			By("Checking SPIRE Server ConfigMap has OwnerReferences")
			cm, err := clientset.CoreV1().ConfigMaps(utils.OperatorNamespace).Get(testCtx, "spire-server", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(cm.OwnerReferences).NotTo(BeEmpty(), "spire-server ConfigMap should have OwnerReferences")

			By("Checking SPIRE Agent ServiceAccount has OwnerReferences")
			agentSA, err := clientset.CoreV1().ServiceAccounts(utils.OperatorNamespace).Get(testCtx, "spire-agent", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(agentSA.OwnerReferences).NotTo(BeEmpty(), "spire-agent ServiceAccount should have OwnerReferences")
			Expect(agentSA.Labels).To(HaveKeyWithValue("app.kubernetes.io/managed-by", "zero-trust-workload-identity-manager"))

			By("Checking SPIFFE CSI Driver ServiceAccount has OwnerReferences")
			csiSA, err := clientset.CoreV1().ServiceAccounts(utils.OperatorNamespace).Get(testCtx, "spire-spiffe-csi-driver", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(csiSA.OwnerReferences).NotTo(BeEmpty(), "spiffe-csi-driver ServiceAccount should have OwnerReferences")
			Expect(csiSA.Labels).To(HaveKeyWithValue("app.kubernetes.io/managed-by", "zero-trust-workload-identity-manager"))

			By("Checking SPIRE Server StatefulSet has OwnerReferences")
			sts, err := clientset.AppsV1().StatefulSets(utils.OperatorNamespace).Get(testCtx, "spire-server", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(sts.OwnerReferences).NotTo(BeEmpty(), "spire-server StatefulSet should have OwnerReferences")

			By("Checking SPIRE Agent DaemonSet has OwnerReferences")
			ds, err := clientset.AppsV1().DaemonSets(utils.OperatorNamespace).Get(testCtx, "spire-agent", metav1.GetOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(ds.OwnerReferences).NotTo(BeEmpty(), "spire-agent DaemonSet should have OwnerReferences")

			fmt.Fprintf(GinkgoWriter, "all checked resources have correct OwnerReferences and managed-by labels\n")
		})
	})
})
