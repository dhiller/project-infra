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
	"fmt"
	"sort"

	"kubevirt.io/project-infra/pkg/flakefinder"
)

// TestFlakiness describes the observed flakiness of a test over an aggregation
// window.
type TestFlakiness struct {

	// Name is the test name as it appears in the source data, for instance the
	// junit test name of a flakefinder report
	Name string

	// Executions is the number of times the test was executed in the
	// aggregation window, skipped executions do not count
	Executions int

	// Failures is the number of failing executions in the aggregation window
	Failures int

	// Flakiness is the share of failing executions, a value between 0 (never
	// failed) and 1 (always failing)
	Flakiness float64

	// Label is the CANNIER class derived from the execution counts
	Label TestLabel
}

// NewTestFlakiness derives the flakiness value and the CANNIER class of a test
// from its execution counts over an aggregation window.
//
// It errors when the counts carry no evidence or are contradictory: a test
// without executions cannot get a flakiness value, and neither can a test that
// reportedly failed more often than it was executed.
func NewTestFlakiness(name string, executions, failures int) (TestFlakiness, error) {
	if executions <= 0 {
		return TestFlakiness{}, fmt.Errorf("test %q has no execution data", name)
	}
	if failures < 0 || failures > executions {
		return TestFlakiness{}, fmt.Errorf("test %q has an impossible number of failures: %d of %d executions", name, failures, executions)
	}
	return TestFlakiness{
		Name:       name,
		Executions: executions,
		Failures:   failures,
		Flakiness:  float64(failures) / float64(executions),
		Label:      LabelFromExecutionCounts(executions, failures),
	}, nil
}

// LabelFromExecutionCounts derives the CANNIER class of a test from its
// execution counts: a test that never failed is Stable, a test that failed on
// every execution is Unstable, everything in between is Flaky.
//
// The caller must ensure that executions is greater than zero.
func LabelFromExecutionCounts(executions, failures int) TestLabel {
	switch {
	case failures == 0:
		return TestLabelStable
	case failures == executions:
		return TestLabelUnstable
	default:
		return TestLabelFlaky
	}
}

// FlakinessFromReports aggregates the per lane execution counts of all given
// flakefinder reports per test and returns the flakiness values of all tests
// encountered, sorted by test name.
//
// The counts of a test are aggregated over all lanes and all reports, so the
// returned value describes the test over the whole covered time window. Tests
// only carry skipped executions in the reports are left out, their outcome
// carries no evidence about their flakiness. Test names are aggregated by
// their normalized form (see flakefinder.NormalizeTestName), so that the
// counts of a quarantined test and its non-quarantined variant end up on the
// same entry.
//
// Please note that flakefinder reports only contain tests that failed at least
// once in the report window, and that the succeeded counts of a report only
// cover builds in which at least one test failed. The flakiness value is
// therefore an upper bound estimate for the tests encountered: the executions
// of builds without any failure are missing from the denominator.
func FlakinessFromReports(reports []*flakefinder.Params) ([]TestFlakiness, error) {
	executionsPerTest := map[string]int{}
	failuresPerTest := map[string]int{}
	rawNames := map[string]string{}
	for _, report := range reports {
		for testName, detailsPerJob := range report.Data {
			normalizedTestName := flakefinder.NormalizeTestName(testName)
			var executions, failures int
			for _, details := range detailsPerJob {
				executions += details.Succeeded + details.Failed
				failures += details.Failed
			}
			if _, exists := rawNames[normalizedTestName]; !exists {
				rawNames[normalizedTestName] = testName
			}
			executionsPerTest[normalizedTestName] += executions
			failuresPerTest[normalizedTestName] += failures
		}
	}
	testFlakinessSlice := make([]TestFlakiness, 0, len(executionsPerTest))
	for normalizedTestName, executions := range executionsPerTest {
		if executions == 0 {
			continue
		}
		testFlakiness, err := NewTestFlakiness(rawNames[normalizedTestName], executions, failuresPerTest[normalizedTestName])
		if err != nil {
			return nil, err
		}
		testFlakinessSlice = append(testFlakinessSlice, testFlakiness)
	}
	sort.Slice(testFlakinessSlice, func(i, j int) bool {
		return testFlakinessSlice[i].Name < testFlakinessSlice[j].Name
	})
	return testFlakinessSlice, nil
}
