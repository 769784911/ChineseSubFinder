<template>
  <q-btn
    color="primary"
    icon="format_list_bulleted"
    size="sm"
    flat
    dense
    v-bind="$attrs"
    title="接口字幕清单（手动挑选）"
    @click="visible = true"
  />

  <q-dialog v-model="visible" transition-show="slide-up" transition-hide="slide-down">
    <q-card style="width: 1100px; max-width: min(1100px, 96vw)">
      <q-card-section class="q-pb-none">
        <div class="row justify-between items-center no-wrap">
          <div class="text-h6">接口字幕清单</div>
          <q-btn icon="close" flat round dense @click="visible = false" title="关闭" />
        </div>
        <div class="text-grey ellipsis" :title="path">{{ path?.split(/\/|\\/).pop() }}</div>
      </q-card-section>
      <q-card-section style="max-height: 72vh" class="scroll">
        <!-- 打开就搜；和「字幕搜索 → 接口清单」用的是同一个组件 -->
        <sub-browse-panel v-if="visible" :path="path" :is-movie="isMovie" />
      </q-card-section>
    </q-card>
  </q-dialog>
</template>

<script setup>
import { ref } from 'vue';
import SubBrowsePanel from 'pages/library/SubBrowsePanel.vue';

defineProps({
  path: String,
  isMovie: { type: Boolean, default: false },
});

const visible = ref(false);
</script>
