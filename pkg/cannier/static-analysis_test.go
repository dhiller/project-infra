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
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"kubevirt.io/project-infra/pkg/ginkgo"
)

func TestStaticAnalysis(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "metrics suite")
}

var _ = Describe("static analysis", func() {
	When("ast depth is calculated for a simple test file", func() {

		var file *ast.File

		BeforeEach(func() {

			const testFilename = "testdata/simple_test.go"

			fs := token.NewFileSet()
			var err error
			file, err = parser.ParseFile(fs, testFilename, nil, parser.ParseComments)
			if err != nil {
				panic(err)
			}
		})

		It("computes a value greater zero", func() {
			astDepth := calculateASTDepth(file)
			Expect(astDepth).To(BeNumerically(">", 0))
		})

	})

	When("assertions are counted on a ginkgo test", func() {

		var test *ginkgo.SourceTestDescriptor

		BeforeEach(func() {
			var err error
			test, err = ginkgo.NewTestDescriptorForName("simple does something is executed does not return an error", "testdata/simple_test.go")
			Expect(err).ToNot(HaveOccurred())
		})

		It("counts every gomega assertion entry point exactly once", func() {
			Expect(countAssertions(test.Test())).To(BeEquivalentTo(8))
		})

		It("counts no assertions on nodes without gomega calls", func() {
			funcDecl, _, err := parseFuncBody(`func f() {
				fmt.Println("Expect")
			}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(countAssertions(funcDecl)).To(BeEquivalentTo(0))
		})

		It("counts no assertions on dotted calls that look like gomega", func() {
			funcDecl, _, err := parseFuncBody(`func f() {
				lib.Expect(1)
			}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(countAssertions(funcDecl)).To(BeEquivalentTo(0))
		})

		It("counts the lines of code the test node spans", func() {
			Expect(countLinesOfCode(test.Test(), test.FileSet())).To(BeEquivalentTo(21))
		})

		It("counts a single line of code for a single line node", func() {
			funcDecl, fileSet, err := parseFuncBody(`func f() { x := 1; _ = x }`)
			Expect(err).ToNot(HaveOccurred())
			Expect(countLinesOfCode(funcDecl.Body, fileSet)).To(BeEquivalentTo(1))
		})

		It("counts every line of a multi line node", func() {
			funcDecl, fileSet, err := parseFuncBody(`func f() {
	x := 1
	_ = x
}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(countLinesOfCode(funcDecl.Body, fileSet)).To(BeEquivalentTo(4))
		})

		It("counts only non-standard imports as external modules", func() {
			file, err := parser.ParseFile(token.NewFileSet(), "test.go", `package test

import (
	"fmt"
	"go/ast"

	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/resource"
	"kubevirt.io/project-infra/pkg/cannier"
	"golang.org/x/text/width"
)`, 0)
			Expect(err).ToNot(HaveOccurred())
			Expect(countExternalModules(file)).To(BeEquivalentTo(4))
		})

		It("counts no external modules without imports", func() {
			file, err := parser.ParseFile(token.NewFileSet(), "test.go", `package test`, 0)
			Expect(err).ToNot(HaveOccurred())
			Expect(countExternalModules(file)).To(BeEquivalentTo(0))
		})

		It("calculates zero halstead volume for empty code", func() {
			funcDecl, _, err := parseFuncBody(`func f() {}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(calculateHalsteadVolume(funcDecl.Body)).To(BeEquivalentTo(0))
		})

		It("calculates the halstead volume from operators and operands", func() {
			// operators: :=, +, return (3 distinct, 4 occurrences)
			// operands: x, 1, y, 2 (4 distinct, 6 occurrences)
			// volume: (4 + 6) * log2(3 + 4)
			funcDecl, _, err := parseFuncBody(`func f() {
	x := 1
	y := x + 2
	return y
}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(calculateHalsteadVolume(funcDecl.Body)).To(BeNumerically("~", 10*math.Log2(7), 0.001))
		})

		It("counts function names as operators and their arguments as operands", func() {
			// operators: g, Expect, To, BeNil (4 distinct, 4 occurrences)
			// operands: x (1 distinct, 1 occurrence)
			// volume: 5 * log2(5)
			funcDecl, _, err := parseFuncBody(`func f() {
	g(Expect(x).To(BeNil()))
}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(calculateHalsteadVolume(funcDecl.Body)).To(BeNumerically("~", 5*math.Log2(5), 0.001))
		})

		It("counts repeated operators and operands once for the vocabulary", func() {
			// operators: :=, =, + (3 distinct, 5 occurrences)
			// operands: x, 1, 2 (3 distinct, 8 occurrences)
			// volume: (5 + 8) * log2(3 + 3)
			funcDecl, _, err := parseFuncBody(`func f() {
	x := 1
	x = x + x
	x = x + 2
}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(calculateHalsteadVolume(funcDecl.Body)).To(BeNumerically("~", 13*math.Log2(6), 0.001))
		})

		It("calculates a halstead volume greater zero on the test node", func() {
			Expect(calculateHalsteadVolume(test.Test())).To(BeNumerically(">", 0))
		})

		It("calculates cyclomatic complexity from decision points", func() {
			// one base + if + && + range + case + case
			funcDecl, _, err := parseFuncBody(`func f(items []string, b bool) {
	if b && len(items) > 0 {
	}
	for i := range items {
		_ = i
	}
	switch {
	case b:
	case !b:
	}
}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(calculateCyclomaticComplexity(funcDecl.Body)).To(BeEquivalentTo(6))
		})

		It("counts select cases as decision points", func() {
			funcDecl, _, err := parseFuncBody(`func f(a, b chan int) {
	select {
	case <-a:
	case <-b:
	}
}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(calculateCyclomaticComplexity(funcDecl.Body)).To(BeEquivalentTo(3))
		})

		It("counts switch cases but not the switch itself", func() {
			funcDecl, _, err := parseFuncBody(`func f(x string) {
	switch x {
	case "a":
	case "b":
	default:
	}
}`)
			Expect(err).ToNot(HaveOccurred())
			Expect(calculateCyclomaticComplexity(funcDecl.Body)).To(BeEquivalentTo(4))
		})

		It("calculates the cyclomatic complexity of the test node", func() {
			// one base + if + for
			Expect(calculateCyclomaticComplexity(test.Test())).To(BeEquivalentTo(3))
		})

		It("calculates the maintainability index from volume, complexity and size", func() {
			featureSet := &FeatureSet{HalsteadVolume: 100, CyclomaticComplexity: 10, TestLinesOfCode: 50}
			err := calculateMaintainability(featureSet)
			Expect(err).ToNot(HaveOccurred())
			Expect(featureSet.Maintainability).To(BeNumerically("~", 47.59, 0.01))
		})

		It("calculates a maintainability index of 100 for the smallest test", func() {
			featureSet := &FeatureSet{HalsteadVolume: 1, CyclomaticComplexity: 0, TestLinesOfCode: 1}
			err := calculateMaintainability(featureSet)
			Expect(err).ToNot(HaveOccurred())
			Expect(featureSet.Maintainability).To(BeNumerically("~", 100.0, 0.01))
		})

		It("clamps the maintainability index of unmanageable tests at zero", func() {
			featureSet := &FeatureSet{HalsteadVolume: 1e15, CyclomaticComplexity: 100000, TestLinesOfCode: 1e9}
			err := calculateMaintainability(featureSet)
			Expect(err).ToNot(HaveOccurred())
			Expect(featureSet.Maintainability).To(BeEquivalentTo(0))
		})

		It("calculates a maintainability index greater zero on the test node features", func() {
			featureSet := &FeatureSet{
				HalsteadVolume:       calculateHalsteadVolume(test.Test()),
				CyclomaticComplexity: calculateCyclomaticComplexity(test.Test()),
				TestLinesOfCode:      countLinesOfCode(test.Test(), test.FileSet()),
			}
			err := calculateMaintainability(featureSet)
			Expect(err).ToNot(HaveOccurred())
			Expect(featureSet.Maintainability).To(BeNumerically(">", 0))
			Expect(featureSet.Maintainability).To(BeNumerically("<=", 100))
		})

	})
})

func parseFuncBody(source string) (*ast.FuncDecl, *token.FileSet, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "test.go", "package test\n"+source, 0)
	if err != nil {
		return nil, nil, err
	}
	return file.Decls[0].(*ast.FuncDecl), fileSet, nil
}
