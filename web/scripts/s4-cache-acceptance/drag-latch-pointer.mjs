// 本函数也在页面初始化时执行。只允许第一个合格指针创建和结束观测区间。
export function createHoldRecorder() {
  const pointers = [];
  let start;
  let interval;
  return {
    record(point, eligible, snapshot) {
      if (!start && (point.type !== 'pointerdown' || !point.trusted || !eligible)) return;
      if (start && point.id !== start.id) return;
      const endpoint = !start || (!interval && ['pointerup', 'pointercancel'].includes(point.type));
      const media = endpoint ? snapshot() : null;
      if (media?.sources) Object.freeze(media.sources);
      const entry = Object.freeze(endpoint ? { ...point, active: media && Object.freeze(media) } : point);
      pointers.push(entry);
      if (!start) start = entry;
      else if (endpoint) interval = Object.freeze({ ownerId: start.id, start, end: entry });
    },
    read: () => ({ ownerId: start?.id, pointers: pointers.slice(), interval }),
  };
}
