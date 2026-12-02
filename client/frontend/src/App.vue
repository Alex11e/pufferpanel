<script setup>
import { ref, inject, watch, onMounted, onUnmounted, onUpdated } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getMotion } from '@/plugins/motion'
import Btn from '@/components/ui/Btn.vue'
import Hotkeys from '@/components/ui/Hotkeys.vue'
import Icon from '@/components/ui/Icon.vue'
import Overlay from '@/components/ui/Overlay.vue'
import Topbar from '@/components/ui/Topbar.vue'
import Sidebar from '@/components/ui/Sidebar.vue'

const api = inject('api')
const toast = inject('toast')
const events = inject('events')
const { t } = useI18n()
const themeClasses = inject('themeClasses')
const sidebarClosedBelow = inject('sidebarClosedBelow')
const route = useRoute()
const router = useRouter()
const allowSidebar = ref(false)
const user = ref(undefined)
const sidebarClosed = ref(window.innerWidth < sidebarClosedBelow.value)
const ltr = inject('ltr')
const error = ref('')
const showError = ref(false)
const showHotkeys = ref(false)
const confirmOpen = ref(false)
const confirm = ref({})
const announcements = ref([])
const showSplash = ref(getMotion() !== 'off' && !sessionStorage.getItem('ui.splashSeen'))
let lastWidth = window.innerWidth

function skipSplash() {
  sessionStorage.setItem('ui.splashSeen', 'true')
  showSplash.value = false
}

if (showSplash.value) setTimeout(skipSplash, getMotion() === 'fast' ? 700 : 1800)
let reauthTimer = null
let announcementTimer = null
let announcementsLoading = false

function isSensitiveRequestField(key) {
  const normalized = key.toLowerCase().replace(/[_-]/g, '')
  return ['password', 'secret', 'clientsecret', 'token', 'sessiontoken', 'accesstoken', 'refreshtoken', 'apikey', 'privatekey', 'authorization'].includes(normalized)
}

function redactSensitiveRequestData(value) {
  if (Array.isArray(value)) return value.map(redactSensitiveRequestData)
  if (typeof value !== 'object' || value === null) return value
  return Object.fromEntries(Object.entries(value).map(([key, child]) => [
    key,
    isSensitiveRequestField(key) ? '[redacted]' : redactSensitiveRequestData(child)
  ]))
}

function showErrorDetails(e) {
  const getCircularReplacer = () => {
    const seen = new WeakSet()
    return (key, value) => {
      if (isSensitiveRequestField(key)) return '[redacted]'
      if (typeof value === 'string') {
        try {
          const json = JSON.parse(value)
          if (typeof json === 'object' && json !== null) {
            return JSON.stringify(redactSensitiveRequestData(json))
          } else { return value }
        } catch { return value }
      }
      if (typeof value === 'object' && value !== null) {
        if (seen.has(value)) {
          return
        }
        seen.add(value)
      }
      return value
    }
  }

  const status = e?.status
  let statusMessage = status ? `${status} ${e.statusText || ''}`.trim() : 'Network error'
  switch (status) {
    case 401:
      statusMessage = 'Not logged in (401)'
      break
    case 403:
      statusMessage = 'Permission denied (403)'
      break
    case 404:
      statusMessage = 'Endpoint not found, is something blocking access to the API? (404)'
      break
    case 500:
      statusMessage = 'Server error (500)'
      break
    case 502:
      statusMessage = 'Bad Gateway, is PufferPanel running? (502)'
      break
  }

  let body = e?.request?.data
  if (body !== undefined && body !== null) {
    if (typeof body === 'string') {
      try { body = JSON.parse(body) } catch { /* Keep non-JSON request bodies readable. */ }
    }
    if (typeof body !== 'string') {
      try { body = JSON.stringify(body, getCircularReplacer(), 2) } catch { body = String(body) }
    }
  }

  error.value = `${statusMessage}${e.msg ? '\n\nDetails: ' + e.msg : ''}${e.code && e.code !== 'ErrUnknownError' ? '\nCode: ' + e.code : ''}

Endpoint: ${e?.request?.method || 'unknown'} ${e?.request?.url || 'unknown'}

${body ? 'Request Body: ' + body : ''}`
    .replace(/>/g, '&gt;')
    .replace(/</g, '&lt;')
    .replace(/ /g, '&nbsp;')
    .replace(/\n/g, '<br />')

  showError.value = true
}

api._errorHandler = e => {
  if (e.status === 401) {
    // session expired, save route and return to login
    sessionStorage.setItem('returnTo', JSON.stringify({
      name: route.name,
      params: route.params,
      hash: route.hash,
      query: route.query
    }))
    // make sure expired session is cleaned up properly
    api.auth.logout()
    toast.error(t('errors.ErrSessionTimedOut'))
    router.push({ name: 'Login' })
  } else if (e.code === 'ErrGeneric' && e.msg) {
    toast.error(t(e.msg))
  } else if (e.code === 'ErrUnknownError') {
    toast.error(t('errors.ErrUnknownError'), () => showErrorDetails(e), t('common.Details'))
  } else {
    toast.error(t('errors.' + e.code, e.response.error.metadata))
  }
}

onMounted(async () => {
  window.addEventListener('resize', onResize)
  events.on('confirm', handleConfirm)

  document.documentElement.style.setProperty('--inner-height', `${window.innerHeight}px`)
  allowSidebar.value = !route.meta.noAuth
  reauthTimer = setInterval(() => {
    if (api.auth.isLoggedIn()) api.auth.reauth()
  }, 1000 * 60 * 15)
  announcementTimer = setInterval(() => {
    if (api.auth.isLoggedIn() && !document.hidden) loadAnnouncements()
  }, 60 * 1000)
  document.addEventListener('visibilitychange', onVisibilityChange)
  if (api.auth.isLoggedIn()) {
    user.value = await api.self.get()
    api.auth.reauth()
    await loadAnnouncements()
  }
})

onUpdated(async () => {
  if (api.auth.isLoggedIn() && user.value == undefined) {
    user.value = await api.self.get()
    await loadAnnouncements()
  }
  if (!api.auth.isLoggedIn() && user.value) {
    user.value = undefined
    announcements.value = []
  }
})

async function loadAnnouncements() {
  if (announcementsLoading || !api.auth.isLoggedIn()) return
  announcementsLoading = true
  try {
    const response = await api.get('/api/announcements')
    announcements.value = (response.data || []).filter(item => {
      try {
        return localStorage.getItem(`announcement-dismissed-${item.id}`) !== item.updatedAt
      } catch {
        return true
      }
    })
  } catch {
    // A temporary notification failure must never block using the panel.
  } finally {
    announcementsLoading = false
  }
}

function dismissAnnouncement(announcement) {
  try {
    localStorage.setItem(`announcement-dismissed-${announcement.id}`, announcement.updatedAt)
  } catch {
    // Dismiss the message for this session even when persistent storage is unavailable.
  }
  announcements.value = announcements.value.filter(item => item.id !== announcement.id)
}

function onVisibilityChange() {
  if (!document.hidden && api.auth.isLoggedIn()) loadAnnouncements()
}

onUnmounted(() => {
  clearInterval(reauthTimer)
  clearInterval(announcementTimer)
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('resize', onResize)
})

watch(
  () => route.meta,
  async newMeta => {
    maybeCloseSidebar()
    allowSidebar.value = !newMeta.noAuth
  }
)

function onResize() {
  if (lastWidth < sidebarClosedBelow.value && window.innerWidth >= sidebarClosedBelow.value) {
    sidebarClosed.value = false
  } else if (lastWidth >= sidebarClosedBelow.value && window.innerWidth < sidebarClosedBelow.value) {
    sidebarClosed.value = true
  }

  lastWidth = window.innerWidth

  document.documentElement.style.setProperty('--inner-height', `${window.innerHeight}px`)
}

function maybeCloseSidebar() {
  if (window.innerWidth < sidebarClosedBelow.value) {
    sidebarClosed.value = true
  }
}

function handleConfirm(title, ok, cancel) {
  if (!title || !ok.action) {
    console.warn('ignoring confirm request, no title or confirm action given')
    return
  }

  let body = null
  if (typeof title === 'object') {
    if (!title.title) {
      console.warn('ignoring confirm request, prompt was an object noto containing a title')
      return
    }
    if (title.body) body = title.body
    title = title.title
  }

  if (!ok.text) ok.text = t('common.Confirm')
  if (!ok.icon) ok.icon = 'apply'
  if (!ok.color) ok.color = 'primary'

  if (!cancel) cancel = {}
  if (!cancel.action) cancel.action = () => {}
  if (!cancel.text) cancel.text = t('common.Cancel')
  if (!cancel.icon) cancel.icon = 'close'
  if (!cancel.color) cancel.color = 'error'

  ok.handle = () => {
    ok.action()
    confirmOpen.value = false
  }

  cancel.handle = () => {
    cancel.action()
    confirmOpen.value = false
  }

  confirm.value = {
    title,
    confirm: ok,
    cancel
  }

  if (body) {
    confirm.value.body = body
  }

  confirmOpen.value = true
}
</script>

<template>
  <div id="root" v-hotkey="['?', 'Shift+?']" :class="themeClasses" @hotkey="showHotkeys = !showHotkeys">
    <transition name="splash">
      <div v-if="showSplash" class="intro-splash" role="presentation">
        <div class="splash-logo">PufferPanel</div>
        <button type="button" class="splash-skip" @click="skipSplash">{{ t('common.SkipAnimation') }}</button>
      </div>
    </transition>
    <topbar :class="allowSidebar ? 'sidebar-exists' : ''" :user="user" @toggleSidebar="sidebarClosed = !sidebarClosed" />
    <sidebar v-if="allowSidebar" :closed="sidebarClosed" :right="!ltr" />
    <main class="main" @click="maybeCloseSidebar()">
      <div v-for="announcement in announcements" :key="announcement.id" :class="['panel-announcement', `panel-announcement-${announcement.level}`]">
        <div><strong>{{ announcement.title }}</strong><span>{{ announcement.message }}</span></div>
        <btn variant="icon" tooltip="Bezárás" @click="dismissAnnouncement(announcement)"><icon name="close" /></btn>
      </div>
      <router-view v-slot="{ Component }">
        <transition name="page" mode="out-in">
          <component :is="Component" />
        </transition>
      </router-view>
    </main>
    <overlay v-model="showError" :title="t('common.ErrorDetails')" closable>
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div dir="ltr" v-html="error" />
    </overlay>
    <overlay v-model="showHotkeys" class="hotkeys" :title="t('hotkeys.Title')" closable>
      <hotkeys />
    </overlay>
    <overlay v-model="confirmOpen" class="confirm-overlay" :title="confirm.title">
      <div v-if="confirm.body" class="body" v-text="confirm.body" />
      <div class="actions">
        <btn :color="confirm.cancel.color" @click="confirm.cancel.handle">
          <icon :name="confirm.cancel.icon" />
          {{ confirm.cancel.text }}
        </btn>
        <btn :color="confirm.confirm.color" @click="confirm.confirm.handle">
          <icon :name="confirm.confirm.icon" />
          {{ confirm.confirm.text }}
        </btn>
      </div>
    </overlay>
    <div id="toasts" />
  </div>
</template>

<style lang="scss">
@use './themes/default/modern';
@use './themes/default/motion';

.panel-announcement { display:flex; align-items:flex-start; justify-content:space-between; gap:12px; margin:0 0 16px; padding:13px 16px; border-left:4px solid var(--color-primary); border-radius:7px; background:var(--color-background-secondary); }
.panel-announcement strong, .panel-announcement span { display:block; }
.panel-announcement span { margin-top:3px; white-space:pre-wrap; color:var(--color-text-secondary); }
.panel-announcement-warning { border-color:var(--color-warning, #e6a700); }
.panel-announcement-maintenance { border-color:var(--color-error); }
</style>
