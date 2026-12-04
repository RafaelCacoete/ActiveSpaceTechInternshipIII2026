import {
  Bounds,
  Center,
  OrbitControls,
  useBounds,
  useGLTF,
} from '@react-three/drei';
import { Canvas, useFrame, useThree } from '@react-three/fiber';
import { useEffect, useRef } from 'react';
import { type Group, Quaternion } from 'three';

import { toThreeQuaternion } from '@/utils/attitude';
import type { Quaternion as NavQuaternion } from '@/utils/models/telemetry';
import { useTelemetry, viewOf } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import styles from './Rocket3DPanel.module.scss';

const UPRIGHT = new Quaternion();

/** Below this (radians, ~0.006°) the model has arrived and stops drawing. */
const SETTLED = 1e-4;

const sameAttitude = (a: NavQuaternion | null, b: NavQuaternion | null) =>
  a === b ||
  (a !== null &&
    b !== null &&
    a.w === b.w &&
    a.x === b.x &&
    a.y === b.y &&
    a.z === b.z);

/**
 * Turns towards the navigator's latest attitude. Telemetry comes at 10 Hz and
 * the screen draws at 60, so easing towards the sample -- rather than jumping
 * to it -- is what keeps a roll from stuttering. Read through getState so a
 * new sample does not re-render the scene.
 *
 * The canvas draws on demand: a new attitude asks for a frame, and the frames
 * keep coming only while the model is still turning towards it. A rocket
 * standing on the pad costs nothing; drawing it at 60 Hz regardless kept the
 * laptop's GPU awake for as long as /launch was open.
 */
function Attitude({ children }: { children: React.ReactNode }) {
  const group = useRef<Group>(null);
  const invalidate = useThree((s) => s.invalidate);

  useEffect(() => {
    let last = viewOf().telemetry.status.navigator.orientation;
    return useMissionControl.subscribe(() => {
      const q = viewOf().telemetry.status.navigator.orientation;
      if (sameAttitude(q, last)) return;
      last = q;
      invalidate();
    });
  }, [invalidate]);

  useFrame((_, delta) => {
    const g = group.current;
    if (!g) return;

    const q = viewOf().telemetry.status.navigator.orientation;
    const target = q ? toThreeQuaternion(q) : UPRIGHT;
    // ~90 % of the way in 0.15 s, frame-rate independent.
    g.quaternion.slerp(target, 1 - Math.exp(-15 * delta));
    if (g.quaternion.angleTo(target) > SETTLED) invalidate();
  });

  return <group ref={group}>{children}</group>;
}

function RocketModel() {
  const { scene } = useGLTF('/models/rocket.glb');
  const bounds = useBounds();

  useEffect(() => {
    // biome-ignore lint/suspicious/noFocusedTests: Drei Bounds API, not a focused test
    bounds.refresh(scene).fit().clip();
  }, [bounds, scene]);

  return (
    <Center>
      <primitive object={scene} />
    </Center>
  );
}

/**
 * The rocket, turned by the navigator's attitude (a Madgwick filter on its
 * IMU, rocket frame -> earth). Upright means what it was at the last tare.
 * Yaw has no magnetometer behind it and drifts, so the heading is relative,
 * not a compass one.
 */
export default function Rocket3DPanel({
  transparent = false,
}: {
  /** Show the page behind it: the new console's themes. */
  transparent?: boolean;
}) {
  const hasAttitude = useTelemetry(
    (t) => t.status.navigator.orientation !== null
  );
  const tared = useTelemetry((t) => t.status.navigator.tared);

  return (
    <div className={styles.rocket3DPanel}>
      <Canvas frameloop="demand" camera={{ position: [0, 0, 8], fov: 45 }}>
        {!transparent && <color attach="background" args={['#111111']} />}

        <ambientLight intensity={2} />
        <directionalLight position={[3, 5, 3]} intensity={5} />

        <Bounds margin={0.9}>
          <Attitude>
            <RocketModel />
          </Attitude>
        </Bounds>
        <OrbitControls makeDefault target={[0, 0, 0]} />
      </Canvas>

      <span className={styles.caption}>
        {!hasAttitude
          ? 'no attitude from the navigator'
          : tared
            ? 'attitude · yaw drifts, no magnetometer'
            : 'attitude · not tared'}
      </span>
    </div>
  );
}
