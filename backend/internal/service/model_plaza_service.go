package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

// PlazaOfficialPricing 模型广场展示用的官方参考价（USD per token），与计费同源：
// LiteLLM → 内置兜底价卡 → 模型策略。字段为 nil 表示该项缺失（0 视为未配置）。
type PlazaOfficialPricing struct {
	// Currency is the provider's native quote currency. Numeric prices above are
	// normalized USD values from the billing catalog and must be converted for CNY.
	Currency           string
	InputPrice         *float64
	OutputPrice        *float64
	CacheWritePrice    *float64 // 5m 缓存写入（= LiteLLM cache_creation）
	CacheWrite1hPrice  *float64 // 1h 缓存写入，仅计费会区分 5m/1h 时给出
	CacheWrite12hPrice *float64 // OpenAI 12h cache-write price
	CacheReadPrice     *float64
	// Intervals 官方长上下文阶梯（多档时给出），不受分组开关影响。
	Intervals []PricingInterval
}

// PlazaModel 模型广场中单个模型条目：按实收口径合成的展示定价 + 官方参考价。
type PlazaModel struct {
	Name            string
	Platform        string
	Pricing         *ChannelModelPricing
	OfficialPricing *PlazaOfficialPricing
	// LongContextBasis 多档时的计价基准（整单 / 仅超出部分），单档为空。
	LongContextBasis ContextPricingBasis
	// TimePricing 计费会生效的分时倍率时段；无分时为 nil。
	TimePricing *TimePricingSchedule
}

// PlazaGroup 模型广场中以分组为顶层的条目。
//
// 与 AvailableGroupRef 相比多了 Description 与 Models；Models 首先取该分组
// 可用账号的 model_mapping，并与渠道支持模型/定价交叉过滤；没有渠道绑定的
// 分组也不会丢失自己的账号模型。
type PlazaGroup struct {
	ID                 int64
	Name               string
	Description        string
	I18n               GroupI18n
	Platform           string
	SubscriptionType   string
	RateMultiplier     float64
	PeakRateEnabled    bool
	PeakStart          string
	PeakEnd            string
	PeakRateMultiplier float64
	IsExclusive        bool
	// 图片按次实付倍率：ImageRateIndependent 为 true 时，图片计费模型的实付
	// = 档位价 × ImageRateMultiplier，不乘分组/用户专属倍率（与计费口径一致）。
	ImageRateIndependent bool
	ImageRateMultiplier  float64
	// 视频独立倍率与图片独立倍率分别配置，开启时覆盖分组/用户专属倍率。
	VideoRateIndependent bool
	VideoRateMultiplier  float64
	// LongContextPricingEnabled 分组是否按上下文长度应用阶梯价；关闭时模型展示的是最低档。
	LongContextPricingEnabled bool
	Models                    []PlazaModel
}

// modelPlazaAccountRepository is the narrow account dependency used to verify
// that a channel model is actually available inside a specific group. The
// availability query deliberately ignores transient rate-limit/overload state
// so a temporarily unhealthy account does not make a configured model vanish
// from the public catalog.
type modelPlazaAccountRepository interface {
	ListModelAvailabilityCandidates(ctx context.Context, groupID *int64, platforms []string, includeGrouped bool) ([]Account, error)
}

// ModelPlazaService 聚合模型广场数据。
//
// 模型枚举来自分组可用账号的 model_mapping；渠道提供候选名称与定价。
// token 模型的展示单价与阶梯由 BillingService 的阶梯表查询给出（与扣费走
// 同一条解析链与计费函数），图片/按次模型沿用渠道/分组档位价。
type ModelPlazaService struct {
	channelRepo    ChannelRepository
	groupRepo      GroupRepository
	accountRepo    modelPlazaAccountRepository
	pricingService *PricingService
	billingService *BillingService
	resolver       *ModelPricingResolver
}

// NewModelPlazaService 创建模型广场服务。
func NewModelPlazaService(
	channelRepo ChannelRepository,
	groupRepo GroupRepository,
	pricingService *PricingService,
	billingService *BillingService,
	resolver *ModelPricingResolver,
	accountRepo AccountRepository,
) *ModelPlazaService {
	return &ModelPlazaService{
		channelRepo:    channelRepo,
		groupRepo:      groupRepo,
		accountRepo:    accountRepo,
		pricingService: pricingService,
		billingService: billingService,
		resolver:       resolver,
	}
}

// ListGroups 返回模型广场数据：每个活跃分组附带其可用模型与定价。
//
// 模型枚举以分组账号的 model_mapping 为准，渠道模型用于补充定价与无映射账号的候选：
//   - 渠道按 lower(name) 排序后遍历，保证同名模型去重结果确定；
//   - 有模型映射的分组只显示自身账号映射中的模型，分组之间不互相继承模型；
//   - 没有渠道绑定但有精确模型映射的分组仍会输出模型，价格可由全局价卡补充；
//   - 同分组同名模型「先见者胜」，仅当已存条目无定价而新条目有定价时升级替换；
//   - token 模型的单价与阶梯按实收口径合成（见 ResolveContextPricingSchedule），
//     图片计费模型的档位价按实收口径合成（见 plazaImageDisplayPricing）；
//   - 每个模型附带官方参考价（查不到为 nil）；
//   - 只返回 Models 非空的分组；分组按 RateMultiplier 升序（同倍率按名称），
//     组内模型按名称排序。
//
// 可见性过滤（专属分组）不在此层做，由 handler 按登录态裁剪。
func (s *ModelPlazaService) ListGroups(ctx context.Context) ([]PlazaGroup, error) {
	channels, err := s.channelRepo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	groups, err := s.groupRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active groups: %w", err)
	}
	groupModelCatalog, err := s.loadGroupModelCatalog(ctx, groups)
	if err != nil {
		return nil, err
	}

	sort.SliceStable(channels, func(i, j int) bool {
		return strings.ToLower(channels[i].Name) < strings.ToLower(channels[j].Name)
	})

	byGroup := make(map[int64]*PlazaGroup, len(groups))
	groupEnt := make(map[int64]*Group, len(groups))
	order := make([]int64, 0, len(groups))
	for i := range groups {
		g := &groups[i]
		byGroup[g.ID] = &PlazaGroup{
			ID:                        g.ID,
			Name:                      g.Name,
			Description:               g.Description,
			I18n:                      g.I18n,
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
		}
		groupEnt[g.ID] = g
		order = append(order, g.ID)
	}

	type modelKey struct {
		platform string
		name     string
	}
	// modelIdx[groupID][platform+modelName] = index into byGroup[groupID].Models
	modelIdx := make(map[int64]map[modelKey]int, len(groups))
	activeChannelGroups := make(map[int64]struct{}, len(groups))
	for i := range channels {
		ch := &channels[i]
		if ch.Status != StatusActive {
			continue
		}
		ch.normalizeBillingModelSource()
		supported := ch.SupportedModels()

		for _, gid := range ch.GroupIDs {
			pg, ok := byGroup[gid]
			if !ok {
				continue
			}
			activeChannelGroups[gid] = struct{}{}
			supportedForGroup := supported
			if s.accountRepo != nil && !ch.RestrictModels {
				if catalog := groupModelCatalog[gid]; catalog != nil {
					if extra := catalog.exactModels(); len(extra) > 0 {
						seen := make(map[string]struct{}, len(supported)+len(extra))
						for j := range supported {
							seen[strings.ToLower(strings.TrimSpace(supported[j].Platform))+"\x00"+strings.ToLower(strings.TrimSpace(supported[j].Name))] = struct{}{}
						}
						additions := make([]SupportedModel, 0, len(extra))
						for j := range extra {
							key := strings.ToLower(strings.TrimSpace(extra[j].Platform)) + "\x00" + strings.ToLower(strings.TrimSpace(extra[j].Name))
							if _, ok := seen[key]; ok {
								continue
							}
							seen[key] = struct{}{}
							additions = append(additions, extra[j])
						}
						if len(additions) > 0 {
							supportedForGroup = append(append([]SupportedModel(nil), supported...), additions...)
						}
					}
				}
			}
			fillGlobalPricingFallback(s.pricingService, supportedForGroup)
			idx := modelIdx[gid]
			if idx == nil {
				idx = make(map[modelKey]int, len(supportedForGroup))
				modelIdx[gid] = idx
			}
			for j := range supportedForGroup {
				m := supportedForGroup[j]
				if pg.Platform == PlatformComposite {
					if !isConcreteRequestPlatform(m.Platform) {
						continue
					}
				} else if m.Platform != pg.Platform {
					continue
				}
				g := groupEnt[gid]
				if s.accountRepo != nil {
					catalog := groupModelCatalog[gid]
					if catalog == nil || !catalog.allows(m.Platform, m.Name) {
						continue
					}
				}
				if g.ModelAllowlistEnabled() && !g.ModelAllowlist.Allows(m.Name) {
					continue
				}
				key := modelKey{platform: m.Platform, name: m.Name}
				if at, seen := idx[key]; seen {
					// 先见者胜；仅当已存条目无定价而新条目有定价时升级。
					if pg.Models[at].Pricing == nil && m.Pricing != nil {
						pg.Models[at].Pricing = m.Pricing
					}
					continue
				}
				idx[key] = len(pg.Models)
				pg.Models = append(pg.Models, PlazaModel{
					Name:     m.Name,
					Platform: m.Platform,
					Pricing:  m.Pricing,
				})
			}
		}
	}

	// A group may have account-level model mappings without being attached to a
	// channel. In that case channel data cannot be the visibility gate: the
	// account mappings are the persisted routing capability. Materialize their
	// exact model names here so every configured group is represented. Channel
	// pricing, when present, is still applied later by fillDisplayPricing.
	if s.accountRepo != nil {
		for _, gid := range order {
			if _, hasActiveChannel := activeChannelGroups[gid]; hasActiveChannel {
				continue
			}
			catalog := groupModelCatalog[gid]
			if catalog == nil {
				continue
			}
			g := groupEnt[gid]
			candidates := make([]SupportedModel, 0)
			for _, m := range catalog.exactModels() {
				if g.Platform == PlatformComposite {
					if !isConcreteRequestPlatform(m.Platform) {
						continue
					}
				} else if m.Platform != g.Platform {
					continue
				}
				if g.ModelAllowlistEnabled() && !g.ModelAllowlist.Allows(m.Name) {
					continue
				}
				candidates = append(candidates, m)
			}
			fillGlobalPricingFallback(s.pricingService, candidates)
			pg := byGroup[gid]
			idx := modelIdx[gid]
			if idx == nil {
				idx = make(map[modelKey]int, len(candidates))
				modelIdx[gid] = idx
			}
			for _, m := range candidates {
				key := modelKey{platform: m.Platform, name: m.Name}
				if _, seen := idx[key]; seen {
					continue
				}
				idx[key] = len(pg.Models)
				pg.Models = append(pg.Models, PlazaModel{
					Name:     m.Name,
					Platform: m.Platform,
					Pricing:  m.Pricing,
				})
			}
		}
	}

	officialMemo := make(map[string]*PlazaOfficialPricing)
	out := make([]PlazaGroup, 0, len(order))
	for _, gid := range order {
		pg := byGroup[gid]
		if len(pg.Models) == 0 {
			continue
		}
		sort.SliceStable(pg.Models, func(i, j int) bool {
			if pg.Models[i].Name != pg.Models[j].Name {
				return pg.Models[i].Name < pg.Models[j].Name
			}
			return pg.Models[i].Platform < pg.Models[j].Platform
		})
		g := groupEnt[gid]
		for j := range pg.Models {
			s.fillDisplayPricing(ctx, &pg.Models[j], g)
			pg.Models[j].OfficialPricing = s.lookupOfficialPricing(ctx, pg.Models[j].Platform, pg.Models[j].Name, officialMemo)
		}
		out = append(out, *pg)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RateMultiplier != out[j].RateMultiplier {
			return out[i].RateMultiplier < out[j].RateMultiplier
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

type plazaGroupModelCatalog struct {
	byPlatform map[string]*plazaPlatformModelCatalog
}

type plazaPlatformModelCatalog struct {
	unrestricted bool
	exact        map[string]string
	patterns     []string
}

func (c *plazaGroupModelCatalog) allows(platform, model string) bool {
	if c == nil {
		return false
	}
	entry := c.byPlatform[platform]
	if entry == nil {
		return false
	}
	if entry.unrestricted {
		return true
	}
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" {
		return false
	}
	if _, ok := entry.exact[model]; ok {
		return true
	}
	for _, pattern := range entry.patterns {
		if groupAllowlistPatternMatches(pattern, model) {
			return true
		}
	}
	return false
}

func (c *plazaGroupModelCatalog) exactModels() []SupportedModel {
	if c == nil {
		return nil
	}
	out := make([]SupportedModel, 0)
	for platform, entry := range c.byPlatform {
		if entry == nil || entry.unrestricted {
			continue
		}
		for _, name := range entry.exact {
			out = append(out, SupportedModel{Name: name, Platform: platform})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Platform != out[j].Platform {
			return out[i].Platform < out[j].Platform
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// loadGroupModelCatalog builds the per-group, per-platform model capability set
// from persisted account model_mapping keys. Empty mappings retain their
// existing unrestricted semantics. Wildcards are intentional admin
// configuration and are matched as anchored patterns; concrete names are
// compared after trim + lowercase and never by substring/prefix.
func (s *ModelPlazaService) loadGroupModelCatalog(ctx context.Context, groups []Group) (map[int64]*plazaGroupModelCatalog, error) {
	if s.accountRepo == nil {
		return nil, nil
	}
	accounts, err := s.accountRepo.ListModelAvailabilityCandidates(ctx, nil, domain.ConcretePlatformIDs(), true)
	if err != nil {
		return nil, fmt.Errorf("list group account model candidates: %w", err)
	}

	activeGroups := make(map[int64]struct{}, len(groups))
	for i := range groups {
		activeGroups[groups[i].ID] = struct{}{}
	}

	out := make(map[int64]*plazaGroupModelCatalog)
	for i := range accounts {
		account := &accounts[i]
		mapping := account.GetModelMapping()
		for _, groupID := range account.GroupIDs {
			if _, ok := activeGroups[groupID]; !ok {
				continue
			}
			groupCatalog := out[groupID]
			if groupCatalog == nil {
				groupCatalog = &plazaGroupModelCatalog{byPlatform: make(map[string]*plazaPlatformModelCatalog)}
				out[groupID] = groupCatalog
			}
			platformCatalog := groupCatalog.byPlatform[account.Platform]
			if platformCatalog == nil {
				platformCatalog = &plazaPlatformModelCatalog{exact: make(map[string]string)}
				groupCatalog.byPlatform[account.Platform] = platformCatalog
			}
			if len(mapping) == 0 {
				platformCatalog.unrestricted = true
				continue
			}
			for configuredModel := range mapping {
				configuredModel = strings.TrimSpace(configuredModel)
				if configuredModel == "" {
					continue
				}
				if strings.Contains(configuredModel, "*") {
					platformCatalog.patterns = append(platformCatalog.patterns, configuredModel)
					continue
				}
				platformCatalog.exact[strings.ToLower(configuredModel)] = configuredModel
			}
		}
	}
	return out, nil
}

// fillDisplayPricing 把模型的展示定价换成实收口径：
// token 模型取计费阶梯表（单价与档位均由真实计费函数得出），
// 图片/按次模型（或阶梯表不可用时）沿用渠道定价与分组图片档位价。
func (s *ModelPlazaService) fillDisplayPricing(ctx context.Context, m *PlazaModel, g *Group) {
	// DeepSeek's official peak pricing is part of the product contract even when
	// a group has no channel-level time_pricing row (e.g. account-only groups).
	// Apply a canonical fallback after every pricing branch below.
	defer func() {
		m.TimePricing = deepSeekPlazaTimePricing(m.Platform, m.TimePricing)
	}()
	if groupPricing := matchGroupModelPricing(g, m.Name); groupPricing != nil {
		m.Pricing = groupPricing
		// 分组模型级固定价就是实收价，不能再被分组图片兜底档位覆盖。
		// 否则模型广场会显示 image_price_1k/2k/4k，而实际按 model_pricing 扣费。
		if groupPricing.BillingMode == BillingModeImage || groupPricing.BillingMode == BillingModePerRequest {
			return
		}
	}
	if s.billingService != nil && s.resolver != nil {
		sched, err := s.billingService.ResolveContextPricingSchedule(ctx, s.resolver, ContextPricingScheduleInput{
			Model:    m.Name,
			Group:    g,
			Platform: m.Platform,
		})
		if err == nil && sched != nil && len(sched.Tiers) > 0 {
			m.Pricing = plazaImageDisplayPricing(plazaPricingFromSchedule(m.Pricing, sched), g, m.Name)
			if m.Pricing.BillingMode == BillingModeToken && len(sched.Tiers) > 1 {
				m.LongContextBasis = sched.Basis
			}
			m.TimePricing = sched.TimePricing
			return
		}
	}
	m.Pricing = plazaImageDisplayPricing(m.Pricing, g, m.Name)
}

func deepSeekPlazaTimePricing(platform string, current *TimePricingSchedule) *TimePricingSchedule {
	if !strings.EqualFold(strings.TrimSpace(platform), PlatformDeepseek) {
		return current
	}
	if current == nil || len(current.Periods) == 0 {
		return &TimePricingSchedule{
			Timezone:     "Asia/Shanghai",
			WeekdaysOnly: true,
			Periods: []TimePricingPeriod{
				{StartTime: "09:00", EndTime: "12:00", Multiplier: 2},
				{StartTime: "14:00", EndTime: "18:00", Multiplier: 2},
			},
		}
	}
	normalized := *current
	normalized.WeekdaysOnly = true
	if strings.TrimSpace(normalized.Timezone) == "" {
		normalized.Timezone = "Asia/Shanghai"
	}
	return &normalized
}

// plazaPricingFromSchedule 把阶梯表压成展示用的 ChannelModelPricing：
// 平价取首档单价，多档时 Intervals 逐档给出绝对单价；图片/按次字段沿用原始定价。
func plazaPricingFromSchedule(raw *ChannelModelPricing, sched *ContextPricingSchedule) *ChannelModelPricing {
	out := &ChannelModelPricing{BillingMode: BillingModeToken}
	if raw != nil {
		out.ImageInputPrice = raw.ImageInputPrice
		out.ImageOutputPrice = raw.ImageOutputPrice
		out.PerRequestPrice = raw.PerRequestPrice
		out.ReasoningEffortMultipliers = reasoningEffortMultipliersFromPricing(raw)
	}
	first := sched.Tiers[0]
	out.InputPrice = first.Input
	out.OutputPrice = first.Output
	out.CacheWritePrice = first.CacheWrite
	out.CacheWrite1hPrice = first.CacheWrite1h
	out.CacheWrite12hPrice = first.CacheWrite12h
	out.CacheReadPrice = first.CacheRead
	if len(sched.Tiers) > 1 {
		out.Intervals = plazaIntervalsFromTiers(sched.Tiers)
	}
	return out
}

func plazaIntervalsFromTiers(tiers []ContextPricingTier) []PricingInterval {
	intervals := make([]PricingInterval, 0, len(tiers))
	for i, t := range tiers {
		intervals = append(intervals, PricingInterval{
			MinTokens:          t.MinTokens,
			MaxTokens:          t.MaxTokens,
			TierLabel:          t.Label,
			InputPrice:         t.Input,
			OutputPrice:        t.Output,
			CacheWritePrice:    t.CacheWrite,
			CacheWrite1hPrice:  t.CacheWrite1h,
			CacheWrite12hPrice: t.CacheWrite12h,
			CacheReadPrice:     t.CacheRead,
			SortOrder:          i,
		})
	}
	return intervals
}

// plazaImageDisplayPricing 为图片计费模型合成展示定价，使档位价与实收口径一致：
// 每档（1K/2K/4K）单价 = 分组图片价 > 渠道同档位价 > 渠道默认按次价，无价的档不展示。
// 分组未配任何图片价、或模型不是生图模型时原样返回。返回克隆，不修改入参
// （渠道定价指针指向缓存共享数据）。
func plazaImageDisplayPricing(p *ChannelModelPricing, g *Group, modelName string) *ChannelModelPricing {
	if p == nil || g == nil {
		return p
	}
	// 图片端点实际扣费会优先使用分组图片档位价，即使通用 token 解析链
	// 返回了 token 模式。目录的 ImageOutputPrice 和模型名共同作为生图识别标记，
	// 普通文本模型不会被分组图片价误判。
	isImageModel := p.BillingMode == BillingModeImage || p.ImageOutputPrice != nil || isOpenAIImageBillingModelAlias(modelName)
	if !isImageModel {
		return p
	}
	if g.ImagePrice1K == nil && g.ImagePrice2K == nil && g.ImagePrice4K == nil {
		return p
	}
	channelTierPrice := func(label string) *float64 {
		for i := range p.Intervals {
			if p.Intervals[i].TierLabel == label && p.Intervals[i].PerRequestPrice != nil {
				return p.Intervals[i].PerRequestPrice
			}
		}
		return p.PerRequestPrice
	}
	tiers := []struct {
		label      string
		groupPrice *float64
	}{
		{"1K", g.ImagePrice1K},
		{"2K", g.ImagePrice2K},
		{"4K", g.ImagePrice4K},
	}
	clone := *p
	clone.BillingMode = BillingModeImage
	clone.InputPrice = nil
	clone.OutputPrice = nil
	clone.CacheWritePrice = nil
	clone.CacheWrite1hPrice = nil
	clone.CacheWrite12hPrice = nil
	clone.CacheReadPrice = nil
	clone.Intervals = make([]PricingInterval, 0, len(tiers))
	for i, t := range tiers {
		price := t.groupPrice
		if price == nil {
			price = channelTierPrice(t.label)
		}
		if price == nil {
			continue
		}
		v := *price
		clone.Intervals = append(clone.Intervals, PricingInterval{
			TierLabel:       t.label,
			PerRequestPrice: &v,
			SortOrder:       i,
		})
	}
	return &clone
}

// lookupOfficialPricing 查询模型的官方参考价（与计费同源：LiteLLM → 内置兜底 → 模型策略），
// 带 memo 避免同名模型重复解析。官方阶梯按无分组、无渠道的口径查阶梯表。
// billingService 为 nil（测试场景）或查不到时返回 nil。
func (s *ModelPlazaService) lookupOfficialPricing(ctx context.Context, platform, modelName string, memo map[string]*PlazaOfficialPricing) *PlazaOfficialPricing {
	if s.billingService == nil {
		return nil
	}
	cacheKey := strings.ToLower(strings.TrimSpace(platform)) + "\x00" + strings.ToLower(strings.TrimSpace(modelName))
	if cached, ok := memo[cacheKey]; ok {
		return cached
	}
	var result *PlazaOfficialPricing
	if mp, err := s.billingService.GetModelPricing(modelName); err == nil && mp != nil {
		result = &PlazaOfficialPricing{
			Currency:        plazaOfficialPricingCurrency(platform),
			InputPrice:      nonZeroPtr(mp.InputPricePerToken),
			OutputPrice:     nonZeroPtr(mp.OutputPricePerToken),
			CacheWritePrice: nonZeroPtr(mp.CacheCreationPricePerToken),
			CacheReadPrice:  nonZeroPtr(mp.CacheReadPricePerToken),
		}
		// 计费只在支持 5m/1h 分档时使用 1h 价，其余情况 1h 价对用户无意义。
		if mp.SupportsCacheBreakdown {
			result.CacheWrite1hPrice = nonZeroPtr(mp.CacheCreation1hPrice)
		}
		result.CacheWrite12hPrice = mp.CacheCreation12hPricePerToken
		if s.resolver != nil {
			sched, schedErr := s.billingService.ResolveContextPricingSchedule(ctx, s.resolver, ContextPricingScheduleInput{Model: modelName})
			if schedErr == nil && sched != nil && len(sched.Tiers) > 1 {
				result.Intervals = plazaIntervalsFromTiers(sched.Tiers)
			}
		}
		if result.InputPrice == nil && result.OutputPrice == nil && result.CacheWritePrice == nil &&
			result.CacheWrite1hPrice == nil && result.CacheWrite12hPrice == nil && result.CacheReadPrice == nil && len(result.Intervals) == 0 {
			result = nil
		}
	}
	memo[cacheKey] = result
	return result
}

func plazaOfficialPricingCurrency(platform string) string {
	normalized := strings.ToLower(strings.TrimSpace(platform))
	if domain.IsCNProviderPlatform(normalized) {
		return "CNY"
	}
	return "USD"
}
