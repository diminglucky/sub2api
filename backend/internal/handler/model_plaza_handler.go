package handler

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// ModelPlazaHandler 处理「模型广场」查询。
//
// 广场路由挂 OptionalJWT 中间件：匿名可访问（除非 require_auth 开启），带 token 则
// 识别用户。可见性规则（橱窗语义，与「可用渠道」的可绑定语义不同）：
//   - 匿名：仅非专属分组（订阅型照常展示）；
//   - 登录：非专属分组 + user_allowed_groups 授权或持有有效订阅的专属分组；
//     若该用户开启了公开分组限制，则公开分组同样需要落在授权集合内。
type ModelPlazaHandler struct {
	plazaService     *service.ModelPlazaService
	apiKeyService    *service.APIKeyService
	settingService   *service.SettingService
	monitorService   *service.ChannelMonitorV2Service
	performanceCache sync.Map // cache key -> modelPlazaPerformanceCacheEntry
}

// NewModelPlazaHandler 创建模型广场 handler。
func NewModelPlazaHandler(
	plazaService *service.ModelPlazaService,
	apiKeyService *service.APIKeyService,
	settingService *service.SettingService,
	monitorService *service.ChannelMonitorV2Service,
) *ModelPlazaHandler {
	return &ModelPlazaHandler{
		plazaService:   plazaService,
		apiKeyService:  apiKeyService,
		settingService: settingService,
		monitorService: monitorService,
	}
}

// modelPlazaOfficialPricing 官方参考价（数值按 USD 归一，Currency 表示供应商原生报价币种）。
type modelPlazaOfficialPricing struct {
	Currency           string   `json:"currency"`
	InputPrice         *float64 `json:"input_price"`
	OutputPrice        *float64 `json:"output_price"`
	CacheWritePrice    *float64 `json:"cache_write_price"`
	CacheWrite1hPrice  *float64 `json:"cache_write_1h_price,omitempty"`
	CacheWrite12hPrice *float64 `json:"cache_write_12h_price,omitempty"`
	CacheReadPrice     *float64 `json:"cache_read_price"`
	// Intervals 官方长上下文阶梯，仅多档模型给出。
	Intervals []userPricingIntervalDTO `json:"intervals,omitempty"`
}

// modelPlazaTimePricingPeriod 分时倍率时段（配置时区当天 [start, end)）。
type modelPlazaTimePricingPeriod struct {
	StartTime  string  `json:"start_time"`
	EndTime    string  `json:"end_time"`
	Multiplier float64 `json:"multiplier"`
}

// modelPlazaTimePricing 计费会生效的分时倍率（仅倍率 ≠ 1 的时段）。
// WeekdaysOnly 为 true 时时段仅周一至周五生效，周末整天按标准价计费。
type modelPlazaTimePricing struct {
	Timezone     string                        `json:"timezone"`
	WeekdaysOnly bool                          `json:"weekdays_only,omitempty"`
	Periods      []modelPlazaTimePricingPeriod `json:"periods"`
}

// modelPlazaModel 广场模型条目：实收口径展示定价（白名单形态）+ 官方参考价。
type modelPlazaModel struct {
	Name            string                     `json:"name"`
	Platform        string                     `json:"platform"`
	Pricing         *userSupportedModelPricing `json:"pricing"`
	OfficialPricing *modelPlazaOfficialPricing `json:"official_pricing"`
	// LongContextBasis 多档时的计价基准："whole_request"（整单按档）| "marginal"（仅超出部分）。
	LongContextBasis string `json:"long_context_basis,omitempty"`
	// TimePricing 分时倍率时段，落在时段内的请求整单乘倍率；无分时省略。
	TimePricing *modelPlazaTimePricing `json:"time_pricing,omitempty"`
}

// modelPlazaGroup 广场分组条目（白名单字段）。
type modelPlazaGroup struct {
	ID                 int64    `json:"id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	Platform           string   `json:"platform"`
	SubscriptionType   string   `json:"subscription_type"`
	RateMultiplier     float64  `json:"rate_multiplier"`
	UserRateMultiplier *float64 `json:"user_rate_multiplier,omitempty"`
	PeakRateEnabled    bool     `json:"peak_rate_enabled"`
	PeakStart          string   `json:"peak_start"`
	PeakEnd            string   `json:"peak_end"`
	PeakRateMultiplier float64  `json:"peak_rate_multiplier"`
	IsExclusive        bool     `json:"is_exclusive"`
	// 生图独立倍率：为 true 时图片计费模型的实付倍率取 ImageRateMultiplier，
	// 不取分组/用户专属倍率。
	ImageRateIndependent bool    `json:"image_rate_independent"`
	ImageRateMultiplier  float64 `json:"image_rate_multiplier"`
	VideoRateIndependent bool    `json:"video_rate_independent"`
	VideoRateMultiplier  float64 `json:"video_rate_multiplier"`
	// 分组是否启用长上下文阶梯计费；关闭时模型实付列只展示最低档/基础价。
	LongContextPricingEnabled bool              `json:"long_context_pricing_enabled"`
	Models                    []modelPlazaModel `json:"models"`
}

// modelPlazaResponse 广场页响应。
type modelPlazaResponse struct {
	Description  string              `json:"description"`
	USDToCNYRate float64             `json:"usd_to_cny_rate"`
	Models       []modelPlazaSummary `json:"models"`
	Groups       []modelPlazaGroup   `json:"groups"`
}

// modelPlazaSummary is the model-first projection consumed by the plaza cards.
// Pricing remains in Groups so existing clients and the detail drawer retain the
// full group-level billing contract.
type modelPlazaSummary struct {
	Name               string                       `json:"name"`
	Platform           string                       `json:"platform"`
	GroupIDs           []int64                      `json:"group_ids"`
	Performance        *modelPlazaPerformance       `json:"performance"`
	PerformanceByGroup []modelPlazaGroupPerformance `json:"performance_by_group,omitempty"`
}

type modelPlazaGroupPerformance struct {
	GroupID             int64                        `json:"group_id"`
	Window              string                       `json:"window"`
	SuccessRate         float64                      `json:"success_rate"`
	TTFTAvgMs           *float64                     `json:"ttft_avg_ms,omitempty"`
	TTFTP50Ms           *int64                       `json:"ttft_p50_ms"`
	DurationP50Ms       *int64                       `json:"duration_p50_ms"`
	AvgTPS              *float64                     `json:"avg_tps,omitempty"`
	RecentSuccessSeries []modelPlazaSuccessRatePoint `json:"recent_success_series,omitempty"`
}

type modelPlazaPerformance struct {
	Window              string                       `json:"window"`
	SuccessRate         float64                      `json:"success_rate"`
	TTFTAvgMs           *float64                     `json:"ttft_avg_ms,omitempty"`
	TTFTP50Ms           *int64                       `json:"ttft_p50_ms"`
	DurationP50Ms       *int64                       `json:"duration_p50_ms"`
	AvgTPS              *float64                     `json:"avg_tps,omitempty"`
	RecentSuccessSeries []modelPlazaSuccessRatePoint `json:"recent_success_series,omitempty"`
}

type modelPlazaSuccessRatePoint struct {
	BucketStart time.Time `json:"bucket_start"`
	SuccessRate *float64  `json:"success_rate"`
}

type modelPlazaPerformanceCacheEntry struct {
	expiresAt time.Time
	rows      []service.ChannelMonitorV2UserModelRow
}

const (
	modelPlazaPerformanceWindow24h = "24h"
	modelPlazaPerformanceWindow7d  = "7d"
	modelPlazaPerformanceWindow30d = "30d"
	modelPlazaPerformanceCacheTTL  = 60 * time.Second
)

func normalizeModelPlazaPerformanceWindow(raw string) string {
	switch strings.TrimSpace(raw) {
	case modelPlazaPerformanceWindow7d:
		return modelPlazaPerformanceWindow7d
	case modelPlazaPerformanceWindow30d:
		return modelPlazaPerformanceWindow30d
	default:
		return modelPlazaPerformanceWindow24h
	}
}

func modelPlazaVisibleGroupIDs(groups []modelPlazaGroup) []int64 {
	ids := make([]int64, 0, len(groups))
	for i := range groups {
		if groups[i].ID > 0 {
			ids = append(ids, groups[i].ID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func (h *ModelPlazaHandler) userModelPerformance(ctx context.Context, groups []modelPlazaGroup, window string) []service.ChannelMonitorV2UserModelRow {
	rows := h.loadUserModelPerformanceWindow(ctx, groups, window)
	if window == modelPlazaPerformanceWindow24h {
		for _, candidateWindow := range []string{"1h", "12h"} {
			mergeLowestWindowTTFT(rows, h.loadUserModelPerformanceWindow(ctx, groups, candidateWindow))
		}
	}
	return rows
}

func (h *ModelPlazaHandler) loadUserModelPerformanceWindow(ctx context.Context, groups []modelPlazaGroup, window string) []service.ChannelMonitorV2UserModelRow {
	if h == nil || h.monitorService == nil {
		return nil
	}
	groupIDs := modelPlazaVisibleGroupIDs(groups)
	if len(groupIDs) == 0 {
		return nil
	}
	parts := make([]string, 0, len(groupIDs))
	for _, id := range groupIDs {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	cacheKey := window + ":" + strings.Join(parts, ",")
	if raw, ok := h.performanceCache.Load(cacheKey); ok {
		if entry, ok := raw.(modelPlazaPerformanceCacheEntry); ok && time.Now().Before(entry.expiresAt) {
			return entry.rows
		}
	}
	filter, err := h.monitorService.ParseFilter(window, nil, nil, groupIDs)
	if err != nil {
		slog.Warn("model_plaza_performance_filter_failed", "error", err, "window", window)
		return nil
	}
	// Use hourly rollups for every plaza window. Coarse 12h/1d rollups skip
	// the current incomplete bucket, which would hide fresh user traffic from
	// the 7d/30d views. Hourly user rollups are retained for 30 days and keep
	// the query incremental without reading raw usage_logs.
	filter.Bucket = time.Hour
	filter.RestrictGroups = true
	filter.AllowedGroupIDs = groupIDs
	filter.IgnoreConfiguredScope = true
	rows, err := h.monitorService.UserModels(ctx, filter)
	if err != nil {
		if !errors.Is(err, service.ErrChannelMonitorDisabled) {
			slog.Warn("model_plaza_performance_failed", "error", err, "window", window)
		}
		rows = nil
	}
	h.performanceCache.Store(cacheKey, modelPlazaPerformanceCacheEntry{
		expiresAt: time.Now().Add(modelPlazaPerformanceCacheTTL),
		rows:      rows,
	})
	return rows
}

func mergeLowestWindowTTFT(target, candidate []service.ChannelMonitorV2UserModelRow) {
	if len(target) == 0 || len(candidate) == 0 {
		return
	}
	targetByModel := make(map[string]*service.ChannelMonitorV2UserModelRow, len(target))
	for i := range target {
		targetByModel[modelPlazaModelKey(target[i].Platform, target[i].Model)] = &target[i]
	}
	for i := range candidate {
		candidateRow := &candidate[i]
		targetRow := targetByModel[modelPlazaModelKey(candidateRow.Platform, candidateRow.Model)]
		if targetRow == nil {
			continue
		}
		mergeLowerLatency(&targetRow.Metrics.TTFT, candidateRow.Metrics.TTFT)
		groupsByID := make(map[int64]*service.ChannelMonitorV2UserModelGroupMetrics, len(targetRow.GroupMetrics))
		for j := range targetRow.GroupMetrics {
			groupsByID[targetRow.GroupMetrics[j].GroupID] = &targetRow.GroupMetrics[j]
		}
		for j := range candidateRow.GroupMetrics {
			candidateGroup := &candidateRow.GroupMetrics[j]
			if targetGroup := groupsByID[candidateGroup.GroupID]; targetGroup != nil {
				mergeLowerLatency(&targetGroup.Metrics.TTFT, candidateGroup.Metrics.TTFT)
			}
		}
	}
}

func mergeLowerLatency(target *service.ChannelMonitorV2Latency, candidate service.ChannelMonitorV2Latency) {
	if target == nil {
		return
	}
	if candidate.AvgMs != nil && (target.AvgMs == nil || *candidate.AvgMs < *target.AvgMs) {
		value := *candidate.AvgMs
		target.AvgMs = &value
	}
	if candidate.P50Ms != nil && (target.P50Ms == nil || *candidate.P50Ms < *target.P50Ms) {
		value := *candidate.P50Ms
		target.P50Ms = &value
	}
}

func buildModelPlazaSummaries(
	groups []modelPlazaGroup,
	performance []service.ChannelMonitorV2UserModelRow,
	window string,
) []modelPlazaSummary {
	performanceByModel := make(map[string]service.ChannelMonitorV2UserModelRow, len(performance))
	for i := range performance {
		row := performance[i]
		performanceByModel[modelPlazaModelKey(row.Platform, row.Model)] = row
	}
	type item struct {
		summary modelPlazaSummary
		seen    map[int64]struct{}
	}
	byModel := make(map[string]*item)
	order := make([]string, 0)
	for i := range groups {
		group := &groups[i]
		for j := range group.Models {
			model := &group.Models[j]
			key := modelPlazaModelKey(model.Platform, model.Name)
			current := byModel[key]
			if current == nil {
				current = &item{
					summary: modelPlazaSummary{Name: model.Name, Platform: model.Platform},
					seen:    make(map[int64]struct{}),
				}
				byModel[key] = current
				order = append(order, key)
			}
			if group.ID > 0 {
				if _, ok := current.seen[group.ID]; !ok {
					current.seen[group.ID] = struct{}{}
					current.summary.GroupIDs = append(current.summary.GroupIDs, group.ID)
				}
			}
		}
	}
	out := make([]modelPlazaSummary, 0, len(order))
	for _, key := range order {
		summary := byModel[key].summary
		sort.Slice(summary.GroupIDs, func(i, j int) bool { return summary.GroupIDs[i] < summary.GroupIDs[j] })
		if row, ok := performanceByModel[key]; ok {
			if row.Metrics.TTFT.AvgMs != nil || row.Metrics.TTFT.P50Ms != nil || row.Metrics.Duration.P50Ms != nil || row.Metrics.SuccessRate > 0 || row.AvgTPS != nil || len(row.RecentSuccessSeries) > 0 {
				summary.Performance = plazaPerformanceFromUserRow(row, window)
			}
			if len(row.GroupMetrics) > 0 {
				summary.PerformanceByGroup = make([]modelPlazaGroupPerformance, 0, len(row.GroupMetrics))
				for _, groupRow := range row.GroupMetrics {
					groupSummaryRow := service.ChannelMonitorV2UserModelRow{
						Platform:            row.Platform,
						Model:               row.Model,
						Metrics:             groupRow.Metrics,
						AvgTPS:              groupRow.AvgTPS,
						RecentSuccessSeries: groupRow.RecentSuccessSeries,
					}
					perf := plazaPerformanceFromUserRow(groupSummaryRow, window)
					summary.PerformanceByGroup = append(summary.PerformanceByGroup, modelPlazaGroupPerformance{
						GroupID:             groupRow.GroupID,
						Window:              perf.Window,
						SuccessRate:         perf.SuccessRate,
						TTFTAvgMs:           perf.TTFTAvgMs,
						TTFTP50Ms:           perf.TTFTP50Ms,
						DurationP50Ms:       perf.DurationP50Ms,
						AvgTPS:              perf.AvgTPS,
						RecentSuccessSeries: perf.RecentSuccessSeries,
					})
				}
			}
		}
		out = append(out, summary)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Platform != out[j].Platform {
			return out[i].Platform < out[j].Platform
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func plazaPerformanceFromUserRow(row service.ChannelMonitorV2UserModelRow, window string) *modelPlazaPerformance {
	series := make([]modelPlazaSuccessRatePoint, 0, len(row.RecentSuccessSeries))
	for _, point := range row.RecentSuccessSeries {
		series = append(series, modelPlazaSuccessRatePoint{BucketStart: point.BucketStart, SuccessRate: point.SuccessRate})
	}
	return &modelPlazaPerformance{
		Window:              window,
		SuccessRate:         row.Metrics.SuccessRate,
		TTFTAvgMs:           row.Metrics.TTFT.AvgMs,
		TTFTP50Ms:           row.Metrics.TTFT.P50Ms,
		DurationP50Ms:       row.Metrics.Duration.P50Ms,
		AvgTPS:              row.AvgTPS,
		RecentSuccessSeries: series,
	}
}

func modelPlazaModelKey(platform, model string) string {
	return strings.ToLower(strings.TrimSpace(platform)) + "\x00" + strings.ToLower(strings.TrimSpace(model))
}

// Get 返回模型广场数据。
// GET /api/v1/model-plaza
func (h *ModelPlazaHandler) Get(c *gin.Context) {
	if h.settingService == nil {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}
	rt := h.settingService.GetModelPlazaRuntime(c.Request.Context())
	if !rt.Enabled {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}

	subject, authed := middleware.GetAuthSubjectFromContext(c)
	if rt.RequireAuth && !authed {
		response.Unauthorized(c, "Authentication required")
		return
	}

	groups, err := h.plazaService.ListGroups(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	// allowedGroups == nil 表示匿名；登录用户恒为非 nil（可能为空集合）。
	var allowedGroups map[int64]struct{}
	var restrictPublicGroups bool
	var userRates map[int64]float64
	if authed {
		allowedGroups, restrictPublicGroups, err = h.apiKeyService.GetUserGroupVisibility(c.Request.Context(), subject.UserID)
		if err != nil {
			// 可见性数据拿不到时不能静默降级成匿名视图（会错漏专属分组），直接报错。
			response.ErrorFrom(c, err)
			return
		}
		userRates, err = h.apiKeyService.GetUserGroupRates(c.Request.Context(), subject.UserID)
		if err != nil {
			// 专属倍率仅是展示增强，失败降级为分组默认倍率。
			slog.Warn("model_plaza_user_rates_failed", "error", err, "user_id", subject.UserID)
			userRates = nil
		}
	}

	visible := filterPlazaVisibleGroups(groups, allowedGroups, restrictPublicGroups)

	// 广场可匿名访问，分组文案随请求语言变化，提示中间缓存按语言区分。
	// 追加而非覆盖：CORS 中间件已为具体来源写入 Vary: Origin。
	c.Writer.Header().Add("Vary", "Accept-Language")
	out := toLocalizedModelPlazaGroups(visible, userRates, c.GetHeader("Accept-Language"))
	window := normalizeModelPlazaPerformanceWindow(c.Query("performance_window"))
	performance := h.userModelPerformance(c.Request.Context(), out, window)
	response.Success(c, modelPlazaResponse{
		Description:  rt.Description,
		USDToCNYRate: rt.USDToCNYRate,
		Models:       buildModelPlazaSummaries(out, performance, window),
		Groups:       out,
	})
}

// filterPlazaVisibleGroups 按登录态裁剪分组可见性。
// allowedGroups == nil 表示匿名（仅非专属）；非 nil 包含普通授权及有效订阅分组。
// restrictPublicGroups 为 true 时，公开分组也必须落在 allowedGroups 内，否则用户会
// 在广场看到自己实际绑定不了的分组。
func filterPlazaVisibleGroups(
	groups []service.PlazaGroup,
	allowedGroups map[int64]struct{},
	restrictPublicGroups bool,
) []service.PlazaGroup {
	visible := make([]service.PlazaGroup, 0, len(groups))
	for _, g := range groups {
		if g.IsExclusive || (restrictPublicGroups && allowedGroups != nil) {
			if allowedGroups == nil {
				continue
			}
			if _, ok := allowedGroups[g.ID]; !ok {
				continue
			}
		}
		visible = append(visible, g)
	}
	return visible
}

// toLocalizedModelPlazaGroups 转换可见分组，并把名称与描述换成请求首选语言的版本。
func toLocalizedModelPlazaGroups(visible []service.PlazaGroup, userRates map[int64]float64, acceptLanguage string) []modelPlazaGroup {
	out := make([]modelPlazaGroup, 0, len(visible))
	for i := range visible {
		group := toModelPlazaGroupDTO(&visible[i], userRates)
		group.Name, group.Description = visible[i].I18n.Localize(acceptLanguage, group.Name, group.Description)
		out = append(out, group)
	}
	return out
}

// toModelPlazaGroupDTO 将 service 层广场分组映射为白名单 DTO,并合并用户专属倍率。
func toModelPlazaGroupDTO(g *service.PlazaGroup, userRates map[int64]float64) modelPlazaGroup {
	models := make([]modelPlazaModel, 0, len(g.Models))
	for i := range g.Models {
		m := &g.Models[i]
		models = append(models, modelPlazaModel{
			Name:             m.Name,
			Platform:         m.Platform,
			Pricing:          toUserPricing(m.Pricing),
			OfficialPricing:  toModelPlazaOfficialPricing(m.OfficialPricing),
			LongContextBasis: string(m.LongContextBasis),
			TimePricing:      toModelPlazaTimePricing(m.TimePricing),
		})
	}
	dto := modelPlazaGroup{
		ID:                        g.ID,
		Name:                      g.Name,
		Description:               g.Description,
		Platform:                  g.Platform,
		SubscriptionType:          g.SubscriptionType,
		RateMultiplier:            g.RateMultiplier,
		PeakRateEnabled:           g.PeakRateEnabled,
		PeakStart:                 g.PeakStart,
		PeakEnd:                   g.PeakEnd,
		PeakRateMultiplier:        g.PeakRateMultiplier,
		IsExclusive:               g.IsExclusive,
		ImageRateIndependent:      g.ImageRateIndependent,
		ImageRateMultiplier:       g.ImageRateMultiplier,
		VideoRateIndependent:      g.VideoRateIndependent,
		VideoRateMultiplier:       g.VideoRateMultiplier,
		LongContextPricingEnabled: g.LongContextPricingEnabled,
		Models:                    models,
	}
	if rate, ok := userRates[g.ID]; ok {
		dto.UserRateMultiplier = &rate
	}
	return dto
}

// toModelPlazaTimePricing 转换分时倍率；nil 透传（JSON 省略）。
func toModelPlazaTimePricing(p *service.TimePricingSchedule) *modelPlazaTimePricing {
	if p == nil || len(p.Periods) == 0 {
		return nil
	}
	periods := make([]modelPlazaTimePricingPeriod, 0, len(p.Periods))
	for _, period := range p.Periods {
		periods = append(periods, modelPlazaTimePricingPeriod{
			StartTime:  period.StartTime,
			EndTime:    period.EndTime,
			Multiplier: period.Multiplier,
		})
	}
	return &modelPlazaTimePricing{Timezone: p.Timezone, WeekdaysOnly: p.WeekdaysOnly, Periods: periods}
}

// toModelPlazaOfficialPricing 转换官方参考价；nil 透传（前端显示 "-"）。
func toModelPlazaOfficialPricing(p *service.PlazaOfficialPricing) *modelPlazaOfficialPricing {
	if p == nil {
		return nil
	}
	return &modelPlazaOfficialPricing{
		Currency:           p.Currency,
		InputPrice:         p.InputPrice,
		OutputPrice:        p.OutputPrice,
		CacheWritePrice:    p.CacheWritePrice,
		CacheWrite1hPrice:  p.CacheWrite1hPrice,
		CacheWrite12hPrice: p.CacheWrite12hPrice,
		CacheReadPrice:     p.CacheReadPrice,
		Intervals:          toUserPricingIntervals(p.Intervals),
	}
}
