// The home pages of the Bento, Mosaic, Spotlight, Showcase, Immersive,
// Editorial, Brutal and Swipe layouts. Classic is in SiteHome.

import React, { useEffect, useRef, useState } from "react";
import { Link, useHistory } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { MosaicCard, SiteScene, formatTime, isNew, mosaicShapes, qualityBadge, sceneTitle } from "./SiteCards";
import { useSite } from "./SiteContext";
import { count, t, views } from "./i18n";

// The banner pieces are shared with Classic.
export interface IHeroSlideProps {
  scene: SiteScene;
  active: boolean;
  // the preview has played to the end: time for the next scene
  onEnded?: (e: React.SyntheticEvent<HTMLVideoElement>) => void;
  // the preview cannot play
  onFailed?: () => void;
}

export interface IHeroParts {
  Slide: React.FC<IHeroSlideProps>;
  Text: React.FC<{ scene: SiteScene }>;
}

// A featured scene's preview. With onEnded it plays once through and
// says when it is done; a preview that won't load, or doesn't start
// playing within a few seconds, counts as failed so the banner moves on.
export const FeaturedVideo: React.FC<{
  src: string;
  onEnded?: (e: React.SyntheticEvent<HTMLVideoElement>) => void;
  onFailed?: () => void;
}> = ({ src, onEnded, onFailed }) => {
  const ref = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    const timer = window.setTimeout(() => {
      const v = ref.current;
      if (v && v.currentTime === 0 && v.paused) onFailed?.();
    }, 7000);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [src]);
  return (
    <video
      ref={ref}
      src={src}
      autoPlay
      muted
      loop={!onEnded}
      playsInline
      onEnded={onEnded}
      onError={() => onFailed?.()}
    />
  );
};

const femaleOnly = (cfg: GQL.SiteConfigDataFragment) => cfg.models_gender === "FEMALE";

function womenFirst(s: SiteScene) {
  const women = s.performers.filter((p) => p.gender !== GQL.GenderEnum.Male);
  return women.length ? women : s.performers;
}

function starring(s: SiteScene, max = 2): string {
  return womenFirst(s)
    .slice(0, max)
    .map((p) => p.name)
    .join(" & ");
}

// Moves to the next banner every 8 seconds unless paused.
// Which featured scene is on. Each stays until its whole preview has
// played, then the next comes on; one with no preview (or one that cannot
// play) stays 8 seconds. Pointed at, the banner stays and the preview
// plays again from the start.
export function useRotation(total: number, hasPreview?: (i: number) => boolean) {
  const [index, setIndex] = useState(0);
  const [paused, setPaused] = useState(false);
  const [failed, setFailed] = useState(false);
  const idx = total ? Math.min(index, total - 1) : 0;
  const waits = !!hasPreview && hasPreview(idx) && !failed;

  useEffect(() => {
    setFailed(false);
  }, [index]);

  useEffect(() => {
    if (total < 2 || paused) return;
    // with a preview, it moves on when the preview ends; this long wait is
    // only in case it never does
    const timer = window.setTimeout(() => setIndex((i) => (i + 1) % total), waits ? 180000 : 8000);
    return () => window.clearTimeout(timer);
  }, [index, total, paused, waits]);

  const pausedRef = useRef(paused);
  pausedRef.current = paused;
  const ended = (e: React.SyntheticEvent<HTMLVideoElement>) => {
    if (pausedRef.current || total < 2) {
      const v = e.currentTarget;
      v.currentTime = 0;
      v.play().catch(() => {});
      return;
    }
    setIndex((i) => (i + 1) % total);
  };
  const fail = () => setFailed(true);

  return { index: idx, setIndex, paused, setPaused, ended, failed: fail };
}

// ---------------------------------------------------------------- Bento

// ---------------------------------------------------------------- Bento

const BentoScene: React.FC<{ scene?: SiteScene; label: string; className: string }> = ({
  scene,
  label,
  className,
}) => {
  if (!scene) return <div className={`site-bento-tile ${className}`} />;
  return (
    <Link to={`/site/scene/${scene.id}`} className={`site-bento-tile has-picture ${className}`}>
      {scene.paths.screenshot && <img src={scene.paths.screenshot} alt="" loading="lazy" />}
      <span className="site-bento-label">{label}</span>
      <h3>{sceneTitle(scene)}</h3>
      <small>{[starring(scene), formatTime(scene.files[0]?.duration)].filter(Boolean).join(" · ")}</small>
    </Link>
  );
};

export const BentoGrid: React.FC<{ scenes: SiteScene[]; parts: IHeroParts }> = ({ scenes, parts }) => {
  const { config } = useSite();
  const { index, setPaused, ended, failed } = useRotation(scenes.length, (i) => !!scenes[i]?.paths.preview);
  const trending = GQL.useSiteSceneListQuery({ variables: { kind: GQL.SiteSceneKind.Trending, per_page: 1 } });
  const top = GQL.useSiteSceneListQuery({ variables: { kind: GQL.SiteSceneKind.TopRated, per_page: 3 } });
  const latest = GQL.useSiteScenesQuery({
    variables: { filter: { sort: "created_at", direction: GQL.SortDirectionEnum.Desc, per_page: 3 } },
    fetchPolicy: "cache-and-network",
  });
  const star = GQL.useSiteModelsQuery({
    variables: {
      filter: { sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc, per_page: 1 },
      performer_filter: femaleOnly(config)
        ? { gender: { value: GQL.GenderEnum.Female, modifier: GQL.CriterionModifier.Equals } }
        : undefined,
    },
  });
  const tags = GQL.useSiteTagsQuery({
    variables: {
      filter: { sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc, per_page: 9 },
      tag_filter: { scene_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
  });

  const trend = trending.data?.siteScenes.scenes[0];
  // the top rated pick should not repeat the trending one
  const best = (top.data?.siteScenes.scenes ?? []).find((s) => s.id !== trend?.id);
  const model = star.data?.findPerformers.performers[0];
  const current = scenes[index];

  return (
    <div className="site-bento">
      <div
        className="site-bento-tile site-bento-feature has-picture"
        onMouseEnter={() => setPaused(true)}
        onMouseLeave={() => setPaused(false)}
      >
        {scenes.map((s, i) => (
          <parts.Slide key={s.id} scene={s} active={i === index} onEnded={ended} onFailed={failed} />
        ))}
        {current && <parts.Text scene={current} />}
      </div>
      <BentoScene scene={trend} label={t("🔥 Trending #1")} className="site-bento-a" />
      <BentoScene scene={best} label={t("Top rated")} className="site-bento-b" />
      {model ? (
        <Link to={`/site/model/${model.id}`} className="site-bento-tile site-bento-model has-picture">
          {model.image_path && <img src={model.image_path} alt="" loading="lazy" />}
          <span className="site-bento-label">{t("Star of the week")}</span>
          <div className="site-bento-rank">#1</div>
          <h3>{model.name}</h3>
          <small>{count(model.scene_count, "scene")}</small>
        </Link>
      ) : (
        <div className="site-bento-tile site-bento-model" />
      )}
      <div className="site-bento-tile site-bento-cats">
        <h4>{t("Browse")}</h4>
        {(tags.data?.findTags.tags ?? []).map((tag) => (
          <Link key={tag.id} to={`/site/category/${tag.id}`}>
            {tag.name}
          </Link>
        ))}
      </div>
      <div className="site-bento-tile site-bento-new">
        <h4>{t("Just added")}</h4>
        <div className="site-bento-new-list">
          {(latest.data?.findScenes.scenes ?? []).map((s) => (
            <Link key={s.id} to={`/site/scene/${s.id}`}>
              {s.paths.screenshot && <img src={s.paths.screenshot} alt="" loading="lazy" />}
              <span>{sceneTitle(s)}</span>
            </Link>
          ))}
        </div>
      </div>
    </div>
  );
};

// ---------------------------------------------------------------- Spotlight

type SpotTab = "trending" | "new" | "top" | "popular" | "foryou";

const spotTabs: [SpotTab, string][] = [
  ["trending", "Trending"],
  ["new", "New"],
  ["top", "Top rated"],
  ["popular", "Most viewed"],
  ["foryou", "Picked for you"],
];

function useSpotScenes(tab: SpotTab): SiteScene[] {
  const kind =
    tab === "top" ? GQL.SiteSceneKind.TopRated : tab === "popular" ? GQL.SiteSceneKind.Popular : GQL.SiteSceneKind.Trending;
  const list = GQL.useSiteSceneListQuery({
    skip: tab === "new" || tab === "foryou",
    variables: { kind, per_page: 10 },
  });
  const latest = GQL.useSiteScenesQuery({
    skip: tab !== "new",
    variables: { filter: { sort: "created_at", direction: GQL.SortDirectionEnum.Desc, per_page: 10 } },
  });
  const extras = GQL.useSiteHomeExtrasQuery({ skip: tab !== "foryou", fetchPolicy: "cache-and-network" });
  if (tab === "new") return latest.data?.findScenes.scenes ?? [];
  if (tab === "foryou") return (extras.data?.recommendedScenes ?? []).slice(0, 10);
  return list.data?.siteScenes.scenes ?? [];
}

export const SpotlightHome: React.FC<{ fallback: SiteScene[]; parts: IHeroParts }> = ({ fallback, parts }) => {
  const history = useHistory();
  const [tab, setTab] = useState<SpotTab>("trending");
  const [picked, setPicked] = useState(0);
  const hover = useRef<number>();
  const fetched = useSpotScenes(tab);
  // with nothing trending yet (a new library), show the featured scenes
  const scenes = fetched.length ? fetched : fallback;
  useEffect(() => setPicked(0), [tab]);

  if (scenes.length === 0) return null;
  const current = scenes[Math.min(picked, scenes.length - 1)];

  return (
    <div className="site-spot">
      <div className="site-spot-stage">
        <parts.Slide key={current.id} scene={current} active />
        <div className="site-hero-shade" />
        <div className="site-spot-count">
          <b>{String(Math.min(picked, scenes.length - 1) + 1).padStart(2, "0")}</b> / {scenes.length}
        </div>
        <parts.Text scene={current} />
      </div>
      <div className="site-spot-list">
        <div className="site-spot-tabs" role="tablist">
          {spotTabs.map(([id, label]) => (
            <button
              type="button"
              role="tab"
              key={id}
              aria-selected={tab === id}
              className={tab === id ? "active" : ""}
              onClick={() => setTab(id)}
            >
              {t(label)}
            </button>
          ))}
        </div>
        {scenes.map((s, i) => (
          <button
            type="button"
            key={s.id}
            className={`site-spot-row ${s.id === current.id ? "active" : ""}`}
            // pointing at a row for a moment shows it big; a click on the
            // shown one opens it
            onMouseEnter={() => {
              window.clearTimeout(hover.current);
              hover.current = window.setTimeout(() => setPicked(i), 250);
            }}
            onMouseLeave={() => window.clearTimeout(hover.current)}
            onClick={() => (s.id === current.id ? history.push(`/site/scene/${s.id}`) : setPicked(i))}
          >
            <span className="site-spot-num">{String(i + 1).padStart(2, "0")}</span>
            {s.paths.screenshot ? <img src={s.paths.screenshot} alt="" loading="lazy" /> : <span />}
            <div>
              <b>{sceneTitle(s)}</b>
              {starring(s) && <div className="site-scene-models">{starring(s, 3)}</div>}
              <small>
                {[s.studio?.name, formatTime(s.files[0]?.duration), s.site_views > 0 ? views(s.site_views) : ""]
                  .filter(Boolean)
                  .join(" · ")}
              </small>
            </div>
          </button>
        ))}
      </div>
    </div>
  );
};

// ---------------------------------------------------------------- Immersive

export const ImmersiveHero: React.FC<{ scenes: SiteScene[]; parts: IHeroParts }> = ({ scenes, parts }) => {
  const { index, setIndex, setPaused, ended, failed } = useRotation(scenes.length, (i) => !!scenes[i]?.paths.preview);
  if (scenes.length === 0) return null;
  return (
    <section
      className="site-immersive-hero"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
    >
      {scenes.map((s, i) => (
        <parts.Slide key={s.id} scene={s} active={i === index} onEnded={ended} onFailed={failed} />
      ))}
      <div className="site-hero-shade" />
      <parts.Text scene={scenes[index]} />
      {scenes.length > 1 && (
        <div className="site-hero-dots">
          {scenes.map((s, i) => (
            <button
              type="button"
              key={s.id}
              className={i === index ? "active" : ""}
              onClick={() => setIndex(i)}
              aria-label={t("Show {title}", { title: sceneTitle(s) })}
            />
          ))}
        </div>
      )}
    </section>
  );
};

// ---------------------------------------------------------------- Mosaic

export const MosaicHome: React.FC<{ promo: React.ReactNode }> = ({ promo }) => {
  const { config } = useSite();
  const female = femaleOnly(config);
  const [tag, setTag] = useState<string | null>(null);
  const [size, setSize] = useState(30);
  useEffect(() => setSize(30), [tag]);
  const tags = GQL.useSiteTagsQuery({
    variables: {
      filter: { sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc, per_page: 16 },
      tag_filter: { scene_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
  });
  const scenes = GQL.useSiteScenesQuery({
    variables: {
      filter: { sort: "created_at", direction: GQL.SortDirectionEnum.Desc, per_page: size },
      scene_filter: tag ? { tags: { value: [tag], modifier: GQL.CriterionModifier.Includes, depth: 0 } } : undefined,
    },
    fetchPolicy: "cache-and-network",
  });
  const models = GQL.useSiteModelsQuery({
    skip: !!tag,
    variables: {
      filter: { sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc, per_page: 4 },
      performer_filter: female
        ? { gender: { value: GQL.GenderEnum.Female, modifier: GQL.CriterionModifier.Equals } }
        : undefined,
    },
  });

  const list = scenes.data?.findScenes.scenes ?? [];
  const total = scenes.data?.findScenes.count ?? 0;
  const stars = tag ? [] : models.data?.findPerformers.performers ?? [];

  // a model card after the 3rd scene, then after every 9th
  const cards: React.ReactNode[] = [];
  let star = 0;
  list.forEach((s, i) => {
    if ((i === 3 || (i > 3 && (i - 3) % 9 === 0)) && star < stars.length) {
      const m = stars[star++];
      cards.push(
        <Link key={`m-${m.id}`} to={`/site/model/${m.id}`} className="site-mosaic-card site-mosaic-model ar-model">
          {m.image_path ? <img src={m.image_path} alt="" loading="lazy" /> : <img alt="" />}
          <span className="site-bento-label">{t(female ? "Pornstar" : "Model")}</span>
          <div className="site-mosaic-info">
            <b>{m.name}</b>
            <small>{count(m.scene_count, "scene")}</small>
          </div>
        </Link>
      );
    }
    cards.push(<MosaicCard key={s.id} scene={s} shape={mosaicShapes[i % mosaicShapes.length]} />);
  });

  return (
    <div className="site-mosaic">
      <div className="site-mosaic-head">
        <h1>{t("Discover")}</h1>
        {total > 0 && <span>{count(total, "scene")}</span>}
      </div>
      <div className="site-mosaic-chips">
        <button type="button" className={tag === null ? "active" : ""} onClick={() => setTag(null)}>
          {t("All")}
        </button>
        {(tags.data?.findTags.tags ?? []).map((x) => (
          <button type="button" key={x.id} className={tag === x.id ? "active" : ""} onClick={() => setTag(x.id)}>
            {x.name}
          </button>
        ))}
      </div>
      {promo}
      {list.length === 0 && !scenes.loading ? (
        <div className="site-empty">{t("Nothing here yet.")}</div>
      ) : (
        <div className="site-mosaic-wall">{cards}</div>
      )}
      {list.length < total && (
        <button
          type="button"
          className="site-btn site-btn-ghost site-mosaic-more"
          disabled={scenes.loading}
          onClick={() => setSize(size + 30)}
        >
          {t("Load more")}
        </button>
      )}
    </div>
  );
};

// ---------------------------------------------------------------- Showcase

export const ShowcaseHero: React.FC<{ scenes: SiteScene[]; parts: IHeroParts }> = ({ scenes, parts }) => {
  const history = useHistory();
  const n = scenes.length;
  const { index, setIndex, setPaused, ended, failed } = useRotation(n, (i) => !!scenes[i]?.paths.preview);
  const touch = useRef<number | null>(null);
  const [videoOk, setVideoOk] = useState(true);
  useEffect(() => setVideoOk(true), [index]);
  if (n === 0) return null;
  const current = scenes[index];
  const go = (d: number) => setIndex((index + d + n) % n);
  const half = Math.floor(n / 2);

  return (
    <section
      className="site-show"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onTouchStart={(e) => {
        touch.current = e.touches[0].clientX;
      }}
      onTouchEnd={(e) => {
        if (touch.current === null) return;
        const dx = e.changedTouches[0].clientX - touch.current;
        touch.current = null;
        if (Math.abs(dx) > 40) go(dx < 0 ? 1 : -1);
      }}
    >
      <div
        className="site-show-glow"
        style={current.paths.screenshot ? { backgroundImage: `url("${current.paths.screenshot}")` } : undefined}
      />
      <div className="site-show-track">
        {scenes.map((s, i) => {
          // how far this card is from the middle one, going round
          const o = ((i - index + n + half) % n) - half;
          const a = Math.abs(o);
          return (
            <button
              type="button"
              key={s.id}
              className={`site-show-card ${o === 0 ? "center" : ""}`}
              style={{
                transform: `translateX(${o * 46}%) translateZ(${-a * 260}px) rotateY(${o * 38}deg) scale(${1 - a * 0.08})`,
                opacity: a > 2 ? 0 : 1,
                pointerEvents: a > 2 ? "none" : undefined,
                zIndex: 10 - a,
              }}
              aria-label={sceneTitle(s)}
              onClick={() => (o === 0 ? history.push(`/site/scene/${s.id}`) : setIndex(i))}
            >
              {s.paths.screenshot && <img src={s.paths.screenshot} alt="" />}
              {o === 0 && s.paths.preview && videoOk && (
                <FeaturedVideo
                  key={s.id}
                  src={s.paths.preview}
                  onEnded={ended}
                  onFailed={() => {
                    setVideoOk(false);
                    failed();
                  }}
                />
              )}
            </button>
          );
        })}
        {n > 1 && (
          <>
            <button type="button" className="site-show-arrow prev" onClick={() => go(-1)} aria-label={t("Previous")}>
              ‹
            </button>
            <button type="button" className="site-show-arrow next" onClick={() => go(1)} aria-label={t("Next")}>
              ›
            </button>
          </>
        )}
      </div>
      <div className="site-show-info">
        <parts.Text scene={current} />
      </div>
      {n > 1 && (
        <div className="site-show-dots">
          {scenes.map((s, i) => (
            <button
              type="button"
              key={s.id}
              className={i === index ? "active" : ""}
              onClick={() => setIndex(i)}
              aria-label={t("Show {title}", { title: sceneTitle(s) })}
            />
          ))}
        </div>
      )}
    </section>
  );
};

// ---------------------------------------------------------------- Editorial
// A magazine: a cover story, "In this issue" and features.

function issueLine(): string {
  const d = new Date();
  return d.toLocaleDateString(undefined, { month: "long", year: "numeric" });
}

export const EditorialHome: React.FC<{ scenes: SiteScene[]; parts: IHeroParts }> = ({ scenes, parts }) => {
  const history = useHistory();
  const latest = GQL.useSiteScenesQuery({
    variables: { filter: { sort: "created_at", direction: GQL.SortDirectionEnum.Desc, per_page: 9 } },
    fetchPolicy: "cache-and-network",
  });
  const cover = scenes[0];
  const shown = new Set(scenes.slice(0, 3).map((s) => s.id));
  const issue = (latest.data?.findScenes.scenes ?? []).filter((s) => !shown.has(s.id)).slice(0, 6);
  const features = scenes.slice(1, 4);
  if (!cover) return null;
  return (
    <div className="site-ed">
      <div className="site-ed-issue">
        <span>{t("The issue")}</span>
        <span>{issueLine()}</span>
      </div>
      <section className="site-ed-cover">
        <Link to={`/site/scene/${cover.id}`} className="site-ed-cover-pic">
          <parts.Slide scene={cover} active />
        </Link>
        <div className="site-ed-cover-text">
          <span className="site-ed-kicker">{t("Cover story")}</span>
          <h1>
            <Link to={`/site/scene/${cover.id}`}>{sceneTitle(cover)}</Link>
          </h1>
          {starring(cover, 3) && (
            <p className="site-ed-byline">
              {t("Starring")} {starring(cover, 3)}
            </p>
          )}
          {cover.details && <p className="site-ed-dek">{cover.details}</p>}
          <button
            type="button"
            className="site-btn site-btn-primary"
            onClick={() => history.push(`/site/scene/${cover.id}`)}
          >
            {t("▶ Watch now")}
          </button>
        </div>
      </section>
      {issue.length > 0 && (
        <section className="site-ed-index">
          <h2>{t("In this issue")}</h2>
          <ol>
            {issue.map((s, i) => (
              <li key={s.id}>
                <Link to={`/site/scene/${s.id}`}>
                  <span className="site-ed-num">{String(i + 1).padStart(2, "0")}</span>
                  <span>
                    <b>{sceneTitle(s)}</b>
                    <small>
                      {[starring(s), formatTime(s.files[0]?.duration)].filter(Boolean).join(" · ")}
                    </small>
                  </span>
                </Link>
              </li>
            ))}
          </ol>
        </section>
      )}
      {features.length > 0 && (
        <section className="site-ed-features">
          {features.map((s, i) => (
            <Link key={s.id} to={`/site/scene/${s.id}`} className={`site-ed-feature ${i === 0 ? "lead" : ""}`}>
              <span className="site-ed-feature-pic">
                {s.paths.screenshot && <img src={s.paths.screenshot} alt="" loading="lazy" />}
              </span>
              <span className="site-ed-kicker">{s.studio?.name ?? t("Feature")}</span>
              <b>{sceneTitle(s)}</b>
              {starring(s) && <small>{starring(s)}</small>}
            </Link>
          ))}
        </section>
      )}
    </div>
  );
};

// ---------------------------------------------------------------- Brutal
// Bold blocks, thick borders and hard shadows.

export const BrutalHome: React.FC<{ scenes: SiteScene[]; parts: IHeroParts }> = ({ scenes, parts }) => {
  const history = useHistory();
  const { index, setIndex, setPaused, ended, failed } = useRotation(scenes.length, (i) => !!scenes[i]?.paths.preview);
  const latest = GQL.useSiteScenesQuery({
    variables: { filter: { sort: "created_at", direction: GQL.SortDirectionEnum.Desc, per_page: 12 } },
    fetchPolicy: "cache-and-network",
  });
  if (scenes.length === 0) return null;
  const s = scenes[index];
  const badge = qualityBadge(s);
  const marquee = latest.data?.findScenes.scenes ?? [];
  return (
    <>
      <section className="site-brutal-hero" onMouseEnter={() => setPaused(true)} onMouseLeave={() => setPaused(false)}>
        <div className="site-brutal-block">
          <span className="site-brutal-sticker">{isNew(s) ? t("New") : t("Featured")}</span>
          <h1>{sceneTitle(s)}</h1>
          {starring(s, 3) && <p>{starring(s, 3)}</p>}
          <div className="site-brutal-actions">
            <button type="button" className="site-btn site-btn-primary" onClick={() => history.push(`/site/scene/${s.id}`)}>
              {t("▶ Watch now")}
            </button>
            {scenes.length > 1 && (
              <button type="button" className="site-btn site-btn-ghost" onClick={() => setIndex((index + 1) % scenes.length)}>
                {t("Next")} →
              </button>
            )}
          </div>
        </div>
        <Link to={`/site/scene/${s.id}`} className="site-brutal-pic">
          {scenes.map((x, i) => (
            <parts.Slide key={x.id} scene={x} active={i === index} onEnded={ended} onFailed={failed} />
          ))}
          {badge && <span className="site-brutal-sticker site-brutal-sticker-2">{badge}</span>}
          {s.files[0]?.duration ? <span className="site-brutal-sticker site-brutal-sticker-3">{formatTime(s.files[0].duration)}</span> : null}
        </Link>
      </section>
      {marquee.length > 0 && (
        <div className="site-brutal-marquee" aria-hidden="true">
          <div>
            {[...marquee, ...marquee].map((x, i) => (
              <Link key={`${x.id}-${i}`} to={`/site/scene/${x.id}`}>
                {sceneTitle(x)} <span>✦</span>
              </Link>
            ))}
          </div>
        </div>
      )}
    </>
  );
};

// ---------------------------------------------------------------- Swipe
// A deck of scenes: drag right (or ♥) to like, left (or ✕) to skip.

const SWIPED_KEY = "stasharr-swiped";

function swipedBefore(): Set<string> {
  try {
    return new Set(JSON.parse(sessionStorage.getItem(SWIPED_KEY) ?? "[]") as string[]);
  } catch {
    return new Set();
  }
}

function rememberSwiped(ids: Set<string>) {
  try {
    sessionStorage.setItem(SWIPED_KEY, JSON.stringify([...ids].slice(-300)));
  } catch {
    // private window: forgotten on reload
  }
}

export const SwipeDeck: React.FC = () => {
  const history = useHistory();
  const extras = GQL.useSiteHomeExtrasQuery({ fetchPolicy: "cache-and-network" });
  const trending = GQL.useSiteSceneListQuery({ variables: { kind: GQL.SiteSceneKind.Trending, per_page: 30 } });
  const latest = GQL.useSiteScenesQuery({
    variables: { filter: { sort: "random", direction: GQL.SortDirectionEnum.Desc, per_page: 30 } },
  });
  const [like] = GQL.useSiteToggleLikeMutation({ refetchQueries: ["SiteLiked"] });
  const [later] = GQL.useWatchLaterToggleMutation();
  const [gone, setGone] = useState<Set<string>>(swipedBefore);
  const [liked, setLiked] = useState<SiteScene[]>([]);
  const [drag, setDrag] = useState<{ x: number; y: number } | null>(null);
  const [leaving, setLeaving] = useState<"left" | "right" | null>(null);
  const start = useRef<{ x: number; y: number } | null>(null);
  const [saved, setSaved] = useState<string | null>(null);

  // the deck: picks for you, then trending, then a random mix
  const pool: SiteScene[] = [];
  const seen = new Set<string>();
  for (const s of [
    ...(extras.data?.recommendedScenes ?? []),
    ...(trending.data?.siteScenes.scenes ?? []),
    ...(latest.data?.findScenes.scenes ?? []),
  ]) {
    if (!seen.has(s.id) && !gone.has(s.id) && s.paths.screenshot) {
      seen.add(s.id);
      pool.push(s);
    }
  }
  const top = pool[0];
  const loading = extras.loading || trending.loading || latest.loading;

  const finish = (dir: "left" | "right") => {
    if (!top || leaving) return;
    setLeaving(dir);
    if (dir === "right") {
      setLiked((l) => [top, ...l].slice(0, 8));
      like({ variables: { scene_id: top.id } }).catch(() => undefined);
    }
    window.setTimeout(() => {
      setGone((g) => {
        const next = new Set<string>(g);
        next.add(top.id);
        rememberSwiped(next);
        return next;
      });
      setLeaving(null);
      setDrag(null);
    }, 260);
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement)?.closest("input, textarea, select")) return;
      if (e.key === "ArrowLeft") finish("left");
      if (e.key === "ArrowRight") finish("right");
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const dx = drag?.x ?? 0;
  const transform = leaving
    ? `translateX(${leaving === "right" ? 140 : -140}%) rotate(${leaving === "right" ? 24 : -24}deg)`
    : `translate(${dx}px, ${(drag?.y ?? 0) * 0.3}px) rotate(${dx / 18}deg)`;

  return (
    <section className="site-swipe">
      <div className="site-swipe-side">
        <h2>{t("Swipe to discover")}</h2>
        <p>{t("Drag right or tap ♥ to like a scene, left or ✕ to skip. Arrow keys work too.")}</p>
      </div>
      <div className="site-swipe-deck">
        {!top && (
          <div className="site-swipe-empty">
            {loading ? (
              t("Loading…")
            ) : (
              <>
                <b>{t("You've seen them all")}</b>
                <button
                  type="button"
                  className="site-btn site-btn-ghost"
                  onClick={() => {
                    const none = new Set<string>();
                    rememberSwiped(none);
                    setGone(none);
                  }}
                >
                  {t("Start again")}
                </button>
              </>
            )}
          </div>
        )}
        {pool
          .slice(0, 3)
          .reverse()
          .map((s) => {
            const depth = pool.indexOf(s);
            const isTop = depth === 0;
            return (
              <div
                key={s.id}
                className={`site-swipe-card ${isTop ? "top" : ""} ${drag && isTop ? "dragging" : ""}`}
                style={
                  isTop
                    ? { transform }
                    : { transform: `translateY(${depth * 14}px) scale(${1 - depth * 0.05})` }
                }
                onPointerDown={
                  isTop
                    ? (e) => {
                        start.current = { x: e.clientX, y: e.clientY };
                        e.currentTarget.setPointerCapture(e.pointerId);
                      }
                    : undefined
                }
                onPointerMove={
                  isTop
                    ? (e) => {
                        if (!start.current) return;
                        setDrag({ x: e.clientX - start.current.x, y: e.clientY - start.current.y });
                      }
                    : undefined
                }
                onPointerUp={
                  isTop
                    ? () => {
                        const moved = drag?.x ?? 0;
                        start.current = null;
                        if (moved > 110) finish("right");
                        else if (moved < -110) finish("left");
                        else if (Math.abs(moved) < 6 && Math.abs(drag?.y ?? 0) < 6) history.push(`/site/scene/${s.id}`);
                        else setDrag(null);
                      }
                    : undefined
                }
              >
                <img src={s.paths.screenshot ?? ""} alt="" draggable={false} />
                {isTop && s.paths.preview && <video src={s.paths.preview} autoPlay muted loop playsInline />}
                {isTop && (
                  <>
                    <span className="site-swipe-stamp like" style={{ opacity: Math.max(0, Math.min(1, dx / 110)) }}>
                      {t("Like")}
                    </span>
                    <span className="site-swipe-stamp nope" style={{ opacity: Math.max(0, Math.min(1, -dx / 110)) }}>
                      {t("Skip")}
                    </span>
                  </>
                )}
                <div className="site-swipe-info">
                  <b>{sceneTitle(s)}</b>
                  <small>
                    {[starring(s, 3), formatTime(s.files[0]?.duration), qualityBadge(s)].filter(Boolean).join(" · ")}
                  </small>
                </div>
              </div>
            );
          })}
        {top && (
          <div className="site-swipe-buttons">
            <button type="button" className="nope" onClick={() => finish("left")} aria-label={t("Skip")}>
              ✕
            </button>
            <button
              type="button"
              className="list"
              aria-label={t("My list")}
              onClick={async () => {
                try {
                  await later({ variables: { scene_id: top.id } });
                  setSaved(top.id);
                  window.setTimeout(() => setSaved(null), 1500);
                } catch {
                  // not saved
                }
              }}
            >
              {saved === top.id ? "✓" : "+"}
            </button>
            <button type="button" className="play" onClick={() => history.push(`/site/scene/${top.id}`)} aria-label={t("Watch")}>
              ▶
            </button>
            <button type="button" className="like" onClick={() => finish("right")} aria-label={t("Like")}>
              ♥
            </button>
          </div>
        )}
      </div>
      <div className="site-swipe-side site-swipe-liked">
        <h3>{t("Liked just now")}</h3>
        {liked.length === 0 ? (
          <p>{t("Scenes you like show up here.")}</p>
        ) : (
          liked.map((s) => (
            <Link key={s.id} to={`/site/scene/${s.id}`}>
              {s.paths.screenshot && <img src={s.paths.screenshot} alt="" />}
              <span>{sceneTitle(s)}</span>
            </Link>
          ))
        )}
      </div>
    </section>
  );
};

// ---------------------------------------------------------------- Orbit
// The featured scenes stand round a slowly turning ring, like a carousel
// on one fixed path: the one at the front plays its whole preview, and the
// ones going round the back are seen from behind, mirrored.

export const OrbitHero: React.FC<{ scenes: SiteScene[]; parts: IHeroParts }> = ({ scenes, parts }) => {
  const history = useHistory();
  const list = scenes;
  const n = list.length;
  // turns keep counting up, so going from the last back to the first
  // carries on round instead of spinning back
  const [step, setStep] = useState(0);
  const [paused, setPaused] = useState(false);
  const [videoOk, setVideoOk] = useState(true);
  const [cardW, setCardW] = useState(400);
  const [stageW, setStageW] = useState(1200);
  const [failed, setFailed] = useState(false);
  const stage = useRef<HTMLDivElement>(null);
  const drag = useRef<number | null>(null);

  // the ring's size follows the cards' size
  useEffect(() => {
    const el = stage.current;
    if (!el) return;
    const measure = () => {
      const c = el.querySelector(".site-orbit-card") as HTMLElement | null;
      if (c && c.offsetWidth) setCardW(c.offsetWidth);
      if (el.offsetWidth) setStageW(el.offsetWidth);
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [n]);

  const index = n ? ((step % n) + n) % n : 0;
  // the front scene moves on when its preview has played to the end; one
  // without a preview (or whose preview can't play) stays 8 seconds
  const waits = !!list[index]?.paths.preview && videoOk && !failed;
  useEffect(() => {
    if (n < 2 || paused) return;
    const timer = window.setTimeout(() => setStep((s) => s + 1), waits ? 180000 : 8000);
    return () => window.clearTimeout(timer);
  }, [step, paused, n, waits]);

  useEffect(() => {
    setVideoOk(true);
    setFailed(false);
  }, [step]);

  const pausedRef = useRef(paused);
  pausedRef.current = paused;

  if (n === 0) return null;
  const current = list[index];
  const angle = 360 / n;
  // wide: at least most of the way across the page, and far enough out that
  // neighbouring cards don't touch
  const fit = n < 3 ? cardW * 0.7 : cardW / 2 / Math.tan(Math.PI / n) + cardW * 0.2;
  const radius = Math.round(Math.max(fit, stageW * (stageW > 700 ? 0.46 : 0.6)));
  const go = (d: number) => setStep((s) => s + d);
  const pick = (i: number) => {
    let d = (((i - index) % n) + n) % n;
    if (d > n / 2) d -= n;
    setStep((s) => s + d);
  };

  return (
    <section
      className="site-orbit"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onKeyDown={(e) => {
        if (e.key === "ArrowLeft") go(-1);
        else if (e.key === "ArrowRight") go(1);
      }}
    >
      <div
        className="site-orbit-glow"
        style={current.paths.screenshot ? { backgroundImage: `url("${current.paths.screenshot}")` } : undefined}
      />
      <div
        ref={stage}
        className="site-orbit-stage"
        onPointerDown={(e) => {
          drag.current = e.clientX;
        }}
        onPointerUp={(e) => {
          if (drag.current === null) return;
          const dx = e.clientX - drag.current;
          drag.current = null;
          if (Math.abs(dx) > 40) go(dx < 0 ? 1 : -1);
        }}
        onPointerCancel={() => {
          drag.current = null;
        }}
      >
        <div className="site-orbit-tilt">
          <div
            className="site-orbit-ring"
            style={{ transform: `translateZ(${-radius}px) rotateY(${-step * angle}deg)` }}
          >
            {list.map((s, i) => {
              // where the card is now, from the front (0) round to the back (180)
              const rel = ((((i - step) * angle) % 360) + 540) % 360 - 180;
              const front = i === index;
              const depth = (Math.cos((rel * Math.PI) / 180) + 1) / 2; // 1 front, 0 back
              const behind = Math.abs(rel) > 90;
              return (
                <button
                  type="button"
                  key={s.id}
                  className={`site-orbit-card ${front ? "front" : ""} ${behind ? "behind" : ""}`}
                  style={{
                    // fixed on the ring, facing outwards: the ones at the back
                    // are seen from behind
                    transform: `rotateY(${i * angle}deg) translateZ(${radius}px) scale(${front ? 1.1 : 1})`,
                    filter: front ? undefined : `brightness(${(0.32 + depth * 0.43).toFixed(2)}) saturate(${(0.6 + depth * 0.3).toFixed(2)})`,
                  }}
                  aria-label={sceneTitle(s)}
                  onClick={() => (front ? history.push(`/site/scene/${s.id}`) : pick(i))}
                >
                  {s.paths.screenshot && <img src={s.paths.screenshot} alt="" draggable={false} />}
                  {front && s.paths.preview && videoOk && (
                    <FeaturedVideo
                      key={s.id}
                      src={s.paths.preview}
                      onEnded={(e) => {
                        if (pausedRef.current || n < 2) {
                          e.currentTarget.currentTime = 0;
                          e.currentTarget.play().catch(() => {});
                        } else {
                          setStep((x) => x + 1);
                        }
                      }}
                      onFailed={() => {
                        setVideoOk(false);
                        setFailed(true);
                      }}
                    />
                  )}
                  {front && <span className="site-orbit-play" aria-hidden="true">▶</span>}
                </button>
              );
            })}
          </div>
        </div>
        {n > 1 && (
          <>
            <button type="button" className="site-orbit-arrow prev" onClick={() => go(-1)} aria-label={t("Previous")}>
              ‹
            </button>
            <button type="button" className="site-orbit-arrow next" onClick={() => go(1)} aria-label={t("Next")}>
              ›
            </button>
          </>
        )}
      </div>
      <div className="site-orbit-floor" />
      <div className="site-orbit-info">
        <parts.Text scene={current} />
      </div>
      {n > 1 && (
        <div className="site-orbit-dots">
          {list.map((s, i) => (
            <button
              type="button"
              key={s.id}
              className={i === index ? "active" : ""}
              onClick={() => pick(i)}
              aria-label={t("Show {title}", { title: sceneTitle(s) })}
            />
          ))}
        </div>
      )}
    </section>
  );
};
