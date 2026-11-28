import { reactive } from 'vue'
import api, { ok } from './api'

export const auth = reactive({
  user: null,
  loaded: false,
})

export async function fetchMe(force = false) {
  if (auth.loaded && !force) return auth.user
  try {
    const res = await api.me()
    auth.user = ok(res) ? res.data : null
  } catch (e) {
    auth.user = null
  }
  auth.loaded = true
  return auth.user
}

export function clearAuth() {
  auth.user = null
  auth.loaded = true
}

export const isManagerRole = () => !!auth.user && auth.user.role === 'manager'
export const isManager = () => isManagerRole() && !auth.user.user_mode
