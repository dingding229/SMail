<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { parsePlainTextBlocks, tokenizePlainLine } from '@/utils/reader';

const props = defineProps<{
  text: string;
}>();

const blocks = computed(() => parsePlainTextBlocks(props.text));
const expandedQuotes = ref<Record<number, boolean>>({});

watch(
  () => props.text,
  () => {
    expandedQuotes.value = {};
  },
);

function toggleQuote(idx: number): void {
  expandedQuotes.value[idx] = !expandedQuotes.value[idx];
}
</script>

<template>
  <div class="plain-text-body" data-testid="plain-text-body">
    <template v-for="(block, bIdx) in blocks" :key="bIdx">
      <div v-if="block.type === 'body'" class="plain-block">
        <div
          v-for="(line, lIdx) in block.lines"
          :key="lIdx"
          :class="['plain-line', { 'is-blank': line.length === 0 }]"
        >
          <template v-if="line.length === 0">&nbsp;</template>
          <template v-else>
            <template v-for="(tok, tIdx) in tokenizePlainLine(line)" :key="tIdx">
              <a
                v-if="tok.type === 'link' && tok.href"
                :href="tok.href"
                target="_blank"
                rel="noopener noreferrer"
                class="plain-link"
              >
                {{ tok.text }}
              </a>
              <span v-else>{{ tok.text }}</span>
            </template>
          </template>
        </div>
      </div>

      <div v-else class="plain-quote-section" data-testid="plain-quote-section">
        <button
          type="button"
          class="quote-toggle-btn"
          :aria-expanded="Boolean(expandedQuotes[bIdx])"
          data-testid="quote-toggle-btn"
          @click="toggleQuote(bIdx)"
        >
          {{ expandedQuotes[bIdx] ? '隐藏引用内容' : '显示引用内容 …' }}
        </button>

        <div v-if="expandedQuotes[bIdx]" class="plain-quote-content">
          <div
            v-for="(line, lIdx) in block.lines"
            :key="lIdx"
            :class="['plain-line', { 'is-blank': line.length === 0 }]"
          >
            <template v-if="line.length === 0">&nbsp;</template>
            <template v-else>
              <template v-for="(tok, tIdx) in tokenizePlainLine(line)" :key="tIdx">
                <a
                  v-if="tok.type === 'link' && tok.href"
                  :href="tok.href"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="plain-link"
                >
                  {{ tok.text }}
                </a>
                <span v-else>{{ tok.text }}</span>
              </template>
            </template>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.plain-text-body {
  max-width: 72em;
  font-family: var(--font-sans);
  font-size: var(--text-md);
  line-height: 1.7;
  color: var(--color-text-primary);
  word-break: break-word;
}

.plain-line {
  white-space: pre-wrap;
}

.plain-line.is-blank {
  height: 0.9em;
}

.plain-link {
  color: var(--color-brand-text);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.plain-link:hover {
  opacity: 0.85;
}

.plain-quote-section {
  margin-top: 12px;
}

.quote-toggle-btn {
  display: inline-flex;
  align-items: center;
  padding: 3px 10px;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  cursor: pointer;
}

.quote-toggle-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.plain-quote-content {
  margin-top: 8px;
  padding-left: 12px;
  border-left: 2px solid var(--color-border-default);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}
</style>
