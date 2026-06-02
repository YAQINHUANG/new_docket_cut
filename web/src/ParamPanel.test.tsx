import { render, fireEvent, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { ParamPanel } from "./ParamPanel";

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
    expect(onFitModeChange).toHaveBeenCalledWith("custom");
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

  it("output ratio dropdown calls onAspectChange", () => {
    const onAspectChange = vi.fn();
    render(<ParamPanel {...baseProps} onAspectChange={onAspectChange} />);
    const select = screen.getByLabelText("输出比例");
    fireEvent.change(select, { target: { value: "9:16" } });
    expect(onAspectChange).toHaveBeenCalledWith("9:16");
  });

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

  it("renders current aspect as selected in dropdown", () => {
    const { rerender } = render(<ParamPanel {...baseProps} aspect="9:16" />);
    const select = screen.getByLabelText("输出比例") as HTMLSelectElement;
    expect(select.value).toBe("9:16");

    rerender(<ParamPanel {...baseProps} aspect="4:3" />);
    expect(select.value).toBe("4:3");
  });
});
