import { Quaternion, Vector3 } from 'three';
import { describe, expect, it } from 'vitest';

import { toThreeQuaternion } from '@/utils/attitude';

// The navigator's attitude is rocket frame -> earth frame with z up; three.js
// is y up, and the model's long axis is its +y. The conversion is where a
// wrong axis would lay the rocket on its side or tip it the wrong way.
const tipped = (q: { w: number; x: number; y: number; z: number }) =>
  new Vector3(0, 1, 0).applyQuaternion(toThreeQuaternion(q));

describe('toThreeQuaternion', () => {
  it('stands an upright rocket up', () => {
    const v = tipped({ w: 1, x: 0, y: 0, z: 0 });
    expect(v.x).toBeCloseTo(0);
    expect(v.y).toBeCloseTo(1);
    expect(v.z).toBeCloseTo(0);
  });

  // 30 deg about earth -x tips the rocket's nose towards earth +y (north).
  // Earth +y is three's -z.
  it('tips the nose north as three -z', () => {
    const h = (-30 * Math.PI) / 180 / 2;
    const v = tipped({ w: Math.cos(h), x: Math.sin(h), y: 0, z: 0 });
    expect(v.x).toBeCloseTo(0);
    expect(v.y).toBeCloseTo(Math.cos(Math.PI / 6));
    expect(v.z).toBeCloseTo(-Math.sin(Math.PI / 6));
  });

  // 30 deg about earth +y tips the nose towards earth +x, which three keeps.
  it('tips the nose east as three +x', () => {
    const h = (30 * Math.PI) / 180 / 2;
    const v = tipped({ w: Math.cos(h), x: 0, y: Math.sin(h), z: 0 });
    expect(v.x).toBeCloseTo(Math.sin(Math.PI / 6));
    expect(v.y).toBeCloseTo(Math.cos(Math.PI / 6));
  });

  // A roll about the rocket's own axis leaves the axis where it is.
  it('keeps the axis still through a roll', () => {
    const h = (90 * Math.PI) / 180 / 2;
    const q = toThreeQuaternion({ w: Math.cos(h), x: 0, y: 0, z: Math.sin(h) });
    const v = new Vector3(0, 1, 0).applyQuaternion(q);
    expect(v.y).toBeCloseTo(1);
    // ...while a point on the skin goes round it.
    const skin = new Vector3(1, 0, 0).applyQuaternion(q);
    expect(skin.y).toBeCloseTo(0);
    expect(Math.hypot(skin.x, skin.z)).toBeCloseTo(1);
    expect(q).toBeInstanceOf(Quaternion);
  });
});
