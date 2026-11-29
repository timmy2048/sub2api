package service

// Traditional Chinese notification templates converted from the Simplified
// templates with OpenCC s2twp. Regenerate with backend/scripts/generate-zh-hant.mjs.
// Proofreading edits belong in this file; running the generator again overwrites them.

func init() {
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventAuthVerifyCode,
		"[{{site_name}}] 信箱驗證碼",
		notificationEmailCard("#4f46e5", "信箱驗證碼", `

<p>{{recipient_name}}，您好：</p>
<p>您的驗證碼是：</p>
<p style="font-size: 32px; font-weight: 700; letter-spacing: 8px; text-align: center;">{{verification_code}}</p>
<p>驗證碼將在 <strong>{{expires_in_minutes}}</strong> 分鐘後失效。</p>
<p>如果不是您本人操作，請忽略此郵件。</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventAuthPasswordReset,
		"[{{site_name}}] 密碼重置請求",
		notificationEmailCard("#7c3aed", "密碼重置", `

<p>{{recipient_name}}，您好：</p>
<p>我們收到了您的密碼重置請求，請點選下方按鈕設定新密碼。</p>
<p><a class="button" href="{{reset_url}}">重置密碼</a></p>
<p>此連結將在 <strong>{{expires_in_minutes}}</strong> 分鐘後失效。</p>
<p class="muted">如果按鈕無法點選，請複製以下連結到瀏覽器中開啟：<br>{{reset_url}}</p>
<p>如果不是您本人操作，請忽略此郵件。</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventNotificationEmailVerifyCode,
		"[{{site_name}}] 通知信箱驗證碼",
		notificationEmailCard("#0ea5e9", "通知信箱驗證", `

<p>{{recipient_name}}，您好：</p>
<p>您正在新增額外的通知信箱，請輸入以下驗證碼完成驗證。</p>
<p style="font-size: 32px; font-weight: 700; letter-spacing: 8px; text-align: center;">{{verification_code}}</p>
<p>驗證碼將在 <strong>{{expires_in_minutes}}</strong> 分鐘後失效。</p>
<p>如果不是您本人操作，請忽略此郵件。</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventSubscriptionPurchaseSuccess,
		"[{{site_name}}] 訂閱購買成功",
		notificationEmailCard("#2563eb", "訂閱已開通", `

<p>{{recipient_name}}，您好：</p>
<p>您的 <strong>{{subscription_group}}</strong> 訂閱已成功開通，有效期 <strong>{{subscription_days}}</strong> 天。</p>
<p>到期時間：<strong>{{expiry_time}}</strong></p>
<p>訂單號：{{order_id}}</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventSubscriptionExpiryReminder,
		"[{{site_name}}] 訂閱將在 {{days_remaining}} 天後到期",
		notificationEmailCard("#f97316", "訂閱到期提醒", `

<p>{{recipient_name}}，您好：</p>
<p>您的 <strong>{{subscription_group}}</strong> 訂閱將在 <strong>{{days_remaining}}</strong> 天後到期。</p>
<p>到期時間：<strong>{{expiry_time}}</strong></p>
<p class="muted"><a href="{{unsubscribe_url}}">退訂此類訂閱提醒</a></p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventBalanceLow,
		"[{{site_name}}] 餘額不足提醒",
		notificationEmailCard("#d97706", "餘額不足提醒", `

<p>{{recipient_name}}，您好：</p>
<p>您當前餘額為 <strong>${{current_balance}}</strong>，已低於提醒閾值 <strong>${{threshold}}</strong>。</p>
<p>請及時充值以免服務中斷。</p>
<p><a class="button" href="{{recharge_url}}">立即充值</a></p>
<p class="muted"><a href="{{unsubscribe_url}}">退訂此類餘額提醒</a></p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventBalanceRechargeSuccess,
		"[{{site_name}}] 餘額充值成功",
		notificationEmailCard("#16a34a", "餘額充值成功", `

<p>{{recipient_name}}，您好：</p>
<p>您的餘額充值 <strong>${{recharge_amount}}</strong> 已完成。</p>
<p>當前餘額：<strong>${{current_balance}}</strong></p>
			<p>訂單號：{{order_id}}</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventAccountQuotaAlert,
		"[{{site_name}}] 帳號限額告警 - {{account_name}}",
		notificationEmailCard("#dc2626", "帳號限額告警", `

<p>上游帳號 <strong>{{account_name}}</strong> 已觸發配置的額度告警閾值。</p>
<table style="width:100%;border-collapse:collapse;">
  <tr><td>帳號 ID</td><td>{{account_id}}</td></tr>
  <tr><td>平臺</td><td>{{platform}}</td></tr>
  <tr><td>維度</td><td>{{quota_dimension}}</td></tr>
  <tr><td>已用 / 限額</td><td>{{quota_used}} / {{quota_limit}}</td></tr>
  <tr><td>剩餘額度</td><td>{{quota_remaining}}</td></tr>
  <tr><td>告警閾值</td><td>{{quota_threshold}}</td></tr>
</table>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventContentModerationViolation,
		"[{{site_name}}] 帳戶風控提醒",
		notificationEmailCard("#ef4444", "帳戶風控提醒", `

<p>{{recipient_name}}，您好：</p>
<p>您的 API 請求觸發了平臺內容稽核/風控策略。</p>
<table style="width:100%;border-collapse:collapse;">
  <tr><td>觸發時間</td><td>{{triggered_at}}</td></tr>
  <tr><td>所屬分組</td><td>{{group_name}}</td></tr>
  <tr><td>命中類別 / 分數</td><td>{{moderation_category}} / {{moderation_score}}</td></tr>
  <tr><td>累計觸發次數</td><td>{{violation_count}} / {{ban_threshold}}</td></tr>
</table>
<p>請檢查請求內容，避免後續服務受到影響。</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventContentModerationDisabled,
		"[{{site_name}}] 帳戶已被禁用",
		notificationEmailCard("#b91c1c", "帳戶已被禁用", `

<p>{{recipient_name}}，您好：</p>
<p>您的帳戶在統計週期內多次觸發平臺內容稽核/風控規則，系統已自動禁用該帳戶。</p>
<table style="width:100%;border-collapse:collapse;">
  <tr><td>禁用時間</td><td>{{triggered_at}}</td></tr>
  <tr><td>所屬分組</td><td>{{group_name}}</td></tr>
  <tr><td>命中類別 / 分數</td><td>{{moderation_category}} / {{moderation_score}}</td></tr>
  <tr><td>累計觸發次數</td><td>{{violation_count}} / {{ban_threshold}}</td></tr>
</table>
<p>如需申訴或恢復帳號，請聯絡平臺管理員處理。</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventCyberPolicyNotice,
		"[{{site_name}}] 網路安全策略攔截提醒",
		notificationEmailCard("#ef4444", "網路安全策略攔截提醒", `

<p>{{recipient_name}}，您好：</p>
<p>您的請求被上游服務商的網路安全策略（cyber policy）攔截。</p>
<table style="width:100%;border-collapse:collapse;table-layout:fixed;">
  <tr><td style="width:128px;vertical-align:top;">觸發時間</td><td style="overflow-wrap:anywhere;word-break:break-word;">{{triggered_at}}</td></tr>
  <tr><td style="width:128px;vertical-align:top;">模型</td><td style="overflow-wrap:anywhere;word-break:break-word;">{{model}}</td></tr>
  <tr><td style="width:128px;vertical-align:top;">所屬分組</td><td style="overflow-wrap:anywhere;word-break:break-word;">{{group_name}}</td></tr>
  <tr><td style="width:128px;vertical-align:top;">上游說明</td><td style="overflow-wrap:anywhere;word-break:break-all;white-space:pre-wrap;">{{upstream_message}}</td></tr>
</table>
<p>如認為系誤判，可調整請求措辭後重試，或申請獲得授權的安全訪問許可權。</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventOpsAlert,
		"[運維告警][{{severity}}] {{rule_name}}",
		notificationEmailCard("#ea580c", "運維告警", `

<p><strong>規則</strong>：{{rule_name}}</p>
<p><strong>嚴重級別</strong>：{{severity}}</p>
<p><strong>狀態</strong>：{{alert_status}}</p>
<p><strong>指標</strong>：{{metric_type}} {{operator}} {{metric_value}}（閾值 {{threshold_value}}）</p>
<p><strong>觸發時間</strong>：{{triggered_at}}</p>
<p><strong>說明</strong>：{{alert_description}}</p>
`),
	)
	registerTraditionalNotificationEmailTemplate(
		NotificationEmailEventOpsScheduledReport,
		"[運維報表] {{report_name}}",
		notificationEmailTraditionalOpsReportHTML,
	)
}

func registerTraditionalNotificationEmailTemplate(event, subject, html string) {
	locales, ok := notificationEmailOfficialTemplates[event]
	if !ok {
		return
	}
	locales[notificationEmailLocaleTraditional] = notificationEmailOfficialTemplate{
		Subject: subject,
		HTML:    html,
	}
}

const notificationEmailTraditionalOpsReportHTML = `<!DOCTYPE html>
<html lang="zh-Hant">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <style>
    body { margin: 0; padding: 24px 12px; background: #f4f6f8; color: #1f2937; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft JhengHei", sans-serif; }
    .container { width: 100%; max-width: 680px; margin: 0 auto; background: #ffffff; border: 1px solid #dfe7ea; border-radius: 8px; overflow: hidden; }
    .header { padding: 28px 32px 24px; background: #0f766e; color: #ffffff; }
    .eyebrow { margin: 0 0 8px; color: #ccfbf1; font-size: 12px; font-weight: 700; letter-spacing: 0; text-transform: uppercase; }
    h1 { margin: 0; font-size: 26px; line-height: 1.3; }
    .header p { margin: 8px 0 0; color: #e6fffb; font-size: 14px; }
    .content { padding: 28px 32px 32px; }
    .meta { width: 100%; margin: 0 0 20px; border-collapse: collapse; background: #f8fafc; border: 1px solid #e2e8f0; }
    .meta td { padding: 10px 12px; border-bottom: 1px solid #e2e8f0; font-size: 13px; vertical-align: top; }
    .meta tr:last-child td { border-bottom: 0; }
    .meta-label { width: 112px; color: #64748b; font-weight: 600; }
    .section-title { margin: 28px 0 12px; color: #0f172a; font-size: 16px; line-height: 1.4; }
    .metric-grid { width: 100%; border-collapse: separate; border-spacing: 8px; margin: -8px; }
    .metric-cell { width: 50%; padding: 14px 16px; border: 1px solid #e2e8f0; background: #ffffff; vertical-align: top; }
    .metric-label { display: block; color: #64748b; font-size: 12px; line-height: 1.4; }
    .metric-value { display: block; margin-top: 6px; color: #0f172a; font-size: 20px; font-weight: 700; line-height: 1.2; }
    .metric-value.good { color: #15803d; }
    .metric-value.alert { color: #b91c1c; }
    .detail { width: 100%; border-collapse: collapse; }
    .detail td { padding: 10px 12px; border-bottom: 1px solid #e2e8f0; font-size: 13px; }
    .detail td:first-child { width: 56%; color: #475569; }
    .detail td:last-child { color: #0f172a; font-weight: 600; text-align: right; }
    .report-detail { margin-top: 28px; }
    .report-detail:empty { display: none; }
    .footer { padding: 18px 32px; background: #f8fafc; border-top: 1px solid #e2e8f0; color: #64748b; font-size: 12px; line-height: 1.6; }
    @media only screen and (max-width: 620px) {
      body { padding: 0; }
      .container { border: 0; border-radius: 0; }
      .header, .content, .footer { padding-left: 20px; padding-right: 20px; }
      .metric-grid, .metric-grid tbody, .metric-grid tr, .metric-cell { display: block; width: 100% !important; box-sizing: border-box; }
      .metric-cell { margin: 8px 0; }
    }
  </style>
</head>
<body>
  <div class="container">
    <div class="header">
      <p class="eyebrow">運維報表</p>
      <h1>{{report_name}}</h1>
      <p>{{site_name}} 的執行概覽</p>
    </div>
    <div class="content">
      <table class="meta" role="presentation">
        <tr><td class="meta-label">報表</td><td>{{report_name}}</td></tr>
        <tr><td class="meta-label">型別</td><td>{{report_type}}</td></tr>
        <tr><td class="meta-label">統計週期</td><td>{{report_start_time}} 至 {{report_end_time}} (UTC)</td></tr>
      </table>

      <div style="display: {{report_summary_display}};">
      <h2 class="section-title">請求概覽</h2>
      <table class="metric-grid" role="presentation"><tr>
        <td class="metric-cell"><span class="metric-label">總請求數</span><span class="metric-value">{{report_total_requests}}</span></td>
        <td class="metric-cell"><span class="metric-label">成功請求</span><span class="metric-value good">{{report_success_count}}</span></td>
      </tr><tr>
        <td class="metric-cell"><span class="metric-label">SLA 錯誤</span><span class="metric-value alert">{{report_sla_error_count}}</span></td>
        <td class="metric-cell"><span class="metric-label">業務限流</span><span class="metric-value">{{report_business_limited_count}}</span></td>
      </tr></table>

      <h2 class="section-title">可靠性</h2>
      <table class="detail" role="presentation">
        <tr><td>SLA</td><td>{{report_sla}}</td></tr>
        <tr><td>錯誤率</td><td>{{report_error_rate}}</td></tr>
        <tr><td>上游錯誤率（不含 429 / 529）</td><td>{{report_upstream_error_rate}}</td></tr>
        <tr><td>上游錯誤（不含 429 / 529）</td><td>{{report_upstream_error_count_excl_429_529}}</td></tr>
        <tr><td>上游 429 / 529</td><td>{{report_upstream_429_count}} / {{report_upstream_529_count}}</td></tr>
      </table>

      <h2 class="section-title">延遲表現</h2>
      <table class="detail" role="presentation">
        <tr><td>請求延遲 p50 / p99</td><td>{{report_latency_p50}} / {{report_latency_p99}}</td></tr>
        <tr><td>首 Token 時間 p50 / p99</td><td>{{report_ttft_p50}} / {{report_ttft_p99}}</td></tr>
      </table>

      <h2 class="section-title">吞吐量</h2>
      <table class="detail" role="presentation">
        <tr><td>Token 消耗</td><td>{{report_tokens}}</td></tr>
        <tr><td>QPS（當前 / 峰值 / 平均）</td><td>{{report_qps_current}} / {{report_qps_peak}} / {{report_qps_avg}}</td></tr>
        <tr><td>TPS（當前 / 峰值 / 平均）</td><td>{{report_tps_current}} / {{report_tps_peak}} / {{report_tps_avg}}</td></tr>
      </table>

      </div>
      <div class="report-detail" style="display: {{report_detail_display}};">{{report_html}}</div>
    </div>
    <div class="footer">此郵件由 {{site_name}} 自動傳送，請勿直接回覆。</div>
  </div>
</body>
</html>`

func notificationEmailTraditionalSampleVariables() map[string]string {
	variables := map[string]string{
		"site_name":           defaultSiteName,
		"recipient_name":      "張三",
		"recipient_email":     "user@example.com",
		"verification_code":   "123456",
		"expires_in_minutes":  "15",
		"reset_url":           "https://example.com/reset-password?token=preview",
		"subscription_group":  "Claude Pro",
		"subscription_days":   "30",
		"expiry_time":         "2026-06-18 12:00",
		"days_remaining":      "3",
		"current_balance":     "12.34",
		"threshold":           "20.00",
		"recharge_url":        "https://example.com/recharge",
		"recharge_amount":     "50.00",
		"order_id":            "1024",
		"unsubscribe_url":     "https://example.com/unsubscribe",
		"account_id":          "1001",
		"account_name":        "openai-main",
		"platform":            "openai",
		"quota_dimension":     "每日額度",
		"quota_used":          "80.00",
		"quota_limit":         "100.00",
		"quota_remaining":     "20.00",
		"quota_threshold":     "20%",
		"triggered_at":        "2026-05-20 12:00:00",
		"group_name":          "預設分組",
		"moderation_category": "violence",
		"moderation_score":    "0.982",
		"violation_count":     "2",
		"ban_threshold":       "3",
		"rule_name":           "錯誤率過高",
		"severity":            "critical",
		"alert_status":        "firing",
		"metric_type":         "error_rate",
		"operator":            ">=",
		"metric_value":        "12.50",
		"threshold_value":     "10.00",
		"alert_description":   "最近 10 分鐘錯誤率超過閾值",
		"report_name":         "日報",
		"report_type":         "daily_summary",
		"report_start_time":   "2026-07-18T01:00:26Z",
		"report_end_time":     "2026-07-19T01:00:26Z",
		"report_html":         "<h2>日報</h2><p>請求量：2,374</p>",
	}
	addNotificationEmailOpsSummarySampleVariables(variables)
	return variables
}
