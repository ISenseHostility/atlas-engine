import type { App } from '../app';
import { createEditing, type Editing } from './edit';
import { createMeasuring, type Measuring } from './measure';
import { createNoting, type Noting } from './notes';
import { createRegioning, type Regioning } from './region';
import { createSculpting, type Sculpting } from './sculpt';

export type Tools = Measuring & Editing & Regioning & Sculpting & Noting;

/** The tools beside the zoom buttons: measure, edit, regional zoom, sculpt and notes. One is out at a time: each puts the others away. */
export function createTools(app: App): Tools {
  return { ...createMeasuring(app), ...createEditing(app), ...createRegioning(app), ...createSculpting(app), ...createNoting(app) };
}
