// WFA 报告出口的两个上游适配器（V-27.P3 读面）。
//
//   - `WalkForwardParents`：编排的 `GET /api/runs/parents/{id}`（父记录 + 逐窗结论）
//     与 `PATCH /api/runs/parents/{id}/report`（写回报告坐标）；
//   - `WalkForwardMetrics`：core 的 `POST /api/walkforward/metrics`（**唯一**指标口径，
//     core `e0f968e` 引入）。
//
// 本包只做 HTTP → 领域 DTO + 哨兵的映射，不放任何计算：汇总数字一个都不在这里
// 产生，本仓也不复制 `overfit_score` 之类的公式——那正是两套口径的开端。
//
// 失败语义（docs/api-schema.md §2.1）：
//   - 父作业不存在（404）⇒ `ErrWalkForwardParentNotFound`（终态，换 id）；
//   - 写回时父记录已指向另一份（409 `report_conflict`）⇒ `ErrReportConflict`
//     （不可覆盖，不重试）；
//   - 其他非 2xx / 连接失败 / 解码失败 ⇒ `ErrDependencyUnavailable`（fail-closed，
//     不猜语义）。
package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"tellurion-analytics/internal/analysis"
)

// WalkForwardParents 实现 analysis.WalkForwardParentReader。
type WalkForwardParents struct {
	base   string
	client *http.Client
	token  string
}

var _ analysis.WalkForwardParentReader = (*WalkForwardParents)(nil)

// NewWalkForwardParents 构造父作业适配器；base 是 orchestration 的根 URL。
func NewWalkForwardParents(base string, client *http.Client) *WalkForwardParents {
	return NewWalkForwardParentsWithToken(base, client, "")
}

// NewWalkForwardParentsWithToken 同上，并携带 orchestration 的 service token
// （`/api/runs/parents` 是全 service 面，命令面下必须带 Bearer）。
func NewWalkForwardParentsWithToken(base string, client *http.Client, token string) *WalkForwardParents {
	return &WalkForwardParents{
		base:   strings.TrimRight(base, "/"),
		client: clientOr(client),
		token:  strings.TrimSpace(token),
	}
}

// walkForwardParentWire 是 `GET /api/runs/parents/{id}` 的读取投影。
//
// `summary` 的键名是**大写** `Windows`：编排落库的 summary 是 `plan.WalkForwardSummary`
// 直接 `json.Marshal` 的结果（该结构体没有 json tag），而 `Windows` 元素内部的字段
// 有小写 tag。两种大小写混在一份载荷里，读取方必须按真实形状解，不能「统一规范化」。
type walkForwardParentWire struct {
	ParentJobID string `json:"parent_job_id"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	PlanHash    string `json:"plan_hash"`
	Total       int    `json:"total"`
	Summary     *struct {
		Windows []walkForwardWindowWire `json:"Windows"`
	} `json:"summary"`
	TestWindowLock json.RawMessage `json:"test_window_lock"`
	OOSStatus      string          `json:"oos_status"`
	OOSValid       bool            `json:"oos_valid"`
	ReportRef      string          `json:"report_ref"`
	ReportHash     string          `json:"report_hash"`
}

// walkForwardWindowWire 是一窗（`plan.WindowResult` 的只读镜像）。
type walkForwardWindowWire struct {
	Window      int    `json:"window"`
	TrainRunID  string `json:"train_run_id"`
	TestRunID   string `json:"test_run_id"`
	TrainStatus string `json:"train_status"`
	TestStatus  string `json:"test_status"`
	Status      string `json:"status"`
	Error       string `json:"error"`
}

// Get 读父记录并折成领域投影。
func (p *WalkForwardParents) Get(ctx context.Context, parentJobID string) (analysis.WalkForwardParent, error) {
	if strings.TrimSpace(parentJobID) == "" {
		return analysis.WalkForwardParent{}, analysis.ErrWalkForwardParentNotFound
	}
	endpoint := joinURL(p.base, "/api/runs/parents/"+url.PathEscape(parentJobID))
	ctx, cancel := boundedContext(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return analysis.WalkForwardParent{}, fmt.Errorf("%w: build parent request: %v", analysis.ErrDependencyUnavailable, err)
	}
	applyAuth(req, p.token)
	resp, err := p.client.Do(req)
	if err != nil {
		return analysis.WalkForwardParent{}, fmt.Errorf("%w: get parent %s: %v", analysis.ErrDependencyUnavailable, parentJobID, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return analysis.WalkForwardParent{}, fmt.Errorf("%w: %s", analysis.ErrWalkForwardParentNotFound, parentJobID)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return analysis.WalkForwardParent{}, fmt.Errorf("%w: get parent %s: upstream %s: %s",
			analysis.ErrDependencyUnavailable, parentJobID, resp.Status, readErrorBody(resp.Body))
	}

	var wire walkForwardParentWire
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		return analysis.WalkForwardParent{}, fmt.Errorf("%w: decode parent %s: %v", analysis.ErrDependencyUnavailable, parentJobID, err)
	}
	if strings.TrimSpace(wire.ParentJobID) == "" {
		wire.ParentJobID = parentJobID
	}

	parent := analysis.WalkForwardParent{
		ParentJobID:    wire.ParentJobID,
		Kind:           wire.Kind,
		Status:         wire.Status,
		PlanHash:       wire.PlanHash,
		Total:          wire.Total,
		TestWindowLock: append(json.RawMessage(nil), wire.TestWindowLock...),
		OOSStatus:      wire.OOSStatus,
		OOSValid:       wire.OOSValid,
		ReportRef:      wire.ReportRef,
		ReportHash:     wire.ReportHash,
	}
	if wire.Summary != nil {
		parent.HasSummary = true
		parent.Windows = make([]analysis.WalkForwardWindow, 0, len(wire.Summary.Windows))
		for _, window := range wire.Summary.Windows {
			parent.Windows = append(parent.Windows, analysis.WalkForwardWindow{
				Window:      window.Window,
				TrainRunID:  window.TrainRunID,
				TestRunID:   window.TestRunID,
				TrainStatus: analysis.ResultStatus(window.TrainStatus),
				TestStatus:  analysis.ResultStatus(window.TestStatus),
				Status:      window.Status,
				Error:       window.Error,
			})
		}
	}
	return parent, nil
}

// walkForwardReportWire 是 `PATCH /api/runs/parents/{id}/report` 的请求体。
//
// 两个字段**成对**且都必填：只有地址无法核对内容，只有指纹取不到内容（编排侧同样
// 拒收单边写入）。
type walkForwardReportWire struct {
	ReportRef  string `json:"report_ref"`
	ReportHash string `json:"report_hash"`
}

// SetReport 把报告坐标写回父记录。
//
// 409 只在 code=`report_conflict` 时折算成 `ErrReportConflict`；未知 409 仍 fail-closed
// 成 `ErrDependencyUnavailable`（不解析文案、不猜成可覆盖）。
func (p *WalkForwardParents) SetReport(ctx context.Context, parentJobID, reportRef, reportHash string) error {
	body, err := json.Marshal(walkForwardReportWire{ReportRef: reportRef, ReportHash: reportHash})
	if err != nil {
		return fmt.Errorf("%w: encode parent report: %v", analysis.ErrDependencyUnavailable, err)
	}
	endpoint := joinURL(p.base, "/api/runs/parents/"+url.PathEscape(parentJobID)+"/report")
	ctx, cancel := boundedContext(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: build parent report request: %v", analysis.ErrDependencyUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	applyAuth(req, p.token)
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: set parent report %s: %v", analysis.ErrDependencyUnavailable, parentJobID, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %s", analysis.ErrWalkForwardParentNotFound, parentJobID)
	}
	if resp.StatusCode == http.StatusConflict {
		var failure struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 512)).Decode(&failure)
		if failure.Code == "report_conflict" {
			// 父记录已指向另一份报告：刻意的不可覆盖语义，不重试。
			return fmt.Errorf("%w: parent %s already points at another report", analysis.ErrReportConflict, parentJobID)
		}
		return fmt.Errorf("%w: set parent report %s: upstream %s (code=%q)",
			analysis.ErrDependencyUnavailable, parentJobID, resp.Status, failure.Code)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: set parent report %s: upstream %s: %s",
			analysis.ErrDependencyUnavailable, parentJobID, resp.Status, readErrorBody(resp.Body))
	}
	return nil
}

// WalkForwardMetrics 实现 analysis.WalkForwardMetricsAggregator（core 聚合端点）。
type WalkForwardMetrics struct {
	base   string
	client *http.Client
	token  string
}

var _ analysis.WalkForwardMetricsAggregator = (*WalkForwardMetrics)(nil)

// NewWalkForwardMetrics 构造聚合适配器；base 是 core 的根 URL。
func NewWalkForwardMetrics(base string, client *http.Client) *WalkForwardMetrics {
	return NewWalkForwardMetricsWithToken(base, client, "")
}

// NewWalkForwardMetricsWithToken 同上，并携带 core 的 service token。
func NewWalkForwardMetricsWithToken(base string, client *http.Client, token string) *WalkForwardMetrics {
	return &WalkForwardMetrics{
		base:   strings.TrimRight(base, "/"),
		client: clientOr(client),
		token:  strings.TrimSpace(token),
	}
}

// walkForwardWindowRequest 是单窗输入。四值都是**值类型**：core 侧缺字段即 400
// （不按 0 兜底），所以本仓只在四值都拿到时才调用；这里不设 `omitempty`。
type walkForwardWindowRequest struct {
	TrainSharpe     float64 `json:"train_sharpe"`
	TestSharpe      float64 `json:"test_sharpe"`
	TestReturn      float64 `json:"test_return"`
	TestMaxDrawdown float64 `json:"test_max_drawdown"`
}

type walkForwardMetricsRequest struct {
	Windows []walkForwardWindowRequest `json:"windows"`
}

// Aggregate 调 core 聚合逐窗指标，回执原样折成领域镜像。
func (m *WalkForwardMetrics) Aggregate(ctx context.Context, windows []analysis.WalkForwardWindowMetrics) (analysis.WalkForwardMetricsSummary, error) {
	rows := make([]walkForwardWindowRequest, len(windows))
	for i, window := range windows {
		rows[i] = walkForwardWindowRequest{
			TrainSharpe:     window.TrainSharpe,
			TestSharpe:      window.TestSharpe,
			TestReturn:      window.TestReturn,
			TestMaxDrawdown: window.TestMaxDrawdown,
		}
	}
	body, err := json.Marshal(walkForwardMetricsRequest{Windows: rows})
	if err != nil {
		return analysis.WalkForwardMetricsSummary{}, fmt.Errorf("%w: encode walk-forward metrics: %v", analysis.ErrDependencyUnavailable, err)
	}
	endpoint := joinURL(m.base, "/api/walkforward/metrics")
	ctx, cancel := boundedContext(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return analysis.WalkForwardMetricsSummary{}, fmt.Errorf("%w: build walk-forward metrics request: %v", analysis.ErrDependencyUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	applyAuth(req, m.token)
	resp, err := m.client.Do(req)
	if err != nil {
		return analysis.WalkForwardMetricsSummary{}, fmt.Errorf("%w: aggregate walk-forward metrics: %v", analysis.ErrDependencyUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// 上游 4xx/5xx 一律折算成部署态失败：本仓已按契约给齐四值，仍然失败说明
		// 端点未升级 / 口径不匹配，调用方改不了请求（docs/api-schema.md §2.1）。
		return analysis.WalkForwardMetricsSummary{}, fmt.Errorf("%w: aggregate walk-forward metrics: upstream %s: %s",
			analysis.ErrDependencyUnavailable, resp.Status, readErrorBody(resp.Body))
	}
	var summary analysis.WalkForwardMetricsSummary
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&summary); err != nil {
		return analysis.WalkForwardMetricsSummary{}, fmt.Errorf("%w: decode walk-forward metrics: %v", analysis.ErrDependencyUnavailable, err)
	}
	return summary, nil
}
