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

package cmd

import (
	"net/http"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"kubevirt.io/project-infra/pkg/cannier"
)

// ModelTestDescriptor describes a test of the model dataset: the test name, its flakiness value
// over the aggregation window and the CANNIER class derived from it
type ModelTestDescriptor struct {
	cannier.TestFlakiness
}

// generateClassesCmd represents the classes command
var generateClassesCmd = &cobra.Command{
	Use:   "classes",
	Short: "generates the classes of the model from the per-test flakiness data",
	Long: `generates the classes of the model from the per-test flakiness data

The flakefinder reports of the last days-in-the-past days are the primary data
source, the per-test-results documents at the source-data-urls are the fallback
for the tests that the reports do not cover: the reports only contain the tests
that failed at least once in the covered time window, so the classes of the
tests that never failed come from the fallback.

The classes follow the CANNIER method: a test that never failed is Stable, a
test that failed on every execution is Unstable, everything in between is
Flaky.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// generate classes for categorization of the model for later usage
		descriptors, err := ModelTestDescriptors(http.DefaultClient, *generateOrg, *generateRepo, *generateDaysInThePast, *generateSourceDataURLs, time.Now())
		if err != nil {
			return err
		}

		counters := make(map[cannier.TestLabel]int)
		for _, descriptor := range descriptors {
			counters[descriptor.Label]++
		}

		log.Infof("derived the flakiness classes of %d tests", len(descriptors))
		for i, testLabelName := range cannier.TestLabels() {
			if counter, exists := counters[cannier.TestLabel(i)]; exists {
				log.Infof("%s: %d", testLabelName, counter)
			}
		}

		return nil
	},
}

func init() {
	generateCmd.AddCommand(generateClassesCmd)
}
