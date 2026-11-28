<template>
  <el-config-provider :locale="elLocale">
    <router-view />
  </el-config-provider>
</template>

<script setup>
import { elLocale } from './i18n'
</script>

<style>
html, body, #app { height: 100%; margin: 0; }
</style>
