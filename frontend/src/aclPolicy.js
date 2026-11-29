import JSON5 from 'json5'

// ACL 策略的数据模型：把 headscale 的 HuJSON 策略拆成可视化编辑器认识的
// 结构，编辑后再序列化回文本。没有建模的顶层键（nodeAttrs、tests…）和
// 规则里的未知字段原样留在 extra 里，避免可视化编辑把它们弄丢。

const KNOWN_KEYS = ['groups', 'tagOwners', 'hosts', 'acls', 'ssh', 'grants', 'autoApprovers']
const ACL_RULE_KEYS = ['action', 'src', 'dst', 'proto']
const SSH_RULE_KEYS = ['action', 'src', 'dst', 'users', 'checkPeriod']
const GRANT_KEYS = ['src', 'dst', 'ip', 'via']
const AUTO_APPROVER_KEYS = ['routes', 'exitNode']

export function emptyPolicy() {
  return {
    groups: {},
    tagOwners: {},
    hosts: {},
    acls: [],
    ssh: [],
    grants: [],
    autoApprovers: { routes: {}, exitNode: [], extra: {} },
    extra: {},
    keyOrder: [],
  }
}

function isPlainObject(value) {
  return value != null && typeof value === 'object' && !Array.isArray(value)
}

export function parsePolicy(raw) {
  const text = String(raw ?? '')
  if (!text.trim()) return { ok: true, policy: emptyPolicy(), hasComments: false }

  let parsed
  try {
    // JSON5 是 HuJSON 的超集：注释、尾逗号都能解析，写回的仍是标准 JSON。
    parsed = JSON5.parse(text)
  } catch (e) {
    return { ok: false, code: 'syntax', error: String((e && e.message) || e) }
  }

  if (!isPlainObject(parsed)) {
    return { ok: false, code: 'not-object', error: '' }
  }

  const policy = emptyPolicy()
  policy.keyOrder = Object.keys(parsed)
  const extra = {}

  for (const [key, value] of Object.entries(parsed)) {
    switch (key) {
      case 'groups':
      case 'tagOwners':
        if (isPlainObject(value)) {
          policy[key] = toStringListMap(value)
        } else {
          // 类型不对的已知键不再当成可编辑段，原样保留，避免保存时丢数据。
          extra[key] = value
        }
        break
      case 'hosts':
        if (isPlainObject(value)) policy.hosts = toStringMap(value)
        else extra[key] = value
        break
      case 'acls':
        if (Array.isArray(value)) policy.acls = toAclRules(value)
        else extra[key] = value
        break
      case 'ssh':
        if (Array.isArray(value)) policy.ssh = toSshRules(value)
        else extra[key] = value
        break
      case 'grants':
        if (Array.isArray(value)) policy.grants = toGrants(value)
        else extra[key] = value
        break
      case 'autoApprovers':
        if (isPlainObject(value)) policy.autoApprovers = toAutoApprovers(value)
        else extra[key] = value
        break
      default:
        extra[key] = value
    }
  }

  policy.extra = extra
  return { ok: true, policy, hasComments: containsComments(text) }
}

export function serializePolicy(policy) {
  const sections = {}

  // 只写有内容的段，插入顺序沿用原文件的顶层键顺序。
  if (Object.keys(policy.groups || {}).length > 0) sections.groups = policy.groups
  if (Object.keys(policy.tagOwners || {}).length > 0) sections.tagOwners = policy.tagOwners
  if (Object.keys(policy.hosts || {}).length > 0) sections.hosts = policy.hosts
  if ((policy.acls || []).length > 0) sections.acls = policy.acls.map(compactAclRule)
  if ((policy.ssh || []).length > 0) sections.ssh = policy.ssh.map(compactSshRule)
  if ((policy.grants || []).length > 0) sections.grants = policy.grants.map(compactGrant)
  const autoApprovers = compactAutoApprovers(policy.autoApprovers)
  if (Object.keys(autoApprovers).length > 0) sections.autoApprovers = autoApprovers
  for (const [key, value] of Object.entries(policy.extra || {})) sections[key] = value

  const out = {}
  for (const key of policy.keyOrder || []) {
    if (key in sections) out[key] = sections[key]
  }
  // 原文件里没有的段追加到末尾。
  for (const [key, value] of Object.entries(sections)) {
    if (!(key in out)) out[key] = value
  }

  return formatValue(out, 0) + '\n'
}

export function formatPolicy(raw) {
  const parsed = parsePolicy(raw)
  if (!parsed.ok) return parsed
  return { ok: true, value: serializePolicy(parsed.policy) }
}

// MARK: 编辑器可选项

// Headscale 以 `name@` 引用用户。
export function asUserReference(name) {
  return name.endsWith('@') ? name : `${name}@`
}

export function policySources(policy, users) {
  return unique([
    '*',
    'autogroup:member',
    'autogroup:admin',
    'autogroup:tagged',
    ...Object.keys(policy.groups),
    ...Object.keys(policy.tagOwners),
    ...Object.keys(policy.hosts),
    ...users.map(asUserReference),
  ])
}

// 目的地不带端口，规则编辑器保存时会补 `:*`。
export function policyDestinations(policy, users) {
  return unique([
    '*',
    'autogroup:internet',
    'autogroup:self',
    ...Object.keys(policy.groups),
    ...Object.keys(policy.tagOwners),
    ...Object.keys(policy.hosts),
    ...users.map(asUserReference),
  ])
}

// `*`、单个端口、范围，或逗号分隔的端口列表。
const PORT_SPEC = /^(\*|\d{1,5}(-\d{1,5})?(,\d{1,5}(-\d{1,5})?)*)$/

// Headscale 按最后一个冒号拆端口：`fd7a::1:22` 是 `fd7a::1` 的 22 端口。
// 冒号后面是端口、前面本身也是合法目的地，才算带了端口。
export function hasPortSpec(destination) {
  const lastColon = destination.lastIndexOf(':')
  if (lastColon <= 0 || lastColon === destination.length - 1) return false
  if (!PORT_SPEC.test(destination.slice(lastColon + 1))) return false
  return isCompleteDestination(destination.slice(0, lastColon))
}

const ALIAS_PREFIXES = ['tag:', 'group:', 'autogroup:']

function isCompleteDestination(value) {
  if (value.length === 0 || value.endsWith(':')) return false
  if (ALIAS_PREFIXES.some((prefix) => value.startsWith(prefix)) || !value.includes(':')) return true
  // headscale 不接受方括号形式，但手写策略里可能有，别给它补端口。
  if (value.startsWith('[') && value.endsWith(']')) return isIpv6(value.slice(1, -1))
  return isIpv6(value)
}

const IPV6_GROUP = /^[0-9a-fA-F]{1,4}$/
const IPV4 = /^\d{1,3}(\.\d{1,3}){3}$/

// 只够区分地址/前缀和别名，不当完整校验器。
function isIpv6(value) {
  const [address, prefixLength, ...rest] = value.split('/')
  if (rest.length > 0 || (prefixLength !== undefined && !/^\d{1,3}$/.test(prefixLength))) {
    return false
  }

  const halves = address.split('::')
  if (halves.length > 2) return false

  const groups = halves.flatMap((half) => (half.length === 0 ? [] : half.split(':')))
  if (groups.length === 0) return halves.length === 2

  const last = groups[groups.length - 1]
  const head = IPV4.test(last) ? groups.slice(0, -1) : groups
  if (!head.every((group) => IPV6_GROUP.test(group))) return false

  // 内嵌 IPv4 尾部占最后两组。
  const width = IPV4.test(last) ? head.length + 2 : groups.length
  return halves.length === 2 ? width <= 7 : width === 8
}

// headscale 不接受没有端口的目的地，补 `:*`。
export function withDefaultPort(destination) {
  const trimmed = destination.trim()
  if (trimmed.length === 0 || hasPortSpec(trimmed)) return trimmed
  return `${trimmed}:*`
}

export function isValidGroupName(name) {
  return /^group:[a-z0-9][a-z0-9-]*$/.test(name)
}

export function isValidTagName(name) {
  return /^tag:[a-z0-9][a-z0-9-]*$/.test(name)
}

export function isValidHostName(name) {
  return /^[a-z0-9][a-z0-9-]*$/.test(name)
}

export function isValidRoute(route) {
  const [address, prefixLength, ...rest] = route.split('/')
  if (rest.length > 0 || prefixLength === undefined || !/^\d{1,3}$/.test(prefixLength)) {
    return false
  }
  if (IPV4.test(address)) {
    return Number(prefixLength) <= 32 && address.split('.').every((octet) => Number(octet) <= 255)
  }
  return isIpv6(route) && Number(prefixLength) <= 128
}

// MARK: 解析辅助

function toStringListMap(value) {
  const out = {}
  for (const [key, entry] of Object.entries(value)) out[key] = toStringList(entry)
  return out
}

function toStringMap(value) {
  const out = {}
  for (const [key, entry] of Object.entries(value)) {
    if (typeof entry === 'string') out[key] = entry
  }
  return out
}

function toStringList(value) {
  if (typeof value === 'string') return [value]
  if (!Array.isArray(value)) return []
  return value.filter((entry) => typeof entry === 'string')
}

function toAclRules(value) {
  return value
    .filter((entry) => isPlainObject(entry))
    .map((entry) => {
      const rule = {
        action: typeof entry.action === 'string' ? entry.action : 'accept',
        src: toStringList(entry.src),
        dst: toStringList(entry.dst),
        extra: extraKeys(entry, ACL_RULE_KEYS),
      }
      if (typeof entry.proto === 'string' && entry.proto.length > 0) rule.proto = entry.proto
      return rule
    })
}

function toSshRules(value) {
  return value
    .filter((entry) => isPlainObject(entry))
    .map((entry) => {
      const rule = {
        action: typeof entry.action === 'string' ? entry.action : 'accept',
        src: toStringList(entry.src),
        dst: toStringList(entry.dst),
        users: toStringList(entry.users),
        extra: extraKeys(entry, SSH_RULE_KEYS),
      }
      if (typeof entry.checkPeriod === 'string' && entry.checkPeriod.length > 0) {
        rule.checkPeriod = entry.checkPeriod
      }
      return rule
    })
}

function toGrants(value) {
  return value.filter((entry) => isPlainObject(entry)).map((entry) => ({
    src: toStringList(entry.src),
    dst: toStringList(entry.dst),
    ip: toStringList(entry.ip),
    via: toStringList(entry.via),
    extra: extraKeys(entry, GRANT_KEYS),
  }))
}

function toAutoApprovers(value) {
  const routes = {}
  if (isPlainObject(value.routes)) {
    for (const [prefix, approvers] of Object.entries(value.routes)) {
      routes[prefix] = toStringList(approvers)
    }
  }
  return {
    routes,
    exitNode: toStringList(value.exitNode),
    extra: extraKeys(value, AUTO_APPROVER_KEYS),
  }
}

// 没有编辑器的字段（srcPosture、acceptEnv、app…）原样带回去。
function extraKeys(entry, known) {
  const out = {}
  for (const [key, value] of Object.entries(entry)) {
    if (!known.includes(key)) out[key] = value
  }
  return out
}

function compactAclRule(rule) {
  const out = { action: rule.action, src: rule.src, dst: rule.dst }
  if (rule.proto) out.proto = rule.proto
  return { ...out, ...rule.extra }
}

function compactSshRule(rule) {
  const out = { action: rule.action, src: rule.src, dst: rule.dst, users: rule.users }
  if (rule.checkPeriod) out.checkPeriod = rule.checkPeriod
  return { ...out, ...rule.extra }
}

function compactGrant(grant) {
  const out = { src: grant.src, dst: grant.dst }
  if (grant.ip.length > 0) out.ip = grant.ip
  if (grant.via.length > 0) out.via = grant.via
  return { ...out, ...grant.extra }
}

function compactAutoApprovers(approvers) {
  const out = {}
  if (Object.keys(approvers.routes).length > 0) out.routes = approvers.routes
  if (approvers.exitNode.length > 0) out.exitNode = approvers.exitNode
  return { ...out, ...approvers.extra }
}

function unique(values) {
  return Array.from(new Set(values.filter((value) => value.length > 0)))
}

// 扫描字符串之外是否有 // 或 /* */ 注释。JSON5 两种引号都支持。
function containsComments(raw) {
  let i = 0
  while (i < raw.length) {
    const c = raw[i]
    if (c === '"' || c === "'") {
      const quote = c
      i++
      while (i < raw.length) {
        if (raw[i] === '\\') i += 2
        else if (raw[i] === quote) { i++; break }
        else i++
      }
      continue
    }
    if (c === '/' && raw[i + 1] === '/') return true
    if (c === '/' && raw[i + 1] === '*') return true
    i++
  }
  return false
}

// MARK: 格式化

const INLINE_WIDTH = 120

// 原始值数组和短规则保持单行，和 Tailscale / Headscale 官方示例的写法一致。
function formatValue(value, depth, allowInline = false) {
  const indent = '  '.repeat(depth)
  const inner = '  '.repeat(depth + 1)

  if (Array.isArray(value)) {
    if (value.length === 0) return '[]'
    if (value.every(isPrimitive)) {
      return `[${value.map((entry) => JSON.stringify(entry)).join(', ')}]`
    }
    const entries = value.map((entry) => `${inner}${formatValue(entry, depth + 1, true)}`)
    return `[\n${entries.join(',\n')}\n${indent}]`
  }

  if (value != null && typeof value === 'object') {
    const entries = Object.entries(value)
    if (entries.length === 0) return '{}'

    if (allowInline) {
      const inline = inlineObject(entries)
      if (inline !== undefined && indent.length + inline.length <= INLINE_WIDTH) return inline
    }

    const body = entries.map(([key, entry]) => `${inner}${JSON.stringify(key)}: ${formatValue(entry, depth + 1)}`)
    return `{\n${body.join(',\n')}\n${indent}}`
  }

  return JSON.stringify(value)
}

// 有非原始值就返回 undefined，让调用方展开。
function inlineObject(entries) {
  const parts = []
  for (const [key, value] of entries) {
    if (isPrimitive(value)) {
      parts.push(`${JSON.stringify(key)}: ${JSON.stringify(value)}`)
      continue
    }
    if (Array.isArray(value) && value.every(isPrimitive)) {
      parts.push(`${JSON.stringify(key)}: [${value.map((entry) => JSON.stringify(entry)).join(', ')}]`)
      continue
    }
    return undefined
  }
  return `{ ${parts.join(', ')} }`
}

function isPrimitive(value) {
  return value === null || typeof value !== 'object'
}
