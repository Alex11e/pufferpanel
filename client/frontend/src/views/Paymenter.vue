<script setup>
import { inject } from 'vue'
import { useI18n } from 'vue-i18n'

const api = inject('api')
const { t } = useI18n()
const setup = 'sudo bash install-paymenter.sh --menu'
const network = 'sudo bash install-paymenter.sh --network'
const compose = 'sudo docker compose --project-name pufferpanel-paymenter --env-file /opt/pufferpanel-paymenter/config.env -f deploy/paymenter-compose.yml'
</script>

<template>
  <div v-if="api.auth.hasScope('admin')" class="paymenter">
    <h1>{{ t('paymenter.Title') }}</h1>
    <p>{{ t('paymenter.Intro') }}</p>
    <h2>{{ t('paymenter.InstallTitle') }}</h2>
    <p>{{ t('paymenter.InstallHint') }}</p>
    <pre><code>{{ setup }}</code></pre>
    <p>{{ t('paymenter.NetworkHint') }}</p>
    <pre><code>{{ network }}</code></pre>
    <p>{{ t('paymenter.InitHint') }}</p>
    <pre><code>{{ compose }} exec paymenter php artisan app:init
{{ compose }} exec paymenter php artisan db:seed --class=CustomPropertySeeder
{{ compose }} exec paymenter php artisan app:user:create</code></pre>
    <p>{{ t('paymenter.ExposureHint') }}</p>
    <h2>{{ t('paymenter.IntegrationTitle') }}</h2>
    <p role="status">{{ t('paymenter.IntegrationPending') }}</p>
    <a href="https://paymenter.org/docs/installation/docker" target="_blank" rel="noopener noreferrer">{{ t('paymenter.Documentation') }}</a>
  </div>
  <p v-else role="alert">{{ t('paymenter.AdminOnly') }}</p>
</template>

<style scoped>
.paymenter { max-width: 60rem; }
pre { overflow-x: auto; padding: 1rem; border-radius: .5rem; background: var(--color-background-secondary); white-space: pre; }
</style>
