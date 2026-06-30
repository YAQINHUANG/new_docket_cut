import { render, screen, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { AISuggestionBubble } from "./AISuggestionBubble";
import type { AISuggestionResult } from "./api";

// 构造一条建议
function makeSuggestion(over: Partial<AISuggestionResult>): AISuggestionResult {
  return {
    suggestion_id: 1,
    type: "suggest_split",
    at_sec: 1.23,
    message: "",
    ...over,
  };
}

describe("AISuggestionBubble", () => {
  it("suggestion=null → 不渲染", () => {
    const { container } = render(
      <AISuggestionBubble suggestion={null} onAccept={() => {}} onReject={() => {}} />,
    );
    expect(container.firstChild).toBeNull();
  });

  it("suggest_keep → 不渲染（默认保留无需展示）", () => {
    const { container } = render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_keep" })}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    );
    expect(container.firstChild).toBeNull();
  });

  it("suggest_split → 显示「建议在 X.XXs 分割」 + 应用/跳过按钮", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_split", at_sec: 1.23 })}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    );
    expect(screen.getByText(/建议在 1\.23s 分割/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "应用" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "跳过" })).toBeTruthy();
  });

  it("suggest_delete → 显示「建议删除此片段」", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_delete" })}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    );
    expect(screen.getByText(/建议删除此片段/)).toBeTruthy();
  });

  it("suggest_rotate → 显示「建议旋转 90°」", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_rotate" })}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    );
    expect(screen.getByText(/建议旋转 90°/)).toBeTruthy();
  });

  it("suggest_zoom → 显示「建议放大到 1.2x」", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_zoom" })}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    );
    expect(screen.getByText(/建议放大到 1\.2x/)).toBeTruthy();
  });

  it("点击应用 → 调用 onAccept", () => {
    const onAccept = vi.fn();
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_split", at_sec: 1.23 })}
        onAccept={onAccept}
        onReject={() => {}}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "应用" }));
    expect(onAccept).toHaveBeenCalledTimes(1);
  });

  it("点击跳过 → 调用 onReject", () => {
    const onReject = vi.fn();
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_split", at_sec: 1.23 })}
        onAccept={() => {}}
        onReject={onReject}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "跳过" }));
    expect(onReject).toHaveBeenCalledTimes(1);
  });

  it("loading=true → 按钮禁用", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_split", at_sec: 1.23 })}
        onAccept={() => {}}
        onReject={() => {}}
        loading={true}
      />,
    );
    expect(screen.getByRole("button", { name: "应用" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "跳过" })).toBeDisabled();
  });

  // ---- L-05 审核 P1 修复测试 ----
  it("应用/跳过按钮触摸高度 ≥ 44px（H1）", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_split", at_sec: 1.23 })}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    );
    const applyBtn = screen.getByRole("button", { name: "应用" });
    const skipBtn = screen.getByRole("button", { name: "跳过" });
    // minHeight:44 → offsetHeight 至少 44（jsdom 不布局，检查 style.minHeight）
    expect((applyBtn as HTMLElement).style.minHeight).toBe("44px");
    expect((skipBtn as HTMLElement).style.minHeight).toBe("44px");
  });

  it("message 非空 → 文案包含原因（M3）", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_delete", message: "时长超过平均 1.5 倍" })}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    );
    expect(screen.getByText(/建议删除此片段（时长超过平均 1\.5 倍）/)).toBeTruthy();
  });

  it("点击 × 关闭按钮 → 调用 onClose（M4）", () => {
    const onClose = vi.fn();
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_split", at_sec: 1.23 })}
        onAccept={() => {}}
        onReject={() => {}}
        onClose={onClose}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "关闭" }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("loading=true 且无 suggestion → 显示「AI 思考中…」骨架（M5）", () => {
    render(
      <AISuggestionBubble
        suggestion={null}
        onAccept={() => {}}
        onReject={() => {}}
        loading={true}
      />,
    );
    expect(screen.getByText("AI 思考中…")).toBeTruthy();
  });

  // ---- 切片35 Task 1.2 触摸命中区 ----
  it("× 关闭按钮触摸命中区 ≥ 44pt（F-01）", () => {
    render(
      <AISuggestionBubble
        suggestion={makeSuggestion({ type: "suggest_split", at_sec: 1.23 })}
        onAccept={() => {}}
        onReject={() => {}}
        onClose={() => {}}
      />,
    );
    const closeBtn = screen.getByRole("button", { name: "关闭" });
    // jsdom 不布局，检查 style 中的尺寸声明 ≥ 44（minHeight 或 height 或 width 任一）
    const style = (closeBtn as HTMLElement).style;
    const h = parseInt(style.minHeight || style.height || "0", 10);
    const w = parseInt(style.minWidth || style.width || "0", 10);
    expect(h).toBeGreaterThanOrEqual(44);
    expect(w).toBeGreaterThanOrEqual(44);
  });
});
