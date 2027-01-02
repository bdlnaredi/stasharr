import { SceneBadgePills } from "src/components/Shared/SceneRibbon";
import { SupercutButton } from "src/components/Stasharr/Supercut";
import React, { useEffect, useMemo, useRef, useState } from "react";
import { Link, useHistory, useLocation, useParams } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { ScenePlayer } from "src/components/ScenePlayer/ScenePlayer";
import { useHandOffToMini } from "./SiteMiniPlayer";
import {
  CategoryTile,
  Empty,
  Loading,
  ModelTile,
  MovieTile,
  Pager,
  Rail,
  SceneGrid,
  SceneTile,
  Section,
  SpotRow,
  StudioTile,
  ageFrom,
  formatDate,
  formatTime,
  resolutionBadge,
  sceneTitle,
  titleSize,
} from "./SiteCards";
import { useSite } from "./SiteContext";
import { FollowButton, LikeButton, SceneRating, SceneViews } from "./SiteWidgets";
import { SiteComments } from "./SiteComments";
import { count, t } from "./i18n";
import { LoopClip } from "src/components/Shared/LoopClip";
import { MomentsSection } from "./SiteMoments";
import { GalleriesRail } from "./SitePhotos";

function useQueryParams(): [URLSearchParams, (changes: Record<string, string | null>) => void] {
  const location = useLocation();
  const history = useHistory();
  const params = useMemo(() => new URLSearchParams(location.search), [location.search]);
  function set(changes: Record<string, string | null>) {
    const next = new URLSearchParams(location.search);
    for (const [k, v] of Object.entries(changes)) {
      if (v === null || v === "") next.delete(k);
      else next.set(k, v);
    }
    history.push({ pathname: location.pathname, search: next.toString() });
    window.scrollTo({ top: 0 });
  }
  return [params, set];
}

function pageParam(params: URLSearchParams): number {
  const p = Number.parseInt(params.get("page") ?? "1", 10);
  return Number.isNaN(p) || p < 1 ? 1 : p;
}

// ---------------------------------------------------------------- scene lists

interface ISortOption {
  id: string;
  label: string;
  // either a normal scene sort or a list counted across all users
  sort?: string;
  direction?: GQL.SortDirectionEnum;
  kind?: GQL.SiteSceneKind;
}

const allSorts: ISortOption[] = [
  { id: "latest", label: "Latest", sort: "created_at", direction: GQL.SortDirectionEnum.Desc },
  { id: "trending", label: "Trending", kind: GQL.SiteSceneKind.Trending },
  { id: "popular", label: "Most viewed", kind: GQL.SiteSceneKind.Popular },
  { id: "top", label: "Top rated", kind: GQL.SiteSceneKind.TopRated },
  { id: "release", label: "Release date", sort: "date", direction: GQL.SortDirectionEnum.Desc },
  { id: "longest", label: "Longest", sort: "duration", direction: GQL.SortDirectionEnum.Desc },
  { id: "random", label: "Random", sort: "random", direction: GQL.SortDirectionEnum.Asc },
];

const PER_PAGE = 24;

// A sortable, paged grid of scenes. Lists counted across all users are only
// offered when there is no filter.
const lengths: { id: string; label: string; f: GQL.IntCriterionInput }[] = [
  { id: "short", label: "Under 10 min", f: { value: 600, modifier: GQL.CriterionModifier.LessThan } },
  { id: "medium", label: "10–30 min", f: { value: 600, value2: 1800, modifier: GQL.CriterionModifier.Between } },
  { id: "long", label: "30–60 min", f: { value: 1800, value2: 3600, modifier: GQL.CriterionModifier.Between } },
  { id: "xlong", label: "Over 1 hour", f: { value: 3600, modifier: GQL.CriterionModifier.GreaterThan } },
];

const qualities: { id: string; label: string; f: GQL.ResolutionCriterionInput }[] = [
  { id: "4k", label: "4K", f: { value: GQL.ResolutionEnum.QuadHd, modifier: GQL.CriterionModifier.GreaterThan } },
  { id: "fhd", label: "1080p and up", f: { value: GQL.ResolutionEnum.StandardHd, modifier: GQL.CriterionModifier.GreaterThan } },
  { id: "hd", label: "720p and up", f: { value: GQL.ResolutionEnum.Standard, modifier: GQL.CriterionModifier.GreaterThan } },
];

// Category, length, quality and channel pickers above a scene list.
const SceneFilters: React.FC<{ hideCategory?: boolean; hideChannel?: boolean }> = ({
  hideCategory,
  hideChannel,
}) => {
  const [params, set] = useQueryParams();
  const { data } = GQL.useSiteFilterOptionsQuery({ fetchPolicy: "cache-first" });
  const tags = data?.findTags.tags ?? [];
  const studios = data?.findStudios.studios ?? [];
  const active = ["cat", "len", "res", "ch"].some((k) => params.get(k));

  function select(key: string, label: string, options: { id: string; label: string }[]) {
    return (
      <label className="site-filter">
        <span>{t(label)}</span>
        <select value={params.get(key) ?? ""} onChange={(e) => set({ [key]: e.currentTarget.value || null, page: null })}>
          <option value="">{t("Any")}</option>
          {options.map((o) => (
            <option key={o.id} value={o.id}>
              {t(o.label)}
            </option>
          ))}
        </select>
      </label>
    );
  }

  return (
    <div className="site-filters">
      {!hideCategory && select("cat", "Category", tags.map((tag) => ({ id: tag.id, label: tag.name })))}
      {select("len", "Length", lengths)}
      {select("res", "Quality", qualities)}
      {!hideChannel && select("ch", "Channel", studios.map((st) => ({ id: st.id, label: st.name })))}
      {active && (
        <button type="button" className="site-filter-clear" onClick={() => set({ cat: null, len: null, res: null, ch: null, page: null })}>
          {t("Clear filters")}
        </button>
      )}
    </div>
  );
};

function filtersFromParams(params: URLSearchParams, base?: GQL.SceneFilterType): GQL.SceneFilterType | undefined {
  const f: GQL.SceneFilterType = { ...(base ?? {}) };
  let any = !!base;
  const cat = params.get("cat");
  if (cat) {
    f.tags = { value: [cat], modifier: GQL.CriterionModifier.Includes, depth: 0 };
    any = true;
  }
  const len = lengths.find((l) => l.id === params.get("len"));
  if (len) {
    f.duration = len.f;
    any = true;
  }
  const res = qualities.find((r) => r.id === params.get("res"));
  if (res) {
    f.resolution = res.f;
    any = true;
  }
  const ch = params.get("ch");
  if (ch) {
    f.studios = { value: [ch], modifier: GQL.CriterionModifier.Includes, depth: -1 };
    any = true;
  }
  return any ? f : undefined;
}

// A sortable, filterable, paged grid of scenes. Lists counted across all
// users are only offered when nothing is filtered.
const SceneBrowser: React.FC<{
  sceneFilter?: GQL.SceneFilterType;
  q?: string;
  hideCategory?: boolean;
  hideChannel?: boolean;
}> = ({ sceneFilter, q, hideCategory, hideChannel }) => {
  const [params, set] = useQueryParams();
  const filter = filtersFromParams(params, sceneFilter);
  const sorts = filter || q ? allSorts.filter((s) => !s.kind) : allSorts;
  const current = sorts.find((s) => s.id === params.get("sort")) ?? sorts[0];
  const page = pageParam(params);
  const [seed] = useState(() => Math.floor(Math.random() * 1e8));

  const list = GQL.useSiteSceneListQuery({
    variables: { kind: current.kind ?? GQL.SiteSceneKind.Popular, page, per_page: PER_PAGE },
    skip: !current.kind,
  });
  const find = GQL.useSiteScenesQuery({
    variables: {
      filter: {
        q,
        page,
        per_page: PER_PAGE,
        sort: current.sort === "random" ? `random_${seed}` : current.sort,
        direction: current.direction,
      },
      scene_filter: filter,
    },
    skip: !!current.kind,
  });

  const loading = current.kind ? list.loading : find.loading;
  const scenes = (current.kind ? list.data?.siteScenes.scenes : find.data?.findScenes.scenes) ?? [];
  const total = (current.kind ? list.data?.siteScenes.count : find.data?.findScenes.count) ?? 0;

  return (
    <>
      <div className="site-toolbar">
        <div className="site-tabs">
          {sorts.map((s) => (
            <button
              type="button"
              key={s.id}
              className={s.id === current.id ? "active" : ""}
              onClick={() => set({ sort: s.id === sorts[0].id ? null : s.id, page: null })}
            >
              {t(s.label)}
            </button>
          ))}
        </div>
        <span className="site-count">{count(total, "scene")}</span>
      </div>
      <SceneFilters hideCategory={hideCategory} hideChannel={hideChannel} />
      {loading && scenes.length === 0 ? (
        <Loading />
      ) : scenes.length === 0 ? (
        <Empty text={t("No scenes match.")} />
      ) : (
        <SceneGrid scenes={scenes} offset={(page - 1) * PER_PAGE} />
      )}
      <Pager page={page} total={total} perPage={PER_PAGE} onPage={(p) => set({ page: String(p) })} />
    </>
  );
};

export const ScenesPage: React.FC = () => (
  <div className="site-page">
    <h1 className="site-page-title">{t("All scenes")}</h1>
    <SceneBrowser />
  </div>
);

export const SearchPage: React.FC = () => {
  const [params] = useQueryParams();
  const q = params.get("q") ?? "";
  const { config } = useSite();
  const models = GQL.useSiteModelsQuery({
    variables: {
      filter: { q, per_page: 12, sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc },
      performer_filter:
        config.models_gender === "FEMALE"
          ? { gender: { value: GQL.GenderEnum.Female, modifier: GQL.CriterionModifier.Equals } }
          : undefined,
    },
    skip: !q,
  });
  const found = models.data?.findPerformers.performers ?? [];
  const movies = GQL.useSiteMoviesQuery({
    variables: { filter: { q, per_page: 12, sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc } },
    skip: !q,
  });
  const channels = GQL.useSiteStudiosQuery({
    variables: {
      filter: { q, per_page: 12, sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc },
      studio_filter: { scene_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
    skip: !q,
  });
  const foundMovies = movies.data?.findGroups.groups ?? [];
  const foundChannels = channels.data?.findStudios.studios ?? [];
  return (
    <div className="site-page">
      <h1 className="site-page-title">
        {t("Results for")} <em>“{q}”</em>
      </h1>
      {found.length > 0 && (
        <Section title={t(config.models_gender === "FEMALE" ? "Pornstars" : "Models")}>
          <Rail>
            {found.map((m) => (
              <ModelTile key={m.id} model={m} />
            ))}
          </Rail>
        </Section>
      )}
      {foundMovies.length > 0 && (
        <Section title={t("Movies")}>
          <Rail>
            {foundMovies.map((m) => (
              <MovieTile key={m.id} movie={m} />
            ))}
          </Rail>
        </Section>
      )}
      {foundChannels.length > 0 && (
        <Section title={t("Channels")}>
          <Rail>
            {foundChannels.map((c) => (
              <StudioTile key={c.id} studio={c} />
            ))}
          </Rail>
        </Section>
      )}
      {q && <GalleriesRail title={t("Photos")} q={q} />}
      <MomentsSection q={q} />
      <SceneBrowser q={q} />
    </div>
  );
};

// ---------------------------------------------------------------- scene page

// Shown when a scene ends: plays the next one after a countdown.
const UpNext: React.FC<{ next: GQL.SiteSceneCardFragment; onCancel: () => void }> = ({ next, onCancel }) => {
  const history = useHistory();
  const [left, setLeft] = useState(8);
  useEffect(() => {
    if (left <= 0) {
      history.push(`/site/scene/${next.id}`);
      return;
    }
    const timer = window.setTimeout(() => setLeft(left - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [left, next.id, history]);
  return (
    <div className="site-upnext">
      {next.paths.screenshot && <img src={next.paths.screenshot} alt="" />}
      <div className="site-upnext-text">
        <span className="site-kicker">{t("Up next in {n}s", { n: left })}</span>
        <b>{sceneTitle(next)}</b>
        <div>
          <button type="button" className="site-btn site-btn-primary" onClick={() => history.push(`/site/scene/${next.id}`)}>
            {t("▶ Play now")}
          </button>{" "}
          <button type="button" className="site-btn site-btn-ghost" onClick={onCancel}>
            {t("Cancel")}
          </button>
        </div>
      </div>
    </div>
  );
};

function readTheatre(): boolean {
  try {
    return localStorage.getItem("stasharr-site-theatre") === "1";
  } catch {
    return false;
  }
}

function saveTheatre(on: boolean) {
  try {
    localStorage.setItem("stasharr-site-theatre", on ? "1" : "0");
  } catch {
    // private window: not remembered
  }
}

export const ScenePage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const { layout } = useSite();
  const location = useLocation();
  const { data, loading } = GQL.useFindSceneQuery({ variables: { id } });
  const similar = GQL.useSiteSimilarQuery({ variables: { scene_id: id } });
  const [toggle] = GQL.useWatchLaterToggleMutation({ refetchQueries: ["SiteMyList"] });
  const list = GQL.useScenePlaylistsQuery({ variables: { id }, fetchPolicy: "cache-and-network" });
  const [inList, setInList] = useState(false);
  const [ended, setEnded] = useState(false);
  const [theatre, setTheatre] = useState(readTheatre);
  const seek = useRef<(value: number) => void>();
  useEffect(() => setInList(!!list.data?.findScene?.in_watch_later), [list.data]);
  useEffect(() => setEnded(false), [id]);
  const scene = data?.findScene;

  const movie = scene?.groups[0]?.group;
  const fromMovie = GQL.useSiteScenesQuery({
    variables: {
      filter: { per_page: 13, sort: "group_scene_number", direction: GQL.SortDirectionEnum.Asc },
      scene_filter: movie
        ? { groups: { value: [movie.id], modifier: GQL.CriterionModifier.Includes, depth: 0 } }
        : undefined,
    },
    skip: !movie,
  });

  const mainModel = scene?.performers.find((p) => p.gender !== GQL.GenderEnum.Male) ?? scene?.performers[0];
  const more = GQL.useSiteScenesQuery({
    variables: {
      filter: { per_page: 9, sort: "random", direction: GQL.SortDirectionEnum.Asc },
      scene_filter: mainModel
        ? { performers: { value: [mainModel.id], modifier: GQL.CriterionModifier.Includes } }
        : undefined,
    },
    skip: !mainModel,
  });

  useEffect(() => window.scrollTo({ top: 0 }), [id]);

  // leaving while it plays hands the scene to the mini-player
  useHandOffToMini(scene ?? undefined);

  // ?t= starts at a time, for example from a reel
  const startAt = useMemo(() => {
    const at = Number(new URLSearchParams(location.search).get("t"));
    return Number.isFinite(at) && at > 0 ? at : null;
  }, [location.search]);

  const initial = useMemo(() => {
    if (startAt) return startAt;
    const resume = scene?.resume_time ?? 0;
    const duration = scene?.files[0]?.duration ?? 0;
    return resume > 10 && resume < duration - 30 ? resume : 0;
  }, [scene, startAt]);

  if (loading && !scene) return <Loading />;
  if (!scene) {
    return (
      <div className="site-page">
        <Empty text={t("This scene is not available.")} />
      </div>
    );
  }

  const models = scene.performers.filter((p) => p.gender !== GQL.GenderEnum.Male);
  const others = scene.performers.filter((p) => p.gender === GQL.GenderEnum.Male);
  const moreScenes = (more.data?.findScenes.scenes ?? []).filter((s) => s.id !== scene.id).slice(0, 8);
  const movieScenes = (fromMovie.data?.findScenes.scenes ?? []).filter((s) => s.id !== scene.id).slice(0, 12);
  const similarScenes = similar.data?.findSimilarScenes ?? [];
  const next = similarScenes[0] ?? moreScenes[0];
  const f = scene.files[0];
  const badge = f ? resolutionBadge(f.width, f.height) : null;
  const chapters = [...scene.scene_markers].sort((a, b) => a.seconds - b.seconds);
  const duration = f?.duration ?? 0;

  function jump(seconds: number) {
    seek.current?.(seconds);
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  return (
    <div className={`site-scene-page ${theatre ? "theatre" : ""}`}>
      {/* Showcase and Immersive light the page with the scene's picture */}
      {scene.paths.screenshot && (
        <div className="site-scene-ambient" style={{ backgroundImage: `url("${scene.paths.screenshot}")` }} />
      )}
      <div className="site-player">
        <ScenePlayer
          key={scene.id}
          scene={scene}
          hideScrubberOverride
          autoplay
          permitLoop={false}
          chromecast
          initialTimestamp={initial}
          sendSetTimestamp={(fn) => {
            seek.current = fn;
          }}
          onComplete={() => setEnded(true)}
          onNext={() => next && setEnded(true)}
          onPrevious={() => {}}
        />
        {ended && next && <UpNext next={next} onCancel={() => setEnded(false)} />}
      </div>

      {chapters.length > 0 && duration > 0 && (
        <div className="site-chapters">
          <div className="site-chapter-bar">
            {chapters.map((c) => (
              <button
                type="button"
                key={c.id}
                style={{ left: `${Math.min(100, (c.seconds / duration) * 100)}%` }}
                title={`${formatTime(c.seconds)} ${c.title || c.primary_tag.name}`}
                onClick={() => jump(c.seconds)}
              />
            ))}
          </div>
          <div className="site-chapter-list">
            {chapters.map((c) => (
              <button type="button" key={c.id} className="site-chip" onClick={() => jump(c.seconds)}>
                <b>{formatTime(c.seconds) || "0:00"}</b> {c.title || c.primary_tag.name}
              </button>
            ))}
          </div>
        </div>
      )}

      <div className="site-page site-scene-layout">
        <div className="site-scene-main">
        <div className="site-scene-body">
        <div className="site-scene-header">
          <div className="site-scene-header-main">
            {scene.studio && (
              <Link to={`/site/studio/${scene.studio.id}`} className="site-kicker">
                {scene.studio.name}
              </Link>
            )}
            <h1 className={titleSize(sceneTitle(scene))}>
              {sceneTitle(scene)}
              <SceneBadgePills badges={scene.stasharr_badges} />
            </h1>
            <div className="site-hero-meta">
              {scene.date && <span>{formatDate(scene.date)}</span>}
              {f?.duration ? <span>{formatTime(f.duration)}</span> : null}
              {badge && <span className="site-badge">{badge}</span>}
              <SceneViews sceneID={scene.id} />
            </div>
            <SceneRating sceneID={scene.id} />
          </div>
          <div className="site-scene-actions">
            <LikeButton sceneID={scene.id} />
            <button
              type="button"
              className="site-btn site-btn-ghost"
              onClick={async () => {
                try {
                  const res = await toggle({ variables: { scene_id: scene.id } });
                  setInList(!!res.data?.watchLaterToggle);
                } catch {
                  // ignore
                }
              }}
            >
              {inList ? t("✓ In my list") : t("+ My list")}
            </button>
            <button
              type="button"
              className="site-btn site-btn-ghost site-theatre-btn"
              onClick={() => {
                saveTheatre(!theatre);
                setTheatre(!theatre);
              }}
            >
              {theatre ? t("▣ Normal view") : t("▭ Theatre mode")}
            </button>
          </div>
        </div>

        {scene.groups.length > 0 && (
          <div className="site-part-of">
            {scene.groups.map((g) => (
              <Link key={g.group.id} to={`/site/movie/${g.group.id}`} className="site-part-of-item">
                {g.group.front_image_path && !g.group.front_image_path.includes("default=true") && (
                  <img src={g.group.front_image_path} alt="" loading="lazy" />
                )}
                <span>
                  <small>{t("Part of")}</small>
                  <b>{g.group.name}</b>
                  {g.scene_index ? <small>{t("Scene {n}", { n: g.scene_index })}</small> : null}
                </span>
              </Link>
            ))}
          </div>
        )}

        {scene.performers.length > 0 && (
          <div className="site-cast">
            {[...models, ...others].map((p) => (
              <Link key={p.id} to={`/site/model/${p.id}`} className="site-cast-item">
                <span className="site-cast-photo">
                  {p.image_path && <img src={p.image_path} alt="" loading="lazy" />}
                </span>
                <span>{p.name}</span>
              </Link>
            ))}
          </div>
        )}

        {scene.details && <p className="site-scene-details">{scene.details}</p>}

        {scene.tags.length > 0 && (
          <div className="site-tag-list">
            {scene.tags.map((tag) => (
              <Link key={tag.id} to={`/site/category/${tag.id}`} className="site-chip">
                {tag.name}
              </Link>
            ))}
          </div>
        )}
        </div>

        <SiteComments key={scene.id} sceneID={scene.id} />

        <GalleriesRail
          title={t("Photos from this scene")}
          filter={{ scenes: { value: [scene.id], modifier: GQL.CriterionModifier.Includes } }}
        />

        {movie && movieScenes.length > 0 && (
          <Section title={t("More from {name}", { name: movie.name })} link={`/site/movie/${movie.id}`}>
            <SceneGrid scenes={movieScenes} />
          </Section>
        )}

        {moreScenes.length > 0 && mainModel && (
          <Section title={t("More of {name}", { name: mainModel.name })} link={`/site/model/${mainModel.id}`}>
            <SceneGrid scenes={moreScenes} />
          </Section>
        )}

        {similarScenes.length > 0 && layout.id !== "spotlight" && (
          <Section title={t("You may also like")}>
            {layout.id === "mosaic" ? (
              <SceneGrid scenes={similarScenes} />
            ) : (
              <Rail>
                {similarScenes.map((s) => (
                  <SceneTile key={s.id} scene={s} />
                ))}
              </Rail>
            )}
          </Section>
        )}
        </div>
        {/* Spotlight: a numbered list of what to watch next beside the page */}
        {layout.id === "spotlight" && similarScenes.length > 0 && (
          <aside className="site-scene-aside">
            <h3>{t("You may also like")}</h3>
            {similarScenes.slice(0, 12).map((s, i) => (
              <SpotRow key={s.id} scene={s} n={i + 1} />
            ))}
          </aside>
        )}
      </div>
    </div>
  );
};

// ---------------------------------------------------------------- models

const modelSorts = [
  { id: "popular", label: "Most scenes", sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc },
  { id: "rating", label: "Top rated", sort: "rating", direction: GQL.SortDirectionEnum.Desc },
  { id: "new", label: "Newest", sort: "created_at", direction: GQL.SortDirectionEnum.Desc },
  { id: "name", label: "A–Z", sort: "name", direction: GQL.SortDirectionEnum.Asc },
];

export const ModelsPage: React.FC = () => {
  const { config } = useSite();
  const [params, set] = useQueryParams();
  const current = modelSorts.find((s) => s.id === params.get("sort")) ?? modelSorts[0];
  const page = pageParam(params);
  const letter = params.get("letter") ?? "";
  const per = 36;

  const filter: GQL.PerformerFilterType = {
    scene_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan },
  };
  if (config.models_gender === "FEMALE") {
    filter.gender = { value: GQL.GenderEnum.Female, modifier: GQL.CriterionModifier.Equals };
  }
  if (letter) {
    filter.name = { value: `^${letter}`, modifier: GQL.CriterionModifier.MatchesRegex };
  }

  const { data, loading } = GQL.useSiteModelsQuery({
    variables: {
      filter: { page, per_page: per, sort: current.sort, direction: current.direction },
      performer_filter: filter,
    },
  });
  const models = data?.findPerformers.performers ?? [];
  const total = data?.findPerformers.count ?? 0;

  return (
    <div className="site-page">
      <h1 className="site-page-title">{t(config.models_gender === "FEMALE" ? "Pornstars" : "Models")}</h1>
      <div className="site-toolbar">
        <div className="site-tabs">
          {modelSorts.map((s) => (
            <button
              type="button"
              key={s.id}
              className={s.id === current.id ? "active" : ""}
              onClick={() => set({ sort: s.id === "popular" ? null : s.id, page: null })}
            >
              {t(s.label)}
            </button>
          ))}
        </div>
        <span className="site-count">{count(total, "model")}</span>
      </div>
      <div className="site-letters">
        <button type="button" className={!letter ? "active" : ""} onClick={() => set({ letter: null, page: null })}>
          {t("All")}
        </button>
        {"ABCDEFGHIJKLMNOPQRSTUVWXYZ".split("").map((l) => (
          <button
            type="button"
            key={l}
            className={letter === l ? "active" : ""}
            onClick={() => set({ letter: l, page: null })}
          >
            {l}
          </button>
        ))}
      </div>
      {loading && models.length === 0 ? (
        <Loading />
      ) : models.length === 0 ? (
        <Empty text={t("No models found.")} />
      ) : (
        <div className="site-model-grid">
          {models.map((m) => (
            <ModelTile key={m.id} model={m} />
          ))}
        </div>
      )}
      <Pager page={page} total={total} perPage={per} onPage={(p) => set({ page: String(p) })} />
    </div>
  );
};

function heightText(cm?: number | null): string | null {
  if (!cm) return null;
  const inches = Math.round(cm / 2.54);
  return `${cm} cm (${Math.floor(inches / 12)}′${inches % 12}″)`;
}

export const ModelPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const { data, loading } = GQL.useSiteModelQuery({ variables: { id } });
  const popular = GQL.useSiteSceneListQuery({
    variables: { kind: GQL.SiteSceneKind.Popular, per_page: 8, performer_id: id },
  });
  const costars = GQL.useSiteCoStarsQuery({ variables: { performer_id: id } });
  const m = data?.findPerformer;
  const filter = useMemo<GQL.SceneFilterType>(
    () => ({ performers: { value: [id], modifier: GQL.CriterionModifier.Includes } }),
    [id]
  );

  if (loading && !m) return <Loading />;
  if (!m) {
    return (
      <div className="site-page">
        <Empty text={t("This model is not available.")} />
      </div>
    );
  }

  const age = ageFrom(m.birthdate);
  const facts: [string, string | null | undefined][] = [
    ["Age", age ? String(age) : null],
    ["From", m.country],
    ["Ethnicity", m.ethnicity],
    ["Hair", m.hair_color],
    ["Eyes", m.eye_color],
    ["Height", heightText(m.height_cm)],
    ["Measurements", m.measurements],
    ["Career", m.career_start ? `${m.career_start}${m.career_end ? ` – ${m.career_end}` : ` – ${t("now")}`}` : null],
    ["Tattoos", m.tattoos],
    ["Piercings", m.piercings],
  ];
  const popularScenes = popular.data?.siteScenes.scenes ?? [];
  // a wide picture from her most watched scene makes the cover
  const cover = popularScenes.find((s) => s.paths.screenshot)?.paths.screenshot ?? m.image_path;
  const costarList = costars.data?.siteCoStars ?? [];

  return (
    <div className="site-model-page">
      <div className="site-model-hero">
        {cover && <div className="site-model-cover" style={{ backgroundImage: `url("${cover}")` }} />}
        <div className="site-model-cover-shade" />
        <div className="site-page site-model-hero-inner">
          <div className="site-model-hero-photo">{m.image_path && <img src={m.image_path} alt={m.name} />}</div>
          <div className="site-model-hero-text">
            <span className="site-kicker">{t(m.gender === GQL.GenderEnum.Female ? "Pornstar" : "Model")}</span>
            <h1>{m.name}</h1>
            {m.alias_list.length > 0 && <div className="site-model-aliases">{t("Also known as {names}", { names: m.alias_list.slice(0, 5).join(", ") })}</div>}
            <div className="site-model-stat">
              <strong>{count(m.scene_count, "scene")}</strong>
            </div>
            <FollowButton performerID={m.id} following={!!m.site_favorite} />
            {m.scene_count > 0 && (
              <SupercutButton
                performerId={m.id}
                name={m.name}
                label={t("Best of")}
                sceneLink={(id, at) => `/site/scene/${id}?t=${at}`}
              />
            )}
            <dl className="site-facts">
              {facts
                .filter(([, v]) => !!v)
                .map(([k, v]) => (
                  <React.Fragment key={k}>
                    <dt>{t(k)}</dt>
                    <dd>{v}</dd>
                  </React.Fragment>
                ))}
            </dl>
            {m.details && <p className="site-model-bio">{m.details}</p>}
          </div>
        </div>
      </div>
      <div className="site-page">
        {popularScenes.length > 1 && (
          <Section title={t("Most popular scenes")}>
            <Rail>
              {popularScenes.map((s) => (
                <SceneTile key={s.id} scene={s} />
              ))}
            </Rail>
          </Section>
        )}
        {costarList.length > 0 && (
          <Section title={t("Frequently seen with")} className="site-section-models">
            <Rail>
              {costarList.map((c) => (
                <Link key={c.performer.id} to={`/site/model/${c.performer.id}`} className="site-model-tile">
                  <div className="site-model-photo">
                    {c.performer.image_path && <img src={c.performer.image_path} alt="" loading="lazy" />}
                  </div>
                  <div className="site-model-name">{c.performer.name}</div>
                  <div className="site-model-meta">
                    {count(c.scenes, "together")}
                  </div>
                </Link>
              ))}
            </Rail>
          </Section>
        )}
        <GalleriesRail
          title={t("Photos of {name}", { name: m.name })}
          filter={{ performers: { value: [m.id], modifier: GQL.CriterionModifier.Includes } }}
        />
        <h2 className="site-page-subtitle">{t("All scenes with {name}", { name: m.name })}</h2>
        <SceneBrowser sceneFilter={filter} />
      </div>
    </div>
  );
};

// ---------------------------------------------------------------- channels

export const ChannelsPage: React.FC = () => {
  const [params, set] = useQueryParams();
  const page = pageParam(params);
  const per = 36;
  const { data, loading } = GQL.useSiteStudiosQuery({
    variables: {
      filter: { page, per_page: per, sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc },
      studio_filter: { scene_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
  });
  const studios = data?.findStudios.studios ?? [];
  return (
    <div className="site-page">
      <h1 className="site-page-title">{t("Channels")}</h1>
      {loading && studios.length === 0 ? (
        <Loading />
      ) : (
        <div className="site-studio-grid">
          {studios.map((s) => (
            <StudioTile key={s.id} studio={s} />
          ))}
        </div>
      )}
      <Pager page={page} total={data?.findStudios.count ?? 0} perPage={per} onPage={(p) => set({ page: String(p) })} />
    </div>
  );
};

export const ChannelPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const { data } = GQL.useSiteStudioQuery({ variables: { id } });
  const s = data?.findStudio;
  const filter = useMemo<GQL.SceneFilterType>(
    () => ({ studios: { value: [id], modifier: GQL.CriterionModifier.Includes, depth: -1 } }),
    [id]
  );
  const hasLogo = s?.image_path && !s.image_path.includes("default=true");
  return (
    <div className="site-page">
      <div className="site-channel-head">
        {hasLogo && <img src={s!.image_path!} alt="" />}
        <div>
          <span className="site-kicker">{t("Channel")}</span>
          <h1>{s?.name ?? ""}</h1>
          {s?.details && <p>{s.details}</p>}
        </div>
      </div>
      <SceneBrowser sceneFilter={filter} hideChannel />
    </div>
  );
};

// ---------------------------------------------------------------- movies

const movieSorts = [
  { id: "new", label: "Newest", sort: "date", direction: GQL.SortDirectionEnum.Desc },
  { id: "popular", label: "Most scenes", sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc },
  { id: "name", label: "A–Z", sort: "name", direction: GQL.SortDirectionEnum.Asc },
];

export const MoviesPage: React.FC = () => {
  const [params, set] = useQueryParams();
  const current = movieSorts.find((s) => s.id === params.get("sort")) ?? movieSorts[0];
  const page = pageParam(params);
  const per = 36;
  const { data, loading } = GQL.useSiteMoviesQuery({
    variables: {
      filter: { page, per_page: per, sort: current.sort, direction: current.direction },
      group_filter: { scene_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
  });
  const movies = data?.findGroups.groups ?? [];
  const total = data?.findGroups.count ?? 0;
  return (
    <div className="site-page">
      <h1 className="site-page-title">{t("Movies")}</h1>
      <div className="site-toolbar">
        <div className="site-tabs">
          {movieSorts.map((s) => (
            <button
              type="button"
              key={s.id}
              className={s.id === current.id ? "active" : ""}
              onClick={() => set({ sort: s.id === movieSorts[0].id ? null : s.id, page: null })}
            >
              {t(s.label)}
            </button>
          ))}
        </div>
      </div>
      {loading && movies.length === 0 ? (
        <Loading />
      ) : movies.length === 0 ? (
        <Empty text={t("No movies yet.")} />
      ) : (
        <div className="site-movie-grid">
          {movies.map((m) => (
            <MovieTile key={m.id} movie={m} />
          ))}
        </div>
      )}
      <Pager page={page} total={total} perPage={per} onPage={(p) => set({ page: String(p) })} />
    </div>
  );
};

export const MoviePage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const [params, set] = useQueryParams();
  const page = pageParam(params);
  const { data, loading } = GQL.useSiteMovieQuery({ variables: { id } });
  const scenes = GQL.useSiteScenesQuery({
    variables: {
      // in the movie's own order
      filter: { page, per_page: PER_PAGE, sort: "group_scene_number", direction: GQL.SortDirectionEnum.Asc },
      scene_filter: { groups: { value: [id], modifier: GQL.CriterionModifier.Includes, depth: 0 } },
    },
  });
  useEffect(() => window.scrollTo({ top: 0 }), [id]);
  const m = data?.findGroup;
  if (loading && !m) return <Loading />;
  if (!m) {
    return (
      <div className="site-page">
        <Empty text={t("This scene is not available.")} />
      </div>
    );
  }
  const hasCover = m.front_image_path && !m.front_image_path.includes("default=true");
  const list = scenes.data?.findScenes.scenes ?? [];
  const meta = [
    m.date ? formatDate(m.date) : null,
    m.duration ? formatTime(m.duration) : null,
    count(m.scene_count, "scene"),
  ].filter(Boolean);
  return (
    <div className="site-page">
      <div className="site-movie-head">
        {hasCover && <img className="site-movie-poster" src={m.front_image_path!} alt="" />}
        <div>
          {m.studio ? (
            <Link to={`/site/studio/${m.studio.id}`} className="site-kicker">
              {m.studio.name}
            </Link>
          ) : (
            <span className="site-kicker">{t("Movie")}</span>
          )}
          <h1>{m.name}</h1>
          <div className="site-hero-meta">
            {meta.map((x) => (
              <span key={x as string}>{x}</span>
            ))}
          </div>
          {m.director && <p className="site-movie-director">{t("Directed by {name}", { name: m.director })}</p>}
          {m.synopsis && <p className="site-scene-details">{m.synopsis}</p>}
          {m.tags.length > 0 && (
            <div className="site-tag-list">
              {m.tags.map((tag) => (
                <Link key={tag.id} to={`/site/category/${tag.id}`} className="site-chip">
                  {tag.name}
                </Link>
              ))}
            </div>
          )}
        </div>
      </div>
      <Section title={t("Scenes in this movie")}>
        {scenes.loading && list.length === 0 ? (
          <Loading />
        ) : list.length === 0 ? (
          <Empty text={t("No scenes here yet.")} />
        ) : (
          <SceneGrid scenes={list} offset={(page - 1) * PER_PAGE} />
        )}
      </Section>
      <Pager
        page={page}
        total={scenes.data?.findScenes.count ?? 0}
        perPage={PER_PAGE}
        onPage={(p) => set({ page: String(p) })}
      />
    </div>
  );
};

// ---------------------------------------------------------------- categories

export const CategoriesPage: React.FC = () => {
  const [params, set] = useQueryParams();
  const page = pageParam(params);
  const per = 48;
  const { data, loading } = GQL.useSiteTagsQuery({
    variables: {
      filter: { page, per_page: per, sort: "scenes_count", direction: GQL.SortDirectionEnum.Desc },
      tag_filter: { scene_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
  });
  const tags = data?.findTags.tags ?? [];
  return (
    <div className="site-page">
      <h1 className="site-page-title">{t("Categories")}</h1>
      {loading && tags.length === 0 ? (
        <Loading />
      ) : (
        <div className="site-category-grid site-category-grid-all">
          {tags.map((tag) => (
            <CategoryTile key={tag.id} tag={tag} />
          ))}
        </div>
      )}
      <Pager page={page} total={data?.findTags.count ?? 0} perPage={per} onPage={(p) => set({ page: String(p) })} />
    </div>
  );
};

export const CategoryPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const { data } = GQL.useSiteTagQuery({ variables: { id } });
  const tag = data?.findTag;
  const filter = useMemo<GQL.SceneFilterType>(
    () => ({ tags: { value: [id], modifier: GQL.CriterionModifier.Includes, depth: 0 } }),
    [id]
  );
  const ownImage = tag?.image_path && !tag.image_path.includes("default=true");
  return (
    <div className="site-page">
      {tag?.clip && !ownImage && (
        <div className="site-category-banner">
          <LoopClip video={tag.clip.video} still={tag.clip.still} />
        </div>
      )}
      <span className="site-kicker">{t("Category")}</span>
      <h1 className="site-page-title">{tag?.name ?? ""}</h1>
      {tag?.description && <p className="site-lead">{tag.description}</p>}
      <SceneBrowser sceneFilter={filter} hideCategory />
    </div>
  );
};

// ---------------------------------------------------------------- my list

export const MyListPage: React.FC = () => {
  const lists = GQL.useSiteMyListQuery({ fetchPolicy: "cache-and-network" });
  const extras = GQL.useSiteHomeExtrasQuery({ fetchPolicy: "cache-and-network" });
  const liked = GQL.useSiteLikedQuery({ variables: { per_page: 48 }, fetchPolicy: "cache-and-network" });
  const favs = GQL.useSiteFavoriteModelsQuery({ fetchPolicy: "cache-and-network" });
  const fromFavs = GQL.useSiteFromFavoritesQuery({ variables: { per_page: 12 }, fetchPolicy: "cache-and-network" });
  const later = lists.data?.findPlaylists.find((p) => p.watch_later)?.scenes ?? [];
  const cont = extras.data?.continueWatching ?? [];
  const likedScenes = liked.data?.siteLikedScenes.scenes ?? [];
  const favModels = favs.data?.siteFavoriteModels ?? [];
  const newFromFavs = fromFavs.data?.siteFromFavorites.scenes ?? [];

  if (lists.loading && !lists.data) return <Loading />;

  return (
    <div className="site-page">
      <h1 className="site-page-title">{t("My list")}</h1>
      {cont.length > 0 && (
        <Section title={t("Continue watching")}>
          <Rail>
            {cont.map((s) => (
              <SceneTile key={s.id} scene={s} />
            ))}
          </Rail>
        </Section>
      )}
      <Section title={t("Favourite pornstars")} className="site-section-models">
        {favModels.length === 0 ? (
          <Empty text={t("Tap “Add to favourites” on a model's page to follow her.")} />
        ) : (
          <Rail>
            {favModels.map((m) => (
              <ModelTile key={m.id} model={m} />
            ))}
          </Rail>
        )}
      </Section>
      {newFromFavs.length > 0 && (
        <Section title={t("New from your favourites")}>
          <Rail>
            {newFromFavs.map((s) => (
              <SceneTile key={s.id} scene={s} />
            ))}
          </Rail>
        </Section>
      )}
      <Section title={t("Saved for later")}>
        {later.length === 0 ? <Empty text={t("Nothing saved yet. Tap “+ My list” on any scene.")} /> : <SceneGrid scenes={later} />}
      </Section>
      <Section title={t("Liked scenes")}>
        {likedScenes.length === 0 ? <Empty text={t("Tap the heart on a scene to like it.")} /> : <SceneGrid scenes={likedScenes} />}
      </Section>
      <PlaylistsSection mine={(lists.data?.findPlaylists ?? []).filter((p) => !p.watch_later)} />
    </div>
  );
};

// your own playlists (with who can see them) and the ones others share
const PlaylistsSection: React.FC<{
  mine: GQL.SiteMyListQuery["findPlaylists"];
}> = ({ mine }) => {
  const shared = GQL.useSiteSharedPlaylistsQuery({ fetchPolicy: "cache-and-network" });
  const [update] = GQL.usePlaylistUpdateMutation({ refetchQueries: ["SiteMyList"] });
  const others = shared.data?.sharedPlaylists ?? [];
  if (mine.length === 0 && others.length === 0) return null;
  return (
    <>
      {mine.length > 0 && (
        <Section title={t("Your playlists")}>
          <div className="site-playlist-list">
            {mine.map((p) => (
              <div key={p.id} className="site-playlist-row">
                <Link to={`/site/playlist/${p.id}`}>{p.name}</Link>
                <span className="site-muted">{count(p.scene_count, "scene")}</span>
                <select
                  value={p.sharing}
                  aria-label={t("Who can see it")}
                  onChange={(e) => update({ variables: { input: { id: p.id, sharing: e.currentTarget.value } } }).catch(() => {})}
                >
                  <option value="">{t("Only me")}</option>
                  <option value="users">{t("Everyone with an account")}</option>
                  {p.sharing === "site" && <option value="site">{t("Staff pick")}</option>}
                </select>
              </div>
            ))}
          </div>
        </Section>
      )}
      {others.length > 0 && (
        <Section title={t("Shared playlists")}>
          <div className="site-playlist-tiles">
            {others.map((p) => (
              <Link key={p.id} to={`/site/playlist/${p.id}`} className="site-playlist-tile">
                <div className="site-playlist-cover">
                  {p.cover?.paths.screenshot && <img src={p.cover.paths.screenshot} alt="" loading="lazy" />}
                  <span>{count(p.scene_count, "scene")}</span>
                </div>
                <div className="site-playlist-name">{p.name}</div>
                <div className="site-muted">
                  {p.sharing === "site" ? t("Staff pick") : t("by {name}", { name: p.owner })}
                </div>
              </Link>
            ))}
          </div>
        </Section>
      )}
    </>
  );
};

export const PlaylistPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const { data, loading } = GQL.useSitePlaylistQuery({ variables: { id }, fetchPolicy: "cache-and-network" });
  if (loading && !data) return <Loading />;
  const p = data?.findPlaylist;
  if (!p) {
    return (
      <div className="site-page">
        <Empty text={t("This playlist is not shared, or no longer exists.")} />
      </div>
    );
  }
  return (
    <div className="site-page">
      <h1 className="site-page-title">{p.name}</h1>
      <div className="site-muted site-playlist-by">
        {p.sharing === "site" ? t("Staff pick") : !p.mine ? t("by {name}", { name: p.owner }) : null}
        {p.description ? ` · ${p.description}` : ""}
      </div>
      {p.scenes.length === 0 ? <Empty text={t("Nothing here yet.")} /> : <SceneGrid scenes={p.scenes} />}
    </div>
  );
};
