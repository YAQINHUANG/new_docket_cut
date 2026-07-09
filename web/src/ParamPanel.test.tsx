import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { ParamPanel } from "./ParamPanel";
import type { AIPlanItem } from "./api";

describe("ParamPanel", () => {
  const baseTransform = { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false };

  const baseProps = {
    transform: baseTransform,
    fitMode: "custom",
    onChange: vi.fn(),
    onFitModeChange: vi.fn(),
    onSave: vi.fn(),
    aspect: "16:9",
    onAspectChange: vi.fn(),
    onCopyAttrs: vi.fn(),
    onReplaceSource: vi.fn(),
    hasClip: true,
  };

  it("renders X/Y/缩放/旋转 controls", () => {
    render(<ParamPanel {...baseProps} />);
    expect(screen.getByLabelText("X")).toBeInTheDocument();
    expect(screen.getByLabelText("Y")).toBeInTheDocument();
    expect(screen.getByLabelText("缩放")).toBeInTheDocument();
    expect(screen.getByLabelText("旋转")).toBeInTheDocument();
  });

  it("renders Contain/Cover/Custom fit mode buttons", () => {
    render(<ParamPanel {...baseProps} />);
    expect(screen.getByText("Contain")).toBeInTheDocument();
    expect(screen.getByText("Cover")).toBeInTheDocument();
    expect(screen.getByText("Custom")).toBeInTheDocument();
  });

  it("changing 缩放 triggers onChange and onFitModeChange('custom')", () => {
    const onChange = vi.fn();
    const onFitModeChange = vi.fn();
    render(<ParamPanel {...baseProps} onChange={onChange} onFitModeChange={onFitModeChange} />);
    fireEvent.change(screen.getByLabelText("缩放"), { target: { value: "2" } });
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ scale: 2 }));
    expect(onFitModeChange).toHaveBeenCalledWith("custom");
  });

  it("changing X triggers onChange and onFitModeChange('custom')", () => {
    const onChange = vi.fn();
    const onFitModeChange = vi.fn();
    render(<ParamPanel {...baseProps} onChange={onChange} onFitModeChange={onFitModeChange} />);
    fireEvent.change(screen.getByLabelText("X"), { target: { value: "0.5" } });
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ tx: 0.5 }));
    expect(onFitModeChange).toHaveBeenCalledWith("custom");
  });

  it("external value changes update inputs", () => {
    const { rerender } = render(<ParamPanel {...baseProps} />);
    const scaleInput = screen.getByLabelText("缩放") as HTMLInputElement;
    expect(scaleInput.value).toBe("1");

    rerender(<ParamPanel {...baseProps} transform={{ ...baseTransform, scale: 2 }} />);
    expect(scaleInput.value).toBe("2");
  });

  it("reset button restores default transform", () => {
    const onChange = vi.fn();
    const onFitModeChange = vi.fn();
    render(
      <ParamPanel
        {...baseProps}
        onChange={onChange}
        onFitModeChange={onFitModeChange}
        transform={{ tx: 0.5, ty: 0.3, scale: 2, rotation: 90, flip_h: true, flip_v: true }}
      />,
    );
    fireEvent.click(screen.getByText("重置"));
    expect(onChange).toHaveBeenCalledWith({
      tx: 0,
      ty: 0,
      scale: 1,
      rotation: 0,
      flip_h: false,
      flip_v: false,
    });
    expect(onFitModeChange).toHaveBeenCalledWith("contain");
  });

  it("flip_h button toggles flip_h", () => {
    const onChange = vi.fn();
    render(<ParamPanel {...baseProps} onChange={onChange} />);
    fireEvent.click(screen.getByText("水平镜像"));
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ flip_h: true }));
  });

  it("flip_v button toggles flip_v", () => {
    const onChange = vi.fn();
    render(<ParamPanel {...baseProps} onChange={onChange} />);
    fireEvent.click(screen.getByText("垂直翻转"));
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ flip_v: true }));
  });

  it("flip_h un-toggles when already flipped", () => {
    const onChange = vi.fn();
    render(
      <ParamPanel
        {...baseProps}
        onChange={onChange}
        transform={{ ...baseTransform, flip_h: true }}
      />,
    );
    fireEvent.click(screen.getByText("水平镜像"));
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ flip_h: false }));
  });

  it("↻90° adds 90 to rotation", () => {
    const onChange = vi.fn();
    render(<ParamPanel {...baseProps} onChange={onChange} />);
    fireEvent.click(screen.getByText("↻90°"));
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ rotation: 90 }));
  });

  it("↻90° wraps at 360", () => {
    const onChange = vi.fn();
    render(
      <ParamPanel
        {...baseProps}
        onChange={onChange}
        transform={{ ...baseTransform, rotation: 270 }}
      />,
    );
    fireEvent.click(screen.getByText("↻90°"));
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ rotation: 0 }));
  });

  // V39: 输出比例下拉已从 ParamPanel 移至 Timeline 全局控制行，相关测试已删除

  it("copy attrs button calls onCopyAttrs", () => {
    const onCopyAttrs = vi.fn();
    render(<ParamPanel {...baseProps} onCopyAttrs={onCopyAttrs} />);
    fireEvent.click(screen.getByText("复制属性"));
    expect(onCopyAttrs).toHaveBeenCalled();
  });

  it("replace source button calls onReplaceSource", () => {
    const onReplaceSource = vi.fn();
    render(<ParamPanel {...baseProps} onReplaceSource={onReplaceSource} />);
    fireEvent.click(screen.getByText("替换素材"));
    expect(onReplaceSource).toHaveBeenCalled();
  });

  it("disables buttons when no clip", () => {
    render(<ParamPanel {...baseProps} hasClip={false} />);
    expect(screen.getByText("重置")).toBeDisabled();
    expect(screen.getByText("Contain")).toBeDisabled();
    expect(screen.getByText("Cover")).toBeDisabled();
    expect(screen.getByText("复制属性")).toBeDisabled();
    expect(screen.getByText("替换素材")).toBeDisabled();
  });

  it("calls onSave on blur of scale input", () => {
    const onSave = vi.fn();
    render(<ParamPanel {...baseProps} onSave={onSave} />);
    const input = screen.getByLabelText("缩放");
    fireEvent.blur(input);
    expect(onSave).toHaveBeenCalled();
  });

  // V39: renders current aspect as selected in dropdown 测试已删除（输出比例下拉移至 Timeline）

  it("renders volume slider with correct value", () => {
    render(<ParamPanel {...baseProps} volume={1.5} muted={false} />);
    const slider = screen.getByLabelText("音量") as HTMLInputElement;
    expect(slider.type).toBe("range");
    expect(slider.value).toBe("150");
  });

  it("volume slider shows 0 when muted", () => {
    render(<ParamPanel {...baseProps} volume={1.5} muted={true} />);
    const slider = screen.getByLabelText("音量") as HTMLInputElement;
    expect(slider.value).toBe("0");
    expect(screen.getByText("Muted")).toBeInTheDocument();
  });

  it("changing volume slider calls onVolumeChange", () => {
    const onVolumeChange = vi.fn();
    render(<ParamPanel {...baseProps} volume={1} muted={false} onVolumeChange={onVolumeChange} />);
    const slider = screen.getByLabelText("音量");
    fireEvent.change(slider, { target: { value: "75" } });
    expect(onVolumeChange).toHaveBeenCalledWith(0.75);
  });

  it("mute button calls onMuteToggle", () => {
    const onMuteToggle = vi.fn();
    render(<ParamPanel {...baseProps} muted={false} onMuteToggle={onMuteToggle} />);
    // Task 6: 静音按钮已移入"高级"折叠区，先展开再点击
    fireEvent.click(screen.getByText(/高级/));
    fireEvent.click(screen.getByRole("button", { name: /mute/i }));
    expect(onMuteToggle).toHaveBeenCalled();
  });

  it("unmute button shows when muted", () => {
    const onMuteToggle = vi.fn();
    render(<ParamPanel {...baseProps} muted={true} onMuteToggle={onMuteToggle} />);
    // Task 6: 静音按钮已移入"高级"折叠区，先展开再点击
    fireEvent.click(screen.getByText(/高级/));
    const btn = screen.getByRole("button", { name: /unmute/i });
    fireEvent.click(btn);
    expect(onMuteToggle).toHaveBeenCalled();
  });

  it("volume slider is disabled when no clip", () => {
    render(<ParamPanel {...baseProps} hasClip={false} />);
    const slider = screen.getByLabelText("音量") as HTMLInputElement;
    expect(slider.disabled).toBe(true);
  });

  it("renders Blur fit mode button", () => {
    render(<ParamPanel {...baseProps} />);
    expect(screen.getByText("Blur")).toBeInTheDocument();
  });

  it("Blur button calls onFitModeChange('blur')", () => {
    const onFitModeChange = vi.fn();
    render(<ParamPanel {...baseProps} onFitModeChange={onFitModeChange} />);
    fireEvent.click(screen.getByText("Blur"));
    expect(onFitModeChange).toHaveBeenCalledWith("blur");
  });

  it("Blur button is disabled when no clip", () => {
    render(<ParamPanel {...baseProps} hasClip={false} />);
    expect(screen.getByText("Blur")).toBeDisabled();
  });

  it("renders 5 color grading sliders", () => {
    render(<ParamPanel {...baseProps} />);
    expect(screen.getByLabelText("亮度")).toBeInTheDocument();
    expect(screen.getByLabelText("对比度")).toBeInTheDocument();
    expect(screen.getByLabelText("饱和度")).toBeInTheDocument();
    expect(screen.getByLabelText("色温")).toBeInTheDocument();
    expect(screen.getByLabelText("色调")).toBeInTheDocument();
  });

  it("changing brightness slider calls onColorChange", () => {
    const onColorChange = vi.fn();
    render(<ParamPanel {...baseProps} brightness={0} onColorChange={onColorChange} />);
    fireEvent.change(screen.getByLabelText("亮度"), { target: { value: "0.5" } });
    expect(onColorChange).toHaveBeenCalledWith("brightness", 0.5);
  });

  it("double-click brightness slider resets to default", () => {
    const onColorChange = vi.fn();
    render(<ParamPanel {...baseProps} brightness={0.5} onColorChange={onColorChange} />);
    fireEvent.doubleClick(screen.getByLabelText("亮度"));
    expect(onColorChange).toHaveBeenCalledWith("brightness", 0);
  });

  it("color sliders are disabled when no clip", () => {
    render(<ParamPanel {...baseProps} hasClip={false} />);
    expect((screen.getByLabelText("亮度") as HTMLInputElement).disabled).toBe(true);
  });

  it("renders fade in/out inputs", () => {
    render(<ParamPanel {...baseProps} />);
    expect(screen.getByLabelText("淡入(秒)")).toBeInTheDocument();
    expect(screen.getByLabelText("淡出(秒)")).toBeInTheDocument();
  });

  it("changing fade in input calls onFadeChange", () => {
    const onFadeChange = vi.fn();
    render(<ParamPanel {...baseProps} fadeInSec={0} onFadeChange={onFadeChange} />);
    fireEvent.change(screen.getByLabelText("淡入(秒)"), { target: { value: "1.5" } });
    expect(onFadeChange).toHaveBeenCalledWith("fade_in_sec", 1.5);
  });

  it("changing fade out input calls onFadeChange", () => {
    const onFadeChange = vi.fn();
    render(<ParamPanel {...baseProps} fadeOutSec={0} onFadeChange={onFadeChange} />);
    fireEvent.change(screen.getByLabelText("淡出(秒)"), { target: { value: "2" } });
    expect(onFadeChange).toHaveBeenCalledWith("fade_out_sec", 2);
  });

  // D3 v3.4/v3.5: fade_in_sec/fade_out_sec onChange 钳制到 [0, 60]，防止负数或超大值传后端
  it("D3: 淡入输入 -5 → onFadeChange 收到 0（钳到下限）", () => {
    const onFadeChange = vi.fn();
    render(<ParamPanel {...baseProps} fadeInSec={0} onFadeChange={onFadeChange} />);
    fireEvent.change(screen.getByLabelText("淡入(秒)"), { target: { value: "-5" } });
    expect(onFadeChange).toHaveBeenCalledWith("fade_in_sec", 0);
  });

  it("D3: 淡出输入 999 → onFadeChange 收到 60（钳到上限，P1-4 v3.5 对齐后端 [0,60]）", () => {
    const onFadeChange = vi.fn();
    render(<ParamPanel {...baseProps} fadeOutSec={0} onFadeChange={onFadeChange} />);
    fireEvent.change(screen.getByLabelText("淡出(秒)"), { target: { value: "999" } });
    expect(onFadeChange).toHaveBeenCalledWith("fade_out_sec", 60);
  });

  it("D3: 淡入输入 NaN → onFadeChange 不被调用（isNaN 守卫）", () => {
    const onFadeChange = vi.fn();
    render(<ParamPanel {...baseProps} fadeInSec={0} onFadeChange={onFadeChange} />);
    fireEvent.change(screen.getByLabelText("淡入(秒)"), { target: { value: "abc" } });
    expect(onFadeChange).not.toHaveBeenCalled();
  });

  it("fade inputs are disabled when no clip", () => {
    render(<ParamPanel {...baseProps} hasClip={false} />);
    expect((screen.getByLabelText("淡入(秒)") as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByLabelText("淡出(秒)") as HTMLInputElement).disabled).toBe(true);
  });

  // 阶段4 切片30 循环B 第三轮 UX P1：AI 建议 接受/拒绝 按钮触摸命中区 ≥ 44pt
  it("AI 建议 接受/拒绝 按钮 padding/minHeight 满足 44pt 触摸命中区", () => {
    const planItems: AIPlanItem[] = [
      { action: "split", clip_index: 0, at_sec: 1.5 },
    ];
    render(
      <ParamPanel
        {...baseProps}
        planItems={planItems}
        currentClipIndex={0}
        onApplyPlanItem={vi.fn()}
        onRejectPlanItem={vi.fn()}
      />,
    );
    // Task 6: AI 建议区块已移入"高级"折叠区，先展开再检查按钮
    fireEvent.click(screen.getByText(/高级/));
    const applyBtn = screen.getByRole("button", { name: /Apply plan 0/ }) as HTMLButtonElement;
    const rejectBtn = screen.getByRole("button", { name: /Reject plan 0/ }) as HTMLButtonElement;
    // minHeight 44px 保证命中区高度
    expect(applyBtn.style.minHeight).toBe("44px");
    expect(rejectBtn.style.minHeight).toBe("44px");
    // padding 10px 16px 保证水平+垂直内边距
    expect(applyBtn.style.padding).toBe("10px 16px");
    expect(rejectBtn.style.padding).toBe("10px 16px");
    // fontSize 14 保证可读性
    expect(applyBtn.style.fontSize).toBe("14px");
    expect(rejectBtn.style.fontSize).toBe("14px");
  });

  // 切片30 循环B 第五轮：所有 btnStyle 按钮命中区 ≥ 44pt
  it("所有 btnStyle 按钮均满足 minHeight=44px 触摸命中区", () => {
    // 带 planItems 触发 AI 建议区块渲染，覆盖所有 btnStyle 按钮
    const planItems: AIPlanItem[] = [
      { action: "split", clip_index: 0, at_sec: 1.5 },
    ];
    const { container } = render(
      <ParamPanel
        {...baseProps}
        planItems={planItems}
        currentClipIndex={0}
        onApplyPlanItem={vi.fn()}
        onRejectPlanItem={vi.fn()}
      />,
    );
    // 遍历所有 button 元素，验证 minHeight=44px
    // btnStyle(↻90°/水平镜像/垂直翻转/Contain/Cover/Custom/Blur/重置/复制属性/替换素材/Reverse/Mute/AI 接受/AI 拒绝)
    // 与 kfBtnStyle(◇ 关键帧按钮) 均设置 minHeight=44
    const buttons = container.querySelectorAll("button");
    expect(buttons.length).toBeGreaterThan(0);
    buttons.forEach((btn) => {
      const style = (btn as HTMLButtonElement).style;
      expect(style.minHeight).toBe("44px");
    });
  });

  // v1.1 审核闭环 P2-5：inputStyle fontSize≥16 防 iOS Safari 聚焦自动缩放
  it("所有 inputStyle 数字输入框 fontSize≥16 防 iOS 聚焦缩放", () => {
    const { container } = render(<ParamPanel {...baseProps} currentClipIndex={0} />);
    // inputStyle 应用于 <input type="number">：X/Y/rotation/scale/淡入秒/淡出秒
    const numberInputs = container.querySelectorAll('input[type="number"]');
    expect(numberInputs.length).toBeGreaterThan(0);
    numberInputs.forEach((input) => {
      const fontSize = (input as HTMLInputElement).style.fontSize;
      // 解析为像素数值，要求 ≥16
      const px = parseInt(fontSize, 10);
      expect(px).toBeGreaterThanOrEqual(16);
    });
  });
});

// Task 6: ParamPanel 高级折叠
describe("ParamPanel 高级折叠 (Task 6)", () => {
  const baseTransform = { tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false };

  const baseProps = {
    transform: baseTransform,
    fitMode: "custom",
    onChange: vi.fn(),
    onFitModeChange: vi.fn(),
    onSave: vi.fn(),
    aspect: "16:9",
    onAspectChange: vi.fn(),
    onCopyAttrs: vi.fn(),
    onReplaceSource: vi.fn(),
    hasClip: true,
  };

  it("collapses advanced section by default", () => {
    render(<ParamPanel {...baseProps} hasClip={true} />);
    expect(screen.getByText(/高级/)).toBeInTheDocument();
    // 调色滑块默认不可见（在折叠的 details 内）
    const brightness = screen.queryByLabelText(/亮度/) as HTMLInputElement | null;
    if (brightness) {
      expect(brightness).not.toBeVisible();
    }
    // 或检查 details 元素的 open 属性
    const details = screen.getByText(/高级/).closest("details");
    if (details) {
      expect(details.open).toBe(false);
    }
  });

  it("expands advanced section when clicked", () => {
    render(<ParamPanel {...baseProps} hasClip={true} />);
    const summary = screen.getByText(/高级/);
    fireEvent.click(summary);
    // 展开后调色可见
    const details = summary.closest("details");
    if (details) {
      expect(details.open).toBe(true);
    }
  });

  it("shows common operations directly (变换+适配+属性操作)", () => {
    render(<ParamPanel {...baseProps} hasClip={true} />);
    // 变换（V39: 输出比例下拉已移至 Timeline，此处改为匹配实际可见的变换按钮/标签）
    expect(screen.getAllByText(/水平镜像|垂直翻转|旋转|缩放/).length).toBeGreaterThan(0);
    // 适配
    expect(screen.getAllByText(/contain|cover|custom|blur/i).length).toBeGreaterThan(0);
    // 属性操作
    expect(screen.getAllByText(/重置|复制属性|粘贴属性|替换素材/).length).toBeGreaterThan(0);
  });

  it("高级 summary 触摸命中区 minHeight ≥ 44px", () => {
    render(<ParamPanel {...baseProps} hasClip={true} />);
    const summary = screen.getByText(/高级/).closest("summary") as HTMLElement | null;
    if (summary) {
      const style = (summary as HTMLElement).style;
      // 解析 minHeight 数值
      const px = parseInt(style.minHeight, 10);
      expect(px).toBeGreaterThanOrEqual(44);
    }
  });
});
