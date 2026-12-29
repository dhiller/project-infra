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

// getMonitoringExtractors returns the extractors for the dynamic features.
//
// The dynamic features describe the behavior of a test during an actual test
// execution, but feature extraction only looks at the test source and never
// runs the test, so they all stay zero at extraction time:
//
//   - RunTime, the elapsed time of a test case execution, is not part of the
//     per-test-results CSVs (they only carry pass and fail per build), it
//     will get derived from the junit XML of the builds during dataset
//     generation and filled into the feature vector there.
//   - ReadCount, WriteCount, WaitTime, ContextSwitches, MaxThreads,
//     MaxChildren and MaxMemory would require running the test with OS level
//     instrumentation. They stay zero, Boruta feature selection drops
//     features that carry no signal.
//
// The decision is recorded in robots/cannier/PLAN.md.
func getMonitoringExtractors() []featureExtractor {
	return []featureExtractor{
		func(featureSet *FeatureSet) error {
			featureSet.ReadCount, featureSet.WriteCount = 0, 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.RunTime = 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.WaitTime = 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.ContextSwitches = 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.MaxThreads = 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.MaxChildren = 0
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.MaxMemory = 0
			return nil
		},
	}
}
