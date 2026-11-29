// Generate the Traditional Chinese locale and email templates from Simplified
// Chinese with OpenCC s2twp (Taiwan vocabulary), plus a short list of corrections
// for OpenCC mistakes that would read oddly in this app.
//
//   npm install --prefix /tmp/opencc-work opencc-js
//   node backend/scripts/generate-zh-hant.mjs
//
// Re-running overwrites frontend/src/i18n/locales/zh-Hant, the Traditional legal
// note, and backend/internal/service/notification_email_zh_hant.go.

import { createRequire } from 'node:module'
import fs from 'node:fs'
import path from 'node:path'

const require = createRequire(import.meta.url)
function findRepoRoot(start) {
  let dir = start
  while (dir !== path.dirname(dir)) {
    if (fs.existsSync(path.join(dir, 'frontend')) && fs.existsSync(path.join(dir, 'backend'))) {
      return dir
    }
    dir = path.dirname(dir)
  }
  throw new Error('repository root not found')
}

const root = findRepoRoot(path.dirname(new URL(import.meta.url).pathname))

function loadOpenCC() {
  const candidates = [
    '/tmp/opencc-work/node_modules/opencc-js',
    path.join(root, 'node_modules/opencc-js')
  ]
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) return require(candidate)
  }
  throw new Error('opencc-js is not installed. See the header comment in this script.')
}

const { Converter } = loadOpenCC()
const convertOpenCC = Converter({ from: 'cn', to: 'twp' })

// Phrases OpenCC would collapse or mistranslate. The token is restored after conversion.
const locks = [
  ['激活', '激活'],
  ['参数', '參數']
]

const corrections = [
  ['控制檯', '主控台'],
  ['儀表盤', '儀表板'],
  ['質量', '品質'],
  ['郵箱', '信箱'],
  ['賬', '帳'],
  // OpenCC keeps 天后 as the deity name, so "N days later" has to be restored.
  ['天后到期', '天後到期'],
  // 稽覈 is a rare variant; 稽核 is the ordinary Taiwan word for this review.
  ['稽覈', '稽核'],
  // 回复 in an email footer means "reply", which is 回覆.
  ['請勿直接回復', '請勿直接回覆']
]

function toTraditional(input) {
  let text = input
  locks.forEach((pair, index) => {
    text = text.split(pair[0]).join(`@@ZH${index}@@`)
  })
  text = convertOpenCC(text)
  for (const [from, to] of corrections) {
    text = text.split(from).join(to)
  }
  locks.forEach((pair, index) => {
    text = text.split(`@@ZH${index}@@`).join(pair[1])
  })
  return text
}

function walk(dir, files = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) walk(full, files)
    else files.push(full)
  }
  return files
}

function copyLocaleTree() {
  const source = path.join(root, 'frontend/src/i18n/locales/zh')
  const target = path.join(root, 'frontend/src/i18n/locales/zh-Hant')
  fs.rmSync(target, { recursive: true, force: true })
  fs.cpSync(source, target, { recursive: true })
  for (const file of walk(target)) {
    const original = fs.readFileSync(file, 'utf8')
    fs.writeFileSync(file, toTraditional(original))
  }
}

function copyLegal() {
  const source = path.join(root, 'docs/legal/admin-compliance.zh.md')
  const target = path.join(root, 'docs/legal/admin-compliance.zh-Hant.md')
  fs.writeFileSync(target, toTraditional(fs.readFileSync(source, 'utf8')))
}

function extractBalanced(source, openIndex) {
  let depth = 0
  let inRaw = false
  let inString = false
  let escape = false
  for (let i = openIndex; i < source.length; i++) {
    const ch = source[i]
    if (inRaw) {
      if (ch === '`') inRaw = false
      continue
    }
    if (inString) {
      if (escape) {
        escape = false
        continue
      }
      if (ch === '\\') {
        escape = true
        continue
      }
      if (ch === '"') inString = false
      continue
    }
    if (ch === '`') {
      inRaw = true
      continue
    }
    if (ch === '"') {
      inString = true
      continue
    }
    if (ch === '{') depth++
    if (ch === '}') {
      depth--
      if (depth === 0) return source.slice(openIndex, i + 1)
    }
  }
  throw new Error(`unbalanced delimiter at ${openIndex}`)
}

function goQuote(value) {
  return JSON.stringify(value)
}

function parseCardCall(block) {
  const marker = 'notificationEmailCard('
  const start = block.indexOf(marker)
  if (start < 0) return null
  let i = start + marker.length
  const args = []
  while (args.length < 3) {
    while (i < block.length && /[\s,]/.test(block[i])) i++
    if (block[i] === '"') {
      let value = ''
      i++
      while (i < block.length) {
        if (block[i] === '\\') {
          value += block[i + 1]
          i += 2
          continue
        }
        if (block[i] === '"') {
          i++
          break
        }
        value += block[i]
        i++
      }
      args.push(value)
      continue
    }
    if (block[i] === '`') {
      const end = block.indexOf('`', i + 1)
      if (end < 0) throw new Error('unterminated raw string in email card')
      args.push(block.slice(i + 1, end))
      i = end + 1
      continue
    }
    throw new Error(`unexpected email card argument at ${block.slice(i, i + 40)}`)
  }
  return args
}

function parseSubject(block) {
  const match = block.match(/Subject:\s*"((?:\\.|[^"\\])*)"/)
  if (!match) throw new Error('email template is missing Subject')
  return JSON.parse(`"${match[1]}"`)
}

function extractOpsHTML(source) {
  const marker = 'if normalizeNotificationLocale(locale) == notificationEmailLocaleChinese {'
  const start = source.indexOf(marker)
  if (start < 0) throw new Error('ops report simplified template was not found')
  const returnAt = source.indexOf('return `', start)
  const end = source.indexOf('`', returnAt + 'return `'.length)
  if (returnAt < 0 || end < 0) throw new Error('ops report raw string was not found')
  return source.slice(returnAt + 'return `'.length, end)
}

function extractSampleMap(source) {
  const marker = 'notificationEmailLocaleChinese {'
  const start = source.indexOf(marker)
  const mapAt = source.indexOf('variables := map[string]string{', start)
  if (mapAt < 0) throw new Error('simplified sample variables were not found')
  const open = source.indexOf('{', mapAt)
  return extractBalanced(source, open)
}

function generateEmailTemplates() {
  const sourcePath = path.join(root, 'backend/internal/service/notification_email_service.go')
  const source = fs.readFileSync(sourcePath, 'utf8')
  const opsHTML = toTraditional(extractOpsHTML(source))
    .replace('lang="zh-CN"', 'lang="zh-Hant"')
    .replaceAll('Microsoft YaHei', 'Microsoft JhengHei')
  const blocks = []
  let cursor = 0
  const needle = 'notificationEmailLocaleChinese: {'
  while (true) {
    const found = source.indexOf(needle, cursor)
    if (found < 0) break
    const open = source.indexOf('{', found)
    const block = extractBalanced(source, open)
    const subject = toTraditional(parseSubject(block))
    if (block.includes('notificationEmailOpsScheduledReportTemplate')) {
      blocks.push({ kind: 'ops', subject })
    } else {
      const card = parseCardCall(block)
      if (!card) throw new Error(`could not parse a simplified email template near ${found}`)
      blocks.push({
        kind: 'card',
        subject,
        accent: card[0],
        title: toTraditional(card[1]),
        body: toTraditional(card[2])
      })
    }
    cursor = found + block.length
  }
  if (blocks.length < 2) throw new Error(`expected email templates, found ${blocks.length}`)

  const events = [
    'NotificationEmailEventAuthVerifyCode',
    'NotificationEmailEventAuthPasswordReset',
    'NotificationEmailEventNotificationEmailVerifyCode',
    'NotificationEmailEventSubscriptionPurchaseSuccess',
    'NotificationEmailEventSubscriptionExpiryReminder',
    'NotificationEmailEventBalanceLow',
    'NotificationEmailEventBalanceRechargeSuccess',
    'NotificationEmailEventAccountQuotaAlert',
    'NotificationEmailEventContentModerationViolation',
    'NotificationEmailEventContentModerationDisabled',
    'NotificationEmailEventCyberPolicyNotice',
    'NotificationEmailEventOpsAlert',
    'NotificationEmailEventOpsScheduledReport'
  ]
  if (blocks.length !== events.length) {
    throw new Error(`template count ${blocks.length} != event count ${events.length}`)
  }

  const lines = []
  lines.push('package service')
  lines.push('')
  lines.push('// Traditional Chinese notification templates converted from the Simplified')
  lines.push('// templates with OpenCC s2twp. Regenerate with backend/scripts/generate-zh-hant.mjs.')
  lines.push('// Proofreading edits belong in this file; running the generator again overwrites them.')
  lines.push('')
  lines.push('func init() {')
  blocks.forEach((block, index) => {
    const event = events[index]
    if (block.kind === 'ops') {
      lines.push('\tregisterTraditionalNotificationEmailTemplate(')
      lines.push(`\t\t${event},`)
      lines.push(`\t\t${goQuote(block.subject)},`)
      lines.push('\t\tnotificationEmailTraditionalOpsReportHTML,')
      lines.push('\t)')
      return
    }
    if (block.body.includes('`')) throw new Error(`${event} body contains a backtick`)
    lines.push('\tregisterTraditionalNotificationEmailTemplate(')
    lines.push(`\t\t${event},`)
    lines.push(`\t\t${goQuote(block.subject)},`)
    lines.push(`\t\tnotificationEmailCard(${goQuote(block.accent)}, ${goQuote(block.title)}, \``)
    lines.push(block.body.replace(/\s+$/, ''))
    lines.push('`),')
    lines.push('\t)')
  })
  lines.push('}')
  lines.push('')
  lines.push('func registerTraditionalNotificationEmailTemplate(event, subject, html string) {')
  lines.push('\tlocales, ok := notificationEmailOfficialTemplates[event]')
  lines.push('\tif !ok {')
  lines.push('\t\treturn')
  lines.push('\t}')
  lines.push('\tlocales[notificationEmailLocaleTraditional] = notificationEmailOfficialTemplate{')
  lines.push('\t\tSubject: subject,')
  lines.push('\t\tHTML:    html,')
  lines.push('\t}')
  lines.push('}')
  lines.push('')
  lines.push('const notificationEmailTraditionalOpsReportHTML = `' + opsHTML + '`')
  lines.push('')
  const sampleMap = toTraditional(extractSampleMap(source))
  lines.push('func notificationEmailTraditionalSampleVariables() map[string]string {')
  lines.push('\tvariables := map[string]string' + sampleMap)
  lines.push('\taddNotificationEmailOpsSummarySampleVariables(variables)')
  lines.push('\treturn variables')
  lines.push('}')
  lines.push('')

  const target = path.join(root, 'backend/internal/service/notification_email_zh_hant.go')
  fs.writeFileSync(target, lines.join('\n'))
  return blocks.length
}

copyLocaleTree()
copyLegal()
const count = generateEmailTemplates()
console.log(`generated zh-Hant locale, legal note, and ${count} email templates`)
