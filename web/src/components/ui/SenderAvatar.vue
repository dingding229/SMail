<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { getLoadedBrandIcon, loadBrandIcons, matchBrandByEmail } from '@/brand/matcher';
import { useThemeStore } from '@/stores/theme';
import { getSenderAvatarTone, getSenderInitial } from '@/utils/avatar';

const props = withDefaults(
  defineProps<{
    from: { name?: string; address: string };
    seen?: boolean;
    size?: number;
  }>(),
  {
    seen: false,
    size: 32,
  },
);

const themeStore = useThemeStore();
const iconsReady = ref(false);

const brand = computed(() => matchBrandByEmail(props.from.address));
const isDark = computed(() => themeStore.resolved === 'dark');

const brandIconSrc = computed(() => {
  if (!brand.value) return null;
  void iconsReady.value;
  return getLoadedBrandIcon(brand.value.id, isDark.value);
});

const initial = computed(() => getSenderInitial(props.from));
const tone = computed(() => getSenderAvatarTone(props.from.address, props.seen));

function ensureIconsLoaded(): void {
  if (!brand.value) return;
  if (getLoadedBrandIcon(brand.value.id, isDark.value)) {
    iconsReady.value = true;
    return;
  }
  void loadBrandIcons().then(() => {
    iconsReady.value = true;
  });
}

watch(
  () => brand.value?.id,
  () => {
    ensureIconsLoaded();
  },
  { immediate: true },
);

onMounted(() => {
  ensureIconsLoaded();
});
</script>

<template>
  <span
    v-if="brand && brandIconSrc"
    :class="['sender-avatar', 'sender-avatar--brand', { 'is-dark': isDark }]"
    :style="{ width: `${size}px`, height: `${size}px` }"
    :title="brand.name"
    :data-brand-id="brand.id"
    data-testid="brand-avatar"
  >
    <img
      :src="brandIconSrc"
      :alt="brand.name"
      :title="brand.name"
      class="brand-avatar-img"
      decoding="async"
    />
  </span>
  <span
    v-else
    class="sender-avatar sender-avatar--initial"
    :style="{
      width: `${size}px`,
      height: `${size}px`,
      fontSize: `${size <= 24 ? 11 : size >= 36 ? 14 : 13}px`,
      background: tone.bg,
      color: tone.fg,
    }"
    aria-hidden="true"
    data-testid="initial-avatar"
  >
    {{ initial }}
  </span>
</template>

<style scoped>
.sender-avatar {
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  overflow: hidden;
  user-select: none;
}

.sender-avatar--initial {
  font-weight: var(--weight-semibold);
}

.sender-avatar--brand {
  background: #ffffff;
  border: 1px solid var(--color-border-subtle);
  padding: 4px;
  box-sizing: border-box;
}

.sender-avatar--brand.is-dark {
  background: #1e2533;
  border-color: var(--color-border-default);
}

.brand-avatar-img {
  width: 100%;
  height: 100%;
  object-fit: contain;
  display: block;
}
</style>
