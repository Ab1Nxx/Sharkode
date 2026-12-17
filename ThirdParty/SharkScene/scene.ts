import { World } from "./src/world";
import { AsciiRenderer } from "./src/renderer";

const canvas = document.querySelector("canvas")!;
const paint = new AsciiRenderer(canvas);
paint.setTheme("light");
paint.setFontFamily("Menlo, monospace");
const world = new World([
  {kind: "greathammer", size: 1.08},
  {kind: "mako", size: 0.80},
  {kind: "tiger", size: 0.73},
  {kind: "thresher", size: 0.54}
], 0, false, true);
let stableFrames = 0;
let ready = false;
let started: number | undefined;
let active = true;
let animate = true;
let handle = 0;
let last: number | undefined;
const reduced = matchMedia("(prefers-reduced-motion: reduce)");
function draw(now: number) {
  handle = 0;
  if (!innerWidth || !innerHeight) return;
  resize();
  // WebKit can reuse a timestamp around resize/resume. The banking model
  // divides its change of heading by the time step, so never step at zero.
  const elapsed = last === undefined ? 0 : Math.max(0, now - last);
  const dt = Math.min(0.08, elapsed / 1000);
  last = Math.max(last ?? now, now);
  const steps = Math.ceil(dt * 80);
  for (let i=0; i<steps; i++) world.step(dt*1.32/steps);
  paint.render(world,dt);
  const running = active && animate && !reduced.matches && !document.hidden;
  if (!ready) {
    started ??= now;
    stableFrames = elapsed > 0 && elapsed <= 36 ? stableFrames + 1 : 0;
    if (!running || stableFrames >= 3 || now - started >= 700) {
      ready = true;
      Object.assign(window, { oceanReady: true });
    }
  }
  if (running) handle=requestAnimationFrame(draw);
}
function schedule() {
  cancelAnimationFrame(handle);
  handle = 0;
  last = undefined;
  if (!document.hidden) handle = requestAnimationFrame(draw);
}
let width=0, height=0;
function resize() {
  if (!innerWidth || !innerHeight || (width===innerWidth && height===innerHeight)) return;
  width=innerWidth; height=innerHeight;
  const scale=1.65;
  paint.resize(Math.round(width*scale),Math.round(height*scale),Math.min(1.8,devicePixelRatio/scale));
  world.resize(Math.round(width*scale), Math.round(height*scale), paint.cellWidth, paint.cellHeight);
}
Object.assign(window, { oceanState(on:boolean, motion:boolean) {
  if (active === on && animate === motion) return;
  active=on; animate=motion; schedule();
}});
addEventListener("resize", () => { if (!handle) schedule() });
reduced.addEventListener("change",schedule);
document.addEventListener("visibilitychange",schedule);
schedule();
