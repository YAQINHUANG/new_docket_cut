import { describe, it, expect } from "vitest";
import { GestureMachine } from "./timelineGesture";

describe("GestureMachine", () => {
  it("single-finger horizontal move => scroll", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 1, x: 50, y: 60, t: 0 });
    m.feed({ type: "move", pointers: 1, x: 90, y: 62, t: 50 });
    expect(m.gesture).toBe("scroll");
  });
  it("hold still on clip => longpress", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 1, x: 50, y: 60, t: 0, onClip: 2 });
    // Simulate tick at 600ms (over 500ms threshold)
    m.feed({ type: "tick", t: 600, pointers: 1, x: 50, y: 60 });
    expect(m.gesture).toBe("longpress");
  });
  it("two pointers => pinch", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 2, x: 50, y: 60, t: 0 });
    expect(m.gesture).toBe("pinch");
  });
  it("trim handle move => trim", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 1, x: 0, y: 60, t: 0, onHandle: true });
    m.feed({ type: "move", pointers: 1, x: 10, y: 62, t: 50 });
    expect(m.gesture).toBe("trim");
  });
  it("short tap does not trigger longpress", () => {
    const m = new GestureMachine();
    m.feed({ type: "down", pointers: 1, x: 50, y: 60, t: 0, onClip: 2 });
    m.feed({ type: "up", pointers: 0, x: 50, y: 60, t: 100 });
    expect(m.gesture).toBe("idle");
  });
});
