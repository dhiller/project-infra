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
	"math"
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
			featureSet.HalsteadVolume = calculateHalsteadVolume(test.Test())
			return nil
		},
		calculateMaintainability,
	}, nil
}

// calculateMaintainability calculates the maintainability index of the test
// code from the already extracted features, using the classic SEI formula
// without the comment term: MI = 171 - 5.2*ln(V) - 0.23*CC - 16.2*ln(LOC),
// with V the Halstead volume, CC the cyclomatic complexity and LOC the lines
// of code of the test. The result is scaled to the range 0 to 100 and clamped
// at 0. V and LOC are clamped to at least 1 to keep the logarithm defined.
// This extractor must run after the ones filling HalsteadVolume,
// CyclomaticComplexity and TestLinesOfCode.
func calculateMaintainability(featureSet *FeatureSet) error {
	volume := math.Max(featureSet.HalsteadVolume, 1)
	linesOfCode := math.Max(float64(featureSet.TestLinesOfCode), 1)
	maintainabilityIndex := 171 - 5.2*math.Log(volume) - 0.23*float64(featureSet.CyclomaticComplexity) - 16.2*math.Log(linesOfCode)
	featureSet.Maintainability = math.Max(maintainabilityIndex*100/171, 0)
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

// calculateCyclomaticComplexity calculates the cyclomatic complexity of the
// given node as one plus the number of decision points in its code, following
// the definition of gocyclo: if, for and range statements, case clauses
// (including the cases of a select statement) and the boolean operators && and
// || each count as one decision point. The switch statement itself does not
// count, only its cases do.
func calculateCyclomaticComplexity(node ast.Node) int {
	complexity := 1
	ast.Inspect(node, func(n ast.Node) bool {
		switch expr := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			complexity++
		case *ast.BinaryExpr:
			if expr.Op == token.LAND || expr.Op == token.LOR {
				complexity++
			}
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

// calculateHalsteadVolume calculates the Halstead volume of the code of the
// given node as V = N * log2(n), where N is the total number of operator and
// operand occurrences and n the number of distinct operators and operands.
//
// Operators are the binary, unary, assignment and increment operators, the
// keywords that control the program flow (if, for, range, switch, case,
// select, go, defer, return, break, continue, fallthrough, goto, func, chan,
// map, struct, interface, var, const, type), the ... operator and the name of
// every called function. Operands are identifiers and literals; identifiers
// serving as call operators are not counted as operands. Punctuation like
// brackets, commas, colons and dots is not counted.
func calculateHalsteadVolume(node ast.Node) float64 {
	operators, operands := halsteadOperatorsAndOperands(node)
	length := 0
	for _, count := range operators {
		length += count
	}
	for _, count := range operands {
		length += count
	}
	vocabulary := len(operators) + len(operands)
	if vocabulary == 0 {
		return 0
	}
	return float64(length) * math.Log2(float64(vocabulary))
}

// halsteadOperatorsAndOperands counts the operator and operand occurrences in
// the code of the given node, keyed by operator respective operand name.
func halsteadOperatorsAndOperands(node ast.Node) (operators map[string]int, operands map[string]int) {
	calleePositions := callCalleePositions(node)
	return countHalsteadOperators(node), countHalsteadOperands(node, calleePositions)
}

// callCalleePositions returns the positions of the identifiers that serve as
// call operators, so that they are not counted as operands as well.
func callCalleePositions(node ast.Node) map[token.Pos]bool {
	calleePositions := make(map[token.Pos]bool)
	ast.Inspect(node, func(n ast.Node) bool {
		callExpr, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := callExpr.Fun.(type) {
		case *ast.Ident:
			calleePositions[fun.Pos()] = true
		case *ast.SelectorExpr:
			calleePositions[fun.Sel.Pos()] = true
		}
		return true
	})
	return calleePositions
}

// countHalsteadOperators counts the operator occurrences in the code of the
// given node, keyed by operator name.
func countHalsteadOperators(node ast.Node) map[string]int {
	operators := make(map[string]int)
	ast.Inspect(node, func(n ast.Node) bool {
		switch expr := n.(type) {
		case *ast.BinaryExpr:
			operators[expr.Op.String()]++
		case *ast.UnaryExpr:
			operators[expr.Op.String()]++
		case *ast.StarExpr:
			operators["*"]++
		case *ast.IncDecStmt:
			operators[expr.Tok.String()]++
		case *ast.AssignStmt:
			operators[expr.Tok.String()]++
		case *ast.IfStmt:
			operators["if"]++
		case *ast.ForStmt:
			operators["for"]++
		case *ast.RangeStmt:
			operators["for"]++
			operators["range"]++
			if expr.Key != nil {
				operators[expr.Tok.String()]++
			}
		case *ast.SwitchStmt:
			operators["switch"]++
		case *ast.TypeSwitchStmt:
			operators["switch"]++
		case *ast.CaseClause:
			operators["case"]++
		case *ast.SelectStmt:
			operators["select"]++
		case *ast.CommClause:
			operators["case"]++
		case *ast.GoStmt:
			operators["go"]++
		case *ast.DeferStmt:
			operators["defer"]++
		case *ast.ReturnStmt:
			operators["return"]++
		case *ast.BranchStmt:
			operators[expr.Tok.String()]++
		case *ast.SendStmt:
			operators["<-"]++
		case *ast.FuncType:
			operators["func"]++
		case *ast.ChanType:
			operators["chan"]++
		case *ast.MapType:
			operators["map"]++
		case *ast.StructType:
			operators["struct"]++
		case *ast.InterfaceType:
			operators["interface"]++
		case *ast.GenDecl:
			operators[expr.Tok.String()]++
		case *ast.Ellipsis:
			operators["..."]++
		case *ast.CallExpr:
			operators[callOperatorName(expr.Fun)]++
		}
		return true
	})
	return operators
}

// countHalsteadOperands counts the operand occurrences in the code of the
// given node, keyed by operand name. Identifiers at the given callee positions
// are skipped, they count as call operators.
func countHalsteadOperands(node ast.Node, calleePositions map[token.Pos]bool) map[string]int {
	operands := make(map[string]int)
	ast.Inspect(node, func(n ast.Node) bool {
		switch expr := n.(type) {
		case *ast.Ident:
			if !calleePositions[expr.Pos()] {
				operands[expr.Name]++
			}
		case *ast.BasicLit:
			operands[expr.Value]++
		}
		return true
	})
	return operands
}

// callOperatorName returns the Halstead operator name for the callee of a call
// expression: the function name for plain and selector calls, "call" for
// anything else.
func callOperatorName(fun ast.Expr) string {
	switch callee := fun.(type) {
	case *ast.Ident:
		return callee.Name
	case *ast.SelectorExpr:
		return callee.Sel.Name
	default:
		return "call"
	}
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
