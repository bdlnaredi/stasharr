import React, { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { getPlatformURL } from "src/core/createClient";
import { useCurrentUser } from "src/components/Stasharr/CurrentUser";
import "./supercut.scss";

// Stasharr: a performer supercut, the best moments of all their scenes,
// played one after another. Nothing is copied to play it; "Make a video"
// turns it into one file to download.

type Clip = GQL.TvProgrammeDataFragment;

const LENGTHS = [5, 10, 20, 30];

function clock(sec: number): string {
  const s = Math.max(0, Math.round(sec));
  const m = Math.floor(s / 60);
  return `${m}:${String(s % 60).padStart(2, "0")}`;
}

function size(bytes: number): string {
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  return `${Math.max(1, Math.round(bytes / 1e6))} MB`;
}

// the converted stream of a scene from a point in its file, for videos the
// browser cannot play as they are
function liveURL(stream: string, start: number): string {
  try {
    const u = new URL(stream, window.location.href);
    u.pathname = u.pathname.replace(/\/stream$/, "/stream.mp4");
    u.searchParams.set("start", String(Math.floor(start)));
    return u.toString();
  } catch {
    return stream;
  }
}

const SupercutPlayer: React.FC<{
  performerId: string;
  name: string;
  // where a scene opens: on the site, or in the admin pages
  sceneLink: (id: string, t: number) => string;
  onClose: () => void;
}> = ({ performerId, name, sceneLink, onClose }) => {
  const { isAdmin, canDownload } = useCurrentUser();
  const [minutes, setMinutes] = useState(10);
  const { data, loading } = GQL.usePerformerSupercutQuery({
    variables: { id: performerId, minutes },
    fetchPolicy: "cache-and-network",
  });
  const clips: Clip[] = data?.performerSupercut ?? [];
  const [index, setIndex] = useState(0);
  const [muted, setMuted] = useState(false);
  const [playing, setPlaying] = useState(true);
  const [note, setNote] = useState("");
  const video = useRef<HTMLVideoElement>(null);
  // set when the converted stream is used: where in the file it starts
  const liveBase = useRef<number | null>(null);
  const moving = useRef(false);

  const videoState = GQL.usePerformerSupercutVideoQuery({
    variables: { id: performerId },
    fetchPolicy: "network-only",
    skip: !canDownload,
  });
  const [startVideo, { loading: starting }] = GQL.usePerformerSupercutVideoStartMutation();
  const [saveChannel] = GQL.useTvChannelSaveMutation();
  const vs = videoState.data?.performerSupercutVideo ?? null;
  const making = vs?.status === "running";

  useEffect(() => {
    if (making) videoState.startPolling(3000);
    else videoState.stopPolling();
    return () => videoState.stopPolling();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [making]);

  useEffect(() => setIndex(0), [minutes, data]);

  const clip = clips[Math.min(index, clips.length - 1)];

  // load each moment at its start
  useEffect(() => {
    const v = video.current;
    if (!v || !clip?.scene.paths.stream) return;
    moving.current = false;
    liveBase.current = null;
    v.src = clip.scene.paths.stream;
    const onMeta = () => {
      v.currentTime = clip.file_start;
      if (playing) v.play().catch(() => {});
    };
    v.addEventListener("loadedmetadata", onMeta, { once: true });
    v.load();
    return () => v.removeEventListener("loadedmetadata", onMeta);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [clip]);

  useEffect(() => {
    if (video.current) video.current.muted = muted;
  }, [muted]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
      else if (e.key === "ArrowRight") next();
      else if (e.key === "ArrowLeft") prev();
      else if (e.key === " ") {
        e.preventDefault();
        toggle();
      }
    };
    window.addEventListener("keydown", onKey);
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = "";
    };
  });

  function next() {
    if (clips.length === 0) return;
    setIndex((i) => (i + 1) % clips.length);
  }
  function prev() {
    if (clips.length === 0) return;
    setIndex((i) => (i - 1 + clips.length) % clips.length);
  }
  function toggle() {
    const v = video.current;
    if (!v) return;
    if (v.paused) {
      v.play().catch(() => {});
      setPlaying(true);
    } else {
      v.pause();
      setPlaying(false);
    }
  }

  function fileTime() {
    const v = video.current;
    return (liveBase.current ?? 0) + (v?.currentTime ?? 0);
  }

  function onTimeUpdate() {
    if (!clip || moving.current) return;
    if (fileTime() >= clip.file_end - 0.2) {
      moving.current = true;
      next();
    }
  }

  function onError() {
    const v = video.current;
    if (!v || !clip?.scene.paths.stream) return;
    if (liveBase.current !== null) {
      // already converted and still failing: on to the next moment
      if (!moving.current) {
        moving.current = true;
        window.setTimeout(next, 1000);
      }
      return;
    }
    liveBase.current = Math.floor(clip.file_start);
    v.src = liveURL(clip.scene.paths.stream, clip.file_start);
    v.play().catch(() => {});
  }

  async function makeVideo() {
    try {
      await startVideo({ variables: { id: performerId, minutes } });
      await videoState.refetch();
    } catch (e) {
      setNote((e as Error).message);
    }
  }

  async function addChannel() {
    try {
      await saveChannel({
        variables: {
          input: { name: `Best of ${name}`, kind: "moments", performer_ids: [performerId], clip_seconds: 30 },
        },
      });
      setNote(`Added the TV channel "Best of ${name}".`);
    } catch (e) {
      setNote((e as Error).message);
    }
  }

  const total = clips.reduce((n, c) => n + (c.end - c.start), 0);
  const before = clips.slice(0, index).reduce((n, c) => n + (c.end - c.start), 0);
  const inClip = clip ? Math.max(0, Math.min(fileTime() - clip.file_start, clip.end - clip.start)) : 0;
  const url = vs?.url ? getPlatformURL(vs.url.replace(/^\//, "")).toString() : null;

  return createPortal(
    <div className="supercut" role="dialog" aria-label={`Best of ${name}`}>
      <div className="supercut-head">
        <div>
          <div className="supercut-kicker">Best of</div>
          <div className="supercut-name">{name}</div>
        </div>
        <div className="supercut-lengths">
          {LENGTHS.map((m) => (
            <button key={m} type="button" className={m === minutes ? "on" : ""} onClick={() => setMinutes(m)}>
              {m} min
            </button>
          ))}
        </div>
        <button type="button" className="supercut-close" onClick={onClose} aria-label="Close">
          ✕
        </button>
      </div>

      <div className="supercut-screen" onClick={toggle}>
        <video ref={video} playsInline autoPlay onTimeUpdate={onTimeUpdate} onError={onError} poster={clip?.scene.paths.screenshot ?? undefined} />
        {loading && clips.length === 0 && <div className="supercut-empty">Finding the best moments…</div>}
        {!loading && clips.length === 0 && <div className="supercut-empty">No scenes to make a best of from yet.</div>}
        {!playing && clips.length > 0 && <div className="supercut-paused">▶</div>}
      </div>

      {clip && (
        <div className="supercut-bar">
          <div className="supercut-progress">
            {clips.map((c, i) => (
              <button
                type="button"
                key={`${c.scene.id}-${c.start}`}
                className={i === index ? "on" : i < index ? "done" : ""}
                style={{ flexGrow: c.end - c.start }}
                onClick={() => setIndex(i)}
                title={c.title || c.scene.title || ""}
              >
                {i === index && <span style={{ width: `${(inClip / Math.max(1, c.end - c.start)) * 100}%` }} />}
              </button>
            ))}
          </div>
          <div className="supercut-row">
            <button type="button" onClick={prev} aria-label="Previous moment">
              ⏮
            </button>
            <button type="button" onClick={toggle} aria-label={playing ? "Pause" : "Play"}>
              {playing ? "⏸" : "▶"}
            </button>
            <button type="button" onClick={next} aria-label="Next moment">
              ⏭
            </button>
            <button type="button" onClick={() => setMuted(!muted)}>
              {muted ? "Sound on" : "Mute"}
            </button>
            <div className="supercut-now">
              <strong>{clip.title || clip.scene.title || "Scene"}</strong>
              <span>
                {" "}
                · {index + 1} of {clips.length} · {clock(before + inClip)} / {clock(total)}
              </span>
            </div>
            <Link className="supercut-open" to={sceneLink(clip.scene.id, Math.floor(clip.start + inClip))} onClick={onClose}>
              Open scene
            </Link>
          </div>
          <div className="supercut-row supercut-extra">
            {canDownload &&
              (making && vs ? (
                <span>
                  Making the video… {vs.done} of {vs.total} moments
                </span>
              ) : url && vs?.status === "done" ? (
                <>
                  <a className="supercut-open" href={url}>
                    Download video ({size(vs.size)})
                  </a>
                  <button type="button" disabled={starting} onClick={makeVideo}>
                    Make it again
                  </button>
                </>
              ) : (
                <button type="button" disabled={starting || clips.length === 0} onClick={makeVideo}>
                  Make a video to download
                </button>
              ))}
            {vs?.status === "failed" && <span className="supercut-error">{vs.error}</span>}
            {isAdmin && (
              <button type="button" onClick={addChannel}>
                Add as a TV channel
              </button>
            )}
            {note && <span className="supercut-note">{note}</span>}
          </div>
        </div>
      )}
    </div>,
    document.body
  );
};

// The button that opens a performer's supercut.
export const SupercutButton: React.FC<{
  performerId: string;
  name: string;
  className?: string;
  label?: string;
  sceneLink: (id: string, t: number) => string;
}> = ({ performerId, name, className, label, sceneLink }) => {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className={className ?? "supercut-button"} onClick={() => setOpen(true)}>
        ▶ {label ?? "Best of"}
      </button>
      {open && <SupercutPlayer performerId={performerId} name={name} sceneLink={sceneLink} onClose={() => setOpen(false)} />}
    </>
  );
};

export default SupercutButton;
