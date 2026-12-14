import type { LiveConnection, ProxyNode, Subscription } from '@/types/panel';

// Keep arithmetic on calendar dates, like Subscription.Deadline and PanelSettings.LocalTime.
const DAY = 86400000;
const stamp = (day: string) => Date.parse(day + 'T00:00:00Z');
export const daysBetween = (start: string, end: string) => (stamp(end) - stamp(start)) / DAY;
export function addDays(start: string, days: number) {
  const date = new Date(stamp(start) + days * DAY);
  return Number.isFinite(date.getTime()) ? date.toISOString().split('T')[0] : '';
}
export function lastDay(sub: Pick<Subscription, 'cyclePolicy' | 'expiresAt'>) {
  const cycle = sub.cyclePolicy;
  let end = sub.expiresAt || '';
  if (cycle.enabled && cycle.maxCycles > 0 && cycle.nextResetAt) {
    const left = Math.max(0, Math.min(10000, cycle.maxCycles - Math.max(1, cycle.currentCycle)));
    const cycleDay = addDays(cycle.nextResetAt, left * Math.max(1, Math.min(3650, cycle.intervalDays)) - 1);
    if (cycleDay && (!end || stamp(cycleDay) < stamp(end))) end = cycleDay;
  }
  return end;
}
export const attentionKeys = ['online', 'expiring', 'low', 'quota', 'expired', 'manual', 'noLine'] as const;
export type Attention = (typeof attentionKeys)[number];
export function attentionFor(value: string | null) {
  return attentionKeys.find((key) => key === value) || '';
}
export function subscriptionStats(
  subs: Subscription[],
  nodes: ProxyNode[],
  connections: LiveConnection[],
  today: string,
  billed: (up: number, down: number) => number,
) {
  const live = new Set(nodes.filter((n) => n.enabled).map((n) => n.id));
  const counts = new Map<string, number>();
  for (const { subscriptionId: id } of connections) if (id) counts.set(id, (counts.get(id) || 0) + 1);
  return new Map(
    subs.map((s) => {
      const end = lastDay(s);
      const days = end ? daysBetween(today, end) : Infinity;
      const used = billed(s.usedUpGB, s.usedDownGB);
      const count = counts.get(s.id) || 0;
      const manual = !s.enabled && !s.pauseReason;
      const expired = !manual && (days < 0 || s.pauseReason === 'expired');
      const quota =
        !manual &&
        !expired &&
        (s.pauseReason === 'quota' || (s.quotaPerCycleGB > 0 && used >= s.quotaPerCycleGB));
      const ready = s.enabled && !expired && !quota;
      const flags = {
        online: count > 0,
        expiring: ready && days >= 0 && days < 7,
        low: ready && s.quotaPerCycleGB > 0 && used >= s.quotaPerCycleGB * 0.9,
        quota,
        expired,
        manual,
        noLine: !s.nodeIds.some((id) => live.has(id)),
      };
      return [s.id, { end, days, used, count, flags }] as const;
    }),
  );
}
