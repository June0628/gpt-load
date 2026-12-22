import type { Group, UpstreamInfo } from "@/types/models";

// MiniMax 上游主机名
const MINIMAX_UPSTREAM_HOST = "api.minimaxi.com";

// 判断上游列表是否包含 MiniMax（api.minimaxi.com），仅做主机名精确匹配
export function hasMiniMaxUpstream(upstreams?: UpstreamInfo[]): boolean {
  if (!upstreams?.length) {
    return false;
  }
  return upstreams.some(upstream => {
    const url = upstream.url.trim();
    if (!url) {
      return false;
    }
    try {
      return new URL(url).hostname.toLowerCase() === MINIMAX_UPSTREAM_HOST;
    } catch {
      return false;
    }
  });
}

// 分组是否实际启用订阅余量查询（开关开启且上游包含 MiniMax，与后端 ShouldQueryRemains 一致）
export function isRemainsQueryEnabled(group?: Group | null): boolean {
  if (!group?.remains_query_config?.enabled) {
    return false;
  }
  return hasMiniMaxUpstream(group.upstreams);
}
