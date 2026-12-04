<script setup>
import {ref, inject, onMounted, onUnmounted, computed} from 'vue'
import { useI18n } from 'vue-i18n'
const events = inject('events')
import Loader from '@/components/ui/Loader.vue'
import Btn from '@/components/ui/Btn.vue'
import Icon from '@/components/ui/Icon.vue'
import TextField from '@/components/ui/TextField.vue'
import Toggle from '@/components/ui/Toggle.vue'

const { t, locale } = useI18n()
const toast = inject('toast')

const props = defineProps({
  server: { type: Object, required: true }
})

const backups = ref(null)
const backupName = ref("")
const backupRunning = ref(false)
const loading = ref(false)
const refreshing = ref(false)
const backupError = ref('')
const serverStatus = ref('unknown')
const automaticEnabled = ref(false)
const automaticRetention = ref(24)
const automaticInterval = ref(24)
const automaticSaving = ref(false)
const restoreRunning = ref(false)
const restoreInfo = ref('')
const restoreError = ref('')
let restoreTracked = false
let restoreChecking = false
let refreshTimer = null
const sortedBackups = computed(() => backups.value.slice().sort((a, b) => b.createdAt.localeCompare(a.createdAt)));
const hasPendingBackup = computed(() => Array.isArray(backups.value) && backups.value.some(backup => backup.status === 'pending'))
const backupUsagePercentage = computed(() => {
  if (!props.server.backupLimit || !Array.isArray(backups.value)) return 0
  return Math.min(100, Math.round(backups.value.length / props.server.backupLimit * 100))
})

onMounted(async () => {
  automaticEnabled.value = props.server.autoBackupEnabled
  automaticRetention.value = props.server.autoBackupRetention || 24
  automaticInterval.value = props.server.autoBackupInterval || 24
  refreshTimer = setInterval(() => {
    loadServerStatus()
    if (!Array.isArray(backups.value) || hasPendingBackup.value) loadBackups()
    if (restoreRunning.value) refreshRestore()
  }, 5000)
  await Promise.all([loadBackups(), loadServerStatus(), refreshRestore()])
})
onUnmounted(() => clearInterval(refreshTimer))

async function loadServerStatus() {
  if (!props.server.hasScope('server.status')) return
  try {
    serverStatus.value = await props.server.getStatus()
  } catch {
    serverStatus.value = 'unknown'
  }
}

async function refreshRestore() {
  if (!props.server.hasScope('server.backup.restore') || restoreChecking) return
  restoreChecking = true
  try {
    const result = await props.server.getRestoreStatus()
    restoreError.value = ''
    if (result.status === 'running') {
      restoreRunning.value = true
      restoreTracked = true
      restoreInfo.value = t('backup.RestoreInProgress')
    } else if (result.status === 'failed') {
      restoreRunning.value = false
      restoreTracked = false
      restoreInfo.value = ''
      restoreError.value = t('backup.RestoreFailed', { message: result.message })
    } else if (result.status === 'complete' && restoreTracked) {
      restoreRunning.value = false
      restoreTracked = false
      restoreInfo.value = t('backup.RestoreComplete')
      await loadServerStatus()
    } else if (!result.status && restoreTracked) {
      restoreRunning.value = false
      restoreTracked = false
      restoreInfo.value = ''
      restoreError.value = t('backup.RestoreUnknown')
    }
  } catch (failure) {
    restoreError.value = errorMessage(failure)
  } finally {
    restoreChecking = false
  }
}

async function saveAutomaticBackup() {
  try {
    automaticSaving.value = true
    backupError.value = ''
    await props.server.setAutomaticBackup(automaticEnabled.value, Number(automaticRetention.value), Number(automaticInterval.value))
    toast.success(t('backup.AutomaticSaved'))
  } catch (failure) {
    backupError.value = errorMessage(failure)
  } finally {
    automaticSaving.value = false
  }
}

async function loadBackups() {
  try {
    backups.value = await props.server.getBackups()
    backupError.value = ''
  } catch (failure) {
    backupError.value = errorMessage(failure)
  }
}

async function refreshBackups() {
  refreshing.value = true
  try {
    await Promise.all([loadBackups(), loadServerStatus(), refreshRestore()])
  } finally {
    refreshing.value = false
  }
}

function errorMessage(failure) {
  if (failure?.code === 'ErrBackupServerRunning' || failure?.msg === 'cannot backup server, is running') return t('backup.ServerMustBeStopped')
  if (!failure?.status && failure?.request) return t('backup.NetworkError')
  return failure?.msg || failure?.message || t('backup.CreateFailed')
}

function isBackingUp() {
  return backupRunning.value
}

function isLoading() {
  return !Array.isArray(backups.value) || loading.value
}

function limitReached() {
  return !!props.server.backupLimit && Array.isArray(backups.value) && backups.value.length >= props.server.backupLimit
}

async function save(name = backupName.value.trim()) {
  if (!name) return
  try {
    backupRunning.value = true
    backupError.value = ''
    await loadServerStatus()
    if (serverStatus.value === 'online' || serverStatus.value === 'installing') {
      backupError.value = t('backup.ServerMustBeStopped')
      return
    }
    await props.server.createBackup(name)
    toast.success(t('backup.BackupStarted'))
    await loadBackups()
  } catch (failure) {
    backupError.value = errorMessage(failure)
  }
  finally {
    backupRunning.value = false
  }
}

function snapshot() {
  const name = `Snapshot ${new Date().toISOString().replace('T', ' ').slice(0, 19)}`
  save(name)
}

/*
const numFormat = new Intl.NumberFormat('en-US', { maximumFractionDigits: 2 })
function formatFileSize(size) {
  if (!size) return '0 B'
  if (size < Math.pow(2, 10)) return numFormat.format(size) + ' B'
  if (size < Math.pow(2, 20)) return numFormat.format(size / Math.pow(2, 10)) + ' KiB'
  if (size < Math.pow(2, 30)) return numFormat.format(size / Math.pow(2, 20)) + ' MiB'
  if (size < Math.pow(2, 40)) return numFormat.format(size / Math.pow(2, 30)) + ' GiB'
  return numFormat.format(size / Math.pow(2, 40)) + ' TiB'
}
*/

function promptRestore(file){
  events.emit(
      'confirm',
      {
        title: t('backup.RestorePrompt'),
        body: t('backup.RestorePromptBody'),
      },
      {
        text: t('backup.Restore'),
        icon: 'remove',
        action: () => {
          restore(file)
        }
      },
      {
        color: 'neutral'
      }
    )
}

async function restore(file) {
  try {
    loading.value = true
    backupError.value = ''
    restoreError.value = ''
    await loadServerStatus()
    if (serverStatus.value === 'online' || serverStatus.value === 'installing') {
      backupError.value = t('backup.ServerMustBeStopped')
      return
    }
    await props.server.restoreBackup(file.id);
    restoreRunning.value = true
    restoreTracked = true
    restoreInfo.value = t('backup.RestoreInProgress')
    toast.success(t('backup.RestoreStarted'))
    await refreshRestore()
  } catch (failure) {
    restoreError.value = errorMessage(failure)
  }
  finally {
    loading.value = false
  }
}

function promptDelete(file){
  events.emit(
      'confirm',
      {
        title: t('backup.DeletePrompt'),
        body: t('backup.DeletePromptBody'),
      },
      {
        text: t('backup.Delete'),
        icon: 'restore',
        color: 'error',
        action: () => {
          deleteBackup(file)
        }
      },
      {
        color: 'primary'
      }
    )
}

async function deleteBackup(file) {
  try {
    loading.value = true
    await props.server.deleteBackup(file.id);
    toast.success(t('backup.Deleted'))
    await loadBackups()
  } catch (failure) {
    backupError.value = errorMessage(failure)
  }
  finally {
    loading.value = false
  }
}

const intl = new Intl.DateTimeFormat(
  [locale.value.replace('_', '-'), 'en'],
  { day: '2-digit', month: '2-digit', year: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' }
)

</script>

<template>
  <div class="backup-manager">
    <h2 v-text="t('backup.Backup')" />
    <p v-if="backupError" class="error" role="alert">{{ backupError }}</p>
    <p v-if="restoreError" class="error" role="alert">{{ restoreError }}</p>
    <p v-if="restoreInfo" role="status">{{ restoreInfo }}</p>
    <p v-if="(server.hasScope('server.backup.create') || server.hasScope('server.backup.restore')) && (serverStatus === 'online' || serverStatus === 'installing')" class="hint" v-text="t('backup.ServerMustBeStopped')" />
    <div v-if="server.hasScope('server.backup.create')">
      <text-field v-model="backupName" :label="t('backup.Name')" />
      <btn color="primary" :disabled="!backupName.trim() || isBackingUp() || hasPendingBackup || restoreRunning || isLoading() || limitReached() || serverStatus === 'online' || serverStatus === 'installing'" @click="save()">
        <icon v-if="!isBackingUp()" name="plus" />
        <icon v-else name="loading" spin /> {{ t('backup.Create') }}
      </btn>
      <template v-if="server.type === 'hypervm'">
        <p class="hint">{{ t('backup.SnapshotHint') }}</p>
        <btn :disabled="isBackingUp() || hasPendingBackup || restoreRunning || isLoading() || limitReached() || serverStatus !== 'offline'" @click="snapshot">{{ t('backup.CreateSnapshot') }}</btn>
      </template>
      <div v-if="server.backupLimit" class="backup-quota">
        <div class="quota-label"><small>{{ Array.isArray(backups) ? backups.length : 0 }} / {{ server.backupLimit }}</small><small v-if="limitReached()" role="status">{{ t('backup.LimitReached') }}</small></div>
        <div class="quota-track" role="progressbar" :aria-label="t('backup.BackupLimit')" :aria-valuenow="backupUsagePercentage" aria-valuemin="0" aria-valuemax="100"><span :class="{ full: limitReached() }" :style="{ width: `${backupUsagePercentage}%` }" /></div>
      </div>
    </div>
    <div v-if="server.hasScope('server.backup.create')" class="automatic-backup">
      <h3 v-text="t('backup.AutomaticHeader')" />
      <toggle v-model="automaticEnabled" :label="t('backup.AutomaticEnabled')" :hint="t(server.type === 'hypervm' ? 'backup.AutomaticVpsHint' : 'backup.AutomaticHint')" />
      <text-field v-model="automaticInterval" :label="t('backup.AutomaticIntervalHours')" type="number" />
      <text-field v-model="automaticRetention" :label="t('backup.Retention')" type="number" />
      <btn color="primary" :disabled="automaticSaving || automaticInterval < 1 || automaticInterval > 168 || automaticRetention < 1 || automaticRetention > 168" @click="saveAutomaticBackup()"><icon name="save" />{{ t('common.Save') }}</btn>
    </div>

    <div class="group-header">
      <div class="title">
        <h3 v-text="t('backup.BackupsHeader')" />
      </div>
      <btn :disabled="refreshing" @click="refreshBackups">
        <icon v-if="refreshing" name="loading" spin />
        {{ t('backup.Refresh') }}
      </btn>
    </div>
    <div class="backup-list">
      <loader v-if="isLoading()" />
      <p v-else-if="backupError && !backups.length" class="error" role="alert">{{ backupError }}</p>
      <p v-else-if="!backups.length" class="empty" v-text="t('backup.NoBackups')" />
      <!-- eslint-disable-next-line vue/no-template-shadow -->
      <div v-for="backup in sortedBackups" v-else :key="backup.id" tabindex="0" class="backup">
        <icon class="file-icon" name="file" />
        <div class="details">
          <div class="name">{{ backup.name }} ({{ intl.format(new Date(backup.createdAt)) }})</div>
          <small v-if="backup.status === 'pending'">{{ t('backup.BackupPending') }}</small>
          <small v-else-if="backup.status === 'failed'" class="error" role="alert">{{ t('backup.BackupFailed') }}</small>
          <!--<div class="size">{{ formatFileSize(backup.fileSize) }}</div> -->
        </div>
        <btn
          v-if="server.hasScope('server.backup.restore')"
          tabindex="-1"
          variant="icon"
          :tooltip="t('backup.Restore')"
          :disabled="backup.status !== 'complete' || isBackingUp() || restoreRunning || loading || serverStatus === 'online' || serverStatus === 'installing'"
          @click.stop="promptRestore(backup)"
        >
          <icon name="restore" />
        </btn>
        <a v-if="backup.status === 'complete'" tabindex="-1" class="dl-link" :href="props.server.getBackupUrl(backup.id)" target="_blank" rel="noopener">
          <btn tabindex="-1" variant="icon" :tooltip="t('backup.Download')">
            <icon name="download" />
          </btn>
        </a>
        <btn
          v-if="server.hasScope('server.backup.delete')"
          tabindex="-1"
          variant="icon"
          :tooltip="t('backup.Delete')"
          :disabled="isBackingUp() || restoreRunning || backup.status === 'pending'"
          @click.stop="promptDelete(backup)"
        >
          <icon name="remove" />
        </btn>
      </div>
    </div>
  </div>
</template>

<style scoped>
.backup-quota { max-width: 360px; margin-top: 8px; }
.quota-label { display: flex; justify-content: space-between; gap: 12px; color: var(--color-text-secondary); }
.quota-label small:last-child { color: var(--color-error); }
.quota-track { height: 6px; margin-top: 5px; overflow: hidden; border-radius: 3px; background: var(--color-background-secondary); }
.quota-track span { display: block; height: 100%; background: var(--color-primary); transition: width 180ms ease; }
.quota-track span.full { background: var(--color-error); }
</style>
