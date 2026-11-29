<template>
  <div class="policy-editor">
    <el-alert
      v-if="hasComments"
      class="pe-alert"
      type="warning"
      :closable="false"
      show-icon
      :title="t('策略里有注释', 'This policy contains comments')"
      :description="t('可视化编辑会重新生成策略文本：注释会丢失、排版会统一。需要原样保留注释或格式，请到「源码」里编辑。', 'Visual edits regenerate the policy text — comments are dropped and formatting is normalized. Use the Source tab to preserve them.')"
    />

    <template v-if="section === 'rules'">
      <section class="pe-section">
        <div class="pe-head">
          <div>
            <div class="pe-title">{{ t('访问规则', 'Access rules') }}</div>
            <div class="pe-desc">{{ t('从上到下匹配，未匹配的流量默认拒绝。目的地需要带端口，不写端口会自动补 :*。', 'Rules are evaluated top to bottom. Traffic is denied unless a rule allows it. Destinations need a port; :* is added when it is missing.') }}</div>
          </div>
          <el-button type="primary" plain :icon="Plus" @click="openRule('acl')">{{ t('添加', 'Add') }}</el-button>
        </div>
        <div class="pe-list">
          <div v-if="!policy.acls.length" class="pe-empty">{{ t('还没有访问规则。', 'No access rules are defined yet.') }}</div>
          <div v-for="(rule, index) in policy.acls" :key="'acl-' + index" class="pe-row">
            <div class="pe-main">
              <span class="pe-action" :class="{ allow: rule.action === 'accept' }">{{ actionLabel(rule.action) }}</span>
              <span class="pe-chips"><span v-for="value in rule.src" :key="value" class="pe-chip">{{ value }}</span></span>
              <el-icon class="pe-arrow"><Right /></el-icon>
              <span class="pe-chips"><span v-for="value in rule.dst" :key="value" class="pe-chip">{{ value }}</span></span>
              <span v-if="rule.proto" class="pe-chip proto">{{ rule.proto }}</span>
            </div>
            <div class="pe-actions">
              <el-button link :icon="Edit" :title="t('编辑', 'Edit')" @click="openRule('acl', index)" />
              <el-button link type="danger" :icon="Delete" :title="t('删除', 'Delete')" @click="removeRule('acls', index)" />
            </div>
          </div>
        </div>
      </section>

      <section class="pe-section">
        <div class="pe-head">
          <div>
            <div class="pe-title">{{ t('授权（Grants）', 'Grants') }}</div>
            <div class="pe-desc">{{ t('和访问规则类似，但端口和协议单独填写；Headscale 会把两者合并生效。', 'Grants allow traffic like access rules, with ports and protocols set separately. Headscale combines them with the access rules.') }}</div>
          </div>
          <el-button type="primary" plain :icon="Plus" @click="openRule('grant')">{{ t('添加', 'Add') }}</el-button>
        </div>
        <div class="pe-list">
          <div v-if="!policy.grants.length" class="pe-empty">{{ t('还没有授权规则。', 'No grants are defined yet.') }}</div>
          <div v-for="(grant, index) in policy.grants" :key="'grant-' + index" class="pe-row">
            <div class="pe-main">
              <span class="pe-chips"><span v-for="value in grant.src" :key="value" class="pe-chip">{{ value }}</span></span>
              <el-icon class="pe-arrow"><Right /></el-icon>
              <span class="pe-chips"><span v-for="value in grant.dst" :key="value" class="pe-chip">{{ value }}</span></span>
              <template v-if="grant.ip.length">
                <span class="pe-muted">{{ t('端口', 'Ports') }}</span>
                <span class="pe-chips"><span v-for="value in grant.ip" :key="value" class="pe-chip">{{ value }}</span></span>
              </template>
              <template v-if="grant.via.length">
                <span class="pe-muted">{{ t('经由', 'via') }}</span>
                <span class="pe-chips"><span v-for="value in grant.via" :key="value" class="pe-chip">{{ value }}</span></span>
              </template>
              <span v-if="hasAppCapability(grant)" class="pe-chip proto">{{ t('应用能力', 'App capabilities') }}</span>
            </div>
            <div class="pe-actions">
              <el-button link :icon="Edit" :title="t('编辑', 'Edit')" @click="openRule('grant', index)" />
              <el-button link type="danger" :icon="Delete" :title="t('删除', 'Delete')" @click="removeRule('grants', index)" />
            </div>
          </div>
        </div>
      </section>

      <section class="pe-section">
        <div class="pe-head">
          <div>
            <div class="pe-title">{{ t('SSH 规则', 'SSH rules') }}</div>
            <div class="pe-desc">{{ t('控制哪些节点可以通过 Tailscale SSH 连接，以及登录为哪个本地用户。', 'Control which nodes can be reached over Tailscale SSH and as which local user.') }}</div>
          </div>
          <el-button type="primary" plain :icon="Plus" @click="openRule('ssh')">{{ t('添加', 'Add') }}</el-button>
        </div>
        <div class="pe-list">
          <div v-if="!policy.ssh.length" class="pe-empty">{{ t('还没有 SSH 规则。', 'No SSH rules are defined yet.') }}</div>
          <div v-for="(rule, index) in policy.ssh" :key="'ssh-' + index" class="pe-row">
            <div class="pe-main">
              <span class="pe-action" :class="{ allow: rule.action === 'accept' }">{{ actionLabel(rule.action) }}</span>
              <span class="pe-chips"><span v-for="value in rule.src" :key="value" class="pe-chip">{{ value }}</span></span>
              <el-icon class="pe-arrow"><Right /></el-icon>
              <span class="pe-chips"><span v-for="value in rule.dst" :key="value" class="pe-chip">{{ value }}</span></span>
              <span class="pe-muted">{{ t('登录为', 'as') }}</span>
              <span class="pe-chips"><span v-for="value in rule.users" :key="value" class="pe-chip">{{ value }}</span></span>
            </div>
            <div class="pe-actions">
              <el-button link :icon="Edit" :title="t('编辑', 'Edit')" @click="openRule('ssh', index)" />
              <el-button link type="danger" :icon="Delete" :title="t('删除', 'Delete')" @click="removeRule('ssh', index)" />
            </div>
          </div>
        </div>
      </section>

      <section class="pe-section">
        <div class="pe-head">
          <div>
            <div class="pe-title">{{ t('主机', 'Hosts') }}</div>
            <div class="pe-desc">{{ t('给 IP 地址或网段起个名字，方便在规则里引用。', 'Named IP addresses and CIDR ranges that can be referenced from rules.') }}</div>
          </div>
          <el-button type="primary" plain :icon="Plus" @click="openHost('')">{{ t('添加', 'Add') }}</el-button>
        </div>
        <div class="pe-list">
          <div v-if="!hostEntries.length" class="pe-empty">{{ t('还没有主机。', 'No hosts are defined yet.') }}</div>
          <div v-for="[name, value] in hostEntries" :key="name" class="pe-row">
            <div class="pe-main">
              <span class="pe-key">{{ name }}</span>
              <span class="pe-chip">{{ value }}</span>
            </div>
            <div class="pe-actions">
              <el-button link :icon="Edit" :title="t('编辑', 'Edit')" @click="openHost(name)" />
              <el-button link type="danger" :icon="Delete" :title="t('删除', 'Delete')" @click="removeHost(name)" />
            </div>
          </div>
        </div>
      </section>

      <section class="pe-section">
        <div class="pe-head">
          <div>
            <div class="pe-title">{{ t('自动批准', 'Auto approvers') }}</div>
            <div class="pe-desc">{{ t('这些用户、分组或标签的节点通告的子网路由和出口节点，会自动批准。', 'Subnet routes and exit nodes advertised by these users, groups or tags are approved automatically.') }}</div>
          </div>
          <el-button type="primary" plain :icon="Plus" @click="openApprover()">{{ t('添加', 'Add') }}</el-button>
        </div>
        <div class="pe-list">
          <div v-if="!approverEntries.length" class="pe-empty">{{ t('还没有自动批准规则。', 'No auto approvers are defined yet.') }}</div>
          <div v-for="entry in approverEntries" :key="entry.key" class="pe-row">
            <div class="pe-main">
              <span class="pe-key">{{ entry.target === null ? t('出口节点', 'Exit nodes') : entry.target }}</span>
              <el-icon class="pe-arrow"><Right /></el-icon>
              <span class="pe-chips"><span v-for="value in entry.approvers" :key="value" class="pe-chip">{{ value }}</span></span>
            </div>
            <div class="pe-actions">
              <el-button link :icon="Edit" :title="t('编辑', 'Edit')" @click="openApprover(entry.target, entry.approvers)" />
              <el-button link type="danger" :icon="Delete" :title="t('删除', 'Delete')" @click="removeApprover(entry)" />
            </div>
          </div>
        </div>
      </section>
    </template>

    <template v-else>
      <section class="pe-section">
        <div class="pe-head">
          <div>
            <div class="pe-title">{{ t('分组', 'Groups') }}</div>
            <div class="pe-desc">{{ t('把用户打包成组，规则里可以整组引用；成员关系存在策略里，不在 Headscale 用户表。', 'Groups bundle users together so rules can refer to a team instead of individual accounts. Membership is stored in the policy, not in Headscale.') }}</div>
          </div>
          <el-button type="primary" plain :icon="Plus" @click="openNamed('group', '')">{{ t('添加', 'Add') }}</el-button>
        </div>
        <div class="pe-list">
          <div v-if="!groupEntries.length" class="pe-empty">{{ t('还没有分组。', 'No groups are defined yet.') }}</div>
          <div v-for="[name, members] in groupEntries" :key="name" class="pe-row">
            <div class="pe-main">
              <span class="pe-key">{{ name }}</span>
              <span v-if="!members.length" class="pe-muted">{{ t('无成员', 'No members') }}</span>
              <span v-else class="pe-chips"><span v-for="member in members" :key="member" class="pe-chip">{{ member }}</span></span>
            </div>
            <div class="pe-actions">
              <el-button link :icon="Edit" :title="t('编辑', 'Edit')" @click="openNamed('group', name)" />
              <el-button link type="danger" :icon="Delete" :title="t('删除', 'Delete')" @click="removeNamed('group', name)" />
            </div>
          </div>
        </div>
      </section>

      <section class="pe-section">
        <div class="pe-head">
          <div>
            <div class="pe-title">{{ t('标签', 'Tags') }}</div>
            <div class="pe-desc">{{ t('标签按角色标识设备；必须先在 tagOwners 里声明，才能分配给节点。', 'Tags identify machines by role instead of by owner. A tag must be declared here before it can be assigned to a node.') }}</div>
          </div>
          <el-button type="primary" plain :icon="Plus" @click="openNamed('tag', '')">{{ t('添加', 'Add') }}</el-button>
        </div>
        <div class="pe-list">
          <div v-if="!tagEntries.length" class="pe-empty">{{ t('还没有标签。', 'No tags are defined yet.') }}</div>
          <div v-for="[name, owners] in tagEntries" :key="name" class="pe-row">
            <div class="pe-main">
              <span class="pe-key">{{ name }}</span>
              <span v-if="!owners.length" class="pe-muted">{{ t('无所有者', 'No owners') }}</span>
              <span v-else class="pe-chips"><span v-for="owner in owners" :key="owner" class="pe-chip">{{ owner }}</span></span>
              <span class="pe-usage">{{ tagUsageText(name) }}</span>
            </div>
            <div class="pe-actions">
              <el-button link :icon="Edit" :title="t('编辑', 'Edit')" @click="openNamed('tag', name)" />
              <el-button link type="danger" :icon="Delete" :title="t('删除', 'Delete')" @click="removeNamed('tag', name)" />
            </div>
          </div>
        </div>
      </section>
    </template>

    <el-dialog v-model="dlgOpen" :title="dlgTitle" width="560px" :close-on-click-modal="false" append-to-body>
      <div class="dlg-desc">{{ dlgDesc }}</div>

      <div v-if="dlgKind === 'acl'" class="df-list">
        <div class="df">
          <label class="df-label">{{ t('动作', 'Action') }}</label>
          <el-select v-model="draft.action" style="width: 100%">
            <el-option :label="t('accept（允许）', 'accept (allow)')" value="accept" />
            <el-option v-if="draft.action !== 'accept'" :label="draft.action" :value="draft.action" />
          </el-select>
        </div>
        <TokenList
          v-model="draft.src"
          :label="t('来源', 'Sources')"
          :description="t('允许发起连接的分组、标签、主机、用户或自动分组。', 'Groups, tags, hosts, users or autogroups allowed to initiate the connection.')"
          :suggestions="sources"
          placeholder="group:ops"
        />
        <TokenList
          v-model="draft.dst"
          :label="t('目的地', 'Destinations')"
          :description="t('允许访问的目标，例如 tag:web:80,443；不写端口会自动补 :*。', 'Where the traffic is allowed to go, for example tag:web:80,443. A destination without a port becomes :*.')"
          :suggestions="destinations"
          :normalize="withDefaultPort"
          placeholder="tag:web:80,443"
        />
        <div class="df">
          <label class="df-label">{{ t('协议（可选）', 'Protocol (optional)') }}</label>
          <el-input v-model="draft.proto" placeholder="tcp / udp / icmp" />
        </div>
      </div>

      <div v-else-if="dlgKind === 'ssh'" class="df-list">
        <div class="df">
          <label class="df-label">{{ t('动作', 'Action') }}</label>
          <el-select v-model="draft.action" style="width: 100%">
            <el-option :label="t('accept（允许）', 'accept (allow)')" value="accept" />
            <el-option :label="t('check（定期重新认证）', 'check (periodic re-authentication)')" value="check" />
            <el-option v-if="!['accept', 'check'].includes(draft.action)" :label="draft.action" :value="draft.action" />
          </el-select>
        </div>
        <TokenList
          v-model="draft.src"
          :label="t('来源', 'Sources')"
          :description="t('允许发起 SSH 会话的对象。', 'Who is allowed to open the SSH session.')"
          :suggestions="sources"
          placeholder="group:ops"
        />
        <TokenList
          v-model="draft.dst"
          :label="t('目的地', 'Destinations')"
          :description="t('接受 SSH 会话的节点。', 'The nodes that accept the SSH session.')"
          :suggestions="destinations"
          placeholder="tag:server"
        />
        <TokenList
          v-model="draft.users"
          :label="t('SSH 用户', 'SSH users')"
          :description="t('允许登录的本地 Unix 用户。', 'The local Unix users that may be logged into.')"
          :suggestions="sshUsers"
          placeholder="autogroup:nonroot"
        />
        <div v-if="draft.action === 'check'" class="df">
          <label class="df-label">{{ t('检查周期', 'Check period') }}</label>
          <el-input v-model="draft.checkPeriod" placeholder="12h" />
          <div class="df-hint">{{ t('check 模式下会话保持有效的时长，例如 12h。', 'How long a check-mode session stays valid, for example 12h.') }}</div>
        </div>
      </div>

      <div v-else-if="dlgKind === 'grant'" class="df-list">
        <TokenList
          v-model="draft.src"
          :label="t('来源', 'Sources')"
          :description="t('允许发起连接的分组、标签、主机、用户或自动分组。', 'Groups, tags, hosts, users or autogroups allowed to initiate the connection.')"
          :suggestions="sources"
          placeholder="group:ops"
        />
        <TokenList
          v-model="draft.dst"
          :label="t('目的地', 'Destinations')"
          :description="t('允许访问的目标，不带端口。', 'Where the traffic is allowed to go, without a port.')"
          :suggestions="destinations"
          placeholder="tag:web"
        />
        <TokenList
          v-model="draft.ip"
          :label="t('端口与协议', 'Ports and protocols')"
          :description="t('例如 tcp:443、udp:53，* 表示全部。', 'For example tcp:443 or udp:53; * means everything.')"
          :suggestions="grantIPs"
          placeholder="tcp:443"
        />
        <TokenList
          v-model="draft.via"
          :label="t('经由（可选）', 'Via (optional)')"
          :description="t('流量必须经过的子网路由器或出口节点标签，只能填标签。', 'Tags of the subnet routers or exit nodes the traffic must go through. Only tags are allowed.')"
          :suggestions="tagNames"
          placeholder="tag:router"
        />
      </div>

      <div v-else-if="dlgKind === 'host'" class="df-list">
        <div class="df">
          <label class="df-label">{{ t('名称', 'Name') }}</label>
          <el-input v-model="draft.name" placeholder="office" />
          <div v-if="nameError" class="df-error">{{ nameError }}</div>
        </div>
        <div class="df">
          <label class="df-label">{{ t('地址', 'Address') }}</label>
          <el-input v-model="draft.value" placeholder="100.64.0.0/24" />
          <div class="df-hint">{{ t('可以填单个 IP 或 CIDR 网段。', 'An IP address or a CIDR range.') }}</div>
        </div>
      </div>

      <div v-else-if="dlgKind === 'group' || dlgKind === 'tag'" class="df-list">
        <div class="df">
          <label class="df-label">{{ t('名称', 'Name') }}</label>
          <el-input
            v-model="draft.name"
            :placeholder="dlgKind === 'group' ? 'group:ops' : 'tag:server'"
          />
          <div v-if="nameError" class="df-error">{{ nameError }}</div>
          <div v-else class="df-hint">
            {{ dlgKind === 'group'
              ? t('必须以 group: 开头，只能包含小写字母、数字和短横线。', 'Must start with group: and contain only lowercase letters, numbers and dashes.')
              : t('必须以 tag: 开头，只能包含小写字母、数字和短横线。', 'Must start with tag: and contain only lowercase letters, numbers and dashes.') }}
          </div>
        </div>
        <TokenList
          v-model="draft.members"
          :label="dlgKind === 'group' ? t('成员', 'Members') : t('标签所有者', 'Tag owners')"
          :description="dlgKind === 'group'
            ? t('属于这个分组的 Headscale 用户，写成 用户名@。', 'Headscale users that belong to this group, written as username@.')
            : t('允许把这个标签分配给节点的用户或分组。', 'Users and groups allowed to assign this tag to a node.')"
          :suggestions="dlgKind === 'group' ? userRefs : ownerSuggestions"
          :placeholder="dlgKind === 'group' ? 'alice@' : 'group:ops'"
        />
      </div>

      <div v-else-if="dlgKind === 'approver'" class="df-list">
        <div v-if="draft.original === undefined" class="df">
          <label class="df-label">{{ t('批准类型', 'Approve') }}</label>
          <el-select v-model="draft.mode" style="width: 100%">
            <el-option :label="t('子网路由', 'Subnet route')" value="route" />
            <el-option :label="t('出口节点', 'Exit node')" value="exit" />
          </el-select>
        </div>
        <div v-if="draft.mode !== 'exit'" class="df">
          <label class="df-label">{{ t('路由前缀', 'Route prefix') }}</label>
          <el-input v-model="draft.route" placeholder="10.0.0.0/8" />
          <div v-if="routeError" class="df-error">{{ routeError }}</div>
          <div v-else class="df-hint">{{ t('IPv4 或 IPv6 网段，例如 10.0.0.0/8。', 'An IPv4 or IPv6 prefix, for example 10.0.0.0/8.') }}</div>
        </div>
        <TokenList
          v-model="draft.approvers"
          :label="t('批准者', 'Approvers')"
          :description="t('这些用户、分组或标签的节点会被自动批准。', 'Users, groups or tags whose machines are approved.')"
          :suggestions="approverSuggestions"
          placeholder="tag:router"
        />
      </div>

      <template #footer>
        <el-button @click="dlgOpen = false">{{ t('取消', 'Cancel') }}</el-button>
        <el-button type="primary" :disabled="!canSave" @click="saveDialog">
          {{ isEditing ? t('保存修改', 'Update') : t('添加', 'Add') }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { Delete, Edit, Plus, Right } from '@element-plus/icons-vue'
import TokenList from './TokenList.vue'
import { t } from '../../i18n'
import {
  asUserReference,
  isValidGroupName,
  isValidHostName,
  isValidRoute,
  isValidTagName,
  policyDestinations,
  policySources,
  withDefaultPort,
} from '../../aclPolicy'

const props = defineProps({
  section: { type: String, default: 'rules' }, // rules | groups
  policy: { type: Object, required: true },
  users: { type: Array, default: () => [] },
  nodes: { type: Array, default: () => [] },
  hasComments: { type: Boolean, default: false },
})
const emit = defineEmits(['change'])

const userRefs = computed(() => props.users.map(asUserReference))
const sources = computed(() => policySources(props.policy, props.users))
const destinations = computed(() => policyDestinations(props.policy, props.users))
const tagNames = computed(() => Object.keys(props.policy.tagOwners).sort())
const sshUsers = ['root', 'autogroup:nonroot']
const grantIPs = ['*', 'tcp:22', 'tcp:80', 'tcp:443', 'udp:53', 'icmp']

const ownerSuggestions = computed(() => [...Object.keys(props.policy.groups).sort(), ...userRefs.value])

// 主机和自动分组不能批准路由。
const approverSuggestions = computed(() =>
  sources.value.filter(
    (source) =>
      source !== '*' &&
      !source.startsWith('autogroup:') &&
      !(source in props.policy.hosts),
  ),
)

const hostEntries = computed(() =>
  Object.entries(props.policy.hosts).sort(([a], [b]) => a.localeCompare(b)),
)
const groupEntries = computed(() =>
  Object.entries(props.policy.groups).sort(([a], [b]) => a.localeCompare(b)),
)
const tagEntries = computed(() =>
  Object.entries(props.policy.tagOwners).sort(([a], [b]) => a.localeCompare(b)),
)

const approverEntries = computed(() => {
  const entries = Object.entries(props.policy.autoApprovers.routes).map(([target, approvers]) => ({
    target,
    approvers,
    key: target,
  }))
  if (props.policy.autoApprovers.exitNode.length > 0) {
    entries.push({ target: null, approvers: props.policy.autoApprovers.exitNode, key: 'exit-node' })
  }
  return entries
})

// 标签当前被哪些设备使用（来自节点列表，只用于展示）。
const tagUsage = computed(() => {
  const map = {}
  for (const node of props.nodes) {
    for (const tag of node.tags || []) {
      if (!map[tag]) map[tag] = []
      map[tag].push(node.name || node.userName || `#${node.id}`)
    }
  }
  return map
})

function tagUsageText(tag) {
  const names = tagUsage.value[tag] || []
  if (!names.length) return t('未分配给任何设备', 'Not assigned to any machine')
  const vars = { n: names.length, names: names.join(', ') }
  return names.length === 1
    ? t('1 台设备：{names}', '1 machine: {names}', vars)
    : t('{n} 台设备：{names}', '{n} machines: {names}', vars)
}

function actionLabel(action) {
  return action === 'accept' ? t('允许', 'Allow') : action
}

function hasAppCapability(grant) {
  return grant.extra && 'app' in grant.extra
}

function clone(value) {
  return JSON.parse(JSON.stringify(value))
}

// MARK: 对话框

const dlgOpen = ref(false)
const dlgKind = ref('acl')
const editIndex = ref(-1)
const editName = ref('')
const draft = ref({})

function openRule(kind, index = -1) {
  dlgKind.value = kind
  editIndex.value = index
  editName.value = ''
  const policy = props.policy
  if (kind === 'acl') {
    draft.value = clone(index >= 0 ? policy.acls[index] : { action: 'accept', src: [], dst: [], extra: {} })
  } else if (kind === 'ssh') {
    draft.value = clone(index >= 0 ? policy.ssh[index] : { action: 'accept', src: [], dst: [], users: [], extra: {} })
  } else {
    draft.value = clone(index >= 0 ? policy.grants[index] : { src: [], dst: [], ip: ['*'], via: [], extra: {} })
  }
  dlgOpen.value = true
}

function openHost(name = '') {
  dlgKind.value = 'host'
  editName.value = name
  draft.value = { name, value: name ? props.policy.hosts[name] || '' : '' }
  dlgOpen.value = true
}

function openNamed(kind, name = '') {
  dlgKind.value = kind
  editName.value = name
  const record = kind === 'group' ? props.policy.groups : props.policy.tagOwners
  draft.value = {
    name: name || (kind === 'group' ? 'group:' : 'tag:'),
    members: name ? [...(record[name] || [])] : [],
  }
  dlgOpen.value = true
}

function openApprover(target = undefined, approvers = []) {
  dlgKind.value = 'approver'
  editIndex.value = -1
  editName.value = ''
  if (target === undefined) {
    draft.value = { mode: 'route', route: '', approvers: [], original: undefined }
  } else if (target === null) {
    draft.value = { mode: 'exit', route: '', approvers: [...approvers], original: null }
  } else {
    draft.value = { mode: 'route', route: target, approvers: [...approvers], original: target }
  }
  dlgOpen.value = true
}

const isEditing = computed(() => {
  if (dlgKind.value === 'approver') return draft.value.original !== undefined
  if (dlgKind.value === 'host' || dlgKind.value === 'group' || dlgKind.value === 'tag') {
    return editName.value !== ''
  }
  return editIndex.value >= 0
})

const dlgTitle = computed(() => {
  switch (dlgKind.value) {
    case 'acl':
      return isEditing.value ? t('编辑访问规则', 'Edit access rule') : t('新建访问规则', 'New access rule')
    case 'ssh':
      return isEditing.value ? t('编辑 SSH 规则', 'Edit SSH rule') : t('新建 SSH 规则', 'New SSH rule')
    case 'grant':
      return isEditing.value ? t('编辑授权', 'Edit grant') : t('新建授权', 'New grant')
    case 'host':
      return isEditing.value ? t('编辑主机', 'Edit host') : t('新建主机', 'New host')
    case 'group':
      return isEditing.value ? t('编辑分组', 'Edit group') : t('新建分组', 'New group')
    case 'tag':
      return isEditing.value ? t('编辑标签', 'Edit tag') : t('新建标签', 'New tag')
    default:
      return isEditing.value ? t('编辑自动批准', 'Edit auto approver') : t('新建自动批准', 'New auto approver')
  }
})

const dlgDesc = computed(() => {
  switch (dlgKind.value) {
    case 'acl':
      return t('访问规则允许一组来源访问一组目的地；目的地必须带端口，不写会自动补 :*。', 'Access rules allow traffic from a set of sources to a set of destinations. Destinations must include a port; if you leave it out, :* is added for you.')
    case 'ssh':
      return t('SSH 规则控制 Tailscale SSH 会话；check 模式会要求定期重新认证。', 'SSH rules control Tailscale SSH sessions. Check mode requires periodic re-authentication.')
    case 'grant':
      return t('授权和访问规则类似，但端口和协议在单独的字段里填写。', 'Grants allow traffic like access rules, with ports and protocols set separately.')
    case 'host':
      return t('主机给 IP 地址或网段起个名字，方便在规则里引用。', 'Hosts give a name to an IP address or CIDR range so it can be referenced from rules.')
    case 'group':
      return t('分组把多个用户打包在一起，规则可以直接引用整组。', 'Groups bundle users together so rules can refer to the whole group.')
    case 'tag':
      return t('标签按角色标识设备；只有这里列出的所有者才能把标签分配给节点。', 'Tags identify machines by role. Only the owners listed here may assign the tag to a node.')
    default:
      return t('这些用户、分组或标签的节点通告的路由和出口节点会被自动批准。', 'Routes and exit nodes advertised by these users, groups or tags are approved without manual review.')
  }
})

const nameTaken = computed(() => {
  const name = (draft.value.name || '').trim()
  if (!name) return false
  if (dlgKind.value === 'host') return name !== editName.value && name in props.policy.hosts
  if (dlgKind.value === 'group') return name !== editName.value && name in props.policy.groups
  if (dlgKind.value === 'tag') return name !== editName.value && name in props.policy.tagOwners
  return false
})

const nameError = computed(() => {
  if (dlgKind.value !== 'host' && dlgKind.value !== 'group' && dlgKind.value !== 'tag') return ''
  const name = (draft.value.name || '').trim()
  if (!name) return ''
  const pristine = name === 'group:' || name === 'tag:'
  if (pristine) return ''
  if (nameTaken.value) {
    if (dlgKind.value === 'host') return t('同名主机已存在。', 'A host with this name already exists.')
    if (dlgKind.value === 'group') return t('同名分组已存在。', 'A group with this name already exists.')
    return t('同名标签已存在。', 'A tag with this name already exists.')
  }
  if (dlgKind.value === 'host' && !isValidHostName(name)) {
    return t('只能包含小写字母、数字和短横线。', 'Use lowercase letters, numbers and dashes only.')
  }
  if (dlgKind.value === 'group' && !isValidGroupName(name)) {
    return t('必须以 group: 开头，只能包含小写字母、数字和短横线。', 'Must start with group: and contain only lowercase letters, numbers and dashes.')
  }
  if (dlgKind.value === 'tag' && !isValidTagName(name)) {
    return t('必须以 tag: 开头，只能包含小写字母、数字和短横线。', 'Must start with tag: and contain only lowercase letters, numbers and dashes.')
  }
  return ''
})

const routeError = computed(() => {
  if (dlgKind.value !== 'approver' || draft.value.mode === 'exit') return ''
  const route = (draft.value.route || '').trim()
  if (!route) return ''
  if (route !== draft.value.original && route in props.policy.autoApprovers.routes) {
    return t('这个路由已经有批准者了。', 'This route already has approvers.')
  }
  if (!isValidRoute(route)) {
    return t('请输入 IPv4 或 IPv6 网段，例如 10.0.0.0/8。', 'Enter an IPv4 or IPv6 prefix, for example 10.0.0.0/8.')
  }
  return ''
})

const canSave = computed(() => {
  const value = draft.value
  switch (dlgKind.value) {
    case 'acl':
      return value.src.length > 0 && value.dst.length > 0
    case 'ssh':
      return value.src.length > 0 && value.dst.length > 0 && value.users.length > 0
    case 'grant':
      return value.src.length > 0 && value.dst.length > 0 && (value.ip.length > 0 || hasAppCapability(value))
    case 'host':
      return (value.value || '').trim().length > 0 && isValidHostName((value.name || '').trim()) && !nameTaken.value
    case 'group':
      return (value.name || '').trim() !== 'group:' && isValidGroupName((value.name || '').trim()) && !nameTaken.value
    case 'tag':
      return (value.name || '').trim() !== 'tag:' && isValidTagName((value.name || '').trim()) && !nameTaken.value
    case 'approver':
      return (
        value.approvers.length > 0 &&
        (value.mode === 'exit' || (isValidRoute((value.route || '').trim()) && !routeError.value))
      )
    default:
      return false
  }
})

function cleanList(values) {
  return (values || []).map((value) => value.trim()).filter(Boolean)
}

function saveDialog() {
  if (!canSave.value) return
  const policy = props.policy
  const value = draft.value

  if (dlgKind.value === 'acl') {
    const rule = clone(value)
    rule.action = rule.action || 'accept'
    rule.src = cleanList(rule.src)
    rule.dst = cleanList(rule.dst).map(withDefaultPort)
    if (!rule.proto) delete rule.proto
    const acls = [...policy.acls]
    if (editIndex.value >= 0) acls[editIndex.value] = rule
    else acls.push(rule)
    emit('change', { ...policy, acls })
  } else if (dlgKind.value === 'ssh') {
    const rule = clone(value)
    rule.action = rule.action || 'accept'
    rule.src = cleanList(rule.src)
    rule.dst = cleanList(rule.dst)
    rule.users = cleanList(rule.users)
    // 只有 check 模式才有检查周期；切成 accept 时不要留下这个字段。
    if (rule.action !== 'check' || !rule.checkPeriod) delete rule.checkPeriod
    const ssh = [...policy.ssh]
    if (editIndex.value >= 0) ssh[editIndex.value] = rule
    else ssh.push(rule)
    emit('change', { ...policy, ssh })
  } else if (dlgKind.value === 'grant') {
    const grant = clone(value)
    grant.src = cleanList(grant.src)
    grant.dst = cleanList(grant.dst)
    grant.ip = cleanList(grant.ip)
    grant.via = cleanList(grant.via)
    const grants = [...policy.grants]
    if (editIndex.value >= 0) grants[editIndex.value] = grant
    else grants.push(grant)
    emit('change', { ...policy, grants })
  } else if (dlgKind.value === 'host') {
    const name = value.name.trim()
    const hosts = { ...policy.hosts }
    if (editName.value && editName.value !== name) delete hosts[editName.value]
    hosts[name] = value.value.trim()
    emit('change', { ...policy, hosts })
  } else if (dlgKind.value === 'group' || dlgKind.value === 'tag') {
    const name = value.name.trim()
    const key = dlgKind.value === 'group' ? 'groups' : 'tagOwners'
    const record = { ...policy[key] }
    if (editName.value && editName.value !== name) delete record[editName.value]
    record[name] = cleanList(value.members)
    emit('change', { ...policy, [key]: record })
  } else if (dlgKind.value === 'approver') {
    const autoApprovers = policy.autoApprovers
    const routes = { ...autoApprovers.routes }
    const original = value.original
    const isExit = value.mode === 'exit'
    const target = isExit ? null : value.route.trim()
    if (typeof original === 'string' && original !== target) delete routes[original]
    if (!isExit) routes[target] = cleanList(value.approvers)
    emit('change', {
      ...policy,
      autoApprovers: {
        ...autoApprovers,
        routes,
        exitNode: isExit ? cleanList(value.approvers) : autoApprovers.exitNode,
      },
    })
  }

  dlgOpen.value = false
}

// MARK: 删除

function removeRule(listKey, index) {
  const list = [...props.policy[listKey]]
  list.splice(index, 1)
  emit('change', { ...props.policy, [listKey]: list })
}

function removeHost(name) {
  const hosts = { ...props.policy.hosts }
  delete hosts[name]
  emit('change', { ...props.policy, hosts })
}

function removeNamed(kind, name) {
  const key = kind === 'group' ? 'groups' : 'tagOwners'
  const record = { ...props.policy[key] }
  delete record[name]
  emit('change', { ...props.policy, [key]: record })
}

function removeApprover(entry) {
  const autoApprovers = props.policy.autoApprovers
  if (entry.target === null) {
    emit('change', { ...props.policy, autoApprovers: { ...autoApprovers, exitNode: [] } })
    return
  }
  const routes = { ...autoApprovers.routes }
  delete routes[entry.target]
  emit('change', { ...props.policy, autoApprovers: { ...autoApprovers, routes } })
}
</script>

<style scoped>
.policy-editor { display: flex; flex-direction: column; gap: 26px; padding: 2px 2px 10px; }
.pe-alert { margin: 0 0 2px; }
.pe-section { display: flex; flex-direction: column; }
.pe-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 10px;
}
.pe-title { font-size: 14px; font-weight: 650; color: var(--text); letter-spacing: -0.01em; }
.pe-desc { margin-top: 3px; max-width: 760px; font-size: 12.5px; line-height: 1.55; color: var(--text-3); }
.pe-list { border: 1px solid var(--border); border-radius: 12px; overflow: hidden; background: var(--surface); }
.pe-row { display: flex; align-items: center; gap: 10px; padding: 9px 12px; }
.pe-row + .pe-row { border-top: 1px solid var(--border); }
.pe-main { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 7px; }
.pe-chips { display: inline-flex; flex-wrap: wrap; gap: 5px; min-width: 0; }
.pe-chip {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 7px;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-2);
  font-family: Menlo, Monaco, Consolas, "Liberation Mono", monospace;
  font-size: 11.5px;
  white-space: nowrap;
}
.pe-chip.proto { color: var(--primary); border-color: color-mix(in srgb, var(--primary) 30%, var(--border)); }
.pe-action {
  font-size: 10.5px;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--text-3);
}
.pe-action.allow { color: var(--success); }
.pe-arrow { flex: none; color: var(--text-3); font-size: 13px; }
.pe-key { font-family: Menlo, Monaco, Consolas, "Liberation Mono", monospace; font-size: 12.5px; font-weight: 600; color: var(--text); }
.pe-muted, .pe-usage { font-size: 11.5px; color: var(--text-3); }
.pe-usage { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pe-actions { flex: none; display: flex; align-items: center; }
.pe-actions .el-button + .el-button { margin-left: 2px; }
.pe-empty { padding: 18px 12px; text-align: center; font-size: 12.5px; color: var(--text-3); }

.dlg-desc { margin: -2px 0 16px; font-size: 12.5px; line-height: 1.55; color: var(--text-3); }
.df-list { display: flex; flex-direction: column; gap: 16px; }
.df { display: flex; flex-direction: column; gap: 6px; }
.df-label { font-size: 13px; font-weight: 550; color: var(--text-2); }
.df-error { font-size: 12px; line-height: 1.5; color: var(--danger); }
.df-hint { font-size: 12px; line-height: 1.5; color: var(--text-3); }

@media (max-width: 600px) {
  .policy-editor { gap: 22px; }
  .pe-head { align-items: flex-start; }
  .pe-row { align-items: flex-start; }
  .pe-usage { white-space: normal; }
}
</style>
