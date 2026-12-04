import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import StationDiagram from '@/pages/console/StationDiagram';
import { frameBelongs, modeOf, stripMode } from '@/utils/mode';
import { MissionState } from '@/utils/models/missionstate';
import type { Telemetry } from '@/utils/models/telemetry';
import { ValveID } from '@/utils/models/valve';
import { TelemetrySource, useTelemetry } from '@/utils/source';
import { emptyTelemetry, useMissionControl } from '@/utils/store';

vi.spyOn(console, 'warn').mockImplementation(() => {});

const frame = (edit: (t: Telemetry) => void): Telemetry => {
  const t = emptyTelemetry();
  edit(t);
  return t;
};

const live = frame((t) => {
  t.packetLoss = 3;
  t.commandLog = 'live command';
  t.status.obc.state = MissionState.FillN2O;
});

const replayed = frame((t) => {
  t.replay = { ...t.replay, active: true, file: 'x.arxlog', positionMs: 5000 };
  t.status.obc.state = MissionState.Coast;
});

beforeEach(() => {
  useMissionControl.getState().closeReplay();
  useMissionControl.setState({
    telemetry: emptyTelemetry(),
    history: [],
    log: [],
  });
});

// A tab is one world (utils/mode). Every stream can arrive on its socket; it
// keeps only its own.
describe('a tab keeps only its own stream', () => {
  it('a live tab takes the untyped live link and nothing tagged', () => {
    expect(frameBelongs('live', undefined)).toBe(true);
    expect(frameBelongs('live', 'replay')).toBe(false);
    expect(frameBelongs('live', 'sim')).toBe(false);
  });

  it('a replay tab takes only its replay', () => {
    expect(frameBelongs('replay', 'replay')).toBe(true);
    expect(frameBelongs('replay', undefined)).toBe(false);
    expect(frameBelongs('replay', 'sim')).toBe(false);
  });

  it('a sim tab takes only its simulator', () => {
    expect(frameBelongs('sim', 'sim')).toBe(true);
    expect(frameBelongs('sim', undefined)).toBe(false);
    expect(frameBelongs('sim', 'replay')).toBe(false);
  });

  it('the mode is the URL prefix, and the route under it the page', () => {
    expect(modeOf('/filling')).toBe('live');
    expect(modeOf('/replay/launch')).toBe('replay');
    expect(modeOf('/sim/filling')).toBe('sim');
    expect(stripMode('/replay/launch')).toBe('/launch');
    expect(stripMode('/sim')).toBe('/');
    expect(stripMode('/launch')).toBe('/launch');
  });
});

describe('a replay', () => {
  it('draws on the recording clock', () => {
    useMissionControl.getState().updateReplay(replayed);
    const s = useMissionControl.getState();
    expect(s.telemetry.status.obc.state).toBe(MissionState.Coast);
    expect(s.history).toHaveLength(1);
    expect(s.history[0].t).toBe(5000);
  });

  it('a frame before any STATUS keeps the last one, not a stale other', () => {
    const s = useMissionControl.getState();
    s.updateReplay(replayed);
    s.updateReplay({ ...replayed, status: null } as unknown as Telemetry);

    expect(useMissionControl.getState().telemetry.status.obc.state).toBe(
      MissionState.Coast
    );
  });

  it('opening a recording forgets the last one', () => {
    const s = useMissionControl.getState();
    s.updateReplay(replayed);
    s.openReplay('other.arxlog');

    const after = useMissionControl.getState();
    expect(after.telemetry.status.obc.state).toBe(MissionState.Idle);
    expect(after.history).toEqual([]);
  });

  it('a backfill goes before the frames already drawn from the seek', () => {
    const s = useMissionControl.getState();
    s.updateReplay(replayed); // t = 5000
    s.backfillReplay(5000, [
      { t: 1000, status: live.status },
      { t: 2000, status: live.status },
    ]);

    expect(useMissionControl.getState().history.map((h) => h.t)).toEqual([
      1000, 2000, 5000,
    ]);
  });
});

function State() {
  const state = useTelemetry((t) => t.status.obc.state);
  return <span>{state}</span>;
}

describe('a page draws from its tab', () => {
  it('whatever the source context says', () => {
    useMissionControl.getState().updateTelemetry(live);

    render(
      <TelemetrySource value="replay">
        <State />
      </TelemetrySource>
    );

    expect(screen.getByText(String(MissionState.FillN2O))).toBeTruthy();
  });
});

// Every page draws the same station. A click on a recorded valve used to
// command the real one on the pad.
describe('a recorded valve commands nothing', () => {
  it('ignores click and right-click under the replay source', () => {
    const openValve = vi.fn();
    const closeValve = vi.fn();
    const releaseValve = vi.fn();
    useMissionControl.setState({ openValve, closeValve, releaseValve });

    render(
      <TelemetrySource value="replay">
        <StationDiagram live />
      </TelemetrySource>
    );

    const vent = screen.getByRole('button', { name: /^Vent,/ });
    fireEvent.click(vent);
    fireEvent.contextMenu(vent);

    expect(openValve).not.toHaveBeenCalled();
    expect(releaseValve).not.toHaveBeenCalled();
  });

  it('still commands on a live page', () => {
    const openValve = vi.fn();
    useMissionControl.setState({ openValve });

    render(<StationDiagram live />);
    fireEvent.click(screen.getByRole('button', { name: /^Vent,/ }));

    expect(openValve).toHaveBeenCalledWith(ValveID.Vent);
  });

  it('commands nothing while the diagram is locked', () => {
    const openValve = vi.fn();
    useMissionControl.setState({ openValve });

    render(<StationDiagram live={false} />);
    fireEvent.click(screen.getByRole('button', { name: /^Vent,/ }));

    expect(openValve).not.toHaveBeenCalled();
  });
});
