package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"tellurion-analytics/internal/analysis"
)

// MaxBodyBytes 是单个请求体上限。分析请求只有小 JSON（网格除外，1 MiB 足够）。
const MaxBodyBytes = 1 << 20

// Server 是分析服务的 HTTP 面（21 个端点，docs/api-schema.md §1 / §9）。
//
// 未接线的上游端口由 Service fail-closed 成 503 dependency_unavailable；
// 所有端点都过鉴权闸（裁-15 / docs/ARCHITECTURE.md §9.7 R6）。
type Server struct {
	svc        *analysis.Service
	authorizer Authorizer
	readiness  ReadinessFunc
	limiter    *rateLimiter
	mux        *http.ServeMux
}

// Option 按需装配可选面（鉴权闸 / 就绪判定 / 限流参数）。
type Option func(*Server)

// ReadinessReport 是 /readyz 的一次判定结果。
//
// Store 取 "postgres" / "memory"：分析服务在 memory 模式下也能起进程，但
// 「能出报告」要求结果落 analysis.*，所以 memory 恒不就绪（503）。
// Missing 点名未装配的上游端口（results / benchmarks / holdings / factors / queue）。
type ReadinessReport struct {
	Store   string
	Missing []string
	Err     error
}

// ReadinessFunc 由进程装配提供：PG 可连 + analysis.* 已迁移 + 上游端口装齐。
type ReadinessFunc func(ctx context.Context) ReadinessReport

// WithReadiness 装配 /readyz 的判定。未装配 ⇒ /readyz 恒 503（fail-closed）。
func WithReadiness(f ReadinessFunc) Option {
	return func(s *Server) { s.readiness = f }
}

// WithRateLimit 覆盖默认令牌桶（默认 50 rps / burst 200；测试与容量调参用）。
func WithRateLimit(perSecond, burst int) Option {
	return func(s *Server) { s.limiter = newRateLimiter(perSecond, burst) }
}

// routeSpec 是「注册模式 + handler」；路由表与 policy 表由守卫测试双向对拍。
type routeSpec struct {
	pattern string
	handler http.HandlerFunc
}

func (s *Server) routes() []routeSpec {
	return []routeSpec{
		{"POST /api/analysis/metrics", s.metrics},
		{"POST /api/analysis/benchmark", s.benchmark},
		{"POST /api/analysis/attribution", s.attribution},
		{"POST /api/analysis/sensitivity", s.sensitivity},
		{"POST /api/analysis/montecarlo", s.monteCarlo},
		{"POST /api/analysis/correlation", s.correlation},
		{"POST /api/analysis/walkforward-report", s.walkForwardReport},
		// V3.0 M2 T6a（裁决 C-6）：差异归因**必须先持久化**成内容寻址报告，
		// bundle 只引用本报告的 report_ref / report_hash。
		{"POST /api/analysis/batch-event-diff", s.batchEventDiff},
		// V3.0 M2 T6b：投资 / 技术双重复核**证据链报告**持久化（同一 C-6 模式）。
		// 报告只产证据链（complete / incomplete / unavailable），不产批准——
		// 结论四态（approved / rejected / challenged）归 orchestration 的复核声明（C-4）。
		{"POST /api/analysis/investment-validation", s.investmentValidation},
		{"POST /api/analysis/technical-validation", s.technicalValidation},
		// V3.0 M3a T4：双跑差异的内容寻址报告（消费契约 `dualrun.DailyRecord`；
		// 写 = 落报告，不改上游；未归因的差异落 inconclusive）。
		{"POST /api/analysis/dual-run-diff", s.dualRunDiff},
		// 只读回读：按 `report_ref` 取回同一份报告并复算 `report_hash`。
		{"GET /api/analysis/dual-run-diff-report", s.getDualRunDiffReport},
		// V3.0 M3b T9：五维「实际 vs 预期」TCA / 漂移 / 归因的内容寻址报告
		// （消费契约 `monitor.ActualVsExpected`；缺证据的章节如实 unavailable）。
		{"POST /api/analysis/actual-vs-expected", s.actualVsExpected},
		{"GET /api/analysis/actual-vs-expected-report", s.getActualVsExpectedReport},
		// V3.0 M3c T14：再验证触发证据的内容寻址报告（消费契约 `lifecycle.Trigger`；
		// 只列观测事实——`unavailable` 原样保留，报告不派生退役结论）。
		{"POST /api/analysis/revalidation", s.revalidation},
		{"GET /api/analysis/revalidation-report", s.getRevalidationReport},
		// V3.0 M4 T5：扣费后增量 / 漂移 / 归因的内容寻址报告（消费契约 `model.ModelEvaluation`
		// 的四值裁决；core 侧的基线 / 实际指标只渲染，漂移只承载 core 的 ref+hash）。
		{"POST /api/analysis/model-evaluation", s.modelEvaluation},
		{"GET /api/analysis/model-evaluation-report", s.getModelEvaluationReport},
		{"GET /api/analysis/reports/{id}", s.getReport},
		{"GET /api/analysis/reports/{id}/export", s.exportReport},
		// V3.0 M0-01：LabelSpec owner 纵切（设计 §7.3）。内部面，不是对外分析端点。
		{"POST /internal/research/labels", s.registerLabelSpec},
		{"GET /internal/research/labels/{id}/{version}", s.getLabelSpec},
		{"GET /internal/research/labels/{id}/{version}/caliber", s.getLabelSpecCaliber},
	}
}

// routePatterns 只返回注册模式，守卫测试用它与 policy 表对拍。
func (s *Server) routePatterns() []string {
	specs := s.routes()
	out := make([]string, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec.pattern)
	}
	return out
}

// New 构造 Server 并注册路由。每个业务路由都挂 requireAuth（未装配 Authorizer → 503）；
// /readyz 是部署探针，直接注册、不鉴权不限流（见 readyz）。
func New(svc *analysis.Service, opts ...Option) *Server {
	s := &Server{
		svc:     svc,
		limiter: newRateLimiter(defaultRatePerSecond, defaultRateBurst),
		mux:     http.NewServeMux(),
	}
	for _, opt := range opts {
		opt(s)
	}
	for _, spec := range s.routes() {
		s.mux.Handle(spec.pattern, s.requireAuth(spec.handler))
	}
	s.mux.HandleFunc("GET /readyz", s.readyz)
	return s
}

// Handler 返回 HTTP handler。
func (s *Server) Handler() http.Handler { return s.mux }

// readyBody 是 /readyz 的响应体（部署面契约，不属于 8 个分析端点）。
type readyBody struct {
	Status  string   `json:"status"`
	Store   string   `json:"store"`
	Missing []string `json:"missing,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// readyz 判定「能出报告」而不是「进程活着」：/healthz 承担后者。
//
// 三种未就绪：未装配判定（store=unwired）/ 持久层不可用（Err）/ 上游端口缺失
// （Missing 点名）。memory Store 不算就绪——结果不落 analysis.*，重启即丢失。
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	if s.readiness == nil {
		writeJSON(w, http.StatusServiceUnavailable, readyBody{
			Status:  "not_ready",
			Store:   "unwired",
			Missing: []string{"store"},
		})
		return
	}
	report := s.readiness(r.Context())
	body := readyBody{Status: "not_ready", Store: report.Store, Missing: report.Missing}
	if report.Err != nil {
		body.Error = report.Err.Error()
	}
	if report.Err == nil && report.Store == "postgres" && len(report.Missing) == 0 {
		body.Status = "ready"
		body.Missing = nil
		writeJSON(w, http.StatusOK, body)
		return
	}
	writeJSON(w, http.StatusServiceUnavailable, body)
}

type errorBody struct {
	Error string `json:"error"`
	Code  string `json:"code"`
	// Missing 是 run_result_incomplete 的机器可读明细（缺哪个输入）；
	// 词表见 docs/api-schema.md §6。其他错误码不带本字段。
	Missing        string   `json:"missing,omitempty"`
	InvalidReasons []string `json:"invalid_reasons,omitempty"`
}

type metricsRequest struct {
	RunID string `json:"run_id"`
}

type sensitivityRequest struct {
	RunID     string               `json:"run_id"`
	ParamGrid []analysis.GridParam `json:"param_grid"`
}

type jobResponse struct {
	ReportID string                `json:"report_id"`
	Status   analysis.ReportStatus `json:"status"`
	// ParentJobID 只对 sensitivity 出现（X5b 父作业），montecarlo 不带。
	ParentJobID string `json:"parent_job_id,omitempty"`
}

func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	var req metricsRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	rep, err := s.svc.Metrics(r.Context(), req.RunID)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.MetricsPayload
	writeSync(w, rep, &payload)
}

func (s *Server) benchmark(w http.ResponseWriter, r *http.Request) {
	var req analysis.BenchmarkRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	rep, err := s.svc.Benchmark(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.BenchmarkPayload
	writeSync(w, rep, &payload)
}

func (s *Server) attribution(w http.ResponseWriter, r *http.Request) {
	var req analysis.AttributionRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	rep, err := s.svc.Attribution(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.AttributionPayload
	writeSync(w, rep, &payload)
}

func (s *Server) sensitivity(w http.ResponseWriter, r *http.Request) {
	var req sensitivityRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := s.svc.Sensitivity(r.Context(), req.RunID, req.ParamGrid)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{
		ReportID:    sub.Report.ReportID,
		Status:      sub.Report.Status,
		ParentJobID: sub.ParentJobID,
	})
}

func (s *Server) monteCarlo(w http.ResponseWriter, r *http.Request) {
	var req analysis.MonteCarloRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	rep, err := s.svc.MonteCarlo(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{ReportID: rep.ReportID, Status: rep.Status})
}

func (s *Server) correlation(w http.ResponseWriter, r *http.Request) {
	var req analysis.CorrelationRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	rep, err := s.svc.Correlation(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.CorrelationPayload
	writeSync(w, rep, &payload)
}

// walkForwardReportRequest 是 WFA 报告出口的唯一入参：父作业坐标。
//
// 它**不**接受逐窗指标：那四个数由本仓从逐腿 run 结果里读，调用方递进来的数
// 没有身份可核（谁都能填一份好看的）。
type walkForwardReportRequest struct {
	ParentJobID string `json:"parent_job_id"`
}

// walkForwardReport 是显式同步端点：读父记录 → 逐腿结果 → core 聚合 → 落报告 →
// 写回坐标，一次做完（不排后台任务、不轮询）。
//
// 成功是 200 + 完整报告信封（含 `report_ref` / `report_hash`）。写回时父记录已指向
// 另一份报告 ⇒ 409 `report_conflict`：不可覆盖语义原样上抛，本服务不重试。
func (s *Server) walkForwardReport(w http.ResponseWriter, r *http.Request) {
	var req walkForwardReportRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := s.svc.WalkForwardReport(r.Context(), req.ParentJobID)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.WalkForwardPayload
	writeMerged(w, sub.Report, &payload, map[string]any{
		"parent_job_id": sub.ParentJobID,
		"report_ref":    sub.ReportRef,
		"report_hash":   sub.ReportHash,
	})
}

// batchEventDiff 是 V3.0 M2 T6a 的差异归因报告端点（**同步、持久化**）。
//
// 请求 = M1 读模型的输入形状（`analysis.DiffInput`，严格解码）；响应 = 公共信封
// + 报告体（含 conclusion / unattributed）+ 端点级 `report_ref` / `report_hash`。
//
// 坐标不进报告体：`report_hash` 是报告体的指纹，写进体里就是自指（哈希包含自己）。
func (s *Server) batchEventDiff(w http.ResponseWriter, r *http.Request) {
	var req analysis.DiffInput
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := s.svc.BatchEventDiff(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.BatchEventDiffPayload
	writeMerged(w, sub.Report, &payload, map[string]any{
		"report_ref":  sub.ReportRef,
		"report_hash": sub.ReportHash,
	})
}

// investmentValidation / technicalValidation（V3.0 M2 T6b）：双重复核证据链报告。
// 请求形状 = ReviewChainInput（严格解码，**没有 status 字段**——报告状态由 items
// 机械派生，调用方自报不了）；响应 = 报告体 + report_ref / report_hash 信封（writeMerged，
// 坐标不进报告体，防 report_hash 自指）。
func (s *Server) investmentValidation(w http.ResponseWriter, r *http.Request) {
	s.reviewChainValidation(w, r, s.svc.InvestmentValidationReport)
}

func (s *Server) technicalValidation(w http.ResponseWriter, r *http.Request) {
	s.reviewChainValidation(w, r, s.svc.TechnicalValidationReport)
}

func (s *Server) reviewChainValidation(w http.ResponseWriter, r *http.Request, persist func(context.Context, analysis.ReviewChainInput) (analysis.ReviewChainSubmission, error)) {
	var req analysis.ReviewChainInput
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := persist(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.ReviewChainReport
	writeMerged(w, sub.Report, &payload, map[string]any{
		"report_ref":  sub.ReportRef,
		"report_hash": sub.ReportHash,
	})
}

// dualRunDiff 是 V3.0 M3a T4 的双跑差异报告端点（**同步、持久化**）。
//
// 请求 = 契约双跑日账（`analysis.DualRunDiffInput`，内含 `dualrun.DailyRecord`，严格解码）；
// 响应 = 公共信封 + 报告体（逐日结论 / 汇总 / 四类归因覆盖）+ 端点级 `report_ref` /
// `report_hash`。坐标不进报告体：`report_hash` 是报告体的指纹，写进体里就是自指。
func (s *Server) dualRunDiff(w http.ResponseWriter, r *http.Request) {
	var req analysis.DualRunDiffInput
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := s.svc.DualRunDiff(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.DualRunDiffPayload
	writeMerged(w, sub.Report, &payload, map[string]any{
		"report_ref":  sub.ReportRef,
		"report_hash": sub.ReportHash,
	})
}

// getDualRunDiffReport 是按 `report_ref` 的只读回读（`?report_ref=analysis://...`）。
//
// 用查询参数而不是路径段：`report_ref` 自带 `://`，塞进路径会被 URL 编码成一段难读的
// 转义串。回读时 `report_hash` 从已存报告体复算，不是另存的一份。
func (s *Server) getDualRunDiffReport(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("report_ref")
	if ref == "" {
		writeInvalidParams(w, errors.New("report_ref is required"))
		return
	}
	view, err := s.svc.GetDualRunDiffReport(r.Context(), ref)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report_id":     view.Report.ReportID,
		"run_id":        view.Report.RunID,
		"analysis_type": view.Report.AnalysisType,
		"status":        view.Report.Status,
		"report":        json.RawMessage(view.Report.Body),
		"report_ref":    view.ReportRef,
		"report_hash":   view.ReportHash,
	})
}

// actualVsExpected 是 V3.0 M3b T9 的五维「实际 vs 预期」报告端点（**同步、持久化**）。
//
// 请求 = 五维快照输入（`analysis.ActualVsExpectedInput`，内含契约
// `monitor.ActualVsExpected`，严格解码）；响应 = 公共信封 + 报告体（逐快照汇总 /
// 五维覆盖 / 容差分布 / TCA / 漂移 / 归因章节 / 窗口结论）+ 端点级 `report_ref` /
// `report_hash`。坐标不进报告体：`report_hash` 是报告体的指纹，写进体里就是自指。
func (s *Server) actualVsExpected(w http.ResponseWriter, r *http.Request) {
	var req analysis.ActualVsExpectedInput
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := s.svc.ActualVsExpectedReport(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.ActualVsExpectedPayload
	writeMerged(w, sub.Report, &payload, map[string]any{
		"report_ref":  sub.ReportRef,
		"report_hash": sub.ReportHash,
	})
}

// getActualVsExpectedReport 是按 `report_ref` 的只读回读（`?report_ref=analysis://...`）。
//
// 用查询参数而不是路径段：`report_ref` 自带 `://`，塞进路径会被 URL 编码成一段难读的
// 转义串。回读时 `report_hash` 从已存报告体复算，不是另存的一份。
func (s *Server) getActualVsExpectedReport(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("report_ref")
	if ref == "" {
		writeInvalidParams(w, errors.New("report_ref is required"))
		return
	}
	view, err := s.svc.GetActualVsExpectedReport(r.Context(), ref)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report_id":     view.Report.ReportID,
		"run_id":        view.Report.RunID,
		"analysis_type": view.Report.AnalysisType,
		"status":        view.Report.Status,
		"report":        json.RawMessage(view.Report.Body),
		"report_ref":    view.ReportRef,
		"report_hash":   view.ReportHash,
	})
}

// revalidation 是 V3.0 M3c T14 的再验证触发证据报告端点（**同步、持久化**）。
//
// 请求 = 触发输入（`analysis.RevalidationReportInput`，内含契约 `lifecycle.Trigger`，
// 严格解码 ⇒ 触发带 `to` 会被未知字段门拒掉）；响应 = 公共信封 + 报告体（触发原文 /
// 八类三态计数 / `fired_kinds`）+ 端点级 `report_ref` / `report_hash`。报告只陈述观测
// 事实，不派生退役结论。坐标不进报告体：`report_hash` 是报告体的指纹，写进体里就是自指。
func (s *Server) revalidation(w http.ResponseWriter, r *http.Request) {
	var req analysis.RevalidationReportInput
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := s.svc.RevalidationReport(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.RevalidationPayload
	writeMerged(w, sub.Report, &payload, map[string]any{
		"report_ref":  sub.ReportRef,
		"report_hash": sub.ReportHash,
	})
}

// getRevalidationReport 是按 `report_ref` 的只读回读（`?report_ref=analysis://...`）。
//
// 用查询参数而不是路径段：`report_ref` 自带 `://`，塞进路径会被 URL 编码成一段难读的
// 转义串。回读时 `report_hash` 从已存报告体复算，不是另存的一份。
func (s *Server) getRevalidationReport(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("report_ref")
	if ref == "" {
		writeInvalidParams(w, errors.New("report_ref is required"))
		return
	}
	view, err := s.svc.GetRevalidationReport(r.Context(), ref)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report_id":     view.Report.ReportID,
		"run_id":        view.Report.RunID,
		"analysis_type": view.Report.AnalysisType,
		"status":        view.Report.Status,
		"report":        json.RawMessage(view.Report.Body),
		"report_ref":    view.ReportRef,
		"report_hash":   view.ReportHash,
	})
}

// modelEvaluation 是 V3.0 M4 T5 的模型评估（扣费后增量 / 漂移 / 归因）报告端点
// （**同步、持久化**）。
//
// 请求 = 评估输入（`analysis.ModelEvaluationInput`，严格解码）；响应 = 公共信封 +
// 报告体（两侧指标 / 成本 / 增量 / 漂移 / 归因章节 + 契约 `model.ModelEvaluation`
// 四值裁决）+ 端点级 `report_ref` / `report_hash`。坐标不进报告体：`report_hash` 是
// 报告体的指纹，写进体里就是自指。
func (s *Server) modelEvaluation(w http.ResponseWriter, r *http.Request) {
	var req analysis.ModelEvaluationInput
	if err := decodeBody(w, r, &req); err != nil {
		writeInvalidParams(w, err)
		return
	}
	sub, err := s.svc.ModelEvaluationReport(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	var payload analysis.ModelEvaluationPayload
	writeMerged(w, sub.Report, &payload, map[string]any{
		"report_ref":  sub.ReportRef,
		"report_hash": sub.ReportHash,
	})
}

// getModelEvaluationReport 是按 `report_ref` 的只读回读（`?report_ref=analysis://...`）。
//
// 用查询参数而不是路径段：`report_ref` 自带 `://`，塞进路径会被 URL 编码成一段难读的
// 转义串。回读时 `report_hash` 从已存报告体复算，不是另存的一份。
func (s *Server) getModelEvaluationReport(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("report_ref")
	if ref == "" {
		writeInvalidParams(w, errors.New("report_ref is required"))
		return
	}
	view, err := s.svc.GetModelEvaluationReport(r.Context(), ref)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report_id":     view.Report.ReportID,
		"run_id":        view.Report.RunID,
		"analysis_type": view.Report.AnalysisType,
		"status":        view.Report.Status,
		"report":        json.RawMessage(view.Report.Body),
		"report_ref":    view.ReportRef,
		"report_hash":   view.ReportHash,
	})
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	rep, err := s.svc.GetReport(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) exportReport(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format == "" {
		writeInvalidParams(w, errors.New("format is required (html|csv)"))
		return
	}
	rep, err := s.svc.GetReport(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	body, contentType, filename, err := analysis.Export(rep, format)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(body); err != nil {
		log.Printf("httpapi: write export: %v", err)
	}
}

// writeSync 把已存报告体解回 payload，与公共信封合并成扁平响应。
//
// 用 map 合并而不是匿名嵌入：payload 由调用方以 any 传入，扁平化后字段序
// 由 encoding/json 按 key 排序决定，重放（同报告体）字节一致。
func writeSync(w http.ResponseWriter, rep analysis.Report, payload any) {
	writeMerged(w, rep, payload, nil)
}

// writeMerged 是 writeSync 的扩展：额外把端点级字段（如 WFA 的 report_ref /
// report_hash）并进同一层信封。
//
// 这些字段**不进报告体**：`report_hash` 是报告体的指纹，写进体里就成了自指
// （哈希包含自己）。所以它们只活在响应信封与父记录里。
func writeMerged(w http.ResponseWriter, rep analysis.Report, payload any, extra map[string]any) {
	if err := json.Unmarshal(rep.Body, payload); err != nil {
		log.Printf("httpapi: decode stored report %s: %v", rep.ReportID, err)
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal error", Code: "internal"})
		return
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		log.Printf("httpapi: encode payload %s: %v", rep.ReportID, err)
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal error", Code: "internal"})
		return
	}
	merged := make(map[string]any, 8)
	if err := json.Unmarshal(bodyBytes, &merged); err != nil {
		log.Printf("httpapi: decode payload %s: %v", rep.ReportID, err)
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal error", Code: "internal"})
		return
	}
	merged["report_id"] = rep.ReportID
	merged["run_id"] = rep.RunID
	merged["analysis_type"] = rep.AnalysisType
	merged["status"] = rep.Status
	for key, value := range extra {
		merged[key] = value
	}
	writeJSON(w, http.StatusOK, merged)
}

// decodeBody 严格解码：拒未知字段、拒尾随内容、限制体积。
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("request body is required")
		}
		return err
	}
	if dec.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

// classify 把领域哨兵映射成 wire code（词表唯一真相 = docs/api-schema.md §2）。
func classify(err error) (int, string, []string) {
	var invalid *analysis.InvalidReasonsError
	if errors.As(err, &invalid) {
		return http.StatusConflict, "run_result_invalid", invalid.Reasons
	}
	switch {
	case errors.Is(err, analysis.ErrRunNotFound):
		return http.StatusNotFound, "run_not_found", nil
	case errors.Is(err, analysis.ErrBenchmarkNotRegistered):
		return http.StatusNotFound, "benchmark_not_registered", nil
	case errors.Is(err, analysis.ErrReportNotFound):
		return http.StatusNotFound, "report_not_found", nil
	case errors.Is(err, analysis.ErrWalkForwardParentNotFound):
		// 父作业不存在是终态：换一个 parent_job_id，不是等一会再试。
		return http.StatusNotFound, "walkforward_parent_not_found", nil
	case errors.Is(err, analysis.ErrRunInvalid):
		return http.StatusConflict, "run_result_invalid", nil
	case errors.Is(err, analysis.ErrRunFailed):
		return http.StatusConflict, "run_result_failed", nil
	case errors.Is(err, analysis.ErrRunIncomplete):
		return http.StatusConflict, "run_result_incomplete", nil
	case errors.Is(err, analysis.ErrBenchmarkDataUnavailable):
		return http.StatusConflict, "benchmark_data_unavailable", nil
	case errors.Is(err, analysis.ErrReportNotReady):
		return http.StatusConflict, "report_not_ready", nil
	case errors.Is(err, analysis.ErrReportConflict):
		// 写侧不可变冲突：同 report_id 已有 completed 且内容不同。那是调用方
		// 提交了不可重试的冲突内容，不是服务内部故障（500 会被误当可重试）。
		return http.StatusConflict, "report_conflict", nil
	case errors.Is(err, analysis.ErrInsufficientSample):
		// 滚动相关性的有效样本不足：fail-visible，不回落成默认通过。
		return http.StatusConflict, "insufficient_sample", nil
	// V3.0 M0-01：LabelSpec 的严格校验与不可变冲突（设计 §3.3 / §3.4 / §7.3）。
	case errors.Is(err, analysis.ErrLabelSpecUnknownRef):
		return http.StatusBadRequest, "unknown_ref", nil
	case errors.Is(err, analysis.ErrLabelSpecUnknownEnum):
		return http.StatusBadRequest, "unknown_enum", nil
	case errors.Is(err, analysis.ErrLabelSpecUnknownField):
		return http.StatusBadRequest, "unknown_field", nil
	case errors.Is(err, analysis.ErrLabelSpecHashMismatch):
		return http.StatusBadRequest, "hash_mismatch", nil
	case errors.Is(err, analysis.ErrLabelSpecNotFound):
		return http.StatusNotFound, "label_spec_not_found", nil
	case errors.Is(err, analysis.ErrLabelSpecConflict):
		return http.StatusConflict, "label_spec_conflict", nil
	case errors.Is(err, analysis.ErrLabelSpecInvalid):
		return http.StatusBadRequest, "invalid_params", nil
	case errors.Is(err, analysis.ErrMethodNotSupported):
		return http.StatusBadRequest, "method_not_supported", nil
	case errors.Is(err, analysis.ErrSeedRequired):
		return http.StatusBadRequest, "seed_required", nil
	case errors.Is(err, analysis.ErrInvalidParams):
		return http.StatusBadRequest, "invalid_params", nil
	case errors.Is(err, analysis.ErrDependencyUnavailable):
		return http.StatusServiceUnavailable, "dependency_unavailable", nil
	default:
		return http.StatusInternalServerError, "internal", nil
	}
}

func writeInvalidParams(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, errorBody{Error: err.Error(), Code: "invalid_params"})
}

func writeError(w http.ResponseWriter, err error) {
	status, code, reasons := classify(err)
	// 4xx / 503 的原文透传给调用方（便于修正请求或定位未接线依赖），5xx 才隐藏细节。
	msg := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("httpapi: internal error: %v", err)
		msg = "internal error"
	}
	var incomplete *analysis.IncompleteError
	missing := ""
	if errors.As(err, &incomplete) {
		missing = incomplete.Missing
	}
	writeJSON(w, status, errorBody{Error: msg, Code: code, Missing: missing, InvalidReasons: reasons})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("httpapi: encode response: %v", err)
	}
}
