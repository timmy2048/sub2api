package service

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

type OpenAIMessagesDispatchModelConfig = domain.OpenAIMessagesDispatchModelConfig
type GroupCodexModelsManifestConfig = domain.GroupCodexModelsManifestConfig
type ReasoningEffortMapping = domain.ReasoningEffortMapping

type Group struct {
	ID             int64
	Name           string
	Description    string
	I18n           GroupI18n // 名称与描述的界面语言译文；缺失的语言沿用 Name/Description
	Platform       string
	RateMultiplier float64
	// 高峰时段倍率：peak_rate_enabled 为 true 且当前时刻处于 [PeakStart, PeakEnd) 时，
	// token 计费倍率额外乘以 PeakRateMultiplier。详见 PeakMultiplierAt。
	PeakRateEnabled    bool
	PeakStart          string
	PeakEnd            string
	PeakRateMultiplier float64
	IsExclusive        bool
	Status             string
	Hydrated           bool // indicates the group was loaded from a trusted repository source
	// DuplicateOperationID is internal persistence metadata used only to recover
	// an already committed one-click copy. It must never be mapped to API DTOs.
	DuplicateOperationID string

	SubscriptionType    string
	DailyLimitUSD       *float64
	WeeklyLimitUSD      *float64
	MonthlyLimitUSD     *float64
	DefaultValidityDays int

	// 图片生成计费配置（antigravity 和 gemini 平台使用）
	AllowImageGeneration         bool
	AllowBatchImageGeneration    bool
	ImageCountBilling            bool
	ImageRateIndependent         bool
	ImageRateMultiplier          float64
	ImagePrice1K                 *float64
	ImagePrice2K                 *float64
	ImagePrice4K                 *float64
	BatchImageDiscountMultiplier float64
	BatchImageHoldMultiplier     float64
	VideoRateIndependent         bool
	VideoRateMultiplier          float64
	VideoPrice480P               *float64
	VideoPrice720P               *float64
	VideoPrice1080P              *float64
	// VideoModelPrices is optional per-model-family per-second pricing
	// (groups.video_model_prices JSONB). Shape: family → resolution → USD/s.
	// When set for a model, overrides VideoPrice* for that model only.
	VideoModelPrices map[string]map[string]float64
	// Codex alpha/search 网页搜索单次价格（USD/次，仅 openai 平台使用）；
	// nil 表示使用默认价 defaultWebSearchPricePerCall（官方 $10/1000 次）。
	WebSearchPricePerCall *float64

	// 搜索工具显式定价（per 1k calls）。
	SearchPricePer1k *float64
	// Grok Voice 显式定价（分组级，不按文本 RateMultiplier）。
	AudioRealtimePricePerMin     *float64
	AudioTTSPricePerMillionChars *float64
	AudioSTTPricePerHour         *float64

	// ModelPricing overrides channel and built-in prices for matching models.
	// Token intervals are selected only when LongContextPricingEnabled is true.
	LongContextPricingEnabled bool
	ModelPricing              []ChannelModelPricing

	// Claude Code 客户端限制
	ClaudeCodeOnly  bool
	FallbackGroupID *int64
	// 无效请求兜底分组（仅 anthropic 平台使用）
	FallbackGroupIDOnInvalidRequest *int64

	// 模型路由配置
	// key: 模型匹配模式（支持 * 通配符，如 "claude-opus-*"）
	// value: 优先账号 ID 列表
	ModelRouting        map[string][]int64
	ModelRoutingEnabled bool

	// MCP XML 协议注入开关（仅 antigravity 平台使用）
	MCPXMLInject bool

	// 支持的模型系列（仅 antigravity 平台使用）
	// 可选值: claude, gemini_text, gemini_image
	SupportedModelScopes []string

	// 分组排序
	SortOrder int

	// OpenAI Messages 调度配置（仅 openai 平台使用）
	AllowMessagesDispatch       bool
	AllowLive                   bool
	ForceOpenAIFast             bool // 强制 OpenAI 网关请求使用 service_tier=priority
	ForceOpenAIUltrafast        bool // 对支持 Ultrafast 的模型强制 service_tier=ultrafast，优先于 ForceOpenAIFast
	FreeOpenAIFast              bool // OpenAI Fast 请求按 Standard 价格向用户计费
	RequireOAuthOnly            bool // 仅允许非 apikey 类型账号关联（OpenAI/Antigravity/Anthropic/Gemini）
	RequirePrivacySet           bool // 调度时仅允许 privacy 已成功设置的账号（OpenAI/Antigravity/Anthropic/Gemini）
	DefaultMappedModel          string
	MessagesDispatchModelConfig OpenAIMessagesDispatchModelConfig
	ModelAllowlist              GroupModelAllowlist
	// CodexModelsManifestConfig 开启后，普通模型列表与 Codex manifest 优先使用
	// 固定账号列表拉取并合并，不经过调度器（仅 openai 平台）。
	CodexModelsManifestConfig GroupCodexModelsManifestConfig

	// RPMLimit 分组级每分钟请求数上限（0 = 不限制）。
	// 一旦设置即接管该分组用户的限流（覆盖用户级 rpm_limit），可被 user-group rpm_override 进一步覆盖。
	RPMLimit int

	// MaxReasoningEffort limits the effective Anthropic/OpenAI reasoning effort.
	// Empty means unlimited; supported values are minimal/low/medium/high/xhigh/max.
	MaxReasoningEffort string
	// MaxReasoningEffortOverLimit is the access control when an explicit effort
	// exceeds the ceiling: downgrade (default) or deny.
	MaxReasoningEffortOverLimit string
	// ReasoningEffortMappings rewrites explicit request values before applying the ceiling.
	ReasoningEffortMappings []ReasoningEffortMapping

	// 分组利润控制（五个 token 计费平台可启用）。
	// 调度准入条件：账号倍率 U 满足 U <= D*(1-margin-buffer)，
	// D 为请求用户当刻有效下游倍率（用户覆盖 ?? 分组默认，再乘高峰因子）。
	// 只过滤候选账号，不改变既有排序/评分/粘性/熔断。
	ProfitControlEnabled bool
	ProfitMinMargin      float64 // 最低毛利率，小数存储（0.30=30%）
	ProfitSafetyBuffer   float64 // 安全缓冲，小数，与 margin 相加后从 D 中扣除

	// 专属方案锁定调度（migration 263）。开关与 IsExclusive（可见性/绑定
	// 访问控制）解耦：订阅组默认 IsExclusive=true 但不跑锁定调度，只有
	// ExclusiveSchedulingEnabled=true 的分组走锁定调度（首期仅 anthropic
	// 平台），其余分组保持共享调度不变。参数仅在开关开启时被调度读取。
	ExclusiveSchedulingEnabled  bool
	ExclusiveIdleReleaseMinutes int     // 锁空闲自动释放分钟数
	ExclusivePreemptIdleMinutes int     // 满载抢占阈值分钟数
	ExclusiveCooldownMinSeconds int     // 漏斗冷却下限秒数
	ExclusiveCooldownMaxSeconds int     // 漏斗冷却上限秒数
	ExclusiveSafetyRatio        float64 // 漏斗安全线=停调阈值×该比例
	ExclusiveLockMaxConcurrency int     // 锁持有者单账号并发上限，0=账号槽上限
	// 参数随机化区间（migration 264）：每账号在区间内按账号 ID 确定性
	// 取稳定值，避免全池固定参数形成共同行为特征。区间两端均为 0 表示
	// 未配置，回退上面的固定值（锁内并发/空闲释放）或账号 base_rpm。
	ExclusiveLockConcurrencyMin    int // 锁内并发随机区间下限
	ExclusiveLockConcurrencyMax    int // 锁内并发随机区间上限
	ExclusiveIdleReleaseMinMinutes int // 空闲释放随机区间下限（分钟）
	ExclusiveIdleReleaseMaxMinutes int // 空闲释放随机区间上限（分钟）
	ExclusiveRPMMin                int // 账号 RPM 随机区间下限
	ExclusiveRPMMax                int // 账号 RPM 随机区间上限

	CreatedAt time.Time
	UpdatedAt time.Time

	AccountGroups           []AccountGroup
	AccountCount            int64
	ActiveAccountCount      int64
	RateLimitedAccountCount int64
}

// IsGroupBindableInSimpleMode is the shared policy for groups that may be
// surfaced and bound to accounts while running in simple mode.
func IsGroupBindableInSimpleMode(group *Group) bool {
	return group != nil && group.Platform != PlatformComposite
}

func (g *Group) IsActive() bool {
	return g.Status == StatusActive
}

func (g *Group) IsSubscriptionType() bool {
	return g.SubscriptionType == SubscriptionTypeSubscription
}

func (g *Group) HasDailyLimit() bool {
	return g.DailyLimitUSD != nil && *g.DailyLimitUSD > 0
}

func (g *Group) HasWeeklyLimit() bool {
	return g.WeeklyLimitUSD != nil && *g.WeeklyLimitUSD > 0
}

func (g *Group) HasMonthlyLimit() bool {
	return g.MonthlyLimitUSD != nil && *g.MonthlyLimitUSD > 0
}

// GetImagePrice 根据 image_size 返回对应的图片生成价格
// 如果分组未配置价格，返回 nil（调用方应使用默认值）
func (g *Group) GetImagePrice(imageSize string) *float64 {
	switch imageSize {
	case "1K":
		return g.ImagePrice1K
	case "2K":
		return g.ImagePrice2K
	case "4K":
		return g.ImagePrice4K
	default:
		// 未知尺寸默认按 2K 计费
		return g.ImagePrice2K
	}
}

// GetVideoPrice 根据 resolution 返回对应的视频生成价格。
// 如果分组未配置价格，返回 nil（调用方应使用默认值）。
func (g *Group) GetVideoPrice(resolution string) *float64 {
	switch NormalizeVideoBillingResolutionOrDefault(resolution) {
	case VideoBillingResolution480P:
		return g.VideoPrice480P
	case VideoBillingResolution720P:
		return g.VideoPrice720P
	case VideoBillingResolution1080P:
		return g.VideoPrice1080P
	default:
		return g.VideoPrice480P
	}
}

// GetVideoPriceForModel prefers VideoModelPrices for the model family, then flat columns.
func (g *Group) GetVideoPriceForModel(model, resolution string) *float64 {
	if g == nil {
		return nil
	}
	if price := LookupVideoModelPrice(g.VideoModelPrices, model, resolution); price != nil {
		return price
	}
	return g.GetVideoPrice(resolution)
}

// VideoPriceConfig builds billing config including optional per-model map.
func (g *Group) VideoPriceConfig() *VideoPriceConfig {
	if g == nil {
		return nil
	}
	return &VideoPriceConfig{
		Price480P:   g.VideoPrice480P,
		Price720P:   g.VideoPrice720P,
		Price1080P:  g.VideoPrice1080P,
		ModelPrices: NormalizeVideoModelPrices(g.VideoModelPrices),
	}
}

// IsGroupContextValid reports whether a group from context has the fields required for routing decisions.
func IsGroupContextValid(group *Group) bool {
	if group == nil {
		return false
	}
	if group.ID <= 0 {
		return false
	}
	if !group.Hydrated {
		return false
	}
	if group.Platform == "" || group.Status == "" {
		return false
	}
	return true
}

// GetRoutingAccountIDs 根据请求模型获取路由账号 ID 列表
// 返回匹配的优先账号 ID 列表，如果没有匹配规则则返回 nil
func (g *Group) GetRoutingAccountIDs(requestedModel string) []int64 {
	if !g.ModelRoutingEnabled || len(g.ModelRouting) == 0 || requestedModel == "" {
		return nil
	}

	// 1. 精确匹配优先
	if accountIDs, ok := g.ModelRouting[requestedModel]; ok && len(accountIDs) > 0 {
		return accountIDs
	}

	// 2. 通配符匹配（前缀匹配）
	for pattern, accountIDs := range g.ModelRouting {
		if matchModelPattern(pattern, requestedModel) && len(accountIDs) > 0 {
			return accountIDs
		}
	}

	return nil
}

// matchModelPattern 检查模型是否匹配模式
// 支持 * 通配符，如 "claude-opus-*" 匹配 "claude-opus-4-20250514"
func matchModelPattern(pattern, model string) bool {
	if pattern == model {
		return true
	}

	// 处理 * 通配符（仅支持末尾通配符）
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(model, prefix)
	}

	return false
}

// parseMinutes 把 "HH:MM" 解析为当日分钟数（0..1439），格式非法返回 (0,false)。
// 手工解析而非 time.Parse：本函数位于每请求的计费热路径（PeakMultiplierAt），
// 避免对静态配置字符串重复走 layout 解析与 time.Time 分配。
// 接受集与 time.Parse("15:04", s) 完全一致（存量数据按旧解析写入，不得收窄）：
// 小时 1–2 位数字（0..23，允许不补零如 "1:30"），分钟固定 2 位数字（00..59）。
func parseMinutes(hhmm string) (int, bool) {
	colon := strings.IndexByte(hhmm, ':')
	if (colon != 1 && colon != 2) || len(hhmm)-colon-1 != 2 {
		return 0, false
	}
	h := 0
	for i := 0; i < colon; i++ {
		d := hhmm[i] - '0'
		if d > 9 {
			return 0, false
		}
		h = h*10 + int(d)
	}
	m1, m2 := hhmm[colon+1]-'0', hhmm[colon+2]-'0'
	if m1 > 9 || m2 > 9 {
		return 0, false
	}
	m := int(m1)*10 + int(m2)
	if h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// PeakMultiplierAt 返回指定时刻 now 的高峰因子。
//   - 未启用 / 未配置 / 配置非法（start>=end 或格式错误） / 非高峰时段 → 返回 1.0（安全降级）
//   - 区间为左闭右开 [PeakStart, PeakEnd)，仅支持当日区间，不支持跨天（如 22:00-次日02:00）
//   - 时刻基于全局系统时区（timezone.Location）判定
//
// 该方法是纯函数，不读取任何外部状态，便于单测。
func (g *Group) PeakMultiplierAt(now time.Time) float64 {
	if g == nil || !g.IsSubscriptionType() || !g.PeakRateEnabled || g.PeakStart == "" || g.PeakEnd == "" {
		return 1.0
	}
	start, ok1 := parseMinutes(g.PeakStart)
	end, ok2 := parseMinutes(g.PeakEnd)
	if !ok1 || !ok2 || start >= end {
		return 1.0
	}
	t := now.In(timezone.Location())
	cur := t.Hour()*60 + t.Minute()
	if cur >= start && cur < end {
		return g.PeakRateMultiplier
	}
	return 1.0
}

// ValidatePeakRateConfig 是高峰倍率配置的唯一校验来源，供 handler 与 service 层共用。
// enabled=true 时仅允许订阅类型分组；并要求 start/end 合法且 end>start（不支持跨天），multiplier>=0。
// multiplier=0 是允许的，表示高峰 token 请求按 0 倍计费，可用于折扣/免费策略。
// enabled=false 时放行（不关心类型）。subscriptionType 为空按 standard 处理。
func ValidatePeakRateConfig(subscriptionType string, enabled bool, start, end string, multiplier float64) error {
	if !enabled {
		return nil
	}
	if subscriptionType != SubscriptionTypeSubscription {
		return errors.New("高峰时段倍率仅支持订阅类型分组")
	}
	if start == "" || end == "" {
		return errors.New("peak_rate_enabled 为 true 时 peak_start 与 peak_end 必填")
	}
	st, okStart := parseMinutes(start)
	if !okStart {
		return fmt.Errorf("peak_start 格式应为 HH:MM，got %q", start)
	}
	en, okEnd := parseMinutes(end)
	if !okEnd {
		return fmt.Errorf("peak_end 格式应为 HH:MM，got %q", end)
	}
	if st >= en {
		return errors.New("peak_end 必须大于 peak_start（不支持跨天区间，如 22:00-02:00）")
	}
	if multiplier < 0 {
		return errors.New("peak_rate_multiplier 不能为负")
	}
	return nil
}

// NormalizePeakRateConfig 归一化最终落库的高峰配置，CreateGroup 与 UpdateGroup 两条写路径共用（唯一收口）：
//   - 非订阅类型分组不携带任何高峰配置，一律清空（enabled=false、窗口置空、倍率归 1.0）；
//   - 订阅分组关闭高峰时保留已配置的合法窗口（便于临时停用后再启用），
//     但清掉无法解析的脏字符串与负倍率，避免脏数据入库。
//
// 与 ValidatePeakRateConfig 的分工：enabled=true 时校验已保证各字段合法，本函数为无操作；
// enabled=false 时校验放行，由本函数兜底清洗。调用顺序为先归一化、后校验，
// 使"订阅转标准"这类更新能静默清空高峰配置而不是被校验拒绝。
func NormalizePeakRateConfig(subscriptionType string, enabled bool, start, end string, multiplier float64) (bool, string, string, float64) {
	if subscriptionType != SubscriptionTypeSubscription {
		return false, "", "", 1.0
	}
	if !enabled {
		if _, ok := parseMinutes(start); !ok {
			start = ""
		}
		if _, ok := parseMinutes(end); !ok {
			end = ""
		}
		if multiplier < 0 {
			multiplier = 1.0
		}
	}
	return enabled, start, end, multiplier
}

// computePeakAwareMultipliers 把"基础 token 倍率 base"（已含系统/分组/用户级倍率，但不含高峰）
// 拆分为最终 token 倍率与图片按次倍率：图片按次倍率基于 base 现算、不受高峰影响；token 倍率在 base 上叠加高峰因子。
// gateway_service.recordUsageCore 与 openai_gateway_service.RecordUsage 共用此函数，
// 锁死"高峰因子只乘入 token 倍率、图片按次倍率不受影响"这一叠加顺序——任何调换都会被 group_peak_rate_test 覆盖。
func computePeakAwareMultipliers(apiKey *APIKey, base float64, now time.Time) (text, image float64) {
	image = resolveImageRateMultiplier(apiKey, base)
	peak := 1.0
	if apiKey != nil && apiKey.Group != nil {
		peak = apiKey.Group.PeakMultiplierAt(now)
	}
	text = base * peak
	return
}

// validProfitControlRatio 判定 margin/buffer 是否为可落库的合法小数：[0,1) 且非 NaN/Inf。
func validProfitControlRatio(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v < 1
}

// NormalizeGroupPlatform 把创建分组时省略的 platform 归一化为默认平台。
// handler 的入参预校验必须与 CreateGroup 落库时用同一个归一化结果，否则
// 「省略 platform + 启用利润控制」会被 handler 以「平台不支持」400 掉，
// 而该分组本会被建成受支持的 anthropic 分组。
func NormalizeGroupPlatform(platform string) string {
	if platform == "" {
		return PlatformAnthropic
	}
	return platform
}

// ValidateProfitControlConfig 是分组利润控制配置的唯一校验来源，handler 与 service 层共用。
// enabled=true 时仅允许五个可计费平台分组；margin/buffer 各自 ∈ [0,1)，且 margin+buffer < 1
// （相加 >=1 时阈值 <=0，所有可核价账号都会被排除，视为配置错误而不是静默全黑）。
// enabled=false 时放行（不关心平台），由 Normalize 兜底清洗数值。
func ValidateProfitControlConfig(platform string, enabled bool, minMargin, safetyBuffer float64) error {
	if !enabled {
		return nil
	}
	if !profitControlPlatformSupported(platform) {
		return errors.New("利润控制仅支持 openai、anthropic、gemini、grok、antigravity 平台分组")
	}
	if !validProfitControlRatio(minMargin) {
		return fmt.Errorf("profit_min_margin 应为 [0,1) 的小数，got %v", minMargin)
	}
	if !validProfitControlRatio(safetyBuffer) {
		return fmt.Errorf("profit_safety_buffer 应为 [0,1) 的小数，got %v", safetyBuffer)
	}
	if minMargin+safetyBuffer >= 1 {
		return errors.New("profit_min_margin 与 profit_safety_buffer 之和必须小于 1，否则将排除全部账号")
	}
	return nil
}

// NormalizeProfitControlConfig 归一化最终落库的利润控制配置，CreateGroup 与 UpdateGroup 共用（唯一收口）：
//   - 非五个平台分组不携带利润控制，一律重置为默认（关、0、0）；
//   - 支持平台关闭开关时保留合法数值（便于再次启用），清洗 NaN/Inf/越界脏值。
//
// 与 ValidateProfitControlConfig 的分工同高峰倍率：先归一化、后校验，
// 使"openai 转其他平台"这类更新能静默清空利润配置而不是被校验拒绝。
func NormalizeProfitControlConfig(platform string, enabled bool, minMargin, safetyBuffer float64) (bool, float64, float64) {
	if !profitControlPlatformSupported(platform) {
		return false, 0, 0
	}
	if !enabled {
		if !validProfitControlRatio(minMargin) {
			minMargin = 0
		}
		if !validProfitControlRatio(safetyBuffer) {
			safetyBuffer = 0
		}
	}
	return enabled, minMargin, safetyBuffer
}

func profitControlPlatformSupported(platform string) bool {
	switch platform {
	case PlatformOpenAI, PlatformAnthropic, PlatformGemini, PlatformGrok, PlatformAntigravity:
		return true
	default:
		return false
	}
}

// GetSearchPricePer1k returns explicit search/tool price per 1k calls if configured.
func (g *Group) GetSearchPricePer1k() *float64 {
	if g == nil {
		return nil
	}
	return g.SearchPricePer1k
}

// ExclusiveSchedulingConfig 是专属锁定调度的分组级参数集合。零值字段在
// Effective() 中回落到默认值，兼容 migration 263 之前落库/缓存的分组快照。
type ExclusiveSchedulingConfig struct {
	Enabled            bool
	IdleReleaseMinutes int
	PreemptIdleMinutes int
	CooldownMinSeconds int
	CooldownMaxSeconds int
	SafetyRatio        float64
	LockMaxConcurrency int
	// 随机区间（migration 264）；两端均为 0=未配置，回退固定值。
	LockConcurrencyMin    int
	LockConcurrencyMax    int
	IdleReleaseMinMinutes int
	IdleReleaseMaxMinutes int
	RPMMin                int
	RPMMax                int
}

// DefaultExclusiveSchedulingConfig 返回专属调度参数默认值（与 migration 263
// 列默认值一致）：空闲 12 分钟释放、满载抢占空闲 3 分钟、漏斗冷却
// 60s–3600s、安全线为停调阈值的 85%、锁内并发上限 5。
func DefaultExclusiveSchedulingConfig() ExclusiveSchedulingConfig {
	return ExclusiveSchedulingConfig{
		Enabled:               false,
		IdleReleaseMinutes:    12,
		PreemptIdleMinutes:    3,
		CooldownMinSeconds:    60,
		CooldownMaxSeconds:    3600,
		SafetyRatio:           0.85,
		LockMaxConcurrency:    5,
		LockConcurrencyMin:    4,
		LockConcurrencyMax:    8,
		IdleReleaseMinMinutes: 8,
		IdleReleaseMaxMinutes: 16,
		RPMMin:                10,
		RPMMax:                20,
	}
}

// Effective 把零值/非法字段回落到默认值，返回调度热路径可直接使用的配置。
// LockMaxConcurrency 的 0 是合法语义（用账号并发槽上限），不回落；
// 但负值视为脏数据回落到默认 5。
func (c ExclusiveSchedulingConfig) Effective() ExclusiveSchedulingConfig {
	d := DefaultExclusiveSchedulingConfig()
	if c.IdleReleaseMinutes <= 0 {
		c.IdleReleaseMinutes = d.IdleReleaseMinutes
	}
	if c.PreemptIdleMinutes <= 0 {
		c.PreemptIdleMinutes = d.PreemptIdleMinutes
	}
	if c.CooldownMinSeconds <= 0 {
		c.CooldownMinSeconds = d.CooldownMinSeconds
	}
	if c.CooldownMaxSeconds <= 0 {
		c.CooldownMaxSeconds = d.CooldownMaxSeconds
	}
	if c.CooldownMaxSeconds < c.CooldownMinSeconds {
		c.CooldownMaxSeconds = c.CooldownMinSeconds
	}
	if math.IsNaN(c.SafetyRatio) || math.IsInf(c.SafetyRatio, 0) || c.SafetyRatio <= 0 || c.SafetyRatio > 1 {
		c.SafetyRatio = d.SafetyRatio
	}
	if c.LockMaxConcurrency < 0 {
		c.LockMaxConcurrency = d.LockMaxConcurrency
	}
	// 随机区间：任一端非法（负数、单端为 0、min>max）整对清零，
	// 回退固定值，兼容旧快照与脏数据。
	c.LockConcurrencyMin, c.LockConcurrencyMax = sanitizeExclusiveRange(c.LockConcurrencyMin, c.LockConcurrencyMax)
	c.IdleReleaseMinMinutes, c.IdleReleaseMaxMinutes = sanitizeExclusiveRange(c.IdleReleaseMinMinutes, c.IdleReleaseMaxMinutes)
	c.RPMMin, c.RPMMax = sanitizeExclusiveRange(c.RPMMin, c.RPMMax)
	return c
}

// sanitizeExclusiveRange 校验随机区间：两端同为 0 是合法的未配置；
// 其余情形须 1<=min<=max，否则清零回退固定值。
func sanitizeExclusiveRange(min, max int) (int, int) {
	if min == 0 && max == 0 {
		return 0, 0
	}
	if min < 1 || max < min {
		return 0, 0
	}
	return min, max
}

// exclusiveAccountValue 在 [min,max] 内按账号 ID + 参数名确定性取稳定值：
// 同账号同参数恒定（重启/多实例一致），不同账号散布于区间，
// 不同参数用不同盐避免三项同涨同落形成新的共同特征。
func exclusiveAccountValue(accountID int64, param string, min, max int) int {
	if max <= min {
		return min
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(param))
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(accountID))
	_, _ = h.Write(b[:])
	return min + int(h.Sum64()%uint64(max-min+1))
}

// AccountLockConcurrency 返回该账号的锁内并发上限：配了随机区间取
// 账号稳定值，否则回退固定 LockMaxConcurrency（0=账号槽上限）。
func (c ExclusiveSchedulingConfig) AccountLockConcurrency(accountID int64) int {
	if c.LockConcurrencyMin > 0 {
		return exclusiveAccountValue(accountID, "lock_concurrency", c.LockConcurrencyMin, c.LockConcurrencyMax)
	}
	return c.LockMaxConcurrency
}

// AccountIdleReleaseMinutes 返回该账号的锁空闲释放分钟数。
func (c ExclusiveSchedulingConfig) AccountIdleReleaseMinutes(accountID int64) int {
	if c.IdleReleaseMinMinutes > 0 {
		return exclusiveAccountValue(accountID, "idle_release_minutes", c.IdleReleaseMinMinutes, c.IdleReleaseMaxMinutes)
	}
	return c.IdleReleaseMinutes
}

// AccountRPM 返回该账号的 RPM 上限；未配区间返回 0，调用方回退账号 base_rpm。
func (c ExclusiveSchedulingConfig) AccountRPM(accountID int64) int {
	if c.RPMMin > 0 {
		return exclusiveAccountValue(accountID, "rpm", c.RPMMin, c.RPMMax)
	}
	return 0
}

// ExclusiveConfig 返回分组的专属调度参数（已 Effective 归一化）。
func (g *Group) ExclusiveConfig() ExclusiveSchedulingConfig {
	if g == nil {
		return DefaultExclusiveSchedulingConfig()
	}
	return ExclusiveSchedulingConfig{
		Enabled:               g.ExclusiveSchedulingEnabled,
		IdleReleaseMinutes:    g.ExclusiveIdleReleaseMinutes,
		PreemptIdleMinutes:    g.ExclusivePreemptIdleMinutes,
		CooldownMinSeconds:    g.ExclusiveCooldownMinSeconds,
		CooldownMaxSeconds:    g.ExclusiveCooldownMaxSeconds,
		SafetyRatio:           g.ExclusiveSafetyRatio,
		LockMaxConcurrency:    g.ExclusiveLockMaxConcurrency,
		LockConcurrencyMin:    g.ExclusiveLockConcurrencyMin,
		LockConcurrencyMax:    g.ExclusiveLockConcurrencyMax,
		IdleReleaseMinMinutes: g.ExclusiveIdleReleaseMinMinutes,
		IdleReleaseMaxMinutes: g.ExclusiveIdleReleaseMaxMinutes,
		RPMMin:                g.ExclusiveRPMMin,
		RPMMax:                g.ExclusiveRPMMax,
	}.Effective()
}

// RunsExclusiveScheduling 判定分组是否跑锁定调度：开关开启且为 anthropic
// 平台（首期范围）。openai 等平台即使开关开启也走原共享路径——OpenAI 有
// 独立调度器，平行实现后置，运营不应给非 anthropic 分组开此开关。
func (g *Group) RunsExclusiveScheduling() bool {
	return g != nil && g.ExclusiveSchedulingEnabled && g.Platform == PlatformAnthropic
}

// ValidateExclusiveSchedulingConfig 是专属调度配置的唯一校验来源，handler
// 与 service 层共用。enabled=true 时仅允许 anthropic 平台分组（首期），
// 各数值须落在合理区间；enabled=false 时放行，由 Normalize 兜底清洗。
func ValidateExclusiveSchedulingConfig(platform string, cfg ExclusiveSchedulingConfig) error {
	if !cfg.Enabled {
		return nil
	}
	if platform != PlatformAnthropic {
		return errors.New("专属锁定调度首期仅支持 anthropic 平台分组")
	}
	if cfg.IdleReleaseMinutes < 1 || cfg.IdleReleaseMinutes > 120 {
		return fmt.Errorf("exclusive_idle_release_minutes 应为 1-120，got %d", cfg.IdleReleaseMinutes)
	}
	if cfg.PreemptIdleMinutes < 1 || cfg.PreemptIdleMinutes > cfg.IdleReleaseMinutes {
		return fmt.Errorf("exclusive_preempt_idle_minutes 应为 1-%d（不超过空闲释放），got %d", cfg.IdleReleaseMinutes, cfg.PreemptIdleMinutes)
	}
	if cfg.CooldownMinSeconds < 0 || cfg.CooldownMinSeconds > 86400 {
		return fmt.Errorf("exclusive_cooldown_min_seconds 应为 0-86400，got %d", cfg.CooldownMinSeconds)
	}
	if cfg.CooldownMaxSeconds < cfg.CooldownMinSeconds || cfg.CooldownMaxSeconds > 86400 {
		return fmt.Errorf("exclusive_cooldown_max_seconds 应为 %d-86400，got %d", cfg.CooldownMinSeconds, cfg.CooldownMaxSeconds)
	}
	if math.IsNaN(cfg.SafetyRatio) || math.IsInf(cfg.SafetyRatio, 0) || cfg.SafetyRatio <= 0 || cfg.SafetyRatio > 1 {
		return fmt.Errorf("exclusive_safety_ratio 应为 (0,1] 的小数，got %v", cfg.SafetyRatio)
	}
	if cfg.LockMaxConcurrency < 0 || cfg.LockMaxConcurrency > 100 {
		return fmt.Errorf("exclusive_lock_max_concurrency 应为 0-100，got %d", cfg.LockMaxConcurrency)
	}
	if err := validateExclusiveRange("exclusive_lock_concurrency", cfg.LockConcurrencyMin, cfg.LockConcurrencyMax, 100); err != nil {
		return err
	}
	if err := validateExclusiveRange("exclusive_idle_release", cfg.IdleReleaseMinMinutes, cfg.IdleReleaseMaxMinutes, 120); err != nil {
		return err
	}
	if err := validateExclusiveRange("exclusive_rpm", cfg.RPMMin, cfg.RPMMax, 1000); err != nil {
		return err
	}
	// 抢占阈值不得超过任一账号的空闲释放值，否则短释放账号永不被抢占。
	if cfg.IdleReleaseMinMinutes > 0 && cfg.PreemptIdleMinutes > cfg.IdleReleaseMinMinutes {
		return fmt.Errorf("exclusive_preempt_idle_minutes 应为 1-%d（不超过空闲释放区间下限），got %d", cfg.IdleReleaseMinMinutes, cfg.PreemptIdleMinutes)
	}
	return nil
}

// validateExclusiveRange 校验随机区间：两端同为 0=未配置放行；
// 其余须 1<=min<=max<=cap。
func validateExclusiveRange(name string, min, max, cap int) error {
	if min == 0 && max == 0 {
		return nil
	}
	if min < 1 || max < min || max > cap {
		return fmt.Errorf("%s 区间应为 1<=min<=max<=%d 或同为 0（未配置），got %d-%d", name, cap, min, max)
	}
	return nil
}

// NormalizeExclusiveSchedulingConfig 归一化最终落库的专属调度配置，
// CreateGroup 与 UpdateGroup 共用（唯一收口），分工同利润控制：
// 先归一化、后校验。非 anthropic 平台不携带锁定调度，一律重置默认（关）；
// anthropic 关闭开关时保留合法数值便于再次启用，清洗脏值。
func NormalizeExclusiveSchedulingConfig(platform string, cfg ExclusiveSchedulingConfig) ExclusiveSchedulingConfig {
	if platform != PlatformAnthropic {
		return DefaultExclusiveSchedulingConfig()
	}
	if !cfg.Enabled {
		eff := cfg.Effective()
		eff.Enabled = false
		return eff
	}
	return cfg
}
