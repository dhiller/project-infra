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
	"fmt"
	"net/http"
	"os"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"kubevirt.io/project-infra/pkg/cannier"
	"kubevirt.io/project-infra/pkg/ginkgo"
)

var (
	testSourcePath       *string
	outputBinaryFilepath *string
	outputErrorFilepath  *string
	onlyTestSubset       *bool
)

// generateModelCmd represents the generate command
var generateModelCmd = &cobra.Command{
	Use:   "model",
	Short: "generate model generates the random forest model from a set of test cases",
	Long: `generate model generates the random forest model from a set of test cases

It determines the classes of the tests from the per-test flakiness data: the
flakefinder reports of the last days-in-the-past days are the primary data
source, the per-test-results documents at the source-data-urls are the
fallback for the tests that the reports do not cover. It then uses the test
names to extract the feature vectors, creates the dataset for the model,
trains the model and stores the model as a serialized blob to given path.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		modelLog := log.WithField("cmd", "model")

		modelData, err := GenerateModelData(modelLog)
		if err != nil {
			return err
		}

		startTime := time.Now()
		logElapsedTime := func(e *log.Entry) *log.Entry {
			return e.WithField("elapsed", fmt.Sprintf("%v", time.Since(startTime)))
		}

		logElapsedTime(modelLog).Infof("boruta")
		importantFeatures, mapOfFeatures := modelData.Boruta()
		log.Infof("important features:\n\t%v, map of features:\n\t%v", importantFeatures, mapOfFeatures)

		forest := modelData.Model()

		logElapsedTime(modelLog).Infof("training model")
		forest.Train(1000)

		logElapsedTime(modelLog).Infof("storing model data")
		err = modelData.Store(*outputBinaryFilepath)
		if err != nil {
			return err
		}

		logElapsedTime(modelLog).Infof("loading model data")
		storedDataModel, err := Load(*outputBinaryFilepath)
		if err != nil {
			return err
		}

		model := storedDataModel.Model()
		model.Train(1000)

		return nil
	},
}

func init() {
	generateCmd.AddCommand(generateModelCmd)

	testSourcePath = generateModelCmd.Flags().StringP("test-source-path", "t", "../kubevirt/tests", "Help message for toggle")
	outputBinaryFilepath = generateModelCmd.Flags().StringP("output-binary-filepath", "o", defaultModelFilepath, "output path for binary file to write model data to")
	outputErrorFilepath = generateModelCmd.Flags().StringP("output-error-filepath", "e", defaultErrorFilepath, "output path for error file")
	onlyTestSubset = generateModelCmd.Flags().Bool("test-subset", false, "Help message for toggle")
}

type DescriptorError struct {
	TestName string `json:"test_name"`
	Error    error  `json:"error"`
}

func GenerateModelData(modelLog *log.Entry) (*ModelData, error) {
	modelLog.Infof("fetching test data")

	// determine the classes of the tests from the per-test flakiness data
	descriptors, err := ModelTestDescriptors(http.DefaultClient, *generateOrg, *generateRepo, *generateDaysInThePast, *generateSourceDataURLs, time.Now())
	if err != nil {
		return nil, err
	}
	if *onlyTestSubset && len(descriptors) > 20 {
		descriptors = descriptors[:20]
	}

	// attach file names, then extract the feature vectors
	descriptorErrors := make([]DescriptorError, 0)
	dataSourcesByName := make(map[string]TestDataPool)
	for _, descriptor := range descriptors {
		logTest := modelLog.WithField("test", descriptor.Name)
		if ginkgo.HasTestId(descriptor.Name) {
			logTest.Infof("fetching data for test %q by id", descriptor.Name)
			testFileName, err := ginkgo.FindTestFileById(descriptor.Name, *testSourcePath)
			if err != nil {
				descriptorErrors = append(descriptorErrors, DescriptorError{descriptor.Name, err})
				continue
			}
			testDescriptor, err := ginkgo.NewTestDescriptorForID(descriptor.Name, testFileName)
			if err != nil {
				descriptorErrors = append(descriptorErrors, DescriptorError{descriptor.Name, err})
				continue
			}
			logTest.Infof("extracting feature vector for test %q", descriptor.Name)
			features, err := cannier.ExtractFeatures(testDescriptor)
			if err != nil {
				return nil, err
			}
			dataSourcesByName[descriptor.Name] = TestDataPool{
				ModelTestDescriptor: descriptor,
				testFileName:        testFileName,
				Features:            features,
			}
		} else {
			logTest.Infof("fetching data for test %q by name", descriptor.Name)
			testFileName, err := ginkgo.FindTestFileByName(descriptor.Name, *testSourcePath)
			if err != nil {
				descriptorErrors = append(descriptorErrors, DescriptorError{descriptor.Name, err})
				continue
			}
			testDescriptor, err := ginkgo.NewTestDescriptorForName(descriptor.Name, testFileName)
			if err != nil {
				descriptorErrors = append(descriptorErrors, DescriptorError{descriptor.Name, err})
				continue
			}
			logTest.Infof("extracting feature vector for test %q", descriptor.Name)
			features, err := cannier.ExtractFeatures(testDescriptor)
			if err != nil {
				return nil, err
			}
			dataSourcesByName[descriptor.Name] = TestDataPool{
				ModelTestDescriptor: descriptor,
				testFileName:        testFileName,
				Features:            features,
			}
		}
	}
	if len(descriptorErrors) > 0 {
		log.Warnf("while retrieving test data %d errors occurred", len(descriptorErrors))
		errFile, err := os.Create(*outputErrorFilepath)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := errFile.Close()
			if err != nil {
				log.Errorf("failed to close error file %q: %v", *outputErrorFilepath, err)
			}
		}()
		err = json.NewEncoder(errFile).Encode(&descriptorErrors)
		if err != nil {
			return nil, err
		}
	}

	// generate model from data
	modelData := &ModelData{}
	log.Infof("generating model data")
	for _, ds := range dataSourcesByName {
		modelData.Append(ds.Features.AsFloatVector(), int(ds.ModelTestDescriptor.Label))
	}
	return modelData, nil
}
