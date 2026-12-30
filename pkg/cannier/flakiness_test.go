/*
 * This file is part of the KubeVirt project
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * Copyright the KubeVirt Authors.
 *
 */

package cannier

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"kubevirt.io/project-infra/pkg/flakefinder"
)

var _ = Describe("flakiness", func() {

	When("a test flakiness value is derived from execution counts", func() {

		It("labels a test that never failed as stable", func() {
			testFlakiness, err := NewTestFlakiness("[sig-compute] a test", 406, 0)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakiness.Label).To(BeEquivalentTo(TestLabelStable))
			Expect(testFlakiness.Flakiness).To(BeEquivalentTo(0.0))
			Expect(testFlakiness.Executions).To(BeEquivalentTo(406))
			Expect(testFlakiness.Failures).To(BeEquivalentTo(0))
		})

		It("labels a test that failed on every execution as unstable", func() {
			testFlakiness, err := NewTestFlakiness("[sig-compute] a test", 12, 12)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakiness.Label).To(BeEquivalentTo(TestLabelUnstable))
			Expect(testFlakiness.Flakiness).To(BeEquivalentTo(1.0))
		})

		It("labels a test with mixed outcomes as flaky and stores the failure share", func() {
			testFlakiness, err := NewTestFlakiness("[sig-compute] a test", 8, 3)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakiness.Label).To(BeEquivalentTo(TestLabelFlaky))
			Expect(testFlakiness.Flakiness).To(BeNumerically("~", 0.375, 1e-9))
		})

		It("errors on a test without executions", func() {
			_, err := NewTestFlakiness("[sig-compute] a test", 0, 0)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("no execution data"))
		})

		It("errors on a test that failed more often than it was executed", func() {
			_, err := NewTestFlakiness("[sig-compute] a test", 2, 3)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("impossible number of failures"))
		})

		It("errors on a negative failure count", func() {
			_, err := NewTestFlakiness("[sig-compute] a test", 2, -1)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("impossible number of failures"))
		})

	})

	When("the class is derived from execution counts", func() {

		It("derives stable for a test that never failed", func() {
			Expect(LabelFromExecutionCounts(10, 0)).To(BeEquivalentTo(TestLabelStable))
		})

		It("derives flaky for a test with mixed outcomes", func() {
			Expect(LabelFromExecutionCounts(10, 1)).To(BeEquivalentTo(TestLabelFlaky))
			Expect(LabelFromExecutionCounts(10, 9)).To(BeEquivalentTo(TestLabelFlaky))
		})

		It("derives unstable for a test that always failed", func() {
			Expect(LabelFromExecutionCounts(10, 10)).To(BeEquivalentTo(TestLabelUnstable))
		})

	})

	When("flakiness values are derived from flakefinder reports", func() {

		It("aggregates the executions of all lanes and reports per test", func() {
			reports := []*flakefinder.Params{
				{
					Data: map[string]map[string]*flakefinder.Details{
						"[sig-compute] a test": {
							"periodic-kubevirt-e2e-k8s-1.37-sig-compute": {Succeeded: 4, Failed: 1},
							"pull-kubevirt-e2e-k8s-1.38-sig-compute":     {Succeeded: 1, Failed: 2},
						},
					},
				},
				{
					Data: map[string]map[string]*flakefinder.Details{
						"[sig-compute] a test": {
							"periodic-kubevirt-e2e-k8s-1.36-sig-compute": {Succeeded: 3},
						},
					},
				},
			}

			testFlakinessSlice, err := FlakinessFromReports(reports)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakinessSlice).To(HaveLen(1))
			Expect(testFlakinessSlice[0].Name).To(BeEquivalentTo("[sig-compute] a test"))
			Expect(testFlakinessSlice[0].Executions).To(BeEquivalentTo(11))
			Expect(testFlakinessSlice[0].Failures).To(BeEquivalentTo(3))
			Expect(testFlakinessSlice[0].Flakiness).To(BeNumerically("~", 3.0/11.0, 1e-9))
			Expect(testFlakinessSlice[0].Label).To(BeEquivalentTo(TestLabelFlaky))
		})

		It("aggregates a quarantined test with its non-quarantined variant", func() {
			reports := []*flakefinder.Params{
				{
					Data: map[string]map[string]*flakefinder.Details{
						"[sig-compute] a test": {
							"periodic-kubevirt-e2e-k8s-1.37-sig-compute": {Succeeded: 4},
						},
						"[sig-compute] [QUARANTINE] a test": {
							"periodic-kubevirt-e2e-k8s-1.37-sig-compute": {Succeeded: 1, Failed: 1},
						},
					},
				},
			}

			testFlakinessSlice, err := FlakinessFromReports(reports)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakinessSlice).To(HaveLen(1))
			Expect(testFlakinessSlice[0].Executions).To(BeEquivalentTo(6))
			Expect(testFlakinessSlice[0].Failures).To(BeEquivalentTo(1))
		})

		It("leaves out tests that only carry skipped executions", func() {
			reports := []*flakefinder.Params{
				{
					Data: map[string]map[string]*flakefinder.Details{
						"[sig-compute] a skipped test": {
							"periodic-kubevirt-e2e-k8s-1.37-sig-compute": {Skipped: 3},
						},
						"[sig-compute] an unstable test": {
							"periodic-kubevirt-e2e-k8s-1.37-sig-compute": {Failed: 2},
						},
					},
				},
			}

			testFlakinessSlice, err := FlakinessFromReports(reports)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakinessSlice).To(HaveLen(1))
			Expect(testFlakinessSlice[0].Name).To(BeEquivalentTo("[sig-compute] an unstable test"))
			Expect(testFlakinessSlice[0].Label).To(BeEquivalentTo(TestLabelUnstable))
		})

		It("returns the tests sorted by name", func() {
			reports := []*flakefinder.Params{
				{
					Data: map[string]map[string]*flakefinder.Details{
						"[sig-compute] b test": {
							"a lane": {Failed: 1},
						},
						"[sig-compute] a test": {
							"a lane": {Succeeded: 1},
						},
					},
				},
			}

			testFlakinessSlice, err := FlakinessFromReports(reports)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakinessSlice).To(HaveLen(2))
			Expect(testFlakinessSlice[0].Name).To(BeEquivalentTo("[sig-compute] a test"))
			Expect(testFlakinessSlice[1].Name).To(BeEquivalentTo("[sig-compute] b test"))
		})

		It("returns no flakiness values without reports", func() {
			testFlakinessSlice, err := FlakinessFromReports(nil)
			Expect(err).ToNot(HaveOccurred())
			Expect(testFlakinessSlice).To(BeEmpty())
		})

	})

})
