<template>
  <q-btn
    color="primary"
    icon="format_list_bulleted"
    size="sm"
    flat
    dense
    v-bind="$attrs"
    title="接口字幕清单（手动挑选）"
    @click="open"
  />

  <q-dialog v-model="visible" transition-show="slide-up" transition-hide="slide-down">
    <q-card style="width: 960px; max-width: min(960px, 96vw)">
      <q-card-section class="q-pb-none">
        <div class="row justify-between items-center no-wrap">
          <div class="text-h6">接口字幕清单</div>
          <q-btn icon="close" flat round dense @click="visible = false" title="关闭" />
        </div>
        <div class="text-grey ellipsis" :title="path">{{ path?.split(/\/|\\/).pop() }}</div>
        <div class="text-caption text-grey q-mt-xs">
          这里只列出搜索接口返回的全部结果，不会自动下载；挑一条再点右边下载。和自动下载互不影响（不入队、不占配额、不改动自动流程的缓存）。
        </div>
      </q-card-section>

      <q-card-section class="q-py-sm">
        <div class="row items-center q-gutter-sm">
          <q-input
            v-model="keyword"
            class="col"
            dense
            outlined
            clearable
            label="搜索关键词（留空按文件名自动生成，比如番号）"
            @keyup.enter="search"
          >
            <template #prepend>
              <q-icon name="search" />
            </template>
          </q-input>
          <q-btn color="primary" :loading="loading" label="搜索" @click="search" />
        </div>
        <div v-if="videoCode || videoMs > 0" class="text-caption text-grey q-mt-xs">
          视频番号：<b>{{ videoCode || '未识别' }}</b>
          <span v-if="videoMs > 0"> ｜ 视频时长：{{ fmtDuration(videoMs) }}</span>
        </div>
      </q-card-section>

      <q-separator />

      <q-card-section style="max-height: 62vh" class="scroll q-pa-none">
        <empty-state v-if="loading" loading title="正在搜索…" hint="接口有节流，几秒内出结果" />
        <empty-state v-else-if="error" icon="error_outline" title="搜索失败" :hint="error">
          <q-btn color="primary" outline label="重试" @click="search" />
        </empty-state>
        <empty-state
          v-else-if="searched && !candidates.length"
          icon="search_off"
          title="接口没有返回结果"
          hint="可以换个关键词再搜，比如只留番号、或者去掉 -C/-4K 之类的后缀"
        />
        <empty-state v-else-if="!searched" icon="playlist_add" title="点上面的「搜索」开始" />
        <q-list v-else separator>
          <q-item v-for="(item, i) in candidates" :key="item.url" class="q-py-sm">
            <q-item-section>
              <q-item-label class="candidate-name">{{ item.name }}</q-item-label>
              <q-item-label caption class="row q-gutter-xs items-center q-mt-xs">
                <q-badge :color="item.is_chinese ? 'teal-7' : 'grey-7'">{{ item.language || '未知' }}</q-badge>
                <q-badge color="grey-7" outline>{{ (item.ext || '?').toUpperCase() }}</q-badge>
                <q-badge v-if="item.code_state === 'match'" color="positive" title="番号与视频一致">
                  <q-icon name="check" size="12px" class="q-mr-xs" />{{ item.code }}
                </q-badge>
                <q-badge v-else-if="item.code_state === 'mismatch'" color="negative" title="番号与视频不一致">
                  <q-icon name="priority_high" size="12px" class="q-mr-xs" />{{ item.code }}
                </q-badge>
                <q-badge v-else-if="item.code_state === 'unknown'" color="orange-9" title="文件名里没有番号，无法核对">
                  番号不明
                </q-badge>
                <q-badge
                  v-if="item.has_delta"
                  :color="deltaColor(item.delta_ms)"
                  :title="`字幕对应时长 ${fmtDuration(item.duration)}`"
                >
                  <q-icon name="schedule" size="12px" class="q-mr-xs" />{{ fmtDelta(item.delta_ms) }}
                </q-badge>
                <span class="text-grey-7">#{{ i + 1 }}</span>
              </q-item-label>
            </q-item-section>
            <q-item-section side>
              <q-btn
                color="primary"
                outline
                dense
                no-caps
                label="下载这条"
                :loading="saving === item.url"
                :disable="saving !== null"
                @click="download(item)"
              />
            </q-item-section>
          </q-item>
        </q-list>
      </q-card-section>

      <q-separator />
      <q-card-actions class="q-px-md">
        <q-checkbox v-model="lockAfterSave" dense label="保存后锁定该视频（自动下载不再改动它的字幕）" />
        <q-space />
        <div v-if="candidates.length" class="text-caption text-grey">共 {{ candidates.length }} 条</div>
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<script setup>
import { ref } from 'vue';
import LibraryApi from 'src/api/LibraryApi';
import EmptyState from 'components/EmptyState';
import { SystemMessage } from 'src/utils/message';
import { VIDEO_TYPE_MOVIE, VIDEO_TYPE_TV } from 'src/constants/SettingConstants';

const props = defineProps({
  path: String,
  isMovie: { type: Boolean, default: false },
});

const visible = ref(false);
const loading = ref(false);
const error = ref('');
const searched = ref(false);
const candidates = ref([]);
const keyword = ref('');
const videoCode = ref('');
const videoMs = ref(0);
const saving = ref(null);
const lockAfterSave = ref(false);

const videoType = () => (props.isMovie ? VIDEO_TYPE_MOVIE : VIDEO_TYPE_TV);

const search = async () => {
  loading.value = true;
  error.value = '';
  candidates.value = [];
  const [data, err] = await LibraryApi.browseSubtitles({
    video_f_path: props.path,
    video_type: videoType(),
    keyword: keyword.value?.trim() || '',
  });
  loading.value = false;
  searched.value = true;
  if (err !== null) {
    error.value = err.message;
    return;
  }
  candidates.value = data?.candidates ?? [];
  videoCode.value = data?.video_code ?? '';
  videoMs.value = data?.video_ms ?? 0;
  if (!candidates.value.length) {
    SystemMessage.warning('接口没有返回结果，可以换个关键词再试');
  }
};

const open = () => {
  visible.value = true;
  if (!searched.value) search();
};

const download = async (item) => {
  saving.value = item.url;
  const [res, err] = await LibraryApi.downloadBrowsed({
    video_f_path: props.path,
    video_type: videoType(),
    candidate: { name: item.name, url: item.url, ext: item.ext },
    lock: lockAfterSave.value,
  });
  saving.value = null;
  if (err !== null || res.message !== 'ok') {
    SystemMessage.error(err?.message ?? res?.message ?? '下载失败');
  } else {
    SystemMessage.success('已下载并保存到视频旁');
    visible.value = false;
  }
};

const fmtDuration = (ms) => {
  const s = Math.round(ms / 1000);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`;
};
const fmtDelta = (ms) => {
  const sign = ms < 0 ? '-' : '+';
  const abs = Math.abs(ms);
  const s = Math.round(abs / 1000);
  if (s < 60) return `${sign}${s}s`;
  return `${sign}${Math.floor(s / 60)}m${String(s % 60).padStart(2, '0')}s`;
};
const deltaColor = (ms) => {
  const abs = Math.abs(ms);
  if (abs <= 3000) return 'positive';
  if (abs <= 30000) return 'teal-7';
  return 'orange-9';
};
</script>
