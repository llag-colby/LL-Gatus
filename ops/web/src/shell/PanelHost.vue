<script setup lang="ts">
import { computed } from 'vue'
import { PhX } from '@phosphor-icons/vue'
import { usePanel } from '../lib/panel'
import MachinePanel from './MachinePanel.vue'
import ThreatPanel from './ThreatPanel.vue'
import VulnPanel from './VulnPanel.vue'

const panel = usePanel()
const shown = computed(() => panel.current())
</script>

<template>
  <Transition name="room">
    <aside v-if="shown" class="panel" aria-label="Details">
      <div class="inner">
        <button class="icon-btn x" aria-label="Close" @click="panel.close()"><PhX :size="16" /></button>
        <MachinePanel v-if="shown.kind === 'machine'" :key="shown.name" :name="shown.name" />
        <ThreatPanel v-else-if="shown.kind === 'threat'" :id="shown.name" :key="shown.name" />
        <VulnPanel v-else :key="shown.name" :kind="shown.kind" :name="shown.name" />
      </div>
    </aside>
  </Transition>
</template>

<style scoped>
.panel { width: 400px; background: var(--panel); border-left: 1px solid var(--line); overflow: hidden; z-index: 15; min-height: 0; }
.inner { width: 399px; height: 100%; overflow-y: auto; position: relative; }
.x { position: absolute; top: 10px; right: 10px; z-index: 3; }
.room-enter-active, .room-leave-active { transition: width 0.18s ease-out; }
.room-enter-from, .room-leave-to { width: 0; }
@media (max-width: 1279px) {
  .panel { position: fixed; top: 48px; right: 0; bottom: 0; box-shadow: var(--shadow-modal); max-width: 100vw; }
  .inner { max-width: 100vw; }
}
</style>
