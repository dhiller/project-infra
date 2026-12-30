# CANNIER

Implementation of a feature set extraction as described in the [CANNIER] paper.

## Table 1: The 18 features measured by pytest-CANNIER.<sup>[CANNIER] p. 9</sup>

| Number | Name                  | Description                                                                       |
|--------|-----------------------|-----------------------------------------------------------------------------------|
| 1      | Read Count            | Number of times the filesystem had to perform input                               |
| 2      | Write Count           | Number of times the filesystem had to perform output                              |
| 3      | Run Time              | Elapsed wall-clock time of the whole test case execution.                         |
| 4      | Wait Time             | Elapsed wall-clock time spent waiting for input/output operations to complete.    |
| 5      | Context Switches      | Number of voluntary context switches.                                             |
| 6      | Covered Lines         | Number of lines covered.                                                          |
| 7      | Source Covered Lines  | Number of lines covered that are not part of test cases.                          |
| 8      | Covered Changes       | Total number of times each covered line has been modified in the last 75 commits. |
| 9      | Max. Threads          | Peak number of concurrently running threads.                                      |
| 10     | Max. Children         | Peak number of concurrently running child processes.                              |
| 11     | Max. Memory           | Peak memory usage.                                                                |
| 12     | AST Depth             | Maximum depth of nested program statements in the test case code.                 |
| 13     | Assertions            | Number of assertion statements in the test case code.                             |
| 14     | External Modules      | Number of non-standard modules (i.e., libraries) used by the test case.           |
| 15     | Halstead Volume       | A measure of the size of an algorithm’s implementation [21, 57, 59].              |
| 16     | Cyclomatic Complexity | Number of branches in the test case code [39, 57, 59].                            |
| 17     | Test Lines of Code    | Number of lines in the test case code [57, 59].                                   |
| 18     | Maintainability       | A measure of how easy the test case code is to support and modify [19, 71].       |

## Implementation

The static analysis features (12, 13, 14, 15, 16, 17, 18) are computed on the
AST node of the `It` block that `pkg/ginkgo.SourceTestDescriptor.Test()`
resolves, so every feature describes the test case only, not the whole test
file. Shared container code like `BeforeEach` blocks is deliberately not part
of the values.

* **Assertions** counts the calls to a gomega assertion entry point
  (`Expect`, `ExpectWithOffset`, `Eventually`, `EventuallyWithOffset`,
  `Consistently`, `ConsistentlyWithOffset` and the `Ω` alias); every assertion
  chain counts exactly once, no matter how many matchers are chained to it.
* **AST Depth** is the maximum nesting depth of the AST of the test node.
* **Cyclomatic Complexity** is one plus the number of decision points, following
  the definition of gocyclo: `if`, `for` and `range` statements, `case` clauses
  (including those of a `select` statement) and the boolean operators `&&` and
  `||`. The `switch` statement itself does not count, only its cases do.
* **Test Lines of Code** is the number of source lines the test node spans.
* **External Modules** counts the imports of the test file that do not belong
  to the Go standard library, that is the import paths whose first segment
  contains a dot. Go scopes imports to the file, so the file's imports are the
  closest analog of the modules the test case uses.
* **Halstead Volume** is `V = N * log2(n)` with `N` the total number of
  operator and operand occurrences and `n` the number of distinct operators and
  operands. Operators are the binary, unary, assignment and increment
  operators, the control flow keywords (`if`, `for`, `range`, `switch`, `case`,
  `select`, `go`, `defer`, `return`, `break`, `continue`, `fallthrough`,
  `goto`, `func`, `chan`, `map`, `struct`, `interface`, `var`, `const`,
  `type`), the `...` operator and the name of every called function. Operands
  are identifiers and literals; identifiers serving as call operators are not
  counted as operands. Punctuation like brackets, commas, colons and dots is
  not counted.
* **Maintainability** is the classic SEI maintainability index without the
  comment term, `MI = 171 - 5.2*ln(V) - 0.23*CC - 16.2*ln(LOC)`, over the
  Halstead volume, cyclomatic complexity and lines of code of the test node,
  scaled to the range 0 to 100 and clamped at 0.

The dynamic features (1, 2, 3, 4, 5, 9, 10, 11) and the coverage features (6,
7, 8) stay zero at extraction time: extraction never runs the test. The
decisions where their real values come from are recorded in
[robots/cannier/PLAN.md](../../robots/cannier/PLAN.md).

## Flakiness value and labels

`TestFlakiness` carries the observed flakiness of a test over an aggregation
window: `Flakiness` is the share of failing executions, a value between 0
(never failed) and 1 (always failing), from which the CANNIER class of the
test is derived: never failed → Stable, failed on every execution → Unstable,
everything in between → Flaky.

`FlakinessFromReports` derives the values from the daily flakefinder JSON
reports on GCS: the executions of a test are aggregated over all lanes and
all reports of the covered time window, and skipped executions do not count.
Please note that flakefinder reports only contain tests that failed at least
once in the report window, and that the succeeded counts of a report only
cover builds in which at least one test failed, so the derived value is an
upper bound estimate. Tests that never failed in the window are not part of
the reports at all and need a fallback source, see
[robots/cannier/PLAN.md](../../robots/cannier/PLAN.md).

[CANNIER]: https://www.gregorykapfhammer.com/download/research/papers/key/Parry2023-paper.pdf