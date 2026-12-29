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
	"go/token"
	"regexp"
	"strings"

	"kubevirt.io/project-infra/pkg/ginkgo"
)

func getStaticAnalysisExtractors(test *ginkgo.SourceTestDescriptor) ([]featureExtractor, error) {

	return []featureExtractor{
		func(featureSet *FeatureSet) error { featureSet.ASTDepth = calculateASTDepth(test.Test()); return nil },
		func(featureSet *FeatureSet) error {
			featureSet.Assertions = countAssertions(test.Test())
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.CyclomaticComplexity = calculateCyclomaticComplexity(test.Test())
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.ExternalModules = countExternalModules(test.File())
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.TestLinesOfCode = countLinesOfCode(test.Test(), test.FileSet())
			return nil
		},
		func(featureSet *FeatureSet) error {
			featureSet.HalsteadVolume = calculateHalsteadVolume(test.FileCode())
			return nil
		},
		calculateMaintainability,
	}, nil
}

// calculateMaintainability calculates FeatureSet.Maintainability
// TODO: stubbed
func calculateMaintainability(featureSet *FeatureSet) error {
	featureSet.Maintainability = 0.0
	return nil
}

type maxDepthCapture struct {
	maxDepth int
}

func (c *maxDepthCapture) updateIfGreater(depth int) {
	if depth > c.maxDepth {
		c.maxDepth = depth
	}
}

type astVisitor struct {
	depth int
	*maxDepthCapture
}

func (v *astVisitor) Visit(node ast.Node) ast.Visitor {
	if node == nil {
		return nil
	}
	childDepth := v.depth + 1
	v.maxDepthCapture.updateIfGreater(childDepth)
	w := &astVisitor{depth: childDepth, maxDepthCapture: v.maxDepthCapture}
	return w
}

// calculateASTDepth calculates the maximum AST depth.
func calculateASTDepth(node ast.Node) int {
	visitor := &astVisitor{depth: 0, maxDepthCapture: &maxDepthCapture{maxDepth: 0}}
	ast.Walk(visitor, node)
	return visitor.maxDepthCapture.maxDepth
}

// gomegaAssertionFunctions holds the gomega functions that start an assertion
// chain. The kubevirt e2e tests dot-import gomega, so these functions appear
// as plain identifiers in the test code.
var gomegaAssertionFunctions = map[string]bool{
	"Expect":                 true,
	"ExpectWithOffset":       true,
	"Eventually":             true,
	"EventuallyWithOffset":   true,
	"Consistently":           true,
	"ConsistentlyWithOffset": true,
	"Ω":                      true,
}

// countAssertions counts the number of gomega assertion statements in the code
// of the given test node: every call to a gomega assertion entry point
// (Expect, ExpectWithOffset, Eventually, EventuallyWithOffset, Consistently,
// ConsistentlyWithOffset, Ω) counts as one assertion, no matter how many
// matchers are chained to it. Assertions in helpers outside the test node are
// deliberately not counted, mirroring the per-test-case view of the CANNIER
// paper.
func countAssertions(node ast.Node) int {
	count := 0
	ast.Inspect(node, func(n ast.Node) bool {
		callExpr, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		ident, ok := callExpr.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		if gomegaAssertionFunctions[ident.Name] {
			count++
		}
		return true
	})
	return count
}

// calculateCyclomaticComplexity calculates cyclomatic complexity.
func calculateCyclomaticComplexity(node ast.Node) int {
	// TODO: replace with gocyclo call
	complexity := 1
	ast.Inspect(node, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.CaseClause:
			complexity++
		}
		return true
	})
	return complexity
}

// countExternalModules counts the imports of the test file that do not belong
// to the Go standard library. Go scopes imports to the file, so the file's
// imports are the closest analog of the modules the test case uses.
func countExternalModules(node ast.Node) int {
	count := 0
	ast.Inspect(node, func(n ast.Node) bool {
		if imp, ok := n.(*ast.ImportSpec); ok {
			if isExternalModule(strings.Trim(imp.Path.Value, `"`)) {
				count++
			}
		}
		return true
	})
	return count
}

// isExternalModule reports whether the import path belongs to a module outside
// the Go standard library. Standard library paths like "fmt" or "go/ast" have
// a first path element without a dot, module paths like
// "github.com/onsi/gomega" or "k8s.io/apimachinery" do.
func isExternalModule(importPath string) bool {
	firstSegment, _, _ := strings.Cut(importPath, "/")
	return strings.Contains(firstSegment, ".")
}

// calculateHalsteadVolume calculates Halstead volume
// TODO: stubbed with a simple formula
func calculateHalsteadVolume(code string) float64 {
	// Simple example using unique operators and operands
	operators := regexp.MustCompile(`[+\-*/%=&|<>!]`).FindAllString(code, -1)
	operands := regexp.MustCompile(`\b\w+\b`).FindAllString(code, -1)
	n1 := len(operators)
	n2 := len(operands)
	N := n1 + n2
	n := len(unique(operators)) + len(unique(operands))
	if n == 0 {
		return 0
	}
	return float64(N) * (float64(n) / float64(n1+n2))
}

// countLinesOfCode counts the number of source lines the given node spans, from
// the line the node starts on to the line the node ends on. Passing the test
// node of a ginkgo test yields the lines of code of that test case only, shared
// container code like BeforeEach blocks is not part of the node and therefore
// not counted.
func countLinesOfCode(node ast.Node, fileSet *token.FileSet) int {
	startLine := fileSet.Position(node.Pos()).Line
	endLine := fileSet.Position(node.End()).Line
	return endLine - startLine + 1
}

// unique returns a unique slice of strings.
func unique(input []string) []string {
	keys := make(map[string]bool)
	list := []string{}
	for _, entry := range input {
		if _, value := keys[entry]; !value {
			keys[entry] = true
			list = append(list, entry)
		}
	}
	return list
}
