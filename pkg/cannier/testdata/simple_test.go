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

package main

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestDoesSomething(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "metrics suite")
}

var _ = Describe("simple", func() {

	When("does something is executed", func() {

		It("does not return an error", func() {
			Expect(DoesSomething()).To(BeNil())
			Expect(DoesSomething()).ToNot(HaveOccurred())
			ExpectWithOffset(1, DoesSomething()).Should(Succeed())
			Ω(DoesSomething()).Should(BeNil())
			Eventually(func() error {
				return DoesSomething()
			}).WithTimeout(1).Should(Succeed())
			Consistently(DoesSomething).Should(BeNil())

			if DoesSomething() != nil {
				for i := 0; i < 3; i++ {
					Expect(i).To(BeNumerically("<", 3))
				}
			}

			innerHelper := func() {
				Expect(DoesSomething()).To(BeNil())
			}
			innerHelper()
		})

	})

})
