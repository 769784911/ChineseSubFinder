<template>
  <q-btn
    :label="running ? (forced ? '全库重下中…' : '扫描中…') : '立即扫描'"
    :color="running ? 'grey-7' : 'primary'"
    :outline="!running"
    :icon="running ? 'sync' : 'play_circle_outline'"
    :loading="running"
    @click="openDialog"
  >
    <q-tooltip v-if="queueLen > 0 && !running">队列里还有 {{ queueLen }} 个任务</q-tooltip>
  </q-btn>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { useQuasar } from 'quasar';
import LibraryApi from 'src/api/LibraryApi';
import { SystemMessage } from 'src/utils/message';

// 不用等定时任务：这里直接触发一轮「扫描 + 入队」。
// 「补齐缺失」= 和定时任务完全一样的一轮；「全库重下」= 忽略已有字幕/时间窗，覆盖重下。
const $q = useQuasar();
const running = ref(false);
const forced = ref(false);
const queueLen = ref(0);
let timer = null;

const poll = async () => {
  const [data, err] = await LibraryApi.scanStatus();
  if (err === null && data) {
    running.value = !!data.running;
    forced.value = !!data.forced;
    queueLen.value = data.queue_len || 0;
    if (!running.value && timer) {
      // 跑完停一类，别一直轮询
      clearInterval(timer);
      timer = setInterval(poll, 15000);
    }
  }
};

const startPolling = () => {
  if (timer) clearInterval(timer);
  timer = setInterval(poll, 3000);
};

const submit = async (force) => {
  const [data, err] = await LibraryApi.scanNow(force);
  if (err !== null) {
    SystemMessage.error(err.message);
    return;
  }
  if (data.status === 'already_running') {
    SystemMessage.warning(data.message || '已经有一轮扫描在进行中');
  } else {
    SystemMessage.success(data.message || '已开始扫描', { timeout: 4000 });
    running.value = true;
    forced.value = force;
    startPolling();
  }
};

const openDialog = () => {
  if (running.value) {
    $q.dialog({
      title: '正在扫描',
      message: forced.value
        ? '全库强制扫描进行中，会在任务页陆续看到入队的视频。'
        : '扫描进行中，可以在任务页看队列。',
      ok: '知道了',
    });
    return;
  }
  $q.dialog({
    title: '立即扫描全库',
    message: `
      <div class="q-gutter-y-sm">
        <div><b>补齐缺失</b>：和定时任务跑一轮完全一样，只处理缺字幕、过期需要更新的视频。</div>
        <div><b>全库重下</b>：忽略「已有中文字幕」「90 天内已处理」「跳过中文」这些规则，
          对配置里的所有目录重新下载并覆盖已有字幕；只按本程序配置的目录扫描，不受 Emby 片单限制。
          库大的话会很慢，也会覆盖你手动挑过的字幕。</div>
      </div>`,
    html: true,
    options: {
      type: 'radio',
      items: [
        { label: '补齐缺失（推荐）', value: 'normal', color: 'primary' },
        { label: '全库重下（会覆盖已有字幕）', value: 'force', color: 'negative' },
      ],
      model: 'normal',
    },
    ok: '开始',
    cancel: '取消',
    persistent: true,
  }).onOk((value) => submit(value === 'force'));
};

onMounted(async () => {
  await poll();
  startPolling();
});

onBeforeUnmount(() => {
  if (timer) clearInterval(timer);
});
</script>
