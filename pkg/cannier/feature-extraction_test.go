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

	"kubevirt.io/project-infra/pkg/ginkgo"
)

var _ = Describe("feature extraction", func() {

	When("features are extracted for the simple test", func() {

		var features *FeatureSet

		BeforeEach(func() {
			test, err := ginkgo.NewTestDescriptorForName("simple does something is executed does not return an error", "testdata/simple_test.go")
			Expect(err).ToNot(HaveOccurred())
			features, err = ExtractFeatures(test)
			Expect(err).ToNot(HaveOccurred())
		})

		It("extracts every static analysis feature", func() {
			Expect(features.ASTDepth).To(BeNumerically(">", 0))
			Expect(features.Assertions).To(BeEquivalentTo(8))
			Expect(features.CyclomaticComplexity).To(BeEquivalentTo(3))
			Expect(features.TestLinesOfCode).To(BeEquivalentTo(21))
			// the fixture test file imports ginkgo and gomega
			Expect(features.ExternalModules).To(BeEquivalentTo(2))
			Expect(features.HalsteadVolume).To(BeNumerically(">", 0))
			Expect(features.Maintainability).To(BeNumerically(">", 0))
			Expect(features.Maintainability).To(BeNumerically("<=", 100))
		})

		It("leaves the dynamic features at zero by decision", func() {
			Expect(features.ReadCount).To(BeZero())
			Expect(features.WriteCount).To(BeZero())
			Expect(features.RunTime).To(BeZero())
			Expect(features.WaitTime).To(BeZero())
			Expect(features.ContextSwitches).To(BeZero())
			Expect(features.MaxThreads).To(BeZero())
			Expect(features.MaxChildren).To(BeZero())
			Expect(features.MaxMemory).To(BeZero())
		})

		It("leaves the coverage features at zero by decision", func() {
			Expect(features.CoveredLines).To(BeZero())
			Expect(features.SourceCoveredLines).To(BeZero())
			Expect(features.CoveredChanges).To(BeZero())
		})

	})

	When("something goes wrong", func() {

		It("returns an error if no test descriptor is given", func() {
			features, err := ExtractFeatures(nil)
			Expect(err).To(HaveOccurred())
			Expect(features).To(BeNil())
		})

	})

})
