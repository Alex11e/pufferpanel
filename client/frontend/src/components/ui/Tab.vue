<script setup>
import { inject } from 'vue'

const props = defineProps({
  title: { type: String, required: true },
  icon: { type: String, default: () => undefined },
  id: { type: String, default: () => undefined }
})

const activeKey = inject('activeKey')
const idPrefix = inject('tabIdPrefix')
const key = props.id || props.title.toLowerCase().replace(/ /g, '-')
</script>

<template>
  <div :id="id || `${idPrefix}-panel-${key}`" role="tabpanel" :aria-labelledby="`${idPrefix}-tab-${key}`" :class="['tab', key === activeKey ? 'active' : 'inactive']">
    <slot />
  </div>
</template>
