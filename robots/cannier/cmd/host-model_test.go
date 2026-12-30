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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	randomforest "github.com/malaschitz/randomForest"
	"kubevirt.io/project-infra/pkg/cannier"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("host", func() {

	When("request data serialization", func() {

		It("deserialize works", func() {
			var requestData *RequestData
			open, err := os.Open("testdata/cannier-featureset.json")
			Expect(err).ToNot(HaveOccurred())
			err = json.NewDecoder(open).Decode(&requestData)
			Expect(err).ToNot(HaveOccurred())
		})

		It("serialize works", func() {
			requestData := &RequestData{
				Features: &cannier.FeatureSet{
					ASTDepth:             0,
					Assertions:           0,
					CyclomaticComplexity: 0,
					TestLinesOfCode:      0,
					ExternalModules:      0,
					HalsteadVolume:       0,
					Maintainability:      0,
					ReadCount:            0,
					WriteCount:           0,
					MaxMemory:            0,
					ContextSwitches:      0,
					MaxThreads:           0,
					MaxChildren:          0,
					RunTime:              0,
					WaitTime:             0,
					CoveredLines:         0,
					SourceCoveredLines:   0,
					CoveredChanges:       0,
				},
			}
			temp, err := os.CreateTemp("", "host-model_test*.json")
			Expect(err).ToNot(HaveOccurred())
			err = json.NewEncoder(temp).Encode(&requestData)
			Expect(err).ToNot(HaveOccurred())
		})

	})

	When("a voting handler serves a prediction request", func() {

		newForestWithLeafVotes := func(leafVotes ...[]float64) randomforest.Forest {
			trees := make([]randomforest.Tree, 0, len(leafVotes))
			for _, leafVotes := range leafVotes {
				trees = append(trees, randomforest.Tree{
					Root: randomforest.Branch{
						IsLeaf:    true,
						LeafValue: leafVotes,
					},
				})
			}
			return randomforest.Forest{
				Trees:   trees,
				NTrees:  len(trees),
				Classes: len(leafVotes[0]),
			}
		}

		requestWithFeatures := func() *http.Request {
			requestBody := `{"features": {"ast_depth": 1, "assertions": 1}}`
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(requestBody))
			return request
		}

		It("returns the class probabilities with their labels and the prediction", func() {
			handler := &votingHandler{model: newForestWithLeafVotes(
				[]float64{1, 0, 0},
				[]float64{1, 0, 0},
			)}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, requestWithFeatures())

			Expect(recorder.Code).To(BeEquivalentTo(http.StatusOK))
			responseData := ResponseData{}
			err := json.NewDecoder(recorder.Body).Decode(&responseData)
			Expect(err).ToNot(HaveOccurred())
			Expect(responseData.ClassLabels).To(BeEquivalentTo([]string{"Stable", "Flaky", "Unstable"}))
			Expect(responseData.Probabilities).To(BeEquivalentTo([]float64{1, 0, 0}))
			Expect(responseData.Prediction).To(BeEquivalentTo("Stable"))
		})

		It("returns the shares of the trees per class as the probabilities", func() {
			handler := &votingHandler{model: newForestWithLeafVotes(
				[]float64{1, 0, 0},
				[]float64{0, 1, 0},
			)}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, requestWithFeatures())

			Expect(recorder.Code).To(BeEquivalentTo(http.StatusOK))
			responseData := ResponseData{}
			err := json.NewDecoder(recorder.Body).Decode(&responseData)
			Expect(err).ToNot(HaveOccurred())
			Expect(responseData.Probabilities).To(BeEquivalentTo([]float64{0.5, 0.5, 0}))
			// a tie goes to the first and therefore least flaky class
			Expect(responseData.Prediction).To(BeEquivalentTo("Stable"))
		})

		It("labels the classes of a model that was only trained on two classes", func() {
			handler := &votingHandler{model: newForestWithLeafVotes(
				[]float64{0, 1},
			)}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, requestWithFeatures())

			Expect(recorder.Code).To(BeEquivalentTo(http.StatusOK))
			responseData := ResponseData{}
			err := json.NewDecoder(recorder.Body).Decode(&responseData)
			Expect(err).ToNot(HaveOccurred())
			Expect(responseData.ClassLabels).To(BeEquivalentTo([]string{"Stable", "Flaky"}))
			Expect(responseData.Probabilities).To(BeEquivalentTo([]float64{0, 1}))
			Expect(responseData.Prediction).To(BeEquivalentTo("Flaky"))
		})

		It("rejects a request with a broken body", func() {
			handler := &votingHandler{model: newForestWithLeafVotes([]float64{1, 0, 0})}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("no json")))

			Expect(recorder.Code).To(BeEquivalentTo(http.StatusBadRequest))
		})

	})

	When("the prediction is derived from the class probabilities", func() {

		It("returns the class with the highest probability", func() {
			Expect(predictionFromProbabilities([]string{"Stable", "Flaky", "Unstable"}, []float64{0.2, 0.7, 0.1})).To(BeEquivalentTo("Flaky"))
			Expect(predictionFromProbabilities([]string{"Stable", "Flaky", "Unstable"}, []float64{0.2, 0.1, 0.7})).To(BeEquivalentTo("Unstable"))
		})

		It("returns the first class on a tie", func() {
			Expect(predictionFromProbabilities([]string{"Stable", "Flaky", "Unstable"}, []float64{0.5, 0.5, 0})).To(BeEquivalentTo("Stable"))
		})

		It("returns no prediction without probabilities", func() {
			Expect(predictionFromProbabilities(nil, nil)).To(BeEquivalentTo(""))
		})

	})

	When("the class labels are derived from the class probabilities", func() {

		It("returns all labels", func() {
			Expect(classLabelsForProbabilities([]float64{1, 0, 0})).To(BeEquivalentTo([]string{"Stable", "Flaky", "Unstable"}))
		})

		It("returns only as many labels as probabilities exist", func() {
			Expect(classLabelsForProbabilities([]float64{1, 0})).To(BeEquivalentTo([]string{"Stable", "Flaky"}))
		})

	})

})
