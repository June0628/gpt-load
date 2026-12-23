<script setup lang="ts">
import { keysApi } from "@/api/keys";
import type { BalanceHistory } from "@/types/models";
import { CloseOutline } from "@vicons/ionicons5";
import {
  NButton,
  NCard,
  NDataTable,
  NEmpty,
  NIcon,
  NModal,
  NPagination,
  NSpin,
  NTag,
  type DataTableColumns,
} from "naive-ui";
import { computed, h, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

interface Props {
  show: boolean;
  groupId: number | null;
  groupName: string;
  keyId: number | null;
  keyDisplay: string;
  remains?: boolean; // 是否展示为余量历史（MiniMax / Kimi 订阅余量）
  kimi?: boolean; // 余量历史是否为 Kimi 模式（月度额度）
  kimiCoding?: boolean; // 是否为 Kimi 个人版（另有 5 小时窗口）
}

interface Emits {
  (e: "update:show", value: boolean): void;
}

const props = defineProps<Props>();
const emit = defineEmits<Emits>();

const { t } = useI18n();
const loading = ref(false);
const histories = ref<BalanceHistory[]>([]);
const currentPage = ref(1);
const pageSize = ref(10);
const total = ref(0);

const modalVisible = computed({
  get: () => props.show,
  set: (value: boolean) => emit("update:show", value),
});

// 状态标签颜色：正常为绿色，用尽/不可用为红色，其他为默认
function statusTagType(status: string): "success" | "error" | "default" {
  if (status === "normal" || status === "available" || status === "unlimited") {
    return "success";
  }
  if (status === "exhausted" || status === "unavailable") {
    return "error";
  }
  return "default";
}

// 渲染状态标签，没有状态时显示 "-"
function renderStatus(row: BalanceHistory) {
  if (!row.status) {
    return "-";
  }
  return h(
    NTag,
    { size: "small", type: statusTagType(row.status), bordered: false },
    () => row.status
  );
}

const columns = computed(() => {
  if (props.remains && props.kimi) {
    // Kimi 余量历史：月度额度；个人版另有 5 小时窗口，企业版只有月度配额
    const kimiColumns: DataTableColumns<BalanceHistory> = [
      {
        title: t("keys.balanceHistoryQueriedAt"),
        key: "queried_at",
        render: (row: BalanceHistory) => formatDateTime(row.queried_at),
      },
      {
        title: t("keys.monthlyRemains"),
        key: "balance_total",
        render: (row: BalanceHistory) =>
          row.balance_total && row.balance_total !== "N/A" ? row.balance_total : "N/A",
      },
      {
        title: t("keys.monthlyUsed"),
        key: "balance_used",
        render: (row: BalanceHistory) =>
          row.balance_used && row.balance_used !== "N/A" ? row.balance_used : "N/A",
      },
    ];
    if (props.kimiCoding) {
      kimiColumns.push(
        {
          title: t("keys.intervalRemains"),
          key: "balance_weekly_total",
          render: (row: BalanceHistory) => row.balance_weekly_total || "N/A",
        },
        {
          title: t("keys.intervalUsed"),
          key: "balance_weekly_used",
          render: (row: BalanceHistory) => row.balance_weekly_used || "N/A",
        }
      );
    }
    kimiColumns.push({
      title: t("common.status"),
      key: "status",
      render: renderStatus,
    });
    return kimiColumns;
  }

  if (props.remains) {
    // 余量历史：5 小时窗口 + 周窗口
    return [
      {
        title: t("keys.balanceHistoryQueriedAt"),
        key: "queried_at",
        render: (row: BalanceHistory) => formatDateTime(row.queried_at),
      },
      {
        title: t("keys.intervalRemains"),
        key: "balance_total",
        render: (row: BalanceHistory) =>
          row.balance_total && row.balance_total !== "N/A" ? row.balance_total : "N/A",
      },
      {
        title: t("keys.intervalUsed"),
        key: "balance_used",
        render: (row: BalanceHistory) =>
          row.balance_used && row.balance_used !== "N/A" ? row.balance_used : "N/A",
      },
      {
        title: t("keys.weeklyRemains"),
        key: "balance_weekly_total",
        render: (row: BalanceHistory) => row.balance_weekly_total || "N/A",
      },
      {
        title: t("keys.weeklyUsed"),
        key: "balance_weekly_used",
        render: (row: BalanceHistory) => row.balance_weekly_used || "N/A",
      },
      {
        title: t("common.status"),
        key: "status",
        render: renderStatus,
      },
    ];
  }

  // 余额历史
  return [
    {
      title: t("keys.balanceHistoryQueriedAt"),
      key: "queried_at",
      render: (row: BalanceHistory) => formatDateTime(row.queried_at),
    },
    {
      title: t("keys.totalBalance"),
      key: "balance_total",
      render: (row: BalanceHistory) =>
        row.balance_total ? `${row.balance_total}${row.currency ? ` ${row.currency}` : ""}` : "N/A",
    },
    {
      title: t("keys.totalUsed"),
      key: "balance_used",
      render: (row: BalanceHistory) =>
        row.balance_used && row.balance_used !== "N/A" ? row.balance_used : "N/A",
    },
    {
      title: t("common.status"),
      key: "status",
      render: renderStatus,
    },
  ];
});

const hasData = computed(() => histories.value.length > 0);

watch(
  () => props.show,
  visible => {
    if (visible && props.groupId && props.keyId) {
      currentPage.value = 1;
      loadHistory();
    }
  }
);

watch(currentPage, () => {
  if (props.show) {
    loadHistory();
  }
});

async function loadHistory() {
  if (!props.groupId || !props.keyId) {
    return;
  }

  loading.value = true;
  try {
    const res = await keysApi.getBalanceHistory(props.groupId, {
      page: currentPage.value,
      page_size: pageSize.value,
      key_id: props.keyId,
    });
    histories.value = res.items || [];
    total.value = res.pagination?.total_items || 0;
  } catch {
    histories.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

function handlePageChange(page: number) {
  currentPage.value = page;
}

function handleClose() {
  modalVisible.value = false;
}

function formatDateTime(dt: string): string {
  if (!dt) {
    return "-";
  }
  const d = new Date(dt);
  if (isNaN(d.getTime())) {
    return dt;
  }
  return d.toLocaleString();
}
</script>

<template>
  <n-modal :show="modalVisible" @update:show="handleClose" class="balance-history-modal">
    <n-card
      class="balance-history-card"
      :title="
        t(remains ? 'keys.remainsHistoryTitle' : 'keys.balanceHistoryTitle', { key: keyDisplay })
      "
      :bordered="false"
      size="huge"
      role="dialog"
      aria-modal="true"
    >
      <template #header-extra>
        <n-button quaternary circle @click="handleClose">
          <template #icon>
            <n-icon :component="CloseOutline" />
          </template>
        </n-button>
      </template>

      <div class="modal-body">
        <n-spin :show="loading">
          <n-data-table
            v-if="hasData"
            :columns="columns"
            :data="histories"
            :bordered="false"
            size="small"
            :pagination="false"
            :max-height="400"
          />
          <n-empty v-else :description="t('keys.balanceHistoryEmpty')" />
        </n-spin>
      </div>

      <template v-if="hasData" #footer>
        <div class="modal-footer">
          <n-pagination
            :page="currentPage"
            :page-size="pageSize"
            :item-count="total"
            :page-slot="5"
            size="medium"
            @update:page="handlePageChange"
          />
          <n-button size="small" @click="handleClose">{{ t("common.close") }}</n-button>
        </div>
      </template>
    </n-card>
  </n-modal>
</template>

<style scoped>
.balance-history-modal {
  width: 700px;
  max-width: 90vw;
  --n-color: var(--modal-color);
}

.modal-body {
  min-height: 200px;
}

.modal-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}

:deep(.n-card-header) {
  border-bottom: 1px solid var(--border-color);
  padding: 10px 20px;
}

:deep(.n-card__content) {
  padding: 16px 20px;
}

:deep(.n-card__footer) {
  border-top: 1px solid var(--border-color);
  padding: 10px 15px;
}
</style>
