import { describe, expect, it } from 'vitest';

import { preflightChecks } from '@/utils/preflight';
import { emptyTelemetry } from '@/utils/store';

const ctx = { backend: true, stale: null, control: true, live: true };
const find = (name: string, t = emptyTelemetry()) =>
  preflightChecks(t, ctx).find((c) => c.name === name);

describe('preflight before cortex has answered', () => {
  // The empty telemetry's state is 0, which is Idle: it is no claim of cortex's.
  it('does not say cortex is in Idle', () => {
    expect(find('Cortex in Idle')).toMatchObject({
      level: 'fail',
      detail: 'Not known',
    });
  });

  it('does not say the valves are closed', () => {
    expect(find('Valves')).toMatchObject({
      level: 'fail',
      detail: 'Not known',
    });
  });

  it('says Idle once cortex has said so', () => {
    const t = emptyTelemetry();
    t.statusSeq = 1;
    expect(find('Cortex in Idle', t)).toMatchObject({
      level: 'ok',
      detail: 'Idle',
    });
  });
});
