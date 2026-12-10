import { SceneBadgePills, SceneRibbon } from "src/components/Shared/SceneRibbon";
import React, { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { count, locale, t, views } from "./i18n";
import { LoopClip } from "src/components/Shared/LoopClip";
import { useSite } from "./SiteContext";

export type SiteScene = GQL.SiteSceneCardFragment;
export type SiteModel = GQL.SiteModelCardFragment;

export function sceneTitle(s: { title?: string | null; files: readonly { path: string }[] }): string {
  if (s.title) return s.title;
  const path = s.files[0]?.path ?? "";
  const base = path.split(/[\\/]/).pop() ?? "";
  return tidyFileName(base.replace(/\.[^.]+$/, "")) || t("Untitled");
}

// Turns a release file name such as
// "Studio.26.10.31.Jane.Doe.XXX.1080p.MP4-GROUP" into "Studio 26 10 31 Jane Doe".
export function tidyFileName(name: string): string {
  let s = name.replace(/[._]+/g, " ").replace(/\s+/g, " ").trim();
  // drop everything from the usual release tags onwards
  const cut = s.search(/\b(XXX|\d{3,4}p|4K|2160p|WEB-?DL|WEBRIP|HEVC|x26[45]|h26[45]|MP4|MKV)\b/i);
  if (cut > 3) s = s.slice(0, cut).trim();
  return s.replace(/[-\s]+$/, "");
}

// A size class for a banner title, so long titles stay readable.
export function titleSize(title: string): string {
  if (title.length > 90) return "site-title-xlong";
  if (title.length > 45) return "site-title-long";
  return "";
}

export function formatTime(seconds?: number | null): string {
  if (!seconds || seconds <= 0) return "";
  const s = Math.round(seconds);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const mm = h > 0 ? String(m).padStart(2, "0") : String(m);
  return `${h > 0 ? `${h}:` : ""}${mm}:${String(sec).padStart(2, "0")}`;
}

export function formatDate(d?: string | null): string {
  if (!d) return "";
  const date = new Date(d.length === 10 ? `${d}T12:00:00` : d);
  if (Number.isNaN(date.getTime())) return d;
  return date.toLocaleDateString(locale(), {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

export function qualityBadge(s: Pick<SiteScene, "files">): string | null {
  const f = s.files[0];
  if (!f) return null;
  return resolutionBadge(f.width, f.height);
}

export function resolutionBadge(width: number, height: number): string | null {
  const h = Math.min(width, height) || height;
  if (h >= 2000) return "4K";
  if (h >= 1400) return "2K";
  if (h >= 1000) return "FHD";
  if (h >= 700) return "HD";
  return null;
}

const WEEK = 7 * 24 * 3600 * 1000;

/** New: released in the last week. Without a release date, added in the
 * last week. Old videos added today are not new. */
export function isNew(s: SiteScene): boolean {
  const now = Date.now();
  const added = new Date(s.created_at).getTime();
  if (Number.isNaN(added) || now - added >= WEEK) return false;
  if (!s.date) return true;
  const released = new Date(`${s.date}T00:00:00`).getTime();
  return !Number.isNaN(released) && now - released < WEEK + 24 * 3600 * 1000;
}

export function ageFrom(birthdate?: string | null): number | null {
  if (!birthdate) return null;
  const b = new Date(birthdate);
  if (Number.isNaN(b.getTime())) return null;
  const now = new Date();
  let age = now.getFullYear() - b.getFullYear();
  const m = now.getMonth() - b.getMonth();
  if (m < 0 || (m === 0 && now.getDate() < b.getDate())) age--;
  return age > 0 && age < 120 ? age : null;
}

// Showcase cards lean towards the pointer. Returns the handlers to spread
// on the card, or nothing in the other layouts.
export function useTilt(on: boolean) {
  if (!on) return {};
  return {
    onMouseMove: (e: React.MouseEvent<HTMLElement>) => {
      const el = e.currentTarget;
      const r = el.getBoundingClientRect();
      const x = (e.clientX - r.left) / r.width - 0.5;
      const y = (e.clientY - r.top) / r.height - 0.5;
      el.style.setProperty("--tilt-x", `${(-y * 10).toFixed(2)}deg`);
      el.style.setProperty("--tilt-y", `${(x * 12).toFixed(2)}deg`);
      el.style.setProperty("--glare-x", `${((x + 0.5) * 100).toFixed(0)}%`);
      el.style.setProperty("--glare-y", `${((y + 0.5) * 100).toFixed(0)}%`);
    },
    onMouseLeave: (e: React.MouseEvent<HTMLElement>) => {
      const el = e.currentTarget;
      el.style.removeProperty("--tilt-x");
      el.style.removeProperty("--tilt-y");
    },
  };
}

function starringOf(s: SiteScene): string {
  const women = s.performers.filter((p) => p.gender !== GQL.GenderEnum.Male);
  return (women.length ? women : s.performers)
    .slice(0, 2)
    .map((p) => p.name)
    .join(" & ");
}

// Mosaic: a card in the masonry wall that plays when pointed at.
export const MosaicCard: React.FC<{ scene: SiteScene; shape: number }> = ({ scene, shape }) => {
  const [hover, setHover] = useState(false);
  const [videoOk, setVideoOk] = useState(true);
  const badge = qualityBadge(scene);
  return (
    <Link
      to={`/site/scene/${scene.id}`}
      className={`site-mosaic-card ar-${shape}`}
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
    >
      {scene.paths.screenshot ? <img src={scene.paths.screenshot} alt="" loading="lazy" /> : <img alt="" />}
      {hover && scene.paths.preview && videoOk && (
        <video src={scene.paths.preview} autoPlay muted loop playsInline onError={() => setVideoOk(false)} />
      )}
      <div className="site-thumb-badges">
        {isNew(scene) && <span className="site-badge site-badge-new">{t("New")}</span>}
        {badge && <span className="site-badge">{badge}</span>}
      </div>
      <div className="site-mosaic-info">
        <b>{sceneTitle(scene)}</b>
        <small>
          {[starringOf(scene), formatTime(scene.files[0]?.duration), scene.site_views > 0 ? views(scene.site_views) : ""]
            .filter(Boolean)
            .join(" · ")}
        </small>
      </div>
    </Link>
  );
};

// the card shapes repeat in this order, so the wall looks hand-laid
export const mosaicShapes = [0, 1, 2, 3, 1, 0, 2];

// Spotlight: a numbered row whose picture plays when pointed at.
export const SpotRow: React.FC<{ scene: SiteScene; n: number }> = ({ scene, n }) => {
  const [hover, setHover] = useState(false);
  const [videoOk, setVideoOk] = useState(true);
  const badge = qualityBadge(scene);
  return (
    <Link
      to={`/site/scene/${scene.id}`}
      className="site-spot-row site-spot-link"
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
    >
      <span className="site-spot-num">{String(n).padStart(2, "0")}</span>
      <span className="site-spot-thumb">
        {scene.paths.screenshot && <img src={scene.paths.screenshot} alt="" loading="lazy" />}
        {hover && scene.paths.preview && videoOk && (
          <video src={scene.paths.preview} autoPlay muted loop playsInline onError={() => setVideoOk(false)} />
        )}
        {scene.files[0]?.duration ? <span className="site-duration">{formatTime(scene.files[0].duration)}</span> : null}
      </span>
      <div>
        <b>{sceneTitle(scene)}</b>
        {starringOf(scene) && <div className="site-scene-models">{starringOf(scene)}</div>}
        <small>
          {[scene.studio?.name, formatDate(scene.date), scene.site_views > 0 ? views(scene.site_views) : ""]
            .filter(Boolean)
            .join(" · ")}
          {isNew(scene) && <span className="site-badge site-badge-new">{t("New")}</span>}
          {badge && <span className="site-badge">{badge}</span>}
        </small>
      </div>
    </Link>
  );
};

// A scene thumbnail that plays its short preview when hovered.
export const SceneTile: React.FC<{
  scene: SiteScene;
  size?: "normal" | "large";
}> = ({ scene, size = "normal" }) => {
  const video = useRef<HTMLVideoElement>(null);
  const [playing, setPlaying] = useState(false);
  const timer = useRef<number>();
  const { layout } = useSite();
  const tilt = useTilt(layout.id === "showcase");

  const progress =
    scene.resume_time && scene.files[0]?.duration
      ? Math.min(1, scene.resume_time / scene.files[0].duration)
      : 0;

  function start() {
    if (!scene.paths.preview) return;
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setPlaying(true), 250);
  }

  // Play once the preview is on the video: since React 18 the state change
  // above is only applied after the timeout, so calling play() there found
  // no video yet and the preview never started.
  useEffect(() => {
    const v = video.current;
    if (!playing || !v) return;
    v.muted = true;
    v.play().catch((e: DOMException) => {
      // a newer hover or leaving the card interrupts it: not a failure
      if (e?.name !== "AbortError") setPlaying(false);
    });
  }, [playing]);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  function stop() {
    window.clearTimeout(timer.current);
    setPlaying(false);
    if (video.current) {
      video.current.pause();
      video.current.currentTime = 0;
    }
  }

  const models = scene.performers.filter((p) => p.gender !== GQL.GenderEnum.Male);
  const shown = (models.length ? models : scene.performers).slice(0, 3);
  const badge = qualityBadge(scene);

  return (
    <div className={`site-scene-tile site-scene-tile-${size}`} {...tilt}>
      <Link
        to={`/site/scene/${scene.id}`}
        className="site-thumb"
        onMouseEnter={start}
        onMouseLeave={stop}
        onFocus={start}
        onBlur={stop}
      >
        {scene.paths.screenshot && (
          <img src={scene.paths.screenshot} alt="" loading="lazy" />
        )}
        {scene.paths.preview && (
          <video
            ref={video}
            src={playing ? scene.paths.preview : undefined}
            muted
            loop
            playsInline
            className={playing ? "visible" : ""}
          />
        )}
        <SceneRibbon badges={scene.stasharr_badges} />
        <span className="site-thumb-play" aria-hidden="true">
          ▶
        </span>
        <div className="site-thumb-badges">
          {isNew(scene) && <span className="site-badge site-badge-new">{t("New")}</span>}
          {badge && <span className="site-badge">{badge}</span>}
        </div>
        {scene.files[0]?.duration ? (
          <span className="site-duration">{formatTime(scene.files[0].duration)}</span>
        ) : null}
        {progress > 0.02 && (
          <span className="site-progress">
            <span style={{ width: `${progress * 100}%` }} />
          </span>
        )}
      </Link>
      <div className="site-scene-info">
        <Link to={`/site/scene/${scene.id}`} className="site-scene-title">
          {sceneTitle(scene)}
        </Link>
        <SceneBadgePills badges={scene.stasharr_badges} />
        {shown.length > 0 && (
          <div className="site-scene-models">
            {shown.map((p, i) => (
              <React.Fragment key={p.id}>
                {i > 0 && ", "}
                <Link to={`/site/model/${p.id}`}>{p.name}</Link>
              </React.Fragment>
            ))}
          </div>
        )}
        <div className="site-scene-meta">
          {scene.studio && (
            <Link to={`/site/studio/${scene.studio.id}`}>{scene.studio.name}</Link>
          )}
          {scene.date && <span>{formatDate(scene.date)}</span>}
          {scene.site_views > 0 && <span>{views(scene.site_views)}</span>}
        </div>
      </div>
    </div>
  );
};

// A link to a model page that leans towards the pointer in Showcase.
const ModelLink: React.FC<{ id: string; children?: React.ReactNode }> = ({ id, children }) => {
  const { layout } = useSite();
  const tilt = useTilt(layout.id === "showcase");
  return (
    <Link to={`/site/model/${id}`} className="site-model-tile" {...tilt}>
      {children}
    </Link>
  );
};

export const ModelTile: React.FC<{ model: SiteModel; rank?: number }> = ({
  model,
  rank,
}) => (
  <ModelLink id={model.id}>
    <div className="site-model-photo">
      {model.image_path && <img src={model.image_path} alt="" loading="lazy" />}
      {rank !== undefined && <span className="site-model-rank">{rank}</span>}
    </div>
    <div className="site-model-name">{model.name}</div>
    <div className="site-model-meta">
      {count(model.scene_count, "scene")}
    </div>
  </ModelLink>
);

export const StudioTile: React.FC<{
  studio: { id: string; name: string; image_path?: string | null; scene_count: number };
}> = ({ studio }) => {
  const hasLogo = studio.image_path && !studio.image_path.includes("default=true");
  return (
    <Link to={`/site/studio/${studio.id}`} className="site-studio-tile">
      <div className="site-studio-logo">
        {hasLogo ? (
          <img src={studio.image_path!} alt={studio.name} loading="lazy" />
        ) : (
          <span>{studio.name}</span>
        )}
      </div>
      <div className="site-studio-name">{studio.name}</div>
      <div className="site-model-meta">{count(studio.scene_count, "scene")}</div>
    </Link>
  );
};

// a movie as its box cover, with the year and how many scenes it has
export const MovieTile: React.FC<{ movie: GQL.SiteMovieCardFragment }> = ({ movie }) => {
  const hasCover = movie.front_image_path && !movie.front_image_path.includes("default=true");
  const year = movie.date ? movie.date.slice(0, 4) : null;
  return (
    <Link to={`/site/movie/${movie.id}`} className="site-movie-tile">
      <div className="site-movie-cover">
        {hasCover ? (
          <img src={movie.front_image_path!} alt={movie.name} loading="lazy" />
        ) : (
          <span>{movie.name}</span>
        )}
      </div>
      <div className="site-studio-name">{movie.name}</div>
      <div className="site-model-meta">
        {[year, movie.studio?.name, count(movie.scene_count, "scene")].filter(Boolean).join(" · ")}
      </div>
    </Link>
  );
};

export const CategoryTile: React.FC<{
  tag: {
    id: string;
    name: string;
    image_path?: string | null;
    scene_count: number;
    clip?: { video: string; still: string } | null;
  };
  cover?: string | null;
}> = ({ tag, cover }) => {
  // a picture set by hand wins; then the tag's clip; then a scene picture
  const own = tag.image_path && !tag.image_path.includes("default=true") ? tag.image_path : null;
  const img = own ?? cover;
  return (
    <Link to={`/site/category/${tag.id}`} className={`site-category-tile ${!own && tag.clip ? "has-clip" : ""}`}>
      {!own && tag.clip ? (
        <LoopClip video={tag.clip.video} still={tag.clip.still} />
      ) : (
        img && <img src={img} alt="" loading="lazy" />
      )}
      <div className="site-category-label">
        <span>{tag.name}</span>
        <small>{count(tag.scene_count, "scene")}</small>
      </div>
    </Link>
  );
};

// A titled block on a page.
export const Section: React.FC<{
  children?: React.ReactNode;
  title: React.ReactNode;
  link?: string;
  linkText?: string;
  className?: string;
}> = ({ title, link, linkText = t("View all"), className, children }) => (
  <section className={`site-section ${className ?? ""}`}>
    <div className="site-section-head">
      <h2>{title}</h2>
      {link && (
        <Link to={link} className="site-section-link">
          {linkText} ›
        </Link>
      )}
    </div>
    {children}
  </section>
);

// Scenes laid out the way the layout wants them: a masonry wall in Mosaic,
// a numbered list in Spotlight, cards everywhere else. offset numbers the
// Spotlight list across pages.
export const SceneGrid: React.FC<{ scenes: SiteScene[]; large?: boolean; offset?: number }> = ({
  scenes,
  large,
  offset = 0,
}) => {
  const { layout } = useSite();
  if (layout.id === "mosaic") {
    return (
      <div className="site-mosaic-wall">
        {scenes.map((s, i) => (
          <MosaicCard key={s.id} scene={s} shape={mosaicShapes[(i + offset) % mosaicShapes.length]} />
        ))}
      </div>
    );
  }
  if (layout.id === "spotlight") {
    return (
      <div className="site-spot-rows">
        {scenes.map((s, i) => (
          <SpotRow key={s.id} scene={s} n={offset + i + 1} />
        ))}
      </div>
    );
  }
  return (
    <div className={`site-scene-grid ${large ? "site-scene-grid-large" : ""}`}>
      {scenes.map((s) => (
        <SceneTile key={s.id} scene={s} size={large ? "large" : "normal"} />
      ))}
    </div>
  );
};

// A row that scrolls sideways, with arrow buttons on wide screens.
export const Rail: React.FC<{ className?: string; children?: React.ReactNode }> = ({ className, children }) => {
  const ref = useRef<HTMLDivElement>(null);
  function scroll(dir: number) {
    const el = ref.current;
    if (el) el.scrollBy({ left: dir * el.clientWidth * 0.85, behavior: "smooth" });
  }
  return (
    <div className={`site-rail ${className ?? ""}`}>
      <button type="button" className="site-rail-arrow left" onClick={() => scroll(-1)} aria-label={t("Back")}>
        ‹
      </button>
      <div className="site-rail-track" ref={ref}>
        {children}
      </div>
      <button type="button" className="site-rail-arrow right" onClick={() => scroll(1)} aria-label={t("More")}>
        ›
      </button>
    </div>
  );
};

export const Pager: React.FC<{
  page: number;
  total: number;
  perPage: number;
  onPage: (p: number) => void;
}> = ({ page, total, perPage, onPage }) => {
  const pages = Math.max(1, Math.ceil(total / perPage));
  if (pages <= 1) return null;
  const list: (number | "…")[] = [];
  for (let p = 1; p <= pages; p++) {
    if (p === 1 || p === pages || Math.abs(p - page) <= 2) list.push(p);
    else if (list[list.length - 1] !== "…") list.push("…");
  }
  return (
    <nav className="site-pager">
      <button type="button" disabled={page <= 1} onClick={() => onPage(page - 1)}>
        {t("‹ Prev")}
      </button>
      {list.map((p, i) =>
        p === "…" ? (
          <span key={`gap-${i}`} className="site-pager-gap">
            …
          </span>
        ) : (
          <button
            type="button"
            key={p}
            className={p === page ? "active" : ""}
            onClick={() => onPage(p)}
          >
            {p}
          </button>
        )
      )}
      <button type="button" disabled={page >= pages} onClick={() => onPage(page + 1)}>
        {t("Next ›")}
      </button>
    </nav>
  );
};

export const Loading: React.FC = () => (
  <div className="site-loading">
    <span />
    <span />
    <span />
  </div>
);

export const Empty: React.FC<{ text: string }> = ({ text }) => (
  <div className="site-empty">{text}</div>
);
