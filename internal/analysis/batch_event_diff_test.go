package analysis

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// diffTestHash 是合法内容坐标（64 位小写 hex）。
const diffTestHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// diffTestInput 是「四条指标全都有 delta」的基础输入：
//
//	batch - event：total_return +0.02、sharpe +0.15、max_drawdown -0.02、trade_count +2
func diffTestInput() DiffInput {
	return DiffInput{
		DefinitionHash: diffTestHash,
		BatchRunID:     "batch-run-1",
		EventRunID:     "event-run-1",
		Batch: Metrics{
			TotalReturn: 0.12,
			Sharpe:      1.40,
			MaxDrawdown: 0.18,
			TradeCount:  120,
		},
		Event: Metrics{
			TotalReturn: 0.10,
			Sharpe:      1.25,
			MaxDrawdown: 0.20,
			TradeCount:  118,
		},
		Tolerance: 1e-9,
	}
}

// diffTestAttributionAllFour 是四类各一条，分别覆盖四条指标。
func diffTestAttributionAllFour() []AttributionItem {
	return []AttributionItem{
		{Metric: MetricTotalReturn, Class: DiffCost, Amount: 0.02, EvidenceRef: diffTestHash},
		{Metric: MetricSharpe, Class: DiffTiming, Amount: 0.15, EvidenceRef: diffTestHash},
		{Metric: MetricMaxDrawdown, Class: DiffConstraints, Amount: -0.02, EvidenceRef: diffTestHash},
		{Metric: MetricTradeCount, Class: DiffApproximation, Amount: 2, EvidenceRef: diffTestHash},
	}
}

// renderDiff 是稳定序列化：Deltas 一律按 SortedDeltaKeys() 的升序渲染。
func renderDiff(d BatchEventDiff) string {
	var b strings.Builder
	fmt.Fprintf(&b, "def=%s batch=%s event=%s tol-conclusion=%s\n",
		d.DefinitionHash, d.BatchRunID, d.EventRunID, d.Conclusion)
	for _, key := range d.SortedDeltaKeys() {
		fmt.Fprintf(&b, "delta %s=%s\n", key, strconv.FormatFloat(d.Deltas[key], 'g', -1, 64))
	}
	for _, item := range d.Attribution {
		fmt.Fprintf(&b, "attr %s/%s=%s @%s\n", item.Metric, item.Class,
			strconv.FormatFloat(item.Amount, 'g', -1, 64), item.EvidenceRef)
	}
	b.WriteString("unattributed=" + strings.Join(d.Unattributed, ",") + "\n")
	return b.String()
}

// TestAttributionFourClasses：四类各一条，全部被接受，结论 inconsistent_attributed。
func TestAttributionFourClasses(t *testing.T) {
	in := diffTestInput()
	in.Attribution = diffTestAttributionAllFour()

	got, err := BuildBatchEventDiff(in)
	if err != nil {
		t.Fatalf("BuildBatchEventDiff: %v", err)
	}
	if got.Conclusion != DiffAttributed {
		t.Fatalf("conclusion = %q, want %q", got.Conclusion, DiffAttributed)
	}
	if len(got.Deltas) != 4 {
		t.Fatalf("deltas = %v, want 4 entries", got.Deltas)
	}
	if len(got.Unattributed) != 0 {
		t.Fatalf("unattributed = %v, want empty", got.Unattributed)
	}
	seen := map[DiffClass]bool{}
	for _, item := range got.Attribution {
		if !item.Class.Valid() {
			t.Fatalf("attribution class %q is outside the closed set", item.Class)
		}
		if item.EvidenceRef != diffTestHash {
			t.Fatalf("attribution evidence drifted: %q", item.EvidenceRef)
		}
		seen[item.Class] = true
	}
	for _, class := range []DiffClass{DiffCost, DiffTiming, DiffConstraints, DiffApproximation} {
		if !seen[class] {
			t.Fatalf("class %q missing from accepted attribution %v", class, got.Attribution)
		}
	}
	// 输出契约：metric 升序、再 class 升序。
	if !sort.SliceIsSorted(got.Attribution, func(i, j int) bool {
		if got.Attribution[i].Metric != got.Attribution[j].Metric {
			return got.Attribution[i].Metric < got.Attribution[j].Metric
		}
		return got.Attribution[i].Class < got.Attribution[j].Class
	}) {
		t.Fatalf("attribution not sorted by metric then class: %v", got.Attribution)
	}
}

// TestDeltaWithoutAttributionInconclusive：「未归因不得宣称一致」的机械判据。
func TestDeltaWithoutAttributionInconclusive(t *testing.T) {
	in := diffTestInput() // 四条 delta，零归因
	got, err := BuildBatchEventDiff(in)
	if err != nil {
		t.Fatalf("BuildBatchEventDiff: %v", err)
	}
	if got.Conclusion == DiffConsistent {
		t.Fatalf("conclusion = consistent despite nonzero deltas %v: 未归因不得宣称一致", got.Deltas)
	}
	if got.Conclusion == DiffAttributed {
		t.Fatalf("conclusion = %q despite zero attribution", got.Conclusion)
	}
	if got.Conclusion != DiffInconclusive {
		t.Fatalf("conclusion = %q, want %q", got.Conclusion, DiffInconclusive)
	}
	want := []string{MetricMaxDrawdown, MetricSharpe, MetricTotalReturn, MetricTradeCount}
	sort.Strings(want)
	if strings.Join(got.Unattributed, ",") != strings.Join(want, ",") {
		t.Fatalf("unattributed = %v, want %v", got.Unattributed, want)
	}
}

// TestPartiallyAttributedStillInconclusive：三条 delta 只归因两条 ⇒ 仍 inconclusive。
func TestPartiallyAttributedStillInconclusive(t *testing.T) {
	in := diffTestInput()
	in.Event.MaxDrawdown = in.Batch.MaxDrawdown // 去掉 max_drawdown 的 delta
	in.Attribution = []AttributionItem{
		{Metric: MetricTotalReturn, Class: DiffCost, Amount: 0.02, EvidenceRef: diffTestHash},
		{Metric: MetricSharpe, Class: DiffTiming, Amount: 0.15, EvidenceRef: diffTestHash},
	}

	got, err := BuildBatchEventDiff(in)
	if err != nil {
		t.Fatalf("BuildBatchEventDiff: %v", err)
	}
	if got.Conclusion != DiffInconclusive {
		t.Fatalf("conclusion = %q, want %q", got.Conclusion, DiffInconclusive)
	}
	if len(got.Unattributed) != 1 || got.Unattributed[0] != MetricTradeCount {
		t.Fatalf("unattributed = %v, want [%s]", got.Unattributed, MetricTradeCount)
	}
	if len(got.Deltas) != 3 {
		t.Fatalf("deltas = %v, want 3 entries", got.Deltas)
	}
}

// TestAttributionRequiresEvidence：证据坐标缺失 / 非 hex / 大写一律拒绝。
func TestAttributionRequiresEvidence(t *testing.T) {
	cases := map[string]string{
		"empty":      "",
		"too short":  "abc123",
		"non hex":    strings.Repeat("z", 64),
		"uppercase":  strings.ToUpper(diffTestHash),
		"wrong hash": diffTestHash[:63] + "g",
	}
	for name, ref := range cases {
		t.Run(name, func(t *testing.T) {
			in := diffTestInput()
			in.Attribution = []AttributionItem{{
				Metric: MetricTotalReturn, Class: DiffCost, Amount: 0.02, EvidenceRef: ref,
			}}
			if _, err := BuildBatchEventDiff(in); err == nil {
				t.Fatalf("evidence_ref %q accepted, want error", ref)
			}
		})
	}
}

// TestAttributionClassClosed：第五类字符串 ⇒ error（四类是闭集）。
func TestAttributionClassClosed(t *testing.T) {
	for _, class := range []DiffClass{"slippage", "", "Cost", "cost+timing"} {
		in := diffTestInput()
		in.Attribution = []AttributionItem{{
			Metric: MetricTotalReturn, Class: class, Amount: 0.02, EvidenceRef: diffTestHash,
		}}
		if _, err := BuildBatchEventDiff(in); err == nil {
			t.Fatalf("class %q accepted, want error", class)
		}
	}
}

// TestAttributionOverExplains：Σamount 超出 delta 逾容差 ⇒ ErrAttributionOverExplains。
//
// 一致性校验是双向的（多解释 / 少解释都超出「对不上」），所以这里既断言 0.07 对 0.02
// 报错，也断言容差内的 0.0195 对 0.02 不报错——覆盖判定按「至少一项」算，不是把
// 少解释静默升格成一致。
func TestAttributionOverExplains(t *testing.T) {
	in := diffTestInput()
	in.Tolerance = 0.001
	in.Attribution = []AttributionItem{
		{Metric: MetricTotalReturn, Class: DiffCost, Amount: 0.05, EvidenceRef: diffTestHash},
		{Metric: MetricTotalReturn, Class: DiffTiming, Amount: 0.02, EvidenceRef: diffTestHash},
	}
	if _, err := BuildBatchEventDiff(in); !errors.Is(err, ErrAttributionOverExplains) {
		t.Fatalf("err = %v, want ErrAttributionOverExplains", err)
	}

	// 正对照：同容差内 0.0195 对 0.02（差 5e-4 < 1e-3）不报错，且仍算已归因。
	in.Attribution = []AttributionItem{
		{Metric: MetricTotalReturn, Class: DiffCost, Amount: 0.0195, EvidenceRef: diffTestHash},
		{Metric: MetricSharpe, Class: DiffTiming, Amount: 0.15, EvidenceRef: diffTestHash},
		{Metric: MetricMaxDrawdown, Class: DiffConstraints, Amount: -0.02, EvidenceRef: diffTestHash},
		{Metric: MetricTradeCount, Class: DiffApproximation, Amount: 2, EvidenceRef: diffTestHash},
	}
	got, err := BuildBatchEventDiff(in)
	if err != nil {
		t.Fatalf("within-tolerance explanation rejected: %v", err)
	}
	if got.Conclusion != DiffAttributed {
		t.Fatalf("conclusion = %q, want %q", got.Conclusion, DiffAttributed)
	}
}

// TestBatchEventDiffDeterministic：同输入连跑 50 次，序列化逐字节一致；
// 且打乱归因输入顺序不改变输出（排序是显式的，不信输入序 / map 序）。
func TestBatchEventDiffDeterministic(t *testing.T) {
	in := diffTestInput()
	in.Attribution = diffTestAttributionAllFour()

	first, err := BuildBatchEventDiff(in)
	if err != nil {
		t.Fatalf("BuildBatchEventDiff: %v", err)
	}
	base := fmt.Sprintf("%v", first) // fmt 对 map 按键升序、对 slice 按序
	baseRendered := renderDiff(first)
	if len(first.SortedDeltaKeys()) != 4 {
		t.Fatalf("SortedDeltaKeys = %v, want 4 keys", first.SortedDeltaKeys())
	}
	if !sort.StringsAreSorted(first.SortedDeltaKeys()) {
		t.Fatalf("SortedDeltaKeys not ascending: %v", first.SortedDeltaKeys())
	}

	for i := 0; i < 50; i++ {
		got, err := BuildBatchEventDiff(in)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if fmt.Sprintf("%v", got) != base {
			t.Fatalf("run %d: fmt output drifted:\n%v\nwant:\n%v", i, got, first)
		}
		if renderDiff(got) != baseRendered {
			t.Fatalf("run %d: rendered output drifted:\n%s\nwant:\n%s", i, renderDiff(got), baseRendered)
		}
	}

	reversed := diffTestInput()
	items := diffTestAttributionAllFour()
	for i := len(items) - 1; i >= 0; i-- {
		reversed.Attribution = append(reversed.Attribution, items[i])
	}
	shuffled, err := BuildBatchEventDiff(reversed)
	if err != nil {
		t.Fatalf("reversed input: %v", err)
	}
	if renderDiff(shuffled) != baseRendered {
		t.Fatalf("output depends on input order:\n%s\nwant:\n%s", renderDiff(shuffled), baseRendered)
	}
}

// TestDiffReadOnly 是本文件的只读证据：新增的差异归因模型**没有**写面依赖。
//
// 判据：
//  1. `batch_event_diff.go` 只 import 标准库（不 import pgx / 任何存储包，不碰上游）；
//  2. 本包任何非测试文件都不 import 路径含 `storage` 的包（写面）；
//  3. `batch_event_diff.go` 里没有任何 DDL / DML 语句字面量（本任务是内存读模型）。
//
// 破坏验证：在 batch_event_diff.go 里加一句 `_ "x/storage"` 或一条 CREATE TABLE
// 字面量 ⇒ 本用例红。
func TestDiffReadOnly(t *testing.T) {
	const file = "batch_event_diff.go"
	dirEntries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}

	for _, entry := range dirEntries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed := parsePackageFile(t, name)
		for _, imp := range parsed.Imports {
			importPath, uerr := strconv.Unquote(imp.Path.Value)
			if uerr != nil {
				t.Fatalf("unquote %s: %v", imp.Path.Value, uerr)
			}
			if strings.Contains(importPath, "storage") {
				t.Fatalf("%s imports %q: 本包不得持有写面依赖", name, importPath)
			}
			if name == file && !isStdlibImport(importPath) {
				t.Fatalf("%s imports non-stdlib %q: 差异归因模型只做差，不碰存储 / 上游", name, importPath)
			}
		}
		if name == file {
			assertNoSQLStatements(t, name, parsed)
		}
	}
}

// parsePackageFile 解析单个包内文件（只取 import 与字符串字面量）。
func parsePackageFile(t *testing.T, name string) *ast.File {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, raw, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return file
}

// isStdlibImport 判断 import 路径是否标准库（首段不含点号）。
func isStdlibImport(importPath string) bool {
	first := importPath
	if i := strings.IndexByte(first, '/'); i >= 0 {
		first = first[:i]
	}
	return !strings.Contains(first, ".")
}

// sqlStatementPattern 覆盖写面语句（DDL / DML）。只读差异比较不需要任何一条。
var sqlStatementPattern = regexp.MustCompile(`(?is)\b(create|alter|drop|truncate)\s+(table|index|schema|view)\b|\b(insert\s+into|update\s+\S+\s+set|delete\s+from|copy\s+\S+\s+from)\b`)

// assertNoSQLStatements 断言文件里没有 SQL 写语句
// （判据口径与 g2_schema_write_guard_test.go 一致：本仓把整条 SQL 放在字面量里）。
func assertNoSQLStatements(t *testing.T, name string, file *ast.File) {
	t.Helper()
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		value, uerr := strconv.Unquote(lit.Value)
		if uerr != nil {
			return true
		}
		if sqlStatementPattern.MatchString(value) {
			t.Fatalf("%s contains SQL write statement %q: 本任务零 DDL / 零写回", name, value)
		}
		return true
	})
}
