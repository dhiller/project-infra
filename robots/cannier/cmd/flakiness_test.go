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
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"kubevirt.io/project-infra/pkg/cannier"
)

const (
	fakeOrg  = "fake-org"
	fakeRepo = "fake-repo"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func newFakeClient(respond func(*http.Request) (*http.Response, error)) *http.Client {
	return &http.Client{Transport: roundTripperFunc(respond)}
}

func newHTTPResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Status:     fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func readTestdata(filename string) string {
	content, err := os.ReadFile("testdata/" + filename)
	Expect(err).ToNot(HaveOccurred())
	return string(content)
}

var _ = Describe("flakiness", func() {

	fakeNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	When("flakefinder reports are fetched", func() {

		It("fetches the daily reports of the last days", func() {
			var requestedURLs []string
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				requestedURLs = append(requestedURLs, request.URL.String())
				return newHTTPResponse(http.StatusOK, readTestdata("flakefinder-report-sample.json")), nil
			})

			reports, err := FetchFlakefinderReports(client, fakeOrg, fakeRepo, 3, fakeNow)

			Expect(err).ToNot(HaveOccurred())
			Expect(reports).To(HaveLen(3))
			Expect(reports[0].Org).To(BeEquivalentTo("kubevirt"))
			Expect(reports[0].Data).To(HaveKey("[sig-compute] a flaky test"))
			Expect(requestedURLs).To(BeEquivalentTo([]string{
				"https://storage.googleapis.com/kubevirt-prow/reports/flakefinder/fake-org/fake-repo/flakefinder-2026-12-29-024h.json",
				"https://storage.googleapis.com/kubevirt-prow/reports/flakefinder/fake-org/fake-repo/flakefinder-2026-12-28-024h.json",
				"https://storage.googleapis.com/kubevirt-prow/reports/flakefinder/fake-org/fake-repo/flakefinder-2026-12-27-024h.json",
			}))
		})

		It("skips the days without a report", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				if strings.Contains(request.URL.String(), "2026-12-28") {
					return newHTTPResponse(http.StatusNotFound, ""), nil
				}
				return newHTTPResponse(http.StatusOK, readTestdata("flakefinder-report-sample.json")), nil
			})

			reports, err := FetchFlakefinderReports(client, fakeOrg, fakeRepo, 2, fakeNow)

			Expect(err).ToNot(HaveOccurred())
			Expect(reports).To(HaveLen(1))
		})

		It("errors when no report could be fetched at all", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusNotFound, ""), nil
			})

			_, err := FetchFlakefinderReports(client, fakeOrg, fakeRepo, 2, fakeNow)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("no flakefinder reports found"))
		})

		It("errors on an unexpected http status", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusInternalServerError, ""), nil
			})

			_, err := FetchFlakefinderReports(client, fakeOrg, fakeRepo, 2, fakeNow)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("500"))
		})

		It("fetches nothing without days in the past", func() {
			var requestCount int
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				requestCount++
				return newHTTPResponse(http.StatusOK, "{}"), nil
			})

			reports, err := FetchFlakefinderReports(client, fakeOrg, fakeRepo, 0, fakeNow)

			Expect(err).ToNot(HaveOccurred())
			Expect(reports).To(BeEmpty())
			Expect(requestCount).To(BeEquivalentTo(0))
		})

	})

	When("source records are extracted from per-test-results documents", func() {

		It("returns the records without the header row", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusOK, readTestdata("per-test-results-sample.csv")), nil
			})

			records, err := ExtractSourceRecords(client, "https://fake.source/data.csv")

			Expect(err).ToNot(HaveOccurred())
			Expect(records).To(HaveLen(5))
			Expect(records[0]).To(BeEquivalentTo([]string{"[sig-compute] a stable test", "10", "0"}))
		})

		It("errors when the document does not exist", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusNotFound, ""), nil
			})

			_, err := ExtractSourceRecords(client, "https://fake.source/data.csv")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("404"))
		})

		It("errors on a document that is no csv", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusOK, "no,csv\nonly one column"), nil
			})

			_, err := ExtractSourceRecords(client, "https://fake.source/data.csv")

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("could not parse"))
		})

	})

	When("model test descriptors are derived from per-test-results records", func() {

		It("aggregates the executions of all lanes per test and derives the classes", func() {
			records := [][]string{
				{"[sig-compute] a stable test", "10", "0"},
				{"[sig-compute] a stable test", "5", "0"},
				{"[sig-compute] a flaky test", "8", "3"},
				{"[sig-compute] an unstable test", "2", "2"},
				{"[sig-compute] a skipped test", "0", "0"},
			}

			descriptors, err := ModelTestDescriptorsFromRecords(records)

			Expect(err).ToNot(HaveOccurred())
			Expect(descriptors).To(HaveLen(3))
			Expect(descriptors[0].Name).To(BeEquivalentTo("[sig-compute] a flaky test"))
			Expect(descriptors[0].Executions).To(BeEquivalentTo(8))
			Expect(descriptors[0].Failures).To(BeEquivalentTo(3))
			Expect(descriptors[0].Flakiness).To(BeNumerically("~", 0.375, 1e-9))
			Expect(descriptors[0].Label).To(BeEquivalentTo(cannier.TestLabelFlaky))
			Expect(descriptors[1].Name).To(BeEquivalentTo("[sig-compute] a stable test"))
			Expect(descriptors[1].Executions).To(BeEquivalentTo(15))
			Expect(descriptors[1].Flakiness).To(BeEquivalentTo(0.0))
			Expect(descriptors[1].Label).To(BeEquivalentTo(cannier.TestLabelStable))
			Expect(descriptors[2].Name).To(BeEquivalentTo("[sig-compute] an unstable test"))
			Expect(descriptors[2].Flakiness).To(BeEquivalentTo(1.0))
			Expect(descriptors[2].Label).To(BeEquivalentTo(cannier.TestLabelUnstable))
		})

		It("errors on a record without execution and failure counts", func() {
			_, err := ModelTestDescriptorsFromRecords([][]string{{"[sig-compute] a test"}})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("misses the execution and failure counts"))
		})

		It("errors on a record with a non-numeric execution count", func() {
			_, err := ModelTestDescriptorsFromRecords([][]string{{"[sig-compute] a test", "much", "0"}})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("non-numeric execution count"))
		})

		It("errors on a record with a non-numeric failure count", func() {
			_, err := ModelTestDescriptorsFromRecords([][]string{{"[sig-compute] a test", "1", "many"}})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("non-numeric failure count"))
		})

	})

	When("model test descriptors are derived from flakiness values", func() {

		It("wraps the values in order", func() {
			testFlakiness, err := cannier.NewTestFlakiness("[sig-compute] a test", 4, 1)
			Expect(err).ToNot(HaveOccurred())

			descriptors := ModelTestDescriptorsFromFlakiness([]cannier.TestFlakiness{testFlakiness})

			Expect(descriptors).To(HaveLen(1))
			Expect(descriptors[0].TestFlakiness).To(BeEquivalentTo(testFlakiness))
		})

	})

	When("model test descriptors of two sources are merged", func() {

		It("lets the primary source win and fills the gaps from the fallback", func() {
			stableTest, err := cannier.NewTestFlakiness("[sig-compute] a stable test", 15, 0)
			Expect(err).ToNot(HaveOccurred())
			flakyTest, err := cannier.NewTestFlakiness("[sig-compute] a flaky test", 8, 3)
			Expect(err).ToNot(HaveOccurred())
			fallbackFlakyTest, err := cannier.NewTestFlakiness("[sig-compute] a flaky test", 100, 0)
			Expect(err).ToNot(HaveOccurred())
			unstableTest, err := cannier.NewTestFlakiness("[sig-compute] an unstable test", 2, 2)
			Expect(err).ToNot(HaveOccurred())

			merged := MergeModelTestDescriptors(
				[]ModelTestDescriptor{{TestFlakiness: flakyTest}},
				[]ModelTestDescriptor{{TestFlakiness: fallbackFlakyTest}, {TestFlakiness: stableTest}, {TestFlakiness: unstableTest}},
			)

			Expect(merged).To(HaveLen(3))
			Expect(merged[0].Name).To(BeEquivalentTo("[sig-compute] a flaky test"))
			Expect(merged[0].Executions).To(BeEquivalentTo(8))
			Expect(merged[0].Failures).To(BeEquivalentTo(3))
			Expect(merged[1].Name).To(BeEquivalentTo("[sig-compute] a stable test"))
			Expect(merged[1].Executions).To(BeEquivalentTo(15))
			Expect(merged[2].Name).To(BeEquivalentTo("[sig-compute] an unstable test"))
		})

		It("merges a quarantined test with its non-quarantined variant", func() {
			quarantinedTest, err := cannier.NewTestFlakiness("[sig-compute] [QUARANTINE] a test", 2, 1)
			Expect(err).ToNot(HaveOccurred())
			plainTest, err := cannier.NewTestFlakiness("[sig-compute] a test", 10, 0)
			Expect(err).ToNot(HaveOccurred())

			merged := MergeModelTestDescriptors(
				[]ModelTestDescriptor{{TestFlakiness: quarantinedTest}},
				[]ModelTestDescriptor{{TestFlakiness: plainTest}},
			)

			Expect(merged).To(HaveLen(1))
			Expect(merged[0].Name).To(BeEquivalentTo("[sig-compute] [QUARANTINE] a test"))
			Expect(merged[0].Executions).To(BeEquivalentTo(2))
			Expect(merged[0].Label).To(BeEquivalentTo(cannier.TestLabelFlaky))
		})

	})

	When("model test descriptors are determined from all sources", func() {

		It("derives the flakiness of the tests from the reports and the fallback", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				if strings.Contains(request.URL.String(), "flakefinder") {
					return newHTTPResponse(http.StatusOK, readTestdata("flakefinder-report-sample.json")), nil
				}
				return newHTTPResponse(http.StatusOK, readTestdata("per-test-results-sample.csv")), nil
			})

			descriptors, err := ModelTestDescriptors(client, fakeOrg, fakeRepo, 2, []string{"https://fake.source/data.csv"}, fakeNow)

			Expect(err).ToNot(HaveOccurred())
			Expect(descriptors).To(HaveLen(3))

			// the flaky test carries 4 executions per report, two reports were fetched
			Expect(descriptors[0].Name).To(BeEquivalentTo("[sig-compute] a flaky test"))
			Expect(descriptors[0].Executions).To(BeEquivalentTo(8))
			Expect(descriptors[0].Failures).To(BeEquivalentTo(2))
			Expect(descriptors[0].Label).To(BeEquivalentTo(cannier.TestLabelFlaky))

			// the stable test only exists in the fallback
			Expect(descriptors[1].Name).To(BeEquivalentTo("[sig-compute] a stable test"))
			Expect(descriptors[1].Executions).To(BeEquivalentTo(15))
			Expect(descriptors[1].Label).To(BeEquivalentTo(cannier.TestLabelStable))

			// the skipped test carries no execution data and is left out,
			// the unstable test only exists in the fallback
			Expect(descriptors[2].Name).To(BeEquivalentTo("[sig-compute] an unstable test"))
			Expect(descriptors[2].Label).To(BeEquivalentTo(cannier.TestLabelUnstable))
		})

		It("derives the classes from the fallback only without days in the past", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusOK, readTestdata("per-test-results-sample.csv")), nil
			})

			descriptors, err := ModelTestDescriptors(client, fakeOrg, fakeRepo, 0, []string{"https://fake.source/data.csv"}, fakeNow)

			Expect(err).ToNot(HaveOccurred())
			Expect(descriptors).To(HaveLen(3))
			Expect(descriptors[0].Name).To(BeEquivalentTo("[sig-compute] a flaky test"))
			Expect(descriptors[0].Executions).To(BeEquivalentTo(100))
			Expect(descriptors[0].Label).To(BeEquivalentTo(cannier.TestLabelStable))
		})

	})

	When("flakefinder report params are decoded", func() {

		It("decodes the per lane execution counts", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusOK, readTestdata("flakefinder-report-sample.json")), nil
			})

			report, err := fetchFlakefinderReport(client, "https://fake.source/report.json")

			Expect(err).ToNot(HaveOccurred())
			Expect(report).ToNot(BeNil())
			Expect(report.Headers).To(BeEquivalentTo([]string{"periodic-kubevirt-e2e-k8s-1.37-sig-compute"}))
			Expect(report.Data["[sig-compute] a flaky test"]).To(HaveKey("periodic-kubevirt-e2e-k8s-1.37-sig-compute"))
			Expect(report.Data["[sig-compute] a flaky test"]["periodic-kubevirt-e2e-k8s-1.37-sig-compute"].Succeeded).To(BeEquivalentTo(3))
			Expect(report.Data["[sig-compute] a flaky test"]["periodic-kubevirt-e2e-k8s-1.37-sig-compute"].Failed).To(BeEquivalentTo(1))
			Expect(report.Data["[sig-compute] a flaky test"]["periodic-kubevirt-e2e-k8s-1.37-sig-compute"].NonDeterministic).To(BeTrue())
		})

		It("returns no report and no error for a missing report", func() {
			client := newFakeClient(func(request *http.Request) (*http.Response, error) {
				return newHTTPResponse(http.StatusNotFound, ""), nil
			})

			report, err := fetchFlakefinderReport(client, "https://fake.source/report.json")

			Expect(err).ToNot(HaveOccurred())
			Expect(report).To(BeNil())
		})

	})

})
