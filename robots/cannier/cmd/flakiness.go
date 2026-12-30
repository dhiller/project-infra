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
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"time"

	log "github.com/sirupsen/logrus"
	"kubevirt.io/project-infra/pkg/cannier"
	"kubevirt.io/project-infra/pkg/flakefinder"
)

// flakefinderReportDateRange is the report date range used to derive the flakiness values from,
// the daily reports add up to the whole covered time window without overlap
const flakefinderReportDateRange = flakefinder.DateRange24h

// FetchFlakefinderReports fetches the daily flakefinder reports of the last daysInThePast days
// before now (not including today, whose report is usually not generated yet) and returns them.
//
// A report that does not exist yet on the given day is skipped with a warning, an error is only
// returned when no report at all could be fetched. A daysInThePast of zero or less fetches
// nothing and returns no error.
func FetchFlakefinderReports(client *http.Client, org string, repo string, daysInThePast int, now time.Time) ([]*flakefinder.Params, error) {
	if daysInThePast <= 0 {
		return nil, nil
	}
	reports := make([]*flakefinder.Params, 0, daysInThePast)
	targetReportDate := now.AddDate(0, 0, -1)
	for i := 0; i < daysInThePast; i++ {
		reportURL, err := flakefinder.GenerateReportURL(org, repo, targetReportDate, flakefinderReportDateRange, "json")
		if err != nil {
			return nil, err
		}
		report, err := fetchFlakefinderReport(client, reportURL)
		if err != nil {
			return nil, err
		}
		if report == nil {
			log.Warnf("no flakefinder report found at %q, skipping", reportURL)
		} else {
			reports = append(reports, report)
		}
		targetReportDate = targetReportDate.AddDate(0, 0, -1)
	}
	if len(reports) == 0 {
		return nil, fmt.Errorf("no flakefinder reports found for %s/%s in the last %d days", org, repo, daysInThePast)
	}
	return reports, nil
}

// fetchFlakefinderReport fetches and decodes the flakefinder report at the given url, it returns
// no report and no error when the report does not exist
func fetchFlakefinderReport(client *http.Client, reportURL string) (*flakefinder.Params, error) {
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Get(reportURL)
	if err != nil {
		return nil, fmt.Errorf("could not fetch flakefinder report %q: %w", reportURL, err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			log.Error(err)
		}
	}()
	switch response.StatusCode {
	case http.StatusNotFound:
		return nil, nil
	case http.StatusOK:
	default:
		return nil, fmt.Errorf("http error %q while retrieving flakefinder report %q", response.Status, reportURL)
	}
	var report flakefinder.Params
	err = json.NewDecoder(response.Body).Decode(&report)
	if err != nil {
		return nil, fmt.Errorf("could not decode flakefinder report %q: %w", reportURL, err)
	}
	return &report, nil
}

// ModelTestDescriptorsFromFlakiness wraps the given flakiness values as model test descriptors
// in the order of the given values
func ModelTestDescriptorsFromFlakiness(flakinessValues []cannier.TestFlakiness) []ModelTestDescriptor {
	descriptors := make([]ModelTestDescriptor, 0, len(flakinessValues))
	for _, flakinessValue := range flakinessValues {
		descriptors = append(descriptors, ModelTestDescriptor{TestFlakiness: flakinessValue})
	}
	return descriptors
}

// ModelTestDescriptorsFromRecords aggregates the per-test-results records of all lanes per test
// and returns the model test descriptors of all tests encountered, sorted by test name.
//
// The executions and failures of a test are summed up over all records, so that a test that
// appears on several lanes gets one descriptor covering all of its executions. Records of tests
// without executions are left out, their outcome carries no evidence about their flakiness.
func ModelTestDescriptorsFromRecords(records [][]string) ([]ModelTestDescriptor, error) {
	executionsPerTest := map[string]int{}
	failuresPerTest := map[string]int{}
	for _, record := range records {
		if len(record) < 3 {
			return nil, fmt.Errorf("per-test-results record %v misses the execution and failure counts", record)
		}
		testName, executionsString, failuresString := record[0], record[1], record[2]
		executions, err := strconv.Atoi(executionsString)
		if err != nil {
			return nil, fmt.Errorf("per-test-results record of test %q has a non-numeric execution count: %w", testName, err)
		}
		failures, err := strconv.Atoi(failuresString)
		if err != nil {
			return nil, fmt.Errorf("per-test-results record of test %q has a non-numeric failure count: %w", testName, err)
		}
		normalizedTestName := flakefinder.NormalizeTestName(testName)
		executionsPerTest[normalizedTestName] += executions
		failuresPerTest[normalizedTestName] += failures
	}
	descriptors := make([]ModelTestDescriptor, 0, len(executionsPerTest))
	for normalizedTestName, executions := range executionsPerTest {
		if executions == 0 {
			continue
		}
		testFlakiness, err := cannier.NewTestFlakiness(normalizedTestName, executions, failuresPerTest[normalizedTestName])
		if err != nil {
			return nil, err
		}
		descriptors = append(descriptors, ModelTestDescriptor{TestFlakiness: testFlakiness})
	}
	sort.Slice(descriptors, func(i, j int) bool {
		return descriptors[i].Name < descriptors[j].Name
	})
	return descriptors, nil
}

// MergeModelTestDescriptors merges the model test descriptors of a primary and a fallback source
// by their normalized test name and returns the merged descriptors sorted by test name, the
// entries of the primary source win over the entries of the fallback source
func MergeModelTestDescriptors(primary []ModelTestDescriptor, fallback []ModelTestDescriptor) []ModelTestDescriptor {
	descriptorsByNormalizedName := make(map[string]ModelTestDescriptor, len(primary)+len(fallback))
	for _, descriptor := range fallback {
		descriptorsByNormalizedName[flakefinder.NormalizeTestName(descriptor.Name)] = descriptor
	}
	for _, descriptor := range primary {
		descriptorsByNormalizedName[flakefinder.NormalizeTestName(descriptor.Name)] = descriptor
	}
	descriptors := make([]ModelTestDescriptor, 0, len(descriptorsByNormalizedName))
	for _, descriptor := range descriptorsByNormalizedName {
		descriptors = append(descriptors, descriptor)
	}
	sort.Slice(descriptors, func(i, j int) bool {
		return descriptors[i].Name < descriptors[j].Name
	})
	return descriptors
}

// ModelTestDescriptors determines the model test descriptors of all tests with per-test
// execution data: the flakefinder reports of the last daysInThePast days are the primary
// source, the per-test-results documents at the given source data urls are the fallback for the
// tests that the reports do not cover.
//
// The flakefinder reports only contain the tests that failed at least once in the covered time
// window, so the fallback provides the execution data of the tests that never failed: over the
// typically much longer time window of the per-test-results documents. A test with data from
// both sources gets the value of the reports, the fallback only fills the gaps.
func ModelTestDescriptors(client *http.Client, org string, repo string, daysInThePast int, sourceDataURLs []string, now time.Time) ([]ModelTestDescriptor, error) {
	reports, err := FetchFlakefinderReports(client, org, repo, daysInThePast, now)
	if err != nil {
		return nil, err
	}
	flakinessValues, err := cannier.FlakinessFromReports(reports)
	if err != nil {
		return nil, err
	}
	primaryDescriptors := ModelTestDescriptorsFromFlakiness(flakinessValues)

	var records [][]string
	for _, sourceDataURL := range sourceDataURLs {
		sourceRecords, err := ExtractSourceRecords(client, sourceDataURL)
		if err != nil {
			return nil, err
		}
		records = append(records, sourceRecords...)
	}
	fallbackDescriptors, err := ModelTestDescriptorsFromRecords(records)
	if err != nil {
		return nil, err
	}

	return MergeModelTestDescriptors(primaryDescriptors, fallbackDescriptors), nil
}

// ExtractSourceRecords fetches the per-test-results document at the given url and returns its
// records without the header row
func ExtractSourceRecords(client *http.Client, sourceDataURL string) ([][]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Get(sourceDataURL)
	if err != nil {
		return nil, fmt.Errorf("could not fetch source data document %q: %w", sourceDataURL, err)
	}
	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			log.Error(err)
		}
	}(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http error %q while retrieving source doc %q received", resp.Status, sourceDataURL)
	}
	reader := csv.NewReader(resp.Body)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("could not parse source data document %q: %w", sourceDataURL, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("source data document %q contains no header row", sourceDataURL)
	}
	return records[1:], nil
}
