type Gesture = "idle" | "scroll" | "pinch" | "longpress" | "trim";

export class GestureMachine {
  gesture: Gesture = "idle";
  private startX = 0;
  private startY = 0;
  private startTime = 0;
  private pointerCount = 0;
  private hadMove = false;
  private onClip = false;
  private onHandle = false;
  private setGesture(g: Gesture) { this.gesture = g; }

  feed(e: { type: "down" | "move" | "up" | "tick"; pointers: number; x: number; y: number; t: number; onClip?: number | boolean; onHandle?: boolean }) {
    if (e.type === "down") {
      this.startX = e.x;
      this.startY = e.y;
      this.startTime = e.t;
      this.pointerCount = e.pointers;
      this.hadMove = false;
      this.onClip = typeof e.onClip === "number" || e.onClip === true;
      this.onHandle = e.onHandle === true;
      this.gesture = e.pointers >= 2 ? "pinch" : "idle";
    } else if (e.type === "move") {
      const dx = Math.abs(e.x - this.startX);
      const dy = Math.abs(e.y - this.startY);
      this.hadMove = true;
      if (this.gesture === "pinch") return;
      if (this.onHandle && dx > 4) { this.setGesture("trim"); return; }
      if (dx > 8) { this.setGesture("scroll"); return; }
    } else if (e.type === "up") {
      if (this.gesture !== "idle") { /* keep gesture for consumer to read */ }
      // Reset on next interaction
      this.gesture = "idle";
    } else if (e.type === "tick") {
      const elapsed = e.t - this.startTime;
      if (this.gesture === "idle" && this.onClip && !this.hadMove && elapsed >= 500) {
        this.setGesture("longpress");
      }
    }
  }
}
