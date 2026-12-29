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

import "kubevirt.io/project-infra/pkg/ginkgo"

// getCoverageExtractors returns the extractors for the coverage features.
//
// The coverage features are dropped for v1: CoveredLines and
// SourceCoveredLines would require coverage instrumentation of the test
// execution in the cluster, and CoveredChanges would additionally need
// git log -L over the covered lines, which is expensive. All three stay zero,
// Boruta feature selection drops features that carry no signal anyway. The
// decision is recorded in robots/cannier/PLAN.md.
func getCoverageExtractors(test *ginkgo.SourceTestDescriptor) []featureExtractor {
	return []featureExtractor{
		func(featureSet *FeatureSet) error {
			featureSet.CoveredLines = 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.SourceCoveredLines = 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.CoveredChanges = 0
			return nil
		},
	}
}
