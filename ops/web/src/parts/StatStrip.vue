<template>
  <div class="strip"><slot /></div>
</template>

<style scoped>
/* One strip with hairlines: the gap shows the line color behind. A last row
   with fewer numbers stretches, so there is never an empty cell. */
.strip {
  display: flex; flex-wrap: wrap; gap: 1px; background: var(--line);
  border: 1px solid var(--line); border-radius: 14px; box-shadow: var(--shadow-rest); overflow: hidden;
}
.strip > :deep(*) { flex: 1 1 var(--least, 138px); min-width: 0; }
@media (max-width: 720px) { .strip > :deep(*) { flex-basis: 40%; } }
</style>
