<script>
import { ref, onMounted, onBeforeUnmount, provide, nextTick, useId } from 'vue'
import Icon from './Icon.vue'

export default {
  components: {
    Icon
  },
  props: {
    anchors: { type: Boolean, default: () => false }
  },
  emits: ['tabChanged'],
  setup(props, { slots, emit }) {
    const tabButtons = ref(null)
    const needsLeftScroller = ref(false)
    const needsRightScroller = ref(false)

    const tabs = ref([])
    const activeKey = ref('')
    const idPrefix = useId()
    provide('activeKey', activeKey)
    provide('tabIdPrefix', idPrefix)

    function setActive(key) {
      activeKey.value = key

      if (props.anchors) {
        history.replaceState(history.state, '', '#' + key)
      }

      // deferring emit to next tick to ensure the tab content has changed
      nextTick(() => emit('tabChanged', key))
    }

    function onResizeOrScroll() {
      if (!tabButtons.value) return
      if (tabButtons.value.scrollWidth > tabButtons.value.offsetWidth) {
        needsLeftScroller.value = tabButtons.value.scrollLeft > 5
        const leftMax = tabButtons.value.scrollWidth - tabButtons.value.offsetWidth
        needsRightScroller.value = (leftMax - tabButtons.value.scrollLeft) > 5
      }
    }

    function scroll(dir) {
      const dist = (tabButtons.value.offsetWidth / 2)
      tabButtons.value.scrollTo({
        behavior: document.documentElement.dataset.motion === 'off' ? 'auto' : 'smooth',
        left: tabButtons.value.scrollLeft + (dir === 'right' ? dist : dist * -1)
      })
    }

    function onTabKeydown(event, index) {
      const direction = document.documentElement.dir === 'rtl' ? -1 : 1
      let next
      if (event.key === 'ArrowRight') next = (index + direction + tabs.value.length) % tabs.value.length
      else if (event.key === 'ArrowLeft') next = (index - direction + tabs.value.length) % tabs.value.length
      else if (event.key === 'Home') next = 0
      else if (event.key === 'End') next = tabs.value.length - 1
      else return
      event.preventDefault()
      setActive(tabs.value[next].key)
      nextTick(() => tabButtons.value?.querySelectorAll('[role="tab"]')[next]?.focus())
    }

    onMounted(() => {
      window.addEventListener('resize', onResizeOrScroll)
      nextTick(() => {
        if (!tabButtons.value) return
        tabButtons.value.addEventListener('scroll', onResizeOrScroll)
        onResizeOrScroll()
      })

      tabs.value = slots
        .default()
        .filter(e => e && e.props && e.props.title)
        .map(e => {
          const key = e.props.id || e.props.title.toLowerCase().replace(/ /g, '-')
          return {
            key,
            panelId: e.props.id || `${idPrefix}-panel-${key}`,
            title: e.props.title,
            icon: e.props.icon,
            hotkey: e.props.hotkey
          }
        })

      if (props.anchors && tabs.value.length > 0 && location.hash) {
        const tab = tabs.value.find(e => e.key === location.hash.substring(1))
        if (tab) setActive(tab.key)
      }

      if (tabs.value.length > 0 && !activeKey.value) {
        setActive(tabs.value[0].key)
      }
    })

    onBeforeUnmount(() => {
      window.removeEventListener('resize', onResizeOrScroll)
      tabButtons.value?.removeEventListener('scroll', onResizeOrScroll)
    })

    return { tabButtons, needsLeftScroller, needsRightScroller, tabs, activeKey, idPrefix, setActive, scroll, onTabKeydown }
  }
}
</script>

<template>
  <div class="tabs">
    <div v-if="needsLeftScroller" class="scroll-left" @click="scroll('left')" />
    <div v-if="needsRightScroller" class="scroll-right" @click="scroll('right')" />
    <div ref="tabButtons" class="tab-buttons" role="tablist">
      <button
        v-for="(tab, index) in tabs"
        :id="`${idPrefix}-tab-${tab.key}`"
        :key="tab.key"
        v-hotkey="tab.hotkey"
        type="button"
        role="tab"
        :aria-selected="tab.key === activeKey"
        :aria-controls="tab.panelId"
        :tabindex="tab.key === activeKey ? 0 : -1"
        :class="['tab-button', tab.key === activeKey ? 'active' : 'inactive', tab.icon ? 'has-icon' : '']"
        @click="setActive(tab.key)"
        @hotkey="setActive(tab.key)"
        @keydown="onTabKeydown($event, index)"
      >
        <icon v-if="tab.icon" :name="tab.icon" />
        <span class="title" v-text="tab.title" />
      </button>
    </div>
    <slot />
  </div>
</template>
