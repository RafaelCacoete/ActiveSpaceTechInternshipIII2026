import type { Report } from './grader';

/** One operator's record, as the backend keeps it (hub/training.go). */
export type Progress = {
  lessons: Record<string, { done: boolean; at: number; seconds: number }>;
  runs: Report[];
};

export const emptyProgress = (): Progress => ({ lessons: {}, runs: [] });

const KEY = 'arx.training.operator';

/** The name on this browser, a convenience: the record itself is the backend's. */
export function savedOperator(): string {
  try {
    return localStorage.getItem(KEY) ?? '';
  } catch {
    return '';
  }
}

export function saveOperator(name: string) {
  try {
    localStorage.setItem(KEY, name);
  } catch {}
}

export async function loadAll(): Promise<Record<string, Progress>> {
  try {
    const r = await fetch('/api/training/progress');
    return r.ok ? await r.json() : {};
  } catch {
    return {};
  }
}

export async function save(operator: string, p: Progress) {
  if (!operator) return;
  await fetch(
    `/api/training/progress?operator=${encodeURIComponent(operator)}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(p),
    }
  ).catch(() => {});
}
