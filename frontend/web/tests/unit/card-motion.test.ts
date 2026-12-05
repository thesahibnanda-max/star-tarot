import { describe, expect, it } from "vitest";
import {
  cardAspect,
  chosenPose,
  departedPose,
  fanPose,
  fanStep,
  pilePose,
  poseTransform,
  pullCardCount,
  restingScale,
  riffledPose,
} from "../../src/scripts/card-motion";

describe("poseTransform", () => {
  it("always lists the same functions so browsers interpolate cleanly", () => {
    const shape = /^translate\(-?[\d.]+px, -?[\d.]+px\) rotate\(-?[\d.]+deg\) scale\([\d.]+\)$/;
    for (let index = 0; index < pullCardCount; index++) {
      expect(poseTransform(pilePose(index))).toMatch(shape);
      expect(poseTransform(riffledPose(index))).toMatch(shape);
      expect(poseTransform(fanPose(index, 50))).toMatch(shape);
      expect(poseTransform(departedPose(index, 50))).toMatch(shape);
    }
    expect(poseTransform(chosenPose)).toBe("translate(0px, 0px) rotate(0deg) scale(1)");
    expect(poseTransform({ x: 1 / 3, y: 0, rotate: 0, scale: 1 })).toBe("translate(0.33px, 0px) rotate(0deg) scale(1)");
  });
});

describe("fan", () => {
  it("is symmetric around the middle card", () => {
    const step = 50;
    for (let index = 0; index < pullCardCount; index++) {
      const mirror = fanPose(pullCardCount - 1 - index, step);
      const pose = fanPose(index, step);
      expect(pose.x).toBeCloseTo(-mirror.x);
      expect(pose.rotate).toBeCloseTo(-mirror.rotate);
      expect(pose.y).toBeCloseTo(mirror.y);
    }
    expect(fanPose(2, step)).toMatchObject({ x: 0, rotate: 0, scale: restingScale });
    expect(fanPose(0, step).y).toBeGreaterThan(fanPose(2, step).y);
  });

  it("keeps the outer cards, rotation included, inside the stage", () => {
    const cardWidth = 152;
    const width = cardWidth * restingScale;
    const height = width * cardAspect;
    for (const stageWidth of [320, 350, 384, 480]) {
      const step = fanStep(stageWidth, cardWidth);
      expect(step).toBeGreaterThanOrEqual(24);
      expect(step).toBeLessThanOrEqual(56);
      const outer = fanPose(pullCardCount - 1, step);
      const turn = (outer.rotate * Math.PI) / 180;
      const reach = outer.x + (width / 2) * Math.cos(turn) + height * Math.sin(turn);
      expect(reach).toBeLessThanOrEqual(stageWidth / 2);
    }
    expect(fanStep(100, 152, 1)).toBe(24);
    expect(fanStep(120, 152)).toBe(24);
  });

  it("splits the pile into two halves and sends the others down", () => {
    expect(riffledPose(0).x).toBeLessThan(0);
    expect(riffledPose(1).x).toBeGreaterThan(0);
    expect(departedPose(0, 50).y).toBeGreaterThan(fanPose(0, 50).y);
    expect(pilePose(7).rotate).toBe(pilePose(2).rotate);
  });
});
