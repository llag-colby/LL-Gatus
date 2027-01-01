<script setup lang="ts">
import { PhWarningCircle } from '@phosphor-icons/vue'
defineProps<{ text: string; stale?: boolean }>()
defineEmits<{ again: [] }>()
</script>

<template>
  <div class="band" :class="stale ? 'warn' : 'err'" role="alert">
    <PhWarningCircle :size="18" />
    <span>{{ text }}<template v-if="stale"> What you see is the last good answer.</template></span>
    <button class="btn small" @click="$emit('again')">Try again</button>
  </div>
</template>
