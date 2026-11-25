<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Address } from '@/api/client';
import { dedupeAddresses, parseAddressInput } from '@/utils/compose';

const props = withDefaults(
  defineProps<{
    modelValue: Address[];
    id?: string;
    placeholder?: string;
    suggestions?: Address[];
  }>(),
  {
    id: undefined,
    placeholder: '输入邮箱后按回车添加…',
    suggestions: () => [],
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: Address[]];
}>();

const inputText = ref('');
const invalidHint = ref('');
const focused = ref(false);

const filteredSuggestions = computed(() => {
  const q = inputText.value.trim().toLowerCase();
  if (!q || !focused.value) return [];
  const existing = new Set(props.modelValue.map((a) => a.address.toLowerCase()));
  return props.suggestions
    .filter((s) => {
      const addr = s.address.toLowerCase();
      if (existing.has(addr)) return false;
      return addr.includes(q) || (s.name ?? '').toLowerCase().includes(q);
    })
    .slice(0, 6);
});

function commitRaw(raw: string): void {
  invalidHint.value = '';
  if (!raw.trim()) return;
  const { valid, invalid } = parseAddressInput(raw);
  if (valid.length > 0) {
    emit('update:modelValue', dedupeAddresses([...props.modelValue, ...valid]));
  }
  if (invalid.length > 0) {
    invalidHint.value = `邮箱格式无效：${invalid.join('、')}`;
    inputText.value = invalid.join(', ');
  } else {
    inputText.value = '';
  }
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'Enter' || e.key === ',' || e.key === ';') {
    e.preventDefault();
    commitRaw(inputText.value);
  } else if (e.key === 'Backspace' && !inputText.value && props.modelValue.length > 0) {
    emit('update:modelValue', props.modelValue.slice(0, -1));
  }
}

function onPaste(e: ClipboardEvent): void {
  const text = e.clipboardData?.getData('text/plain') ?? '';
  if (/[,;\n\r]/.test(text)) {
    e.preventDefault();
    commitRaw(text);
  }
}

function onBlur(): void {
  window.setTimeout(() => {
    focused.value = false;
    if (inputText.value.trim()) {
      commitRaw(inputText.value);
    }
  }, 120);
}

function pickSuggestion(addr: Address): void {
  emit('update:modelValue', dedupeAddresses([...props.modelValue, addr]));
  inputText.value = '';
  invalidHint.value = '';
  focused.value = false;
}

function removeAt(index: number): void {
  const next = [...props.modelValue];
  next.splice(index, 1);
  emit('update:modelValue', next);
}
</script>

<template>
  <div class="chip-field">
    <div class="chip-box">
      <span v-for="(addr, idx) in modelValue" :key="addr.address" class="addr-chip">
        <span class="addr-chip__text">
          {{ addr.name ? `${addr.name} <${addr.address}>` : addr.address }}
        </span>
        <button
          type="button"
          class="addr-chip__rm"
          :aria-label="`移除 ${addr.address}`"
          @click="removeAt(idx)"
        >
          ×
        </button>
      </span>
      <input
        :id="id"
        v-model="inputText"
        type="text"
        class="chip-input"
        :placeholder="modelValue.length === 0 ? placeholder : ''"
        autocomplete="off"
        @focus="focused = true"
        @blur="onBlur"
        @keydown="onKeydown"
        @paste="onPaste"
      />
    </div>

    <p v-if="invalidHint" class="chip-err" role="alert">{{ invalidHint }}</p>

    <ul v-if="filteredSuggestions.length > 0" class="suggest-list" role="listbox">
      <li v-for="s in filteredSuggestions" :key="s.address">
        <button type="button" class="suggest-item" @mousedown.prevent="pickSuggestion(s)">
          <span v-if="s.name" class="suggest-name">{{ s.name }}</span>
          <span class="mono suggest-addr">{{ s.address }}</span>
        </button>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.chip-field {
  position: relative;
  flex: 1;
  min-width: 0;
}

.chip-box {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-height: 34px;
}

.addr-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 6px 3px 10px;
  border-radius: var(--radius-full);
  background: var(--color-brand-soft);
  border: 1px solid var(--color-brand-border);
  color: var(--color-brand-text);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  max-width: 100%;
}

.addr-chip__text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.addr-chip__rm {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.addr-chip__rm:hover {
  background: var(--color-brand-soft-hover);
}

.chip-input {
  border: none;
  background: transparent;
  flex: 1;
  min-width: 140px;
  height: 32px;
  font-size: var(--text-base);
  color: var(--color-text-primary);
}

.chip-input:focus {
  outline: none;
}

.chip-err {
  margin: 4px 0 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
}

.suggest-list {
  position: absolute;
  left: 0;
  right: 0;
  top: calc(100% + 4px);
  z-index: var(--z-modal);
  margin: 0;
  padding: 4px;
  list-style: none;
  background: var(--color-bg-surface-elevated);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-md);
}

.suggest-item {
  width: 100%;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: var(--text-sm);
  text-align: left;
}

.suggest-item:hover {
  background: var(--color-bg-hover);
}

.suggest-name {
  font-weight: var(--weight-medium);
}

.suggest-addr {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}
</style>
