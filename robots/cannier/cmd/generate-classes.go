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

	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"kubevirt.io/project-infra/pkg/cannier"
)

const sourceDataURL = "https://storage.googleapis.com/kubevirt-prow/reports/per-test-results/kubevirt/kubevirt/last-six-months/periodic-kubevirt-e2e-k8s-1.31-sig-compute.csv"

// ModelTestDescriptor describes a test of the model dataset: the test name, its flakiness value
// over the aggregation window and the CANNIER class derived from it
type ModelTestDescriptor struct {
	cannier.TestFlakiness
}

// generateClassesCmd represents the classes command
var generateClassesCmd = &cobra.Command{
	Use:   "classes",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// generate classes for categorization of the model for later usage
		var records [][]string
		for _, url := range perTestExecutionCSVLinks {
			sourceRecords, err := ExtractSourceRecords(http.DefaultClient, url)
			if err != nil {
				return err
			}
			records = append(records, sourceRecords...)
		}

		descriptors, err := ModelTestDescriptorsFromRecords(records)
		if err != nil {
			return err
		}

		counters := make(map[cannier.TestLabel]int)
		for _, descriptor := range descriptors {
			if _, ok := counters[descriptor.Label]; !ok {
				counters[descriptor.Label] = 0
			}
			counters[descriptor.Label]++
		}

		for testLabel, counter := range counters {
			log.Infof("%d: %d", testLabel, counter)
		}

		return nil
	},
}

func init() {
	generateCmd.AddCommand(generateClassesCmd)
	generateClassesCmd.Flags().StringP("source-data-url", "u", sourceDataURL, "url for the source data document from per-test-execution in csv format")
}
