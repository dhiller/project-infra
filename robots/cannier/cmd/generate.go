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
	"fmt"

	"github.com/spf13/cobra"
)

var (
	generateOrg            *string
	generateRepo           *string
	generateDaysInThePast  *int
	generateSourceDataURLs *[]string
)

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "generate is the parent of all generation commands",
	Long:  `generate is the parent of all generation commands`,
}

func init() {
	rootCmd.AddCommand(generateCmd)
	generateOrg = generateCmd.PersistentFlags().String("org", "kubevirt", "org of the repository whose test data is used")
	generateRepo = generateCmd.PersistentFlags().String("repo", "kubevirt", "repository whose test data is used")
	generateDaysInThePast = generateCmd.PersistentFlags().Int("days-in-the-past", 30, "number of days the flakefinder reports cover from which the flakiness values are derived")
	generateSourceDataURLs = generateCmd.PersistentFlags().StringArray("source-data-url", perTestResultsCSVLinks(), "urls of the per-test-results documents in csv format that serve as the fallback data source")
}

// perTestResultsCSVLinks returns the urls of the per-test-results documents of all periodic
// e2e lanes that exist for the last six months
func perTestResultsCSVLinks() []string {
	const sourceDataURLTemplate = "https://storage.googleapis.com/kubevirt-prow/reports/per-test-results/kubevirt/kubevirt/last-six-months/periodic-kubevirt-e2e-k8s-%s-sig-%s.csv"
	kubernetesVersions := []string{"1.31", "1.32", "1.33", "1.34", "1.35", "1.36", "1.37"}
	sigs := []string{"compute", "compute-migrations", "network", "operator", "storage"}
	links := make([]string, 0, len(kubernetesVersions)*len(sigs))
	for _, kubernetesVersion := range kubernetesVersions {
		for _, sig := range sigs {
			links = append(links, fmt.Sprintf(sourceDataURLTemplate, kubernetesVersion, sig))
		}
	}
	return links
}
