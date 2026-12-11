import { useState, type ComponentProps } from "react";
import { EditorPage, type ClipClipboard } from "./EditorPage";

type Props = Pick<ComponentProps<typeof EditorPage>, "projectId" | "onBack">;

export function EditorPageWithClipboard(props: Props) {
  const [clipClipboard, setClipClipboard] = useState<ClipClipboard | null>(null);
  return <EditorPage {...props} clipClipboard={clipClipboard} setClipClipboard={setClipClipboard} />;
}
