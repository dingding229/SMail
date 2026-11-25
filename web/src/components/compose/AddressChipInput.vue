<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import type { Address } from '@/api/client';
import { dedupeAddresses, parseAddressInput } from '@/utils/compose';

const props = withDefaults(
  defineProps<{
    modelValue: Address[];
    id?: string;
    placeholder?: string;
    suggestions?: Address[];
    fetchSuggestions?: (query: string) => Promise<Address[]>;
    debounceMs?: number;
  }>(),
  {
    id: undefined,
    placeholder: '输入邮箱后按回车添加…',
    suggestions: () => [],
    fetchSuggestions: undefined,
    debounceMs: 150,
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: Address[]];
}>();

const inputText = ref('');
const invalidHint = ref('');
const focused = ref(false);
const remoteResults = ref<Address[]>([]);
const activeIndex = ref(-1);

let debounceTimer: ReturnType<typeof setTimeout> | null = null;
let requestSeq = 0;

const filteredSuggestions = computed(() => {
  const q = inputText.value.trim().toLowerCase();
  if (!q || !focused.value) return [];
  const existing = new Set(props.modelValue.map((a) => a.address.toLowerCase()));
  const pool = props.fetchSuggestions ? remoteResults.value : props.suggestions;
  return pool
    .filter((s) => {
      const addr = s.address.toLowerCase();
      if (existing.has(addr)) return false;
      if (props.fetchSuggestions) return true;
      return addr.includes(q) || (s.name ?? '').toLowerCase().includes(q);
    })
    .slice(0, 8);
});

watch(filteredSuggestions, (list) => {
  if (list.length === 0) {
    activeIndex.value = -1;
  } else if (activeIndex.value < 0 || activeIndex.value >= list.length) {
    activeIndex.value = 0;
  }
});

watch(inputText, (val) => {
  if (!props.fetchSuggestions) return;
  if (debounceTimer !== null) {
    clearTimeout(debounceTimer);
    debounceTimer = null;
  }
  const q = val.trim();
  if (!q) {
    remoteResults.value = [];
    return;
  }
  const seq = ++requestSeq;
  debounceTimer = setTimeout(async () => {
    try {
      const items = await props.fetchSuggestions!(q);
      if (seq === requestSeq) {
        remoteResults.value = Array.isArray(items) ? items : [];
      }
    } catch {
      if (seq === requestSeq) {
        remoteResults.value = [];
      }
    }
  }, props.debounceMs);
});

onBeforeUnmount(() => {
  if (debounceTimer !== null) clearTimeout(debounceTimer);
});

function splitHighlight(text: string, query: string): Array<{ text: string; match: boolean }> {
  const q = query.trim();
  if (!q) return [{ text, match: false }];
  const lower = text.toLowerCase();
  const idx = lower.indexOf(q.toLowerCase());
  if (idx < 0) return [{ text, match: false }];
  const parts: Array<{ text: string; match: boolean }> = [];
  if (idx > 0) parts.push({ text: text.slice(0, idx), match: false });
  parts.push({ text: text.slice(idx, idx + q.length), match: true });
  if (idx + q.length < text.length) {
    parts.push({ text: text.slice(idx + q.length), match: false });
  }
  return parts;
}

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
    remoteResults.value = [];
  }
}

function onKeydown(e: KeyboardEvent): void {
  const list = filteredSuggestions.value;
  if (e.key === 'ArrowDown' && list.length > 0) {
    e.preventDefault();
    activeIndex.value = (activeIndex.value + 1) % list.length;
    return;
  }
  if (e.key === 'ArrowUp' && list.length > 0) {
    e.preventDefault();
    activeIndex.value = (activeIndex.value - 1 + list.length) % list.length;
    return;
  }
  if (e.key === 'Escape' && list.length > 0) {
    e.preventDefault();
    remoteResults.value = [];
    activeIndex.value = -1;
    return;
  }
  if (e.key === 'Enter') {
    e.preventDefault();
    const picked = list[activeIndex.value];
    if (picked) {
      pickSuggestion(picked);
    } else {
      commitRaw(inputText.value);
    }
    return;
  }
  if (e.key === ',' || e.key === ';') {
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
  }, 140);
}

function pickSuggestion(addr: Address): void {
  emit('update:modelValue', dedupeAddresses([...props.modelValue, addr]));
  inputText.value = '';
  remoteResults.value = [];
  activeIndex.value = -1;
  invalidHint.value = '';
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
        role="combobox"
        :aria-expanded="filteredSuggestions.length > 0"
        aria-autocomplete="list"
        @focus="focused = true"
        @blur="onBlur"
        @keydown="onKeydown"
        @paste="onPaste"
      />
    </div>

    <p v-if="invalidHint" class="chip-err" role="alert">{{ invalidHint }}</p>

    <ul
      v-if="filteredSuggestions.length > 0"
      class="suggest-list"
      data-testid="contact-suggest-list"
      role="listbox"
    >
      <li
        v-for="(s, idx) in filteredSuggestions"
        :key="s.address"
        role="option"
        :aria-selected="idx === activeIndex"
      >
        <button
          type="button"
          :class="['suggest-item', { 'is-active': idx === activeIndex }]"
          @mouseenter="activeIndex = idx"
          @mousedown.prevent="pickSuggestion(s)"
        >
          <span v-if="s.name" class="suggest-name">
            <template v-for="(seg, si) in splitHighlight(s.name, inputText)" :key="si">
              <mark v-if="seg.match" class="suggest-mark">{{ seg.text }}</mark>
              <template v-else>{{ seg.text }}</template>
            </template>
          </span>
          <span class="mono suggest-addr">
            <template v-for="(seg, si) in splitHighlight(s.address, inputText)" :key="si">
              <mark v-if="seg.match" class="suggest-mark">{{ seg.text }}</mark>
              <template v-else>{{ seg.text }}</template>
            </template>
          </span>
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

.chip-input:focus:not(:focus-visible) {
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

.suggest-item:hover,
.suggest-item.is-active {
  background: var(--color-bg-hover);
}

.suggest-name {
  font-weight: var(--weight-medium);
  color: var(--color-text-primary);
}

.suggest-addr {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.suggest-mark {
  background: var(--color-brand-soft);
  color: var(--color-brand-text);
  border-radius: 2px;
  padding: 0 1px;
}
</style>
