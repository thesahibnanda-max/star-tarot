export type Pose = { x: number; y: number; rotate: number; scale: number };

export const pullCardCount = 5;
export const restingScale = 0.66;
export const cardAspect = 1104 / 640;

const pileTilt = [-2.2, 1.6, -0.8, 2.4, 0];

export function poseTransform(pose: Pose): string {
  return `translate(${round(pose.x)}px, ${round(pose.y)}px) rotate(${round(pose.rotate)}deg) scale(${round(pose.scale)})`;
}

const lift = -44;
const tiltPerCard = 6;

export function pilePose(index: number): Pose {
  return { x: 0, y: lift - index * 1.5, rotate: pileTilt[index % pileTilt.length] ?? 0, scale: restingScale };
}

export function riffledPose(index: number): Pose {
  const side = index % 2 === 0 ? -1 : 1;
  return { x: side * 52, y: lift - 8 - index * 1.5, rotate: side * 7, scale: restingScale };
}

export function fanStep(stageWidth: number, cardWidth: number, count = pullCardCount): number {
  const half = (count - 1) / 2;
  if (half <= 0) return 24;
  const width = cardWidth * restingScale;
  const height = width * cardAspect;
  const turn = (half * tiltPerCard * Math.PI) / 180;
  const reach = (width / 2) * Math.cos(turn) + height * Math.sin(turn);
  const room = stageWidth / 2 - reach - 4;
  return Math.max(24, Math.min(56, room / half));
}

export function fanPose(index: number, step: number, count = pullCardCount): Pose {
  const offset = index - (count - 1) / 2;
  return { x: offset * step, y: lift + 6 + offset * offset * 4, rotate: offset * tiltPerCard, scale: restingScale };
}

export function departedPose(index: number, step: number, count = pullCardCount): Pose {
  const pose = fanPose(index, step, count);
  return { ...pose, y: pose.y + 36, scale: restingScale * 0.92 };
}

export const chosenPose: Pose = { x: 0, y: 0, rotate: 0, scale: 1 };

function round(value: number): number {
  return Math.round(value * 100) / 100;
}
