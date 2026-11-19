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
    <q-card style="width: 1100px; max-width: min(1100px, 96vw)">
      <q-card-section class="q-pb-none">
        <div class="row justify-between items-center no-wrap">
          <div class="text-h6">接口字幕清单</div>
          <q-btn icon="close" flat round dense @click="visible = false" title="关闭" />
        </div>
        <div class="text-grey ellipsis" :title="path">{{ path?.split(/\/|\\/).pop() }}</div>
      </q-card-section>

      <q-card-section class="q-py-sm">
        <div class="row items-center q-gutter-sm">
          <q-input v-model="keyword" class="col" dense outlined label="搜索关键词（可以改）" @keyup.enter="search()">
            <template #prepend>
              <q-icon name="search" />
            </template>
          </q-input>
          <q-btn color="primary" :loading="loading" label="搜索" @click="search()" />
        </div>
        <div class="text-caption text-grey q-mt-xs">
          识别到的关键词：
          <q-badge
            v-for="k in autoKeywords"
            :key="k"
            outline
            color="primary"
            class="cursor-pointer q-ml-xs"
            @click="useKeyword(k)"
          >
            {{ k }}
          </q-badge>
          <span v-if="!autoKeywords.length">（无）</span>
          <span class="q-ml-sm">点一下可填进输入框并重新搜索</span>
        </div>
        <div class="text-caption text-grey q-mt-xs">
          视频番号 <b>{{ videoCode || '未识别' }}</b>
          <span v-if="videoMs > 0"> ｜ 视频时长 <b>{{ fmtDuration(videoMs) }}</b></span>
          ｜ 列表是接口原样返回的结果，点右边「下载」才会真的下载
        </div>
      </q-card-section>

      <q-separator />

      <q-card-section style="max-height: 62vh" class="scroll q-pa-none">
        <empty-state v-if="loading" loading title="正在搜索…" hint="接口有节流，几秒内出结果" />
        <empty-state v-else-if="error" icon="error_outline" title="搜索失败" :hint="error">
          <q-btn color="primary" outline label="重试" @click="search()" />
        </empty-state>
        <empty-state
          v-else-if="searched && !candidates.length"
          icon="search_off"
          title="接口没有返回结果"
          hint="换个关键词再试，比如只留番号，去掉 -C/-4K 之类的后缀"
        />
        <empty-state v-else-if="!searched" icon="playlist_add" title="点上面的「搜索」开始" />
        <q-markup-table v-else dense flat class="sub-table">
          <thead>
            <tr>
              <th style="width: 48px">#</th>
              <th style="width: 58px">类型</th>
              <th>字幕文件名（接口原值）</th>
              <th>简体名</th>
              <th style="width: 88px">时长</th>
              <th style="width: 110px">语言</th>
              <th style="width: 76px">番号</th>
              <th style="width: 88px">时长差</th>
              <th style="width: 88px"></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(item, i) in candidates" :key="item.url">
              <td class="text-grey">{{ i + 1 }}</td>
              <td>{{ (item.ext || '?').toUpperCase() }}</td>
              <td class="raw-name">{{ item.name }}</td>
              <td class="raw-name text-grey-8">{{ item.simple_name || '-' }}</td>
              <td>{{ item.duration_t || '-' }}</td>
              <td>{{ (item.languages || []).join(' / ') || '-' }}</td>
              <td>
                <q-badge v-if="item.code_state === 'match'" color="positive" :title="item.code">
                  <q-icon name="check" size="12px" class="q-mr-xs" />一致
                </q-badge>
                <q-badge v-else-if="item.code_state === 'mismatch'" color="negative" :title="item.code">
                  <q-icon name="priority_high" size="12px" class="q-mr-xs" />不符
                </q-badge>
                <q-badge v-else-if="item.code_state === 'unknown'" color="orange-9">不明</q-badge>
                <span v-else class="text-grey">-</span>
              </td>
              <td :class="deltaClass(item)">{{ item.has_delta ? fmtDelta(item.delta_ms) : '-' }}</td>
              <td>
                <q-btn
                  color="primary"
                  outline
                  dense
                  no-caps
                  size="sm"
                  label="下载"
                  :loading="saving === item.url"
                  :disable="saving !== null"
                  @click="download(item)"
                />
              </td>
            </tr>
          </tbody>
        </q-markup-table>
      </q-card-section>

      <q-separator />
      <q-card-actions class="q-px-md">
        <q-checkbox v-model="lockAfterSave" dense label="保存后锁定该视频（自动下载不再改动它的字幕）" />
        <q-space />
        <div v-if="candidates.length" class="text-caption text-grey">
          共 {{ candidates.length }} 条 ｜ 与自动下载互不影响（不入队、不占配额）
        </div>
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
const autoKeywords = ref([]);
const videoCode = ref('');
const videoMs = ref(0);
const saving = ref(null);
const lockAfterSave = ref(false);

const videoType = () => (props.isMovie ? VIDEO_TYPE_MOVIE : VIDEO_TYPE_TV);

const search = async (override) => {
  loading.value = true;
  error.value = '';
  candidates.value = [];
  const kw = typeof override === 'string' ? override : keyword.value?.trim() || '';
  const [data, err] = await LibraryApi.browseSubtitles({
    video_f_path: props.path,
    video_type: videoType(),
    keyword: kw,
  });
  loading.value = false;
  searched.value = true;
  if (err !== null) {
    error.value = err.message;
    return;
  }
  candidates.value = data?.candidates ?? [];
  autoKeywords.value = data?.keywords ?? [];
  videoCode.value = data?.video_code ?? '';
  videoMs.value = data?.video_ms ?? 0;
  // 首次搜索把识别到的关键词填进输入框，用户可以直接改
  if (!keyword.value && autoKeywords.value.length) {
    const [first] = autoKeywords.value;
    keyword.value = first;
  }
};

const useKeyword = (k) => {
  keyword.value = k;
  search(k);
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
const deltaClass = (item) => {
  if (!item.has_delta) return 'text-grey';
  const abs = Math.abs(item.delta_ms);
  if (abs <= 3000) return 'text-positive';
  if (abs <= 30000) return 'text-teal-7';
  return 'text-orange-9';
};
</script>

<style scoped>
.sub-table {
  width: 100%;
}
.sub-table th {
  font-weight: 600;
  white-space: nowrap;
}
/* 文件名原样展示：等宽字体、不省略、可换行，方便逐字对比 */
.raw-name {
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: 12px;
  word-break: break-all;
  white-space: normal;
  line-height: 1.3;
}
</style>
