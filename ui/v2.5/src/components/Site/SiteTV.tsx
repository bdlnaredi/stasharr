import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useHistory, useLocation } from "react-router-dom";
import { Button, Form, Modal } from "react-bootstrap";
import * as GQL from "src/core/generated-graphql";
import { useCurrentUser } from "src/components/Stasharr/CurrentUser";
import {
  GroupSelect,
  PerformerSelect,
  StudioSelect,
  TagSelect,
} from "src/components/Shared/Select";
import { Loading, sceneTitle } from "./SiteCards";
import { SiteIcon } from "./SiteIcons";
import { t } from "./i18n";

// Stasharr: TV. Endless channels of scenes or marker moments that are on
// whether anyone watches: tune in and it plays from wherever the channel is
// now, and keeps going.

type Programme = GQL.TvProgrammeDataFragment;

function clock(sec: number): string {
  const s = Math.max(0, Math.round(sec));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const r = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${r}` : `${m}:${r}`;
}

function programmeTitle(p: Programme): string {
  return p.title || sceneTitle(p.scene);
}

// the converted stream of a scene, starting at a point in its file, for
// videos the browser cannot play as they are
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

// ------------------------------------------------------------------ player

interface ITuned {
  programme: Programme;
  // where the channel was in the programme when it was asked, and when
  offset: number;
  at: number;
}

const TVPlayer: React.FC<{
  channelId: string;
  channelName: string;
  onUp: () => void;
  onDown: () => void;
}> = ({ channelId, channelName, onUp, onDown }) => {
  const video = useRef<HTMLVideoElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const [tuned, setTuned] = useState<ITuned | null>(null);
  const [next, setNext] = useState<Programme[]>([]);
  const [muted, setMuted] = useState(true);
  const [empty, setEmpty] = useState(false);
  const [showInfo, setShowInfo] = useState(true);
  // set when the converted stream is used: where in the file it starts
  const liveBase = useRef<number | null>(null);
  const advancing = useRef(false);

  const [fetchNow] = GQL.useTvNowLazyQuery({ fetchPolicy: "network-only" });

  const tune = useCallback(async () => {
    const res = await fetchNow({ variables: { id: channelId, next: 3 } });
    const now = res.data?.tvNow;
    advancing.current = false;
    if (!now) {
      setEmpty(true);
      setTuned(null);
      return;
    }
    setEmpty(false);
    liveBase.current = null;
    setTuned({ programme: now.programme, offset: now.offset, at: Date.now() });
    setNext(now.next);
    setShowInfo(true);
  }, [channelId, fetchNow]);

  useEffect(() => {
    tune();
  }, [tune]);

  // where the channel is in the file now
  function fileTimeNow(t: ITuned) {
    const elapsed = (Date.now() - t.at) / 1000;
    return Math.min(
      t.programme.file_start + t.offset + elapsed,
      t.programme.file_end - 1
    );
  }

  // load each new programme at the channel's point in it
  useEffect(() => {
    const v = video.current;
    if (!v || !tuned) return;
    const stream = tuned.programme.scene.paths.stream;
    if (!stream) return;
    v.src = stream;
    const onMeta = () => {
      v.currentTime = fileTimeNow(tuned);
      v.play().catch(() => {});
    };
    v.addEventListener("loadedmetadata", onMeta, { once: true });
    v.load();
    return () => v.removeEventListener("loadedmetadata", onMeta);
  }, [tuned]);

  // the info overlay fades after a while
  useEffect(() => {
    if (!showInfo) return;
    const id = window.setTimeout(() => setShowInfo(false), 6000);
    return () => window.clearTimeout(id);
  }, [showInfo, tuned]);

  function onTimeUpdate() {
    const v = video.current;
    if (!v || !tuned || advancing.current) return;
    const fileTime = (liveBase.current ?? 0) + v.currentTime;
    if (fileTime >= tuned.programme.file_end - 0.3) {
      // the programme is over: ask what the channel shows now
      advancing.current = true;
      tune();
    }
  }

  function onError() {
    const v = video.current;
    if (!v || !tuned || liveBase.current !== null) {
      // already on the converted stream: skip to what's next
      if (!advancing.current) {
        advancing.current = true;
        window.setTimeout(() => tune(), 1500);
      }
      return;
    }
    const stream = tuned.programme.scene.paths.stream;
    if (!stream) return;
    const start = fileTimeNow(tuned);
    liveBase.current = Math.floor(start);
    v.src = liveURL(stream, start);
    v.play().catch(() => {});
  }

  function fullscreen() {
    const el = box.current;
    if (!el) return;
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    else el.requestFullscreen?.().catch(() => {});
  }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA") return;
      if (e.key === "ArrowUp" || e.key === "PageUp") {
        e.preventDefault();
        onUp();
      } else if (e.key === "ArrowDown" || e.key === "PageDown") {
        e.preventDefault();
        onDown();
      } else if (e.key === "m" || e.key === "M") {
        setMuted((m) => !m);
      } else if (e.key === "f" || e.key === "F") {
        fullscreen();
      } else if (e.key === "i" || e.key === "I") {
        setShowInfo(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onUp, onDown]);

  useEffect(() => {
    if (video.current) video.current.muted = muted;
  }, [muted]);

  const p = tuned?.programme;
  return (
    <div
      ref={box}
      className={`site-tv-screen ${showInfo ? "info" : ""}`}
      onMouseMove={() => setShowInfo(true)}
      onClick={() => setShowInfo(true)}
    >
      <video
        ref={video}
        muted
        autoPlay
        playsInline
        onTimeUpdate={onTimeUpdate}
        onError={onError}
        poster={p?.scene.paths.screenshot ?? undefined}
      />
      {empty && (
        <div className="site-tv-empty">
          {t("Nothing to show on this channel right now.")}
        </div>
      )}
      <div className="site-tv-overlay">
        <div className="site-tv-top">
          <span className="site-tv-live">● {t("Live")}</span>
          <span className="site-tv-channel">{channelName}</span>
        </div>
        {p && (
          <div className="site-tv-bottom">
            <div className="site-tv-now">
              <div className="site-tv-title">{programmeTitle(p)}</div>
              <div className="site-tv-meta">
                {[p.scene.studio?.name, p.scene.performers.map((x) => x.name).slice(0, 3).join(", ")]
                  .filter(Boolean)
                  .join(" · ")}
              </div>
              {next[0] && (
                <div className="site-tv-next">
                  {t("Up next")}: {programmeTitle(next[0])}
                </div>
              )}
            </div>
            <div className="site-tv-buttons">
              <button type="button" onClick={onUp} title={t("Channel up")}>
                ▲
              </button>
              <button type="button" onClick={onDown} title={t("Channel down")}>
                ▼
              </button>
              <button type="button" onClick={() => setMuted(!muted)}>
                {muted ? t("Sound on") : t("Mute")}
              </button>
              <Link
                className="site-tv-open"
                to={`/site/scene/${p.scene.id}?t=${Math.floor(
                  p.start + (tuned ? (Date.now() - tuned.at) / 1000 + tuned.offset : 0)
                )}`}
              >
                {t("Open scene")}
              </Link>
              <button type="button" onClick={fullscreen} title={t("Full screen")}>
                ⤢
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};

// ------------------------------------------------------------------ editor

type Channel = GQL.TvChannelDataFragment;

const ChannelEditor: React.FC<{ onClose: () => void; onSaved: () => void }> = ({
  onClose,
  onSaved,
}) => {
  const { data, refetch } = GQL.useTvChannelsQuery({ fetchPolicy: "network-only" });
  const [save] = GQL.useTvChannelSaveMutation();
  const [remove] = GQL.useTvChannelDeleteMutation();
  const [editing, setEditing] = useState<Partial<Channel> | null>(null);
  const [error, setError] = useState("");

  async function onSave() {
    if (!editing) return;
    setError("");
    try {
      await save({
        variables: {
          input: {
            id: editing.id,
            name: editing.name ?? "",
            kind: editing.kind ?? "scenes",
            tag_ids: editing.tag_ids ?? [],
            performer_ids: editing.performer_ids ?? [],
            studio_ids: editing.studio_ids ?? [],
            group_ids: editing.group_ids ?? [],
            clip_seconds: editing.clip_seconds ?? 45,
          },
        },
      });
      setEditing(null);
      await refetch();
      onSaved();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  async function onRemove(c: Channel) {
    if (!window.confirm(`${t("Remove the channel")} "${c.name}"?`)) return;
    await remove({ variables: { id: c.id } });
    await refetch();
    onSaved();
  }

  const list = data?.tvChannels ?? [];
  return (
    <Modal show onHide={onClose} size="lg" className="site-tv-editor">
      <Modal.Header closeButton>
        <Modal.Title>{t("TV channels")}</Modal.Title>
      </Modal.Header>
      <Modal.Body>
        {!editing && (
          <>
            <p className="text-muted">
              {t(
                "Everything, Best moments, New this month and My favourites are always there. Add your own: a channel plays scenes, or short moments around markers, with any of the tags, performers, studios and movies you pick."
              )}
            </p>
            {list.length === 0 && <p>{t("No channels of your own yet.")}</p>}
            <ul className="list-unstyled">
              {list.map((c) => (
                <li key={c.id} className="d-flex align-items-center mb-2">
                  <strong className="mr-auto">{c.name}</strong>
                  <span className="text-muted mr-3">
                    {c.kind === "moments" ? t("Moments") : t("Scenes")}
                  </span>
                  <Button size="sm" variant="secondary" className="mr-2" onClick={() => setEditing(c)}>
                    {t("Edit")}
                  </Button>
                  <Button size="sm" variant="danger" onClick={() => onRemove(c)}>
                    {t("Remove")}
                  </Button>
                </li>
              ))}
            </ul>
            <Button onClick={() => setEditing({ kind: "scenes", clip_seconds: 45 })}>
              {t("Add a channel")}
            </Button>
          </>
        )}
        {editing && (
          <Form
            onSubmit={(e) => {
              e.preventDefault();
              onSave();
            }}
          >
            <Form.Group>
              <Form.Label>{t("Name")}</Form.Label>
              <Form.Control
                className="text-input"
                value={editing.name ?? ""}
                onChange={(e) => setEditing({ ...editing, name: e.currentTarget.value })}
                autoFocus
              />
            </Form.Group>
            <Form.Group>
              <Form.Check
                inline
                type="radio"
                id="tv-kind-scenes"
                label={t("Whole scenes")}
                checked={editing.kind !== "moments"}
                onChange={() => setEditing({ ...editing, kind: "scenes" })}
              />
              <Form.Check
                inline
                type="radio"
                id="tv-kind-moments"
                label={t("Moments (around markers)")}
                checked={editing.kind === "moments"}
                onChange={() => setEditing({ ...editing, kind: "moments" })}
              />
            </Form.Group>
            {editing.kind === "moments" && (
              <Form.Group>
                <Form.Label>{t("Seconds per moment")}</Form.Label>
                <Form.Control
                  className="text-input"
                  type="number"
                  min={10}
                  max={600}
                  value={editing.clip_seconds ?? 45}
                  onChange={(e) =>
                    setEditing({ ...editing, clip_seconds: Number(e.currentTarget.value) || 45 })
                  }
                  style={{ width: 120 }}
                />
              </Form.Group>
            )}
            <p className="text-muted small">
              {t("Leave a box empty to not narrow by it. Everything picked in one box counts; the boxes together narrow it down.")}
            </p>
            <Form.Group>
              <Form.Label>{t("Tags")}</Form.Label>
              <TagSelect
                isMulti
                ids={editing.tag_ids ?? []}
                onSelect={(items) => setEditing({ ...editing, tag_ids: items.map((i) => i.id) })}
              />
            </Form.Group>
            <Form.Group>
              <Form.Label>{t("Performers")}</Form.Label>
              <PerformerSelect
                isMulti
                ids={editing.performer_ids ?? []}
                onSelect={(items) => setEditing({ ...editing, performer_ids: items.map((i) => i.id) })}
              />
            </Form.Group>
            <Form.Group>
              <Form.Label>{t("Studios")}</Form.Label>
              <StudioSelect
                isMulti
                ids={editing.studio_ids ?? []}
                onSelect={(items) => setEditing({ ...editing, studio_ids: items.map((i) => i.id) })}
              />
            </Form.Group>
            <Form.Group>
              <Form.Label>{t("Movies")}</Form.Label>
              <GroupSelect
                isMulti
                ids={editing.group_ids ?? []}
                onSelect={(items) => setEditing({ ...editing, group_ids: items.map((i) => i.id) })}
              />
            </Form.Group>
            {error && <p className="text-danger">{error}</p>}
            <Button type="submit" className="mr-2">
              {t("Save")}
            </Button>
            <Button variant="secondary" onClick={() => setEditing(null)}>
              {t("Cancel")}
            </Button>
          </Form>
        )}
      </Modal.Body>
    </Modal>
  );
};

// ------------------------------------------------------------------ page

export const TVPage: React.FC = () => {
  const history = useHistory();
  const location = useLocation();
  const { isAdmin } = useCurrentUser();
  const { data, loading, refetch } = GQL.useTvGuideQuery({
    fetchPolicy: "cache-and-network",
    pollInterval: 60000,
  });
  const [managing, setManaging] = useState(false);
  const [, setTick] = useState(0);
  const fetchedAt = useRef(Date.now());

  useEffect(() => {
    fetchedAt.current = Date.now();
  }, [data]);

  // progress bars move along
  useEffect(() => {
    const id = window.setInterval(() => setTick((n) => n + 1), 5000);
    return () => window.clearInterval(id);
  }, []);

  const guide = useMemo(() => data?.tvGuide ?? [], [data]);
  const wanted = new URLSearchParams(location.search).get("c");
  const current = guide.find((g) => g.channel.id === wanted) ?? guide[0];

  const go = useCallback(
    (step: number) => {
      if (guide.length === 0 || !current) return;
      const i = guide.findIndex((g) => g.channel.id === current.channel.id);
      const n = guide[(i + step + guide.length) % guide.length];
      history.replace(`/site/tv?c=${n.channel.id}`);
    },
    [guide, current, history]
  );
  const onUp = useCallback(() => go(-1), [go]);
  const onDown = useCallback(() => go(1), [go]);

  if (loading && guide.length === 0) return <Loading />;

  const elapsed = (Date.now() - fetchedAt.current) / 1000;

  return (
    <div className="site-tv">
      {current ? (
        <TVPlayer
          key={current.channel.id}
          channelId={current.channel.id}
          channelName={current.channel.name}
          onUp={onUp}
          onDown={onDown}
        />
      ) : (
        <div className="site-tv-empty-page">{t("No channels have anything to show yet.")}</div>
      )}

      <div className="site-tv-guide-head">
        <h2>{t("Channels")}</h2>
        {isAdmin && (
          <button type="button" className="site-tv-manage" onClick={() => setManaging(true)}>
            {t("Manage channels")}
          </button>
        )}
      </div>
      <div className="site-tv-guide">
        {guide.map((g, i) => {
          const p = g.programme;
          const len = Math.max(1, p.end - p.start);
          const done = Math.min(1, (g.offset + elapsed) / len);
          const on = current?.channel.id === g.channel.id;
          return (
            <button
              type="button"
              key={g.channel.id}
              className={`site-tv-tile ${on ? "on" : ""}`}
              onClick={() => {
                history.replace(`/site/tv?c=${g.channel.id}`);
                window.scrollTo({ top: 0, behavior: "smooth" });
              }}
            >
              <div className="site-tv-tile-pic">
                {p.scene.paths.screenshot && <img src={p.scene.paths.screenshot} alt="" loading="lazy" />}
                <span className="site-tv-tile-number">{i + 1}</span>
                <div className="site-tv-tile-bar">
                  <span style={{ width: `${done * 100}%` }} />
                </div>
              </div>
              <div className="site-tv-tile-name">
                <SiteIcon name="tv" /> {g.channel.name}
              </div>
              <div className="site-tv-tile-title">
                {programmeTitle(p)} · {clock(len - Math.min(len, g.offset + elapsed))} {t("left")}
              </div>
            </button>
          );
        })}
      </div>
      <p className="site-tv-keys">
        {t("Keys: ▲ ▼ change channel, M sound, F full screen, I info.")}
      </p>
      {managing && (
        <ChannelEditor
          onClose={() => setManaging(false)}
          onSaved={() => refetch()}
        />
      )}
    </div>
  );
};

export default TVPage;
