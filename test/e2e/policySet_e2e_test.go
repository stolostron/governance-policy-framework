// Copyright (c) 2022 Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project

package e2e

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	policiesv1 "open-cluster-management.io/governance-policy-propagator/api/v1"
	"open-cluster-management.io/governance-policy-propagator/test/utils"

	"github.com/stolostron/governance-policy-framework/test/common"
)

const (
	testPolicyName             string = "test-policy"
	testPolicySetName          string = "test-policyset"
	testPolicySetYaml          string = "../resources/policy_set/test-policyset.yaml"
	testPolicySetPatchYaml     string = "../resources/policy_set/patch-policy-set.yaml"
	testUndoPolicySetPatchYaml string = "../resources/policy_set/undo-patch-policy-set.yaml"
	testedDisablePolicyYaml    string = "../resources/policy_set/disable-policy.yaml"

	exclusionPodPolicyName = "pod-exclusion-policy"
	exclusionPolicySetName = "pod-configmap-exclusion-set"
	exclusionPolicyYaml    = "../resources/policy_set/pod-configmap-exclusion.yaml"

	exclusionPodConfigPolicyName = "pod-exclusion-configuration-policy"
	exclusionPodResourceName     = "pod-exclusion-nginx"

	exclusionCMPolicyName       = "configmap-exclusion-policy"
	exclusionCMConfigPolicyName = "configmap-exclusion-configuration-policy"
	exclusionCMResourceName     = "configmap-exclusion-data"
	exclusionWarning            = "One or more policies were excluded. For details, see status.exclusions."
)

var _ = Describe("Test policy set", func() {
	Describe("Create policy, policyset, and placement in ns: "+userNamespace, Ordered, func() {
		It("Should create and process policy and policyset", func(ctx SpecContext) {
			By("Creating " + testPolicySetYaml)
			_, err := common.OcHub("apply", "-f", testPolicySetYaml, "-n", userNamespace)
			Expect(err).ToNot(HaveOccurred())

			rootPolicy := utils.GetWithTimeout(
				clientHubDynamic, common.GvrPolicy, testPolicyName, userNamespace, true, defaultTimeoutSeconds,
			)
			Expect(rootPolicy).NotTo(BeNil())

			err = common.PatchPlacement(userNamespace, testPolicySetName+"-plr")
			Expect(err).ToNot(HaveOccurred())

			if common.ManuallyPatchDecisions {
				By("Patching " + testPolicySetName + "-plr with decision of cluster " + clusterNamespaceOnHub)
				pld, err := common.CreatePlacementDecision(ctx, userNamespace, testPolicySetName+"-plr")
				Expect(err).ToNot(HaveOccurred())

				pld.Object["status"] = utils.GeneratePldStatus("", "", clusterNamespaceOnHub)
				_, err = clientHubDynamic.Resource(common.GvrPlacementDecision).Namespace(userNamespace).UpdateStatus(
					ctx, pld, metav1.UpdateOptions{},
				)
				Expect(err).ToNot(HaveOccurred())
			}

			By("Checking " + testPolicyName + " on managed cluster in ns " + clusterNamespaceOnHub)
			managedplc := utils.GetWithTimeout(
				clientHubDynamic, common.GvrPolicy, userNamespace+"."+testPolicyName, clusterNamespaceOnHub, true,
				defaultTimeoutSeconds,
			)
			Expect(managedplc).NotTo(BeNil())

			plcSet := utils.GetWithTimeout(
				clientHubDynamic, common.GvrPolicySet, testPolicySetName, userNamespace, true, defaultTimeoutSeconds,
			)
			Expect(plcSet).NotTo(BeNil())

			By("Checking the status of policy set - NonCompliant")

			yamlPlc := utils.ParseYaml("../resources/policy_set/statuscheck-1.yaml")

			Eventually(func() any {
				rootPlcSet := utils.GetWithTimeout(
					clientHubDynamic,
					common.GvrPolicySet,
					testPolicySetName,
					userNamespace,
					true,
					defaultTimeoutSeconds,
				)

				return rootPlcSet.Object["status"]
			}, defaultTimeoutSeconds, 1).Should(utils.SemanticEqual(yamlPlc.Object["status"]))
		})

		It("Should add a status entry in policyset for a policy that does not exist", func() {
			By("Creating " + testPolicySetPatchYaml)
			_, err := common.OcHub("apply", "-f", testPolicySetPatchYaml, "-n", userNamespace)
			Expect(err).ToNot(HaveOccurred())

			plcSet := utils.GetWithTimeout(
				clientHubDynamic, common.GvrPolicySet, testPolicySetName, userNamespace, true, defaultTimeoutSeconds,
			)
			Expect(plcSet).NotTo(BeNil())

			By("Checking the status of policy set")

			yamlPlc := utils.ParseYaml("../resources/policy_set/statuscheck-2.yaml")

			Eventually(func() any {
				rootPlcSet := utils.GetWithTimeout(
					clientHubDynamic,
					common.GvrPolicySet,
					testPolicySetName,
					userNamespace,
					true,
					defaultTimeoutSeconds,
				)

				return rootPlcSet.Object["status"]
			}, defaultTimeoutSeconds, 1).Should(utils.SemanticEqual(yamlPlc.Object["status"]))

			By("Undoing patch with " + testPolicySetPatchYaml)

			_, err = common.OcHub("apply", "-f", testUndoPolicySetPatchYaml, "-n", userNamespace)
			Expect(err).ToNot(HaveOccurred())
		})

		It("Should update to compliant if all its child policy violations have been remediated", func() {
			common.EnforcePolicy(testPolicyName)

			By("Checking the status of policy set")

			yamlPlc := utils.ParseYaml("../resources/policy_set/statuscheck-5.yaml")

			Eventually(func() any {
				rootPlcSet := utils.GetWithTimeout(
					clientHubDynamic,
					common.GvrPolicySet,
					testPolicySetName,
					userNamespace,
					true,
					defaultTimeoutSeconds*3,
				)

				return rootPlcSet.Object["status"]
			}, defaultTimeoutSeconds, 1).Should(utils.SemanticEqual(yamlPlc.Object["status"]))
		})

		It("Should update status properly if a policy is disabled", func() {
			By("Creating " + testedDisablePolicyYaml)
			_, err := common.OcHub("apply", "-f", testedDisablePolicyYaml, "-n", userNamespace)
			Expect(err).ToNot(HaveOccurred())

			plc := utils.GetWithTimeout(
				clientHubDynamic, common.GvrPolicy, testPolicyName, userNamespace, true, defaultTimeoutSeconds,
			)
			Expect(plc).NotTo(BeNil())

			By("Checking the status of policy set")

			yamlPlc := utils.ParseYaml("../resources/policy_set/statuscheck-6.yaml")

			Eventually(func() any {
				rootPlcSet := utils.GetWithTimeout(
					clientHubDynamic,
					common.GvrPolicySet,
					testPolicySetName,
					userNamespace,
					true,
					defaultTimeoutSeconds,
				)

				return rootPlcSet.Object["status"]
			}, defaultTimeoutSeconds, 1).Should(utils.SemanticEqual(yamlPlc.Object["status"]))
		})

		AfterAll(func() {
			_, err := common.OcHub(
				"delete", "-f", testPolicySetYaml,
				"-n", userNamespace, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())

			_, err = common.OcManaged(
				"delete", "pod",
				"-n", "default",
				"pod-that-does-not-exist", "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())
		})
	})

	Describe("Test PolicySet policy exclusion", Ordered, func() {
		It("Should create resources and report the initial exclusion", func(ctx SpecContext) {
			By("Applying the enforceable PolicySet resources")

			// The exclusion will be applied to the pod policy
			// The contents of the second policy doesn't matter. It validates that other
			// policies in the set are unaffected by the exclusion
			_, err := common.OcHub("apply", "-f", exclusionPolicyYaml, "-n", userNamespace)
			Expect(err).ToNot(HaveOccurred())

			Expect(common.PatchPlacement(userNamespace, exclusionPolicySetName+"-placement")).To(Succeed())

			if common.ManuallyPatchDecisions {
				By("Patching the PlacementDecision for " + exclusionPolicySetName + "-placement")
				pld, err := common.CreatePlacementDecision(
					ctx, userNamespace, exclusionPolicySetName+"-placement",
				)
				Expect(err).ToNot(HaveOccurred())

				pld.Object["status"] = utils.GeneratePldStatus("", "", clusterNamespaceOnHub)
				_, err = clientHubDynamic.Resource(common.GvrPlacementDecision).Namespace(userNamespace).UpdateStatus(
					ctx, pld, metav1.UpdateOptions{},
				)
				Expect(err).ToNot(HaveOccurred())
			}

			By("Waiting for the real managed controllers to create the managed resources and report Compliant")
			waitForReplicatedPolicy(exclusionPodPolicyName, exclusionPodConfigPolicyName)
			waitForReplicatedPolicy(
				exclusionCMPolicyName, exclusionCMConfigPolicyName,
			)
			waitForManagedResource(common.GvrPod, exclusionPodResourceName)
			waitForManagedResource(common.GvrConfigMap, exclusionCMResourceName)
			waitForPolicySetCompliance()

			By("Adding the initial exclusion")
			patchExclusions(ctx, exclusionSpec())
			Eventually(func(g Gomega) {
				expectPolicySetExcludedStatus(g)
			}, defaultTimeoutSeconds, 1).Should(Succeed())

			By("Verifying the replicated Policy disappears and the managed resources remain")

			waitForExcludedPolicy(exclusionPodPolicyName, exclusionPodConfigPolicyName)
			waitForReplicatedPolicy(
				exclusionCMPolicyName, exclusionCMConfigPolicyName,
			)

			waitForManagedResource(common.GvrPod, exclusionPodResourceName)
			waitForManagedResource(common.GvrConfigMap, exclusionCMResourceName)
		})

		It("Should re-propagate after the exclusion is cleared", func(ctx SpecContext) {
			By("Deleting the managed Pod before clearing the exclusion")

			_, err := common.OcManaged(
				"delete", "pod", "-n", "default", exclusionPodResourceName, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())

			By("Verifying the managed Pod is removed")
			waitForManagedResourceAbsence(common.GvrPod, exclusionPodResourceName)

			By("Clearing the exclusion")
			patchExclusions(ctx, nil)

			By("Verifying the managed Pod is recreated")
			waitForReplicatedPolicy(exclusionPodPolicyName, exclusionPodConfigPolicyName)
			waitForReplicatedPolicy(
				exclusionCMPolicyName, exclusionCMConfigPolicyName,
			)
			waitForManagedResource(common.GvrPod, exclusionPodResourceName)
			waitForManagedResource(common.GvrConfigMap, exclusionCMResourceName)
			waitForPolicySetCompliance()
		})

		It("Should restore re-added exclusions and update stale compliance", func(ctx SpecContext) {
			By("Deleting the managed Pod while the Policy is still included")

			_, err := common.OcManaged(
				"delete", "pod", "-n", "default", exclusionPodResourceName, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())

			By("Verifying the enforcer recreates the Pod and returns to Compliant")
			waitForManagedResource(common.GvrPod, exclusionPodResourceName)
			waitForPolicySetCompliance()

			By("Re-adding the same exclusion")
			patchExclusions(ctx, exclusionSpec())
			waitForExcludedPolicy(exclusionPodPolicyName, exclusionPodConfigPolicyName)
			waitForReplicatedPolicy(
				exclusionCMPolicyName, exclusionCMConfigPolicyName,
			)
			Eventually(func(g Gomega) {
				expectPolicySetExcludedStatus(g)
			}, defaultTimeoutSeconds, 1).Should(Succeed())

			By("Deleting the managed Pod while the Policy is excluded")

			_, err = common.OcManaged(
				"delete", "pod", "-n", "default", exclusionPodResourceName, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())

			By("Verifying the excluded Policy stays removed and the PolicySet status contains no stale compliance")
			waitForManagedResourceAbsence(common.GvrPod, exclusionPodResourceName)

			Eventually(func(g Gomega) {
				expectRootExclusionStatus(g)
				expectPolicySetExcludedStatus(g)
			}, defaultTimeoutSeconds, 1).Should(Succeed())
		})

		AfterAll(func() {
			_, err := common.OcHub("delete", "-f", exclusionPolicyYaml, "-n", userNamespace, "--ignore-not-found")
			Expect(err).ToNot(HaveOccurred())

			_, err = common.OcManaged(
				"delete", "pod", "-n", "default", exclusionPodResourceName, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())

			_, err = common.OcManaged(
				"delete", "configmap", "-n", "default", exclusionCMResourceName, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())

			_, err = common.OcHosting(
				"delete", "configurationpolicy", exclusionPodConfigPolicyName,
				"-n", clusterNamespace, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())

			_, err = common.OcHosting(
				"delete", "configurationpolicy", exclusionCMConfigPolicyName,
				"-n", clusterNamespace, "--ignore-not-found",
			)
			Expect(err).ToNot(HaveOccurred())
		})
	})
})

func exclusionSpec() []map[string]any {
	return []map[string]any{{
		"policyName":   exclusionPodPolicyName,
		"clusterNames": []string{clusterNamespaceOnHub},
	}}
}

func patchExclusions(ctx context.Context, exclusions []map[string]any) {
	Eventually(func(g Gomega) {
		policySet, err := clientHubDynamic.Resource(common.GvrPolicySet).Namespace(userNamespace).Get(
			ctx, exclusionPolicySetName, metav1.GetOptions{},
		)
		g.Expect(err).ToNot(HaveOccurred())

		spec, _, err := unstructured.NestedMap(policySet.Object, "spec")
		g.Expect(err).ToNot(HaveOccurred())

		if exclusions == nil {
			delete(spec, "exclusions")
		} else {
			spec["exclusions"] = exclusions
		}

		policySet.Object["spec"] = spec

		_, err = clientHubDynamic.Resource(common.GvrPolicySet).Namespace(userNamespace).Update(
			ctx, policySet, metav1.UpdateOptions{},
		)
		g.Expect(err).ToNot(HaveOccurred())
	}, defaultTimeoutSeconds, 1).Should(Succeed())
}

func waitForReplicatedPolicy(policyName, configurationPolicyName string) {
	utils.GetWithTimeout(
		clientHostingDynamic, common.GvrPolicy, userNamespace+"."+policyName, clusterNamespaceOnHub,
		true, defaultTimeoutSeconds,
	)
	utils.GetWithTimeout(
		clientHostingDynamic, common.GvrConfigurationPolicy, configurationPolicyName, clusterNamespace,
		true, defaultTimeoutSeconds,
	)
}

func waitForExcludedPolicy(policyName, configurationPolicyName string) {
	utils.GetWithTimeout(
		clientHostingDynamic, common.GvrPolicy, userNamespace+"."+policyName, clusterNamespaceOnHub,
		false, defaultTimeoutSeconds,
	)
	utils.GetWithTimeout(
		clientHostingDynamic, common.GvrConfigurationPolicy, configurationPolicyName, clusterNamespace,
		false, defaultTimeoutSeconds,
	)
}

func waitForManagedResource(gvr schema.GroupVersionResource, name string) {
	utils.GetWithTimeout(
		clientManagedDynamic, gvr, name, "default", true, defaultTimeoutSeconds,
	)
}

func waitForManagedResourceAbsence(gvr schema.GroupVersionResource, name string) {
	utils.GetWithTimeout(
		clientManagedDynamic, gvr, name, "default", false, defaultTimeoutSeconds,
	)
}

func waitForPolicySetCompliance() {
	Eventually(func(g Gomega) {
		expectExclusionRootCompliance(g, exclusionPodPolicyName)
		expectExclusionRootCompliance(g, exclusionCMPolicyName)

		policySet := getPolicySetUnderExclusion()
		policySetStatus, _, err := unstructured.NestedString(policySet.Object, "status", "compliant")
		g.Expect(err).ToNot(HaveOccurred())
		statusMessage, _, err := unstructured.NestedString(policySet.Object, "status", "statusMessage")

		g.Expect(err).ToNot(HaveOccurred())

		g.Expect(policySetStatus).To(Equal(string(policiesv1.Compliant)))
		g.Expect(statusMessage).ToNot(ContainSubstring(exclusionWarning))
	}, defaultTimeoutSeconds*3, 1).Should(Succeed())
}

func expectExclusionRootCompliance(g Gomega, policyName string) {
	rootPolicy := getRootPolicy(policyName)
	rootStatus, _, err := unstructured.NestedString(rootPolicy.Object, "status", "compliant")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(rootStatus).To(Equal(string(policiesv1.Compliant)))
}

func expectRootExclusionStatus(g Gomega) {
	rootPolicy := getRootPolicy(exclusionPodPolicyName)
	clusterStatuses, _, err := unstructured.NestedSlice(rootPolicy.Object, "status", "status")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(clusterStatuses).To(HaveLen(1))

	clusterStatus, ok := clusterStatuses[0].(map[string]any)
	g.Expect(ok).To(BeTrue())
	g.Expect(clusterStatus["clustername"]).To(Equal(clusterNamespaceOnHub))

	_, hasCompliant := clusterStatus["compliant"]
	g.Expect(hasCompliant).To(BeFalse())

	placements, _, err := unstructured.NestedSlice(rootPolicy.Object, "status", "placement")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(placements).To(HaveLen(1))

	placement, ok := placements[0].(map[string]any)
	g.Expect(ok).To(BeTrue())
	g.Expect(placement["policySet"]).To(Equal(exclusionPolicySetName))
	g.Expect(placement["placementBinding"]).To(Equal(exclusionPolicySetName + "-placement-binding"))

	placementExclusions, _, err := unstructured.NestedSlice(placement, "exclusions")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(placementExclusions).To(HaveLen(1))

	clusterName, _, err := unstructured.NestedString(
		placementExclusions[0].(map[string]any), "clusterName",
	)
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(clusterName).To(Equal(clusterNamespaceOnHub))
}

func expectPolicySetExcludedStatus(g Gomega) {
	policySet := getPolicySetUnderExclusion()

	policySetStatus, _, err := unstructured.NestedString(policySet.Object, "status", "compliant")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(policySetStatus).To(BeEmpty())

	statusMessage, _, err := unstructured.NestedString(policySet.Object, "status", "statusMessage")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(statusMessage).To(ContainSubstring(exclusionWarning))

	exclusions, _, err := unstructured.NestedSlice(policySet.Object, "status", "exclusions")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(exclusions).To(HaveLen(1))

	exclusion, ok := exclusions[0].(map[string]any)
	g.Expect(ok).To(BeTrue())
	g.Expect(exclusion["policyName"]).To(Equal(exclusionPodPolicyName))

	clusters, _, err := unstructured.NestedStringSlice(exclusion, "clusters")
	g.Expect(err).ToNot(HaveOccurred())
	g.Expect(clusters).To(ConsistOf(clusterNamespaceOnHub))
}

func getRootPolicy(policyName string) *unstructured.Unstructured {
	return utils.GetWithTimeout(
		clientHubDynamic, common.GvrPolicy, policyName, userNamespace, true, defaultTimeoutSeconds,
	)
}

func getPolicySetUnderExclusion() *unstructured.Unstructured {
	return utils.GetWithTimeout(
		clientHubDynamic, common.GvrPolicySet, exclusionPolicySetName, userNamespace, true,
		defaultTimeoutSeconds,
	)
}
