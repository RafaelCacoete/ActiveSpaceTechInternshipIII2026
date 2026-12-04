import { ValveID } from '@/utils/models/valve';

import {
  copv,
  happened,
  inState,
  isClosed,
  isOpen,
  MissionState,
  sent,
  state,
  substate,
  tank,
} from './ctx';
import type { Lesson } from './types';

// SUB_IDLE, SUB_VENT, SUB_FILL_OX... (comms.h substate_t)
const SUB_IDLE = 1;
const SUB_VENT_FILL_OX = 6;

/**
 * The curriculum: a game's tutorial, from finding your way around to a full
 * launch. Each lesson is a simulator scenario and a list of steps; a step is
 * done when the pad says so, not when the trainee clicks. The procedures are
 * the firmware's (state_machine.cpp next_substate); the bands are the INVICTUS
 * II pad checklist's (pre 7/5 bar, N2O 38/35 bar with 2/7 C, post 52/50 bar,
 * the checklist's 55 lowered to ox safety's 52;
 * PST_Vault "INVICTUS II launch checklists"). The N2 tank is filled to 150 bar
 * rather than the checklist's 200, which a 200 bar supply bottle cannot quite
 * reach. The lessons purge both lines before the quick connectors let go
 * (Alex, 2026-10-14), with the fills closed and the purges open (2026-11-07). They are not an approved procedure: see ARX/Unknowns.md.
 */
export const LESSONS: Lesson[] = [
  {
    id: 'getting-around',
    chapter: 1,
    title: 'Getting around',
    summary:
      'The stages, the station, and how to tell a simulator from the pad.',
    scenario: 'test',
    preset: 'empty',
    minutes: 3,
    steps: [
      {
        id: 'sim-bar',
        title: 'This is a simulator',
        do: 'The strip under the header says Simulation. Everything in this tab commands a simulated pad running the real flight firmware; the live link is untouched. A live tab has no strip, and a replay has an amber one.',
        why: 'The most dangerous mistake in mission control is not knowing which world a window is in.',
        manual: true,
      },
      {
        id: 'state',
        title: 'Cortex state',
        do: 'Top right, beside Abort, is cortex telling you what it is doing: Idle now. Every procedure is a walk through these states, and every command you send is judged against the one it is in.',
        target: 'cortex-state',
        page: '/fill',
        manual: true,
      },
      {
        id: 'diagram',
        title: 'The station',
        do: 'The rocket runs across the top, nose to the right, with Main and Pressurizing inside it and Vent and Abort leaving it. Below are the quick disconnects, then the N2O and N2 lines, each fill valve under its tank. A solid valve is open, an outlined one closed, a pulsing one moving, a dashed one unknown.',
        target: 'diagram',
        page: '/fill',
        manual: true,
      },
      {
        id: 'arm-page',
        title: 'Arm & Fire',
        do: 'Open Arm & Fire from the header.',
        why: 'Arming and firing live on a page of their own, away from the valves.',
        done: (c) => c.path === '/arm',
      },
      {
        id: 'back',
        title: 'Back to Fill',
        do: 'Go back to Fill. That is where most of a test is run from.',
        done: (c) => c.path === '/fill',
      },
    ],
  },
  {
    id: 'valves',
    chapter: 2,
    title: 'Valves by hand',
    summary:
      'Unlock the diagram, open and close a valve, hand it back to the program.',
    scenario: 'test',
    preset: 'empty',
    minutes: 4,
    steps: [
      {
        id: 'unlock',
        title: 'Unlock the diagram',
        do: 'On the pad the diagram starts locked, so a stray click moves nothing. Click Manual control locked, top right of the diagram, to unlock it.',
        target: 'diagram-lock',
        page: '/fill',
        done: (c) => c.diagramOpen,
      },
      {
        id: 'open-vent',
        title: 'Open the vent',
        do: 'Click Vent. It pulses while cortex moves it and turns solid once the hydra reports it open.',
        why: "What you see is the hydra's feedback, not your click: a valve is open when the board says so.",
        target: `valve-${ValveID.Vent}`,
        page: '/fill',
        done: (c) => isOpen(c, ValveID.Vent),
      },
      {
        id: 'close-vent',
        title: 'Close it again',
        do: 'Click Vent again to close it.',
        target: `valve-${ValveID.Vent}`,
        page: '/fill',
        done: (c) => isClosed(c, ValveID.Vent),
      },
      {
        id: 'n2-by-hand',
        title: 'Some N2 by hand',
        do: 'Open N2 Fill and watch the N2 tank, at the right end of the rocket, climb. Close it again once it passes 20 bar.',
        why: 'Every fill program does exactly this with the same valves; a program just knows when to stop.',
        target: `valve-${ValveID.N2Fill}`,
        page: '/fill',
        hint: 'N2 Fill is straight below the N2 tank.',
        done: (c) => copv(c) > 20 && isClosed(c, ValveID.N2Fill),
        warn: (c) => (copv(c) > 60 ? 'Plenty: close N2 Fill.' : null),
      },
      {
        id: 'auto',
        title: 'Hand a valve back',
        do: 'Right-click Vent. That sends Auto: you stop holding the valve and the fill program (or ox safety) drives it again. All to Auto does it for every valve.',
        why: 'A valve held by hand stays where you put it whatever the program wants, until you let go. Valves by hand only work while cortex is idle or filling; arming clears them all.',
        target: `valve-${ValveID.Vent}`,
        page: '/fill',
        done: (c) => sent(c, 'Vent valve -> Auto'),
      },
    ],
  },
  {
    id: 'fill-n2',
    chapter: 3,
    title: 'Filling the N2 tank',
    summary: 'Run Fill N2 to a target and let cortex stop it.',
    scenario: 'test',
    preset: 'empty',
    minutes: 4,
    speed: 5,
    steps: [
      {
        id: 'pick',
        title: 'Fill N2 to 150 bar',
        do: 'Fill N2 is the first step on the left. Set its target to 150 bar and hold Hold to start until it runs.',
        why: 'Hold to start is deliberate: a click can be an accident, a second of holding cannot.',
        target: 'fill-program',
        page: '/fill',
        done: (c) => inState(c, MissionState.FillN2),
      },
      {
        id: 'watch',
        title: 'Watch it fill',
        do: 'Cortex opens N2 Fill and closes it when the N2 tank reaches the target. The big number on the left follows the N2 tank while Fill N2 runs, and the N2 line falls as the bottle empties into it.',
        target: 'diagram',
        page: '/fill',
        done: (c) =>
          inState(c, MissionState.FillN2) &&
          substate(c) === SUB_IDLE &&
          copv(c) >= 145,
      },
      {
        id: 'stays',
        title: 'It stays filled',
        do: 'Fill N2 has finished, ticked in the list, but cortex is still in Fill N2: a program does not move on by itself. The next one does that. Continue when you have read the N2 tank pressure.',
        manual: true,
      },
    ],
  },
  {
    id: 'pressurise',
    chapter: 4,
    title: 'Pressurise and vent',
    summary: 'The pressurisation programs, and the band they hold the tank in.',
    scenario: 'test',
    preset: 'n2_filled',
    minutes: 4,
    speed: 2,
    steps: [
      {
        id: 'pre',
        title: 'Pre-pressurise to 5 bar',
        do: 'Click Pre Pressurize in the list, set the trigger to 7 bar and the target to 5 bar, and hold Hold to start. Cortex feeds N2 from the N2 tank, through the regulator, into the N2O tank until it reaches the target.',
        why: 'The trigger is the ceiling: above it cortex vents back down to the target. The regulator is sized for the burn, so the tank shoots past 5 bar before the servo valve has closed, and cortex vents it back.',
        target: 'fill-program',
        page: '/fill',
        done: (c) =>
          inState(c, MissionState.PrePressurize) &&
          tank(c) >= 4.5 &&
          substate(c) === SUB_IDLE,
      },
      {
        id: 'vent-down',
        title: 'Vent it back down',
        do: 'Click Stop, then run Pre Pressurize again with the trigger at 3 bar and the target at 1 bar. The tank is above the trigger, so cortex opens the vent and closes it at the target.',
        target: 'fill-program',
        page: '/fill',
        hint: 'A program only takes a new band when it starts, so stop it first.',
        done: (c) =>
          tank(c) <= 1.5 &&
          sent(c, 'Pre Pressurize') &&
          substate(c) === SUB_IDLE,
      },
    ],
  },
  {
    id: 'fill-n2o',
    chapter: 5,
    title: 'Filling N2O',
    summary: 'A vent-fill: keep the tank cold enough to keep taking liquid.',
    scenario: 'test',
    preset: 'n2_filled',
    minutes: 6,
    speed: 10,
    steps: [
      {
        id: 'start',
        title: 'Start Fill N2O',
        do: 'Click Fill N2O in the list. Set the trigger to 38 bar and 2 °C, the target to 35 bar and 7 °C, and hold Hold to start. Cortex opens N2O Fill.',
        why: "The tank only takes liquid while its pressure is below the bottle's. Venting boils some N2O off and cools the rest, which keeps the tank pressure down.",
        target: 'fill-program',
        page: '/fill',
        done: (c) => inState(c, MissionState.FillN2O),
      },
      {
        id: 'chill',
        title: 'The first flash',
        do: "Watch the tank's probes, T1 at the top to T5 at the bottom, on the left: the first liquid flashes to vapour in the warm tank and chills it. The pressure climbs towards the bottle's until cortex starts venting.",
        target: 'fill-program',
        page: '/fill',
        done: (c) => substate(c) === SUB_VENT_FILL_OX,
      },
      {
        id: 'load',
        title: 'Load it until the vent blows white',
        do: "Let the fill run. The probes go cold one by one from the bottom as the liquid covers them, and the vent cycles between the target and the trigger. When the vent's plume turns from clear to white, the liquid has reached the vent's dip tube: the tank is full. On the pad you see that with your eyes; here, open Instructor on the simulation strip.",
        why: 'The white plume is liquid N2O leaving through the vent: the tank cannot take more, and anything still going in goes straight overboard.',
        hint: 'Instructor shows the truth behind the sensors: the plume, and the N2O in the tank.',
        page: '/fill',
        done: (c) => c.sim.truth.ventPlume === 'white',
      },
    ],
  },
  {
    id: 'arming',
    chapter: 6,
    title: 'Arming',
    summary: 'Top up, purge, disconnect, arm.',
    scenario: 'test',
    preset: 'n2o_filled',
    minutes: 5,
    speed: 2,
    steps: [
      {
        id: 'post',
        title: 'Post-pressurise to 50 bar',
        do: 'Click Post Pressurize, set the trigger to 52 bar and the target to 50 bar, and hold Hold to start. N2 from the N2 tank tops the ullage up, so the motor is fed at a pressure the weather does not decide.',
        target: 'fill-program',
        page: '/fill',
        done: (c) => inState(c, MissionState.PostPressurize) && tank(c) >= 49,
      },
      {
        id: 'purge',
        title: 'Purge both lines',
        do: 'Post Pressurize keeps running. Click Purge lines: close both fills, open both purges until the lines are empty, then close the purges.',
        why: 'A quick connector let go under pressure sprays liquid N2O at whoever is nearest, and with a hose under pressure the cylinders cannot pull it off at all.',
        target: 'fill-program',
        page: '/fill',
        done: (c) =>
          c.sim.truth.n2oLineBar < 2 &&
          c.sim.truth.n2LineBar < 2 &&
          isClosed(c, ValveID.N2OPurge) &&
          isClosed(c, ValveID.N2Purge),
      },
      {
        id: 'disconnect',
        title: 'Disconnect',
        do: 'Click Lines are purged, then open N2O QD and N2 QD for a second each and close them. The connectors let go.',
        target: 'fill-program',
        page: '/fill',
        hint: 'Instructor, on the simulation strip, says when the connectors are off.',
        done: (c) => !c.sim.truth.n2oConnected && !c.sim.truth.n2Connected,
      },
      {
        id: 'arm',
        title: 'Arm',
        do: 'Open Arm & Fire and hold Hold to ARM. Cortex goes to Armed and clears every valve held by hand: from here on it drives the valves alone.',
        target: 'arm-fire',
        page: '/arm',
        done: (c) => inState(c, MissionState.Armed),
      },
    ],
  },
  {
    id: 'static-fire',
    chapter: 7,
    title: 'Static fire',
    summary: 'The whole test: key, fire, burn, and make the stand safe.',
    scenario: 'test',
    preset: 'n2o_filled',
    minutes: 6,
    speed: 1,
    steps: [
      {
        id: 'post',
        title: 'Post-pressurise',
        do: 'Run Post Pressurize: trigger 52 bar, target 50 bar.',
        target: 'fill-program',
        page: '/fill',
        done: (c) => tank(c) >= 49,
      },
      {
        id: 'arm',
        title: 'Arm',
        do: 'Hold Hold to ARM on Arm & Fire.',
        target: 'arm-fire',
        page: '/arm',
        done: (c) => inState(c, MissionState.Armed),
      },
      {
        id: 'key',
        title: 'The arm key',
        do: "On the pad, the crew turns Sparky's arm key. Here it is Arm key on the simulation strip: turn it on.",
        why: "Without the key Sparky refuses FIRE, and cortex never hears it. The key is the pad crew's say in it.",
        target: 'arm-key',
        done: (c) => c.sim.sparkyKey,
      },
      {
        id: 'fire',
        title: 'Fire',
        do: 'Hold Hold to FIRE for two seconds. Sparky primes, cortex answers from Armed, the e-match lights, and once the igniter has heated the injector cortex opens the main valve.',
        target: 'arm-fire',
        page: '/arm',
        done: (c) => happened(c, 'burn'),
      },
      {
        id: 'burnout',
        title: 'The burn',
        do: 'Watch thrust and chamber pressure until burnout.',
        page: '/arm',
        done: (c) => happened(c, 'burnout'),
      },
      {
        id: 'safe',
        title: 'Make it safe',
        do: 'On Recovery, send cortex back to Idle, then open the Vent until the tank is under 2 bar.',
        why: 'Nobody walks up to a stand with a pressurised tank on it.',
        target: 'make-safe',
        page: '/recovery',
        done: (c) => inState(c, MissionState.Idle) && tank(c) < 2,
      },
    ],
  },
  {
    id: 'faults',
    chapter: 8,
    title: 'When it goes wrong',
    summary: 'A leak, and a fire that does not light: recognise them, abort.',
    scenario: 'test',
    preset: 'n2o_filled',
    minutes: 6,
    speed: 2,
    steps: [
      {
        id: 'leak',
        title: 'Something is off',
        do: 'Run Post Pressurize (trigger 52, target 50). Then watch the N2O tank with every valve closed.',
        target: 'fill-program',
        page: '/fill',
        done: (c) =>
          inState(c, MissionState.PostPressurize) &&
          c.sim.faults.TankLeakCdA > 0 &&
          c.stepS > 20,
        onEnter: [{ action: 'fault', fault: 'tank_leak', on: true }],
      },
      {
        id: 'abort-leak',
        title: 'Abort',
        do: 'The tank is losing pressure and no valve is open: a leak. Click ABORT. Cortex opens the abort valve and dumps the oxidiser overboard.',
        why: 'A leak on a fuelled rocket only gets worse. Aborting is never the wrong answer to something you cannot explain.',
        target: 'abort',
        done: (c) => inState(c, MissionState.Abort),
      },
      {
        id: 'dud-setup',
        title: 'Again, from the top',
        do: 'The pad has been reset with a fresh, filled tank. Post-pressurise, arm, turn the key and fire.',
        page: '/fill',
        onEnter: [
          { action: 'reset', scenario: 'test', preset: 'n2o_filled' },
          { action: 'fault', fault: 'ematch_dud', on: true },
        ],
        done: (c) => sent(c, 'Fire') && state(c) >= MissionState.Ignition,
      },
      {
        id: 'abort-dud',
        title: 'No ignition',
        do: 'FIRE went through, but there is no flame: the injector stays cold, and in two seconds cortex opens the main valve on its timer anyway. Cold N2O is pouring through the engine. Abort.',
        target: 'abort',
        done: (c) => inState(c, MissionState.Abort),
        warn: (c) =>
          c.stepS > 15 ? 'Every second is oxidiser on the pad. ABORT.' : null,
      },
    ],
  },
  {
    id: 'launch',
    chapter: 9,
    title: 'Launch',
    summary: 'Empty rocket to recovery, on your own.',
    scenario: 'launch',
    preset: 'empty',
    minutes: 15,
    speed: 10,
    steps: [
      {
        id: 'n2',
        title: 'N2',
        do: 'Fill the N2 tank to 150 bar.',
        page: '/fill',
        done: (c) => copv(c) >= 145,
      },
      {
        id: 'n2o',
        title: 'N2O',
        do: 'Vent-fill N2O until the vent blows white.',
        hint: 'Fill N2O: trigger 38 bar and 2 °C, target 35 bar and 7 °C.',
        page: '/fill',
        done: (c) => c.sim.truth.ventPlume === 'white',
      },
      {
        id: 'close-off',
        title: 'Close off the pad',
        do: 'Post-pressurise to 50 bar, purge both lines, disconnect both quick connectors (a connector does not let go of a hose under pressure).',
        page: '/fill',
        done: (c) =>
          tank(c) >= 49 &&
          !c.sim.truth.n2oConnected &&
          !c.sim.truth.n2Connected,
      },
      {
        id: 'fire',
        title: 'Launch',
        do: 'Arm, key, fire.',
        page: '/arm',
        done: (c) => c.sim.truth.liftedOff,
      },
      {
        id: 'recovery',
        title: 'Recovery',
        do: 'Follow it on Flight down to touchdown.',
        page: '/flight',
        done: (c) => c.sim.truth.landed,
      },
    ],
  },
];

export const lessonById = (id: string) => LESSONS.find((l) => l.id === id);
