import { Quaternion, Vector3 } from 'three';

import type { Quaternion as NavQuaternion } from './models/telemetry';

// Earth frame (x east, y north, z up) to three.js (y up): a quarter turn
// about x takes earth +z to three +y and earth +y to three -z. The model is
// drawn with its long axis on +y, which is the rocket frame's +z through the
// same turn, so one change of basis serves both sides.
const EARTH_TO_THREE = new Quaternion().setFromAxisAngle(
  new Vector3(1, 0, 0),
  -Math.PI / 2
);
const THREE_TO_EARTH = EARTH_TO_THREE.clone().invert();

/**
 * The navigator's attitude (rocket frame -> earth frame, z up) as the
 * rotation to put on the model in the three.js scene.
 */
export function toThreeQuaternion(q: NavQuaternion): Quaternion {
  const earth = new Quaternion(q.x, q.y, q.z, q.w).normalize();
  return EARTH_TO_THREE.clone().multiply(earth).multiply(THREE_TO_EARTH);
}
