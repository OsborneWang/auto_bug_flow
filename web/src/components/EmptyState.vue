<script setup lang="ts">
defineProps<{ emoji?: string; title: string; desc?: string }>()
</script>

<template>
  <div class="bf-empty">
    <div class="emoji">{{ emoji || '🗂️' }}</div>
    <div class="title">{{ title }}</div>
    <div v-if="desc" class="desc">{{ desc }}</div>
    <div class="actions"><slot /></div>
  </div>
</template>

<style scoped>
.actions {
  margin-top: 6px;
}
</style>
