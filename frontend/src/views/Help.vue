<template>
  <div class="page-card">
    <div class="page-header"><span class="page-title">{{ t('文档中心', 'Documentation') }}</span></div>
    <el-divider content-position="left">{{ t('客户端安装教程', 'Client installation guides') }}</el-divider>
    <ul class="doc-list">
      <li><a href="https://www.runyf.cn/archives/467/" target="_blank">{{ t('Windows 安装教程', 'Windows setup guide') }}</a></li>
      <li><a href="https://www.runyf.cn/archives/475/" target="_blank">{{ t('Linux 安装教程', 'Linux setup guide') }}</a></li>
      <li><a href="https://www.runyf.cn/archives/473/" target="_blank">{{ t('安卓安装教程', 'Android setup guide') }}</a></li>
    </ul>
    <el-divider content-position="left">{{ t('进阶阅读', 'Further reading') }}</el-divider>
    <ul class="doc-list">
      <li><a href="https://www.runyf.cn/archives/545/" target="_blank">{{ t('tailscale up 参数详解', 'A deep dive into tailscale up flags') }}</a></li>
      <li><a href="https://www.runyf.cn/archives/557/" target="_blank">{{ t('Headscale 标签入门：给设备换一个「主人」', 'Headscale tags primer: giving devices a new owner') }}</a></li>
      <li><a href="https://www.runyf.cn/archives/558/" target="_blank">{{ t('Headscale 标签进阶：端口授权、自动审批与批量上线', 'Headscale tags advanced: port grants, auto-approval and bulk onboarding') }}</a></li>
      <li><a href="https://www.runyf.cn/archives/559/" target="_blank">{{ t('Tailscale SSH 实战：不配密钥、不装 sshd 的远程登录', 'Tailscale SSH in practice: remote login without keys or sshd') }}</a></li>
      <li><a href="https://pkgs.tailscale.com/stable/" target="_blank">Tailscale Packages</a></li>
    </ul>
  </div>
</template>

<script setup>
import { t } from '../i18n'
</script>

<style scoped>
.doc-list { line-height: 2.2; padding-left: 18px; }
:deep(.el-divider__text) { color: var(--text); font-weight: 600; }
.doc-list a { color: var(--primary); text-decoration: none; transition: color 0.15s; }
.doc-list a:hover { color: var(--primary-2); text-decoration: underline; }
</style>
