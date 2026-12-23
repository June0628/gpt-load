import type { Group, UpstreamInfo } from "@/types/models";

// MiniMax 上游主机名
const MINIMAX_UPSTREAM_HOST = "api.minimaxi.com";

// Kimi/月之暗面上游主机名：企业版 api.moonshot.cn，个人版 api.kimi.com / api.kimi.ai
const KIMI_UPSTREAM_HOSTS = ["api.moonshot.cn", "api.kimi.com", "api.kimi.ai"];

// Kimi 个人版（Kimi Code 会员）上游主机名
const KIMI_CODING_UPSTREAM_HOSTS = ["api.kimi.com", "api.kimi.ai"];

// 判断上游列表是否包含指定主机（主机名精确匹配）
function hasUpstreamHost(upstreams?: UpstreamInfo[], host?: string): boolean {
  if (!upstreams?.length || !host) {
    return false;
  }
  return upstreams.some(upstream => {
    const url = upstream.url.trim();
    if (!url) {
      return false;
    }
    try {
      return new URL(url).hostname.toLowerCase() === host;
    } catch {
      return false;
    }
  });
}

// 判断上游列表是否包含 MiniMax（api.minimaxi.com），仅做主机名精确匹配
export function hasMiniMaxUpstream(upstreams?: UpstreamInfo[]): boolean {
  return hasUpstreamHost(upstreams, MINIMAX_UPSTREAM_HOST);
}

// 判断上游列表是否包含 Kimi/月之暗面（企业版 api.moonshot.cn / 个人版 api.kimi.com、api.kimi.ai）
export function hasKimiUpstream(upstreams?: UpstreamInfo[]): boolean {
  return KIMI_UPSTREAM_HOSTS.some(host => hasUpstreamHost(upstreams, host));
}

// 判断上游列表是否包含 Kimi 个人版（api.kimi.com / api.kimi.ai）
export function hasKimiCodingUpstream(upstreams?: UpstreamInfo[]): boolean {
  return KIMI_CODING_UPSTREAM_HOSTS.some(host => hasUpstreamHost(upstreams, host));
}

// 分组是否实际启用订阅余量查询（开关开启且上游包含 MiniMax 或 Kimi，与后端 ShouldQueryRemains 一致）
export function isRemainsQueryEnabled(group?: Group | null): boolean {
  if (!group?.remains_query_config?.enabled) {
    return false;
  }
  return hasMiniMaxUpstream(group.upstreams) || hasKimiUpstream(group.upstreams);
}
