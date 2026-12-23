import React, { useState } from "react";
import { Dropdown } from "react-bootstrap";
import { faDownload } from "@fortawesome/free-solid-svg-icons";
import * as GQL from "src/core/generated-graphql";
import { Icon } from "src/components/Shared/Icon";
import { useToast } from "src/hooks/Toast";

// Stasharr: download a scene's generated files: the video preview, the
// animated preview, the preview as a GIF, the thumbnail sheet and the cover.

const items: { kind: string; label: string; hint?: string }[] = [
  { kind: "preview", label: "Video preview (MP4)" },
  { kind: "gif", label: "Preview as GIF", hint: "Made from the video preview" },
  { kind: "webp", label: "Animated preview (WebP)" },
  { kind: "sprite", label: "Thumbnail sheet (JPG)" },
  { kind: "cover", label: "Cover image" },
];

function downloadURL(scene: GQL.SceneDataFragment, kind: string): string {
  const base = scene.paths.screenshot ?? scene.paths.stream ?? "";
  try {
    const u = new URL(base, window.location.href);
    u.pathname = u.pathname.replace(
      /\/(screenshot|stream)$/,
      `/download/${kind}`
    );
    // keep a sign-in key, drop anything else
    const key = u.searchParams.get("apikey");
    u.search = key ? `?apikey=${encodeURIComponent(key)}` : "";
    return u.toString();
  } catch {
    return `/scene/${scene.id}/download/${kind}`;
  }
}

export const SceneDownloadsButton: React.FC<{
  scene: GQL.SceneDataFragment;
}> = ({ scene }) => {
  const Toast = useToast();
  const [busy, setBusy] = useState<string | null>(null);

  async function onDownload(kind: string) {
    const url = downloadURL(scene, kind);
    setBusy(kind);
    if (kind === "gif") Toast.success("Making the GIF…");
    try {
      // check it is there first (and make the GIF), so a missing file shows
      // a message instead of downloading an error page
      const res = await fetch(url, { method: "HEAD", credentials: "include" });
      // a server or proxy that does not answer checks: just download
      const unchecked = res.status === 405 || res.status === 501;
      if (!res.ok && !unchecked) {
        const msg =
          res.status === 404
            ? kind === "cover"
              ? "This scene has no cover."
              : "Not made yet: generate it first (Operations → Generate)."
            : res.status === 403
            ? "Downloads are not allowed for this account."
            : `Could not download (${res.status}).`;
        Toast.error(msg);
        return;
      }
      const a = document.createElement("a");
      a.href = url;
      a.rel = "noopener";
      document.body.appendChild(a);
      a.click();
      a.remove();
    } catch (e) {
      Toast.error(e);
    } finally {
      setBusy(null);
    }
  }

  return (
    <Dropdown>
      <Dropdown.Toggle
        variant="secondary"
        id="scene-downloads-menu"
        className="minimal"
        title="Download previews"
      >
        <Icon icon={faDownload} />
      </Dropdown.Toggle>
      <Dropdown.Menu className="bg-secondary text-white">
        {items.map((it) => (
          <Dropdown.Item
            key={it.kind}
            className="bg-secondary text-white"
            disabled={busy !== null}
            onClick={() => onDownload(it.kind)}
          >
            {busy === it.kind ? `${it.label}…` : it.label}
            {it.hint && (
              <div className="small text-muted" style={{ whiteSpace: "normal" }}>
                {it.hint}
              </div>
            )}
          </Dropdown.Item>
        ))}
      </Dropdown.Menu>
    </Dropdown>
  );
};

export default SceneDownloadsButton;
