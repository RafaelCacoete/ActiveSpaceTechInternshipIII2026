import type { MouseEvent } from 'react';

import { commands } from '@/utils/commands';
import {
  ValveID as V,
  type ValveID,
  ValveState,
  ValveStateNames,
} from '@/utils/models/valve';
import { useSource, useTelemetry } from '@/utils/source';

import { ROCKET_OUTLINE } from './rocketOutline';
import styles from './StationDiagram.module.scss';

// The rocket from the CAD, nose right. Main and pressurizing sit inside it, on
// their lines; vent and abort leave it, up and down; the fill and purge valves
// and the ground lines are below. The topology is the P&IDs', as FillingDiagram
// has it: PI-UF is the regulator outlet, not the tank, and the vent and the
// pressurizing line are separate lines into the tank. Where the tanks and valves
// sit along the airframe is schematic.

const AXIS = 120;
const BODY = 21.6; // the airframe's radius at this scale
const VALVE_W = 150;
const VALVE_H = 58;
// Vent and abort: one line, name and state, like main and pressurizing.
const SMALL_W = 150;
const ROW_1 = 218;
const ROW_2 = 318;
const BUS_Y = 384; // where the disconnects join their circuit
// Where a purge joins its line: after the fill valve, towards the rocket (Alex,
// 2026-11-07). P1 N2 sits between N2 Fill and this tee, so it sees a purge;
// P2 N2O is before N2O Fill, on the bottle's side, and does not.
const TEE_Y = 250;
const P1_Y = 272;
const BOTTLE_Y = 372; // where the N2 line's stub to the bottle ends
const SUPPLY_Y = 416; // where the ground lines end, above their readings

// Along the airframe, tail to nose, spaced so the rocket reads evenly. Where the
// real tanks and valves sit is not in the CAD.
const CHAMBER = { x: 28, w: 132 };
const INLINE_H = 36;
const MAIN_W = 121;
const MAIN_X = 240;
const TANK = { x: 320, w: 220 };
// The cross between the main valve and the injector, where Pressure Main and
// T-Main sit (2026-12-01): midway between the chamber and Main. Its reading
// stands above the fins (their tips reach y = 63) on a leader, clear of the
// abort line below.
const MAIN_TAP_X = (CHAMBER.x + CHAMBER.w + MAIN_X - MAIN_W / 2) / 2;
const MAIN_READ_Y = 52;
const PRESSURIZING_W = 170;
const PRESSURIZING_X = 645;
const REGULATOR_X = 752;
const COPV = { x: 775, w: 180 };

// Vent and abort tap the tank, and stand off it to either side: vent up and
// towards the nose, abort down and towards the tail. Where they dump is not drawn.
const VENT_TAP_X = 526;
const VENT_X = 625;
const ABORT_TAP_X = 334;
const ABORT_X = 235;

// The ground row: three alike groups of two valves teeing into one reading. The
// QDs are a circuit of their own, on no fill line, so they stand to the left;
// each fill valve is straight below the tank it feeds, its purge beside it.
const QD_N2_X = 85;
const QD_N2O_X = 245;
const QD_X = 165;
const N2O_X = 430;
const N2O_PURGE_X = 590;
const N2_X = 840;
const N2_PURGE_X = 1000;
// P1 N2's leader: from the sensor, round N2 Fill's left, to its reading.
const LEADER_X = 748;
const LEADER = `M${N2_X - 6} ${P1_Y} H${LEADER_X} V432 H${N2_X - 48}`;

type PipeId =
  | 'vent'
  | 'main'
  | 'abort'
  | 'pressurizing'
  | 'n2oFill'
  | 'n2oLine'
  | 'n2oPurge'
  | 'n2Fill'
  | 'n2Line'
  | 'n2Purge'
  | 'qdN2'
  | 'qdN2o'
  | 'qdLine';

const PIPES: Record<PipeId, string> = {
  vent: `M${VENT_TAP_X} ${AXIS - BODY} V34 H${VENT_X - SMALL_W / 2}`,
  main: `M${CHAMBER.x + CHAMBER.w} ${AXIS} H${TANK.x}`,
  abort: `M${ABORT_TAP_X} ${AXIS + BODY} V${ROW_1} H${ABORT_X + SMALL_W / 2}`,
  pressurizing: `M${TANK.x + TANK.w} ${AXIS} H${COPV.x}`,
  n2oFill: `M${N2O_X} ${AXIS + BODY} V${ROW_2 - VALVE_H / 2}`,
  n2oLine: `M${N2O_X} ${ROW_2 + VALVE_H / 2} V${SUPPLY_Y}`,
  n2oPurge: `M${N2O_PURGE_X} ${ROW_2 - VALVE_H / 2} V${TEE_Y} H${N2O_X}`,
  n2Fill: `M${N2_X} ${AXIS + BODY} V${ROW_2 - VALVE_H / 2}`,
  // To the bottle: a stub, so the reading below is not read as the bottle's.
  n2Line: `M${N2_X} ${ROW_2 + VALVE_H / 2} V${BOTTLE_Y}`,
  n2Purge: `M${N2_PURGE_X} ${ROW_2 - VALVE_H / 2} V${TEE_Y} H${N2_X}`,
  qdN2: `M${QD_N2_X} ${ROW_2 + VALVE_H / 2} V${BUS_Y} H${QD_X}`,
  qdN2o: `M${QD_N2O_X} ${ROW_2 + VALVE_H / 2} V${BUS_Y} H${QD_X}`,
  qdLine: `M${QD_X} ${BUS_Y} V${SUPPLY_Y}`,
};

// The lines drawn against the way their gas runs: all but vent and abort, which
// are drawn from the tank outwards. Fills run up to the rocket, the main and the
// pressurizing line towards the tail, a purge out of its line, and the QD
// circuit from its supply to the connectors.
const AGAINST = new Set<PipeId>([
  'main',
  'pressurizing',
  'n2oFill',
  'n2oLine',
  'n2oPurge',
  'n2Fill',
  'n2Line',
  'n2Purge',
  'qdN2',
  'qdN2o',
  'qdLine',
]);

/** Things on the drawing other than pipes and valves. */
type Part =
  | 'chamber'
  | 'mainLine'
  | 'tank'
  | 'temps'
  | 'copv'
  | 'regulator'
  | 'n2oSupply'
  | 'n2Line'
  | 'qdSupply';

type Section = {
  pipes: PipeId[];
  /** Past a valve that closes the section off, drawn plain to say where it goes. */
  context?: PipeId[];
  valves: ValveID[];
  parts: Part[];
  /** What the drawing crops to, in its own units: x, y, width, height. */
  box: [number, number, number, number];
  vessel?: 'tank' | 'copv';
};

/**
 * What each hydraulic-test section is, on the drawing. A test shows its section
 * alone: the lines it holds, the valves that close it off and its reading, and
 * the view crops to them. The rest of the station is not drawn.
 */
const SECTIONS: Record<string, Section> = {
  // P1 N2, between N2 Fill and the rocket's check valve, its purge teed in.
  n2Line: {
    pipes: ['n2Fill', 'n2Purge'],
    context: ['n2Line'],
    valves: [V.N2Fill, V.N2Purge],
    parts: ['n2Line'],
    box: [700, 90, 390, 420],
  },
  // P2 N2O, on the bottle's side of N2O Fill.
  n2oLine: {
    pipes: ['n2oLine'],
    valves: [V.N2OFill],
    parts: ['n2oSupply'],
    box: [280, 270, 300, 255],
  },
  copv: {
    pipes: ['n2Fill', 'pressurizing'],
    valves: [V.N2Fill, V.Pressurizing],
    parts: ['copv', 'regulator'],
    box: [545, 60, 420, 300],
    vessel: 'copv',
  },
  // The regulator outlet: COPV, regulator and the line up to Pressurizing.
  regOut: {
    pipes: ['pressurizing'],
    valves: [V.Pressurizing],
    parts: ['copv', 'regulator'],
    box: [545, 60, 420, 120],
  },
  tank: {
    pipes: ['vent', 'main', 'abort', 'n2oFill', 'pressurizing'],
    valves: [V.Pressurizing, V.Vent, V.Abort, V.Main, V.N2OFill],
    parts: ['tank', 'temps'],
    // Headroom above Vent: the manual-control toggle sits top right.
    box: [150, -50, 595, 405],
    vessel: 'tank',
  },
  qd: {
    pipes: ['qdN2', 'qdN2o', 'qdLine'],
    valves: [V.N2QuickDc, V.N2OQuickDc],
    parts: ['qdSupply'],
    box: [0, 280, 330, 220],
  },
};

const WHOLE: Section['box'] = [0, 0, 1100, 530];
// A small section is padded out to this much of the drawing, so its type does
// not blow up to several times the size of the rest of the console's.
const MIN_W = 640;
const MIN_H = 300;

/** The box grown about its centre to the minimum, and to the whole's shape. */
function framed([x, y, w, h]: Section['box']): Section['box'] {
  const aspect = WHOLE[2] / WHOLE[3];
  let fw = Math.max(w, MIN_W);
  let fh = Math.max(h, MIN_H);
  if (fw / fh < aspect) fw = fh * aspect;
  else fh = fw / aspect;
  return [x + w / 2 - fw / 2, y + h / 2 - fh / 2, fw, fh];
}

const fmt = (v: number | null | undefined, digits = 1) =>
  v === null || v === undefined ? '—' : v.toFixed(digits);

function looks(state: ValveState) {
  switch (state) {
    case ValveState.Opened:
      return { cls: styles.open, word: 'Open' };
    case ValveState.Closed:
      return { cls: '', word: 'Closed' };
    case ValveState.Unknown:
      return { cls: styles.unknown, word: '?' };
    default:
      return { cls: styles.moving, word: 'Moving' };
  }
}

type ValveProps = {
  id: ValveID;
  name: string;
  x: number;
  y: number;
  state: ValveState;
  live: boolean;
  section?: Section;
  /** Inside the airframe: one line this wide, to fit the body's height. */
  inlineW?: number;
};

/**
 * A valve: shape says the state as well as colour does. Solid is open, outlined
 * is closed, dashed is unknown, pulsing is moving, and the word is always there.
 * Click sends the opposite of what is shown, right-click hands it back to Auto.
 */
function Valve({ id, name, x, y, state, live, section, inlineW }: ValveProps) {
  const inline = inlineW !== undefined;
  const recorded = useSource() === 'replay';
  const active = live && !recorded;
  const { cls, word } = looks(state);
  const isOpen = state === ValveState.Opened || state === ValveState.Opening;
  const on = section?.valves.includes(id);
  const w = inlineW ?? VALVE_W;
  const h = inline ? INLINE_H : VALVE_H;
  if (section && !on) return null;

  const toggle = () => commands.setValve(id, !isOpen);
  const auto = (e: MouseEvent) => {
    e.preventDefault();
    if (active) commands.release(id);
  };

  return (
    // biome-ignore lint/a11y/useSemanticElements: an SVG group cannot be a <button>
    <g
      className={`${styles.valve} ${cls} ${active ? styles.live : ''} ${on ? styles.on : ''}`}
      transform={`translate(${x - w / 2} ${y - h / 2})`}
      role="button"
      tabIndex={active ? 0 : -1}
      aria-label={`${name}, ${ValveStateNames[state]}`}
      aria-disabled={!active}
      data-tour={`valve-${id}`}
      onClick={active ? toggle : undefined}
      onKeyDown={(e) => {
        if (active && (e.key === 'Enter' || e.key === ' ')) {
          e.preventDefault();
          toggle();
        }
      }}
      onContextMenu={auto}
    >
      <title>{`${name}: ${ValveStateNames[state]}${active ? '. Click to toggle, right-click for Auto.' : ''}`}</title>
      <rect
        className={styles.valveBox}
        width={w}
        height={h}
        rx={inline ? 8 : 12}
      />
      <rect
        className={styles.valveGloss}
        x="2"
        y="2"
        width={w - 4}
        height={h / 2 - 2}
        rx={inline ? 6 : 10}
      />
      {inline ? (
        <text x={w / 2} y="24" textAnchor="middle">
          <tspan className={styles.valveNameInline}>{name}</tspan>
          <tspan className={styles.valveWord} dx="6">
            {word}
          </tspan>
        </text>
      ) : (
        <>
          <text
            className={styles.valveName}
            x={w / 2}
            y="25"
            textAnchor="middle"
          >
            {name}
          </text>
          <text
            className={styles.valveWord}
            x={w / 2}
            y="46"
            textAnchor="middle"
          >
            {word}
          </text>
        </>
      )}
    </g>
  );
}

/** A vessel's name and reading, set like an inline valve's name and state. */
function Label({
  x,
  y = AXIS + 6,
  name,
  value,
}: {
  x: number;
  y?: number;
  name: string;
  value: string;
}) {
  return (
    <text x={x} y={y} textAnchor="middle">
      <tspan className={styles.valveNameInline}>{name}</tspan>
      <tspan className={styles.reading} dx="6">
        {value}
      </tspan>
    </text>
  );
}

function Supply({
  x,
  name,
  value,
  extra,
}: {
  x: number;
  name: string;
  value?: string;
  extra?: string;
}) {
  return (
    <>
      <text className={styles.textSoft} x={x} y="438" textAnchor="middle">
        {name}
      </text>
      {value !== undefined && (
        <text x={x} y="484" textAnchor="middle">
          <tspan className={styles.supplyValue}>{value}</tspan>
          <tspan className={styles.supplyUnit} dx="8">
            bar
          </tspan>
        </text>
      )}
      {extra && (
        <text className={styles.textSoft} x={x} y="512" textAnchor="middle">
          {extra}
        </text>
      )}
    </>
  );
}

type Props = {
  /** Whether the valves take clicks. */
  live: boolean;
  /** A hydraulic-test section: the drawing crops to it and shows nothing else. */
  section?: string;
  /** The vessel the operator's current step is about: drawn strongest. */
  focus?: 'tank' | 'copv';
};

export default function StationDiagram({ live, section, focus }: Props) {
  const t = useTelemetry((x) => x.status);
  const picked = section ? SECTIONS[section] : undefined;

  const isOpen = (s: ValveState) =>
    s === ValveState.Opened || s === ValveState.Opening;

  // A line is lit when gas can be moving through it, or it is the section's.
  const lit: Partial<Record<PipeId, boolean>> = {
    vent: isOpen(t.hydraUf.ventValve),
    main: isOpen(t.hydraLf.mainValve),
    abort: isOpen(t.hydraLf.abortValve),
    pressurizing: isOpen(t.hydraUf.pressurizingValve),
    n2oFill: isOpen(t.hydraFs.n2o.fillValve),
    n2oLine: isOpen(t.hydraFs.n2o.fillValve),
    n2oPurge: isOpen(t.hydraFs.n2o.purgeValve),
    n2Fill: isOpen(t.hydraFs.n2.fillValve),
    n2Line: isOpen(t.hydraFs.n2.fillValve),
    n2Purge: isOpen(t.hydraFs.n2.purgeValve),
    qdN2: isOpen(t.hydraFs.quickDc.n2Valve),
    qdN2o: isOpen(t.hydraFs.quickDc.n2oValve),
  };

  const temps = [
    t.hydraUf.probeThermo1,
    t.hydraUf.probeThermo2,
    t.hydraUf.probeThermo3,
    t.hydraLf.probeThermo1,
    t.hydraLf.probeThermo2,
  ];

  const v = { live, section: picked };
  const strong = picked?.vessel ?? focus;
  const shows = (part: Part) => !picked || picked.parts.includes(part);
  const box = picked ? framed(picked.box) : WHOLE;

  return (
    <svg
      className={styles.diagram}
      // Never under its own size, so the type never goes under 16 px: a small
      // window scrolls rather than shrinks it.
      style={{ minWidth: box[2], minHeight: box[3] }}
      viewBox={box.join(' ')}
      preserveAspectRatio="xMidYMid meet"
      role="img"
      aria-label="Rocket and filling station"
    >
      <path className={styles.rocket} d={ROCKET_OUTLINE} />

      {(Object.keys(PIPES) as PipeId[])
        .filter(
          (id) =>
            !picked || picked.pipes.includes(id) || picked.context?.includes(id)
        )
        .map((id) => {
          const on = lit[id] || picked?.pipes.includes(id);
          return (
            <g key={id}>
              <path
                d={PIPES[id]}
                className={`${styles.pipe} ${on ? styles.pipeLit : ''}`}
              />
              {/* Only behind an open valve: dashes running the way the gas can. */}
              {lit[id] && (
                <path
                  d={PIPES[id]}
                  className={`${styles.flow} ${AGAINST.has(id) ? styles.flowBack : ''}`}
                />
              )}
            </g>
          );
        })}
      {shows('regulator') && (
        <rect
          className={styles.node}
          x={REGULATOR_X - 8}
          y={AXIS - 8}
          width="16"
          height="16"
          transform={`rotate(45 ${REGULATOR_X} ${AXIS})`}
        />
      )}

      {shows('chamber') && (
        <>
          <rect
            className={styles.vessel}
            x={CHAMBER.x}
            y={AXIS - 16}
            width={CHAMBER.w}
            height="32"
          />
          <Label
            x={CHAMBER.x + CHAMBER.w / 2}
            name="Chamber"
            value={`${fmt(t.hydraLf.chamberPressure)} bar`}
          />
        </>
      )}

      {shows('mainLine') && (
        <>
          <path
            className={styles.leader}
            d={`M${MAIN_TAP_X} ${AXIS - 6} V${MAIN_READ_Y + 8}`}
          />
          <circle className={styles.sensor} cx={MAIN_TAP_X} cy={AXIS} r="6" />
          <Label
            x={MAIN_TAP_X}
            y={MAIN_READ_Y}
            name="Main"
            value={`${fmt(t.hydraLf.mainPressure)} bar · ${fmt(t.hydraLf.mainTemperature, 0)} °C`}
          />
        </>
      )}

      {shows('tank') && (
        <>
          <rect
            className={`${styles.vessel} ${strong === 'tank' ? styles.vesselOn : ''}`}
            x={TANK.x}
            y={AXIS - BODY}
            width={TANK.w}
            height={BODY * 2}
          />
          <Label
            x={TANK.x + TANK.w / 2}
            name="N2O tank"
            value={`${fmt(t.hydraLf.tankBottomPressure)} bar`}
          />
        </>
      )}
      {shows('temps') && (
        <>
          {/* Right-aligned to stay clear of the vent, however wide the numbers get. */}
          <text x={VENT_TAP_X - 12} y={AXIS - BODY - 10} textAnchor="end">
            {/* The five probes, top to bottom, without their names (Alex, 2026-11-07). */}
            {temps.map((v, i) => (
              <tspan key={`v${i + 1}`} className={styles.temp} dx={i ? 10 : 0}>
                {fmt(v, 0)}
              </tspan>
            ))}
            <tspan className={styles.tempSoft} dx="4">
              °C
            </tspan>
          </text>
        </>
      )}

      {shows('copv') && (
        <>
          <rect
            className={`${styles.vessel} ${strong === 'copv' ? styles.vesselOn : ''}`}
            x={COPV.x}
            y={AXIS - 17}
            width={COPV.w}
            height="34"
            rx="15"
          />

          <Label
            x={COPV.x + COPV.w / 2}
            name="N2 tank"
            value={`${fmt(t.hydraUf.copvPressure)} bar`}
          />
        </>
      )}
      {shows('regulator') && (
        <Label
          x={REGULATOR_X}
          y={AXIS - BODY - 10}
          name="Regulator"
          value={`${fmt(t.hydraUf.regOutPressure)} bar`}
        />
      )}

      <Valve
        id={V.Vent}
        name="Vent"
        x={VENT_X}
        y={34}
        inlineW={SMALL_W}
        state={t.hydraUf.ventValve}
        {...v}
      />
      <Valve
        id={V.Main}
        name="Main"
        x={MAIN_X}
        y={AXIS}
        inlineW={MAIN_W}
        state={t.hydraLf.mainValve}
        {...v}
      />
      <Valve
        id={V.Abort}
        name="Abort"
        x={ABORT_X}
        y={ROW_1}
        inlineW={SMALL_W}
        state={t.hydraLf.abortValve}
        {...v}
      />
      <Valve
        id={V.Pressurizing}
        name="Pressurizing"
        x={PRESSURIZING_X}
        y={AXIS}
        inlineW={PRESSURIZING_W}
        state={t.hydraUf.pressurizingValve}
        {...v}
      />
      <Valve
        id={V.N2OPurge}
        name="N2O Purge"
        x={N2O_PURGE_X}
        y={ROW_2}
        state={t.hydraFs.n2o.purgeValve}
        {...v}
      />
      <Valve
        id={V.N2OFill}
        name="N2O Fill"
        x={N2O_X}
        y={ROW_2}
        state={t.hydraFs.n2o.fillValve}
        {...v}
      />
      <Valve
        id={V.N2Purge}
        name="N2 Purge"
        x={N2_PURGE_X}
        y={ROW_2}
        state={t.hydraFs.n2.purgeValve}
        {...v}
      />
      <Valve
        id={V.N2Fill}
        name="N2 Fill"
        x={N2_X}
        y={ROW_2}
        state={t.hydraFs.n2.fillValve}
        {...v}
      />
      <Valve
        id={V.N2QuickDc}
        name="N2 QD"
        x={QD_N2_X}
        y={ROW_2}
        state={t.hydraFs.quickDc.n2Valve}
        {...v}
      />
      <Valve
        id={V.N2OQuickDc}
        name="N2O QD"
        x={QD_N2O_X}
        y={ROW_2}
        state={t.hydraFs.quickDc.n2oValve}
        {...v}
      />

      {shows('n2oSupply') && (
        <Supply
          x={N2O_X}
          name="N2O supply"
          value={fmt(t.hydraFs.n2o.pressure)}
          // No lift age is on the wire: a gone board reads exactly 0, and an
          // HX711 with a bottle on it never does.
          extra={[
            `${fmt(t.hydraFs.n2o.temperature, 0)} °C`,
            ...(t.liftFs.n2oLoadcell
              ? [`${fmt(t.liftFs.n2oLoadcell)} kg`]
              : []),
          ].join(' · ')}
        />
      )}
      {shows('n2Line') && (
        <>
          {/* P1 N2 is after N2 Fill, before the purge's tee: its dot is there, and
          a leader takes it to the reading below (Alex, 2026-11-07). */}
          <path className={styles.leader} d={LEADER} />
          <circle className={styles.sensor} cx={N2_X} cy={P1_Y} r="6" />
          <text className={styles.textSoft} x={N2_X + 12} y={BOTTLE_Y + 5}>
            N2 bottle
          </text>
          <Supply x={N2_X} name="N2 line" value={fmt(t.hydraFs.n2.pressure)} />
        </>
      )}
      {shows('qdSupply') && (
        <Supply
          x={QD_X}
          name="QD circuit"
          value={fmt(t.hydraFs.quickDc.pressure)}
        />
      )}
    </svg>
  );
}
