import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useHistory, useLocation, useParams } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { Empty, Loading, Pager, Rail, Section, formatDate } from "./SiteCards";
import { t } from "./i18n";

// Stasharr: the website's photos: galleries, a gallery's photos, all photos,
// and a full screen viewer.

const PER_PAGE = 36;
const PHOTOS_PER_PAGE = 60;

function useParamsState(): [URLSearchParams, (changes: Record<string, string | null>) => void] {
  const location = useLocation();
  const history = useHistory();
  const params = useMemo(() => new URLSearchParams(location.search), [location.search]);
  const set = useCallback(
    (changes: Record<string, string | null>) => {
      const next = new URLSearchParams(location.search);
      Object.entries(changes).forEach(([k, v]) => (v === null ? next.delete(k) : next.set(k, v)));
      const qs = next.toString();
      history.push(`${location.pathname}${qs ? `?${qs}` : ""}`);
    },
    [history, location.pathname, location.search]
  );
  return [params, set];
}

function pageOf(params: URLSearchParams): number {
  const p = Number(params.get("page"));
  return Number.isFinite(p) && p > 0 ? Math.floor(p) : 1;
}

/** A gallery's title, or its folder or file name when it has none. */
export function galleryTitle(g: GQL.SiteGalleryCardFragment): string {
  if (g.title) return g.title;
  const path = g.folder?.path ?? g.files[0]?.path ?? "";
  const name = path.split(/[\\/]/).filter(Boolean).pop() ?? "";
  return name.replace(/\.(zip|cbz|rar|cbr|7z)$/i, "") || t("Gallery");
}

function photos(n: number): string {
  return n === 1 ? t("1 photo") : t("{n} photos", { n: n.toLocaleString() });
}

export const GalleryTile: React.FC<{ gallery: GQL.SiteGalleryCardFragment }> = ({ gallery }) => {
  const who = gallery.performers
    .filter((p) => p.gender !== GQL.GenderEnum.Male)
    .slice(0, 2)
    .map((p) => p.name)
    .join(", ");
  return (
    <Link to={`/site/gallery/${gallery.id}`} className="site-gallery-tile">
      <div className="site-gallery-cover">
        {gallery.paths.cover && <img src={gallery.paths.cover} alt="" loading="lazy" />}
        <span className="site-gallery-count">▦ {gallery.image_count}</span>
      </div>
      <div className="site-studio-name">{galleryTitle(gallery)}</div>
      <div className="site-model-meta">
        {[who, gallery.studio?.name, gallery.date ? formatDate(gallery.date) : null].filter(Boolean).join(" · ")}
      </div>
    </Link>
  );
};

// ---------------------------------------------------------------- viewer

const Viewer: React.FC<{
  list: GQL.SitePhotoFragment[];
  index: number;
  onIndex: (i: number) => void;
  onClose: () => void;
}> = ({ list, index, onIndex, onClose }) => {
  const photo = list[index];
  const touch = useRef<number | null>(null);
  const prev = useCallback(() => index > 0 && onIndex(index - 1), [index, onIndex]);
  const next = useCallback(() => index < list.length - 1 && onIndex(index + 1), [index, list.length, onIndex]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
      else if (e.key === "ArrowLeft") prev();
      else if (e.key === "ArrowRight") next();
    }
    window.addEventListener("keydown", onKey);
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = overflow;
    };
  }, [onClose, prev, next]);

  // load the neighbours so the next photo shows at once
  useEffect(() => {
    [list[index + 1], list[index - 1]].forEach((p) => {
      if (p?.paths.image) {
        const img = new Image();
        img.src = p.paths.image;
      }
    });
  }, [list, index]);

  if (!photo) return null;
  return (
    <div
      className="site-viewer"
      role="dialog"
      aria-modal="true"
      onClick={onClose}
      onTouchStart={(e) => (touch.current = e.touches[0].clientX)}
      onTouchEnd={(e) => {
        if (touch.current === null) return;
        const dx = e.changedTouches[0].clientX - touch.current;
        touch.current = null;
        if (dx > 50) prev();
        else if (dx < -50) next();
      }}
    >
      <div className="site-viewer-bar" onClick={(e) => e.stopPropagation()}>
        <span>
          {index + 1} / {list.length}
        </span>
        {photo.title && <span className="site-viewer-title">{photo.title}</span>}
        <span className="site-viewer-actions">
          {photo.paths.image && (
            <a href={photo.paths.image} target="_blank" rel="noreferrer" aria-label={t("Full size")}>
              ⤢
            </a>
          )}
          <button type="button" onClick={onClose} aria-label={t("Close")}>
            ✕
          </button>
        </span>
      </div>
      {index > 0 && (
        <button
          type="button"
          className="site-viewer-nav prev"
          aria-label={t("Previous")}
          onClick={(e) => {
            e.stopPropagation();
            prev();
          }}
        >
          ‹
        </button>
      )}
      <img
        key={photo.id}
        className="site-viewer-img"
        src={photo.paths.image ?? photo.paths.thumbnail ?? ""}
        alt={photo.title ?? ""}
        onClick={(e) => e.stopPropagation()}
      />
      {index < list.length - 1 && (
        <button
          type="button"
          className="site-viewer-nav next"
          aria-label={t("Next")}
          onClick={(e) => {
            e.stopPropagation();
            next();
          }}
        >
          ›
        </button>
      )}
    </div>
  );
};

/** A justified-looking grid of photos; a click opens the viewer. */
export const PhotoGrid: React.FC<{ list: GQL.SitePhotoFragment[] }> = ({ list }) => {
  const [open, setOpen] = useState<number | null>(null);
  return (
    <>
      <div className="site-photo-grid">
        {list.map((p, i) => {
          const f = p.visual_files[0];
          const ratio = f && f.width && f.height ? f.width / f.height : 0.75;
          return (
            <button
              type="button"
              key={p.id}
              className="site-photo"
              style={{ flexGrow: ratio * 100, flexBasis: `${ratio * 200}px` }}
              onClick={() => setOpen(i)}
            >
              <i style={{ paddingBottom: `${100 / ratio}%` }} />
              {p.paths.thumbnail && <img src={p.paths.thumbnail} alt={p.title ?? ""} loading="lazy" />}
            </button>
          );
        })}
      </div>
      {open !== null && <Viewer list={list} index={open} onIndex={setOpen} onClose={() => setOpen(null)} />}
    </>
  );
};

// ---------------------------------------------------------------- pages

const gallerySorts = [
  { id: "new", label: "Newest", sort: "created_at", direction: GQL.SortDirectionEnum.Desc },
  { id: "popular", label: "Most photos", sort: "images_count", direction: GQL.SortDirectionEnum.Desc },
  { id: "name", label: "A–Z", sort: "title", direction: GQL.SortDirectionEnum.Asc },
];

const PhotoTabs: React.FC<{ active: "galleries" | "all" }> = ({ active }) => (
  <div className="site-tabs site-photo-tabs">
    <Link to="/site/photos" className={active === "galleries" ? "active" : ""}>
      {t("Galleries")}
    </Link>
    <Link to="/site/photos/all" className={active === "all" ? "active" : ""}>
      {t("All photos")}
    </Link>
  </div>
);

export const GalleriesPage: React.FC = () => {
  const [params, set] = useParamsState();
  const current = gallerySorts.find((s) => s.id === params.get("sort")) ?? gallerySorts[0];
  const page = pageOf(params);
  const { data, loading } = GQL.useSiteGalleriesQuery({
    variables: {
      filter: { page, per_page: PER_PAGE, sort: current.sort, direction: current.direction },
      gallery_filter: { image_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
  });
  const list = data?.findGalleries.galleries ?? [];
  return (
    <div className="site-page">
      <h1 className="site-page-title">{t("Photos")}</h1>
      <PhotoTabs active="galleries" />
      <div className="site-toolbar">
        <div className="site-tabs">
          {gallerySorts.map((s) => (
            <button
              type="button"
              key={s.id}
              className={s.id === current.id ? "active" : ""}
              onClick={() => set({ sort: s.id === gallerySorts[0].id ? null : s.id, page: null })}
            >
              {t(s.label)}
            </button>
          ))}
        </div>
      </div>
      {loading && list.length === 0 ? (
        <Loading />
      ) : list.length === 0 ? (
        <Empty text={t("No photos yet.")} />
      ) : (
        <div className="site-gallery-grid">
          {list.map((g) => (
            <GalleryTile key={g.id} gallery={g} />
          ))}
        </div>
      )}
      <Pager
        page={page}
        total={data?.findGalleries.count ?? 0}
        perPage={PER_PAGE}
        onPage={(p) => set({ page: String(p) })}
      />
    </div>
  );
};

export const AllPhotosPage: React.FC = () => {
  const [params, set] = useParamsState();
  const page = pageOf(params);
  const { data, loading } = GQL.useSitePhotosQuery({
    variables: {
      filter: { page, per_page: PHOTOS_PER_PAGE, sort: "created_at", direction: GQL.SortDirectionEnum.Desc },
    },
  });
  const list = data?.findImages.images ?? [];
  return (
    <div className="site-page">
      <h1 className="site-page-title">{t("Photos")}</h1>
      <PhotoTabs active="all" />
      {loading && list.length === 0 ? (
        <Loading />
      ) : list.length === 0 ? (
        <Empty text={t("No photos yet.")} />
      ) : (
        <PhotoGrid list={list} />
      )}
      <Pager
        page={page}
        total={data?.findImages.count ?? 0}
        perPage={PHOTOS_PER_PAGE}
        onPage={(p) => set({ page: String(p) })}
      />
    </div>
  );
};

export const GalleryPage: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const [params, set] = useParamsState();
  const page = pageOf(params);
  const { data, loading } = GQL.useSiteGalleryQuery({ variables: { id } });
  const imgs = GQL.useSitePhotosQuery({
    variables: {
      filter: { page, per_page: PHOTOS_PER_PAGE, sort: "path", direction: GQL.SortDirectionEnum.Asc },
      image_filter: { galleries: { value: [id], modifier: GQL.CriterionModifier.Includes } },
    },
  });
  useEffect(() => window.scrollTo({ top: 0 }), [id]);
  const g = data?.findGallery;
  if (loading && !g) return <Loading />;
  if (!g) {
    return (
      <div className="site-page">
        <Empty text={t("This gallery is not available.")} />
      </div>
    );
  }
  const list = imgs.data?.findImages.images ?? [];
  return (
    <div className="site-page">
      <div className="site-channel-head site-gallery-head">
        <div>
          {g.studio ? (
            <Link to={`/site/studio/${g.studio.id}`} className="site-kicker">
              {g.studio.name}
            </Link>
          ) : (
            <span className="site-kicker">{t("Gallery")}</span>
          )}
          <h1>{galleryTitle(g)}</h1>
          <div className="site-hero-meta">
            {g.date && <span>{formatDate(g.date)}</span>}
            <span>{photos(g.image_count)}</span>
            {g.photographer && <span>{t("Photos by {name}", { name: g.photographer })}</span>}
          </div>
          {g.details && <p>{g.details}</p>}
        </div>
      </div>
      {g.performers.length > 0 && (
        <div className="site-cast">
          {g.performers.map((p) => (
            <Link key={p.id} to={`/site/model/${p.id}`} className="site-cast-item">
              <span className="site-cast-photo">{p.image_path && <img src={p.image_path} alt="" loading="lazy" />}</span>
              <span>{p.name}</span>
            </Link>
          ))}
        </div>
      )}
      {g.tags.length > 0 && (
        <div className="site-tag-list">
          {g.tags.map((tag) => (
            <Link key={tag.id} to={`/site/category/${tag.id}`} className="site-chip">
              {tag.name}
            </Link>
          ))}
        </div>
      )}
      {g.scenes.length > 0 && (
        <p className="site-gallery-scene">
          <Link to={`/site/scene/${g.scenes[0].id}`} className="site-btn site-btn-ghost">
            ▶ {t("Watch the scene")}
          </Link>
        </p>
      )}
      {imgs.loading && list.length === 0 ? <Loading /> : <PhotoGrid list={list} />}
      <Pager
        page={page}
        total={imgs.data?.findImages.count ?? 0}
        perPage={PHOTOS_PER_PAGE}
        onPage={(p) => set({ page: String(p) })}
      />
    </div>
  );
};

/** A row of a model's (or a scene's) galleries, when there are any. */
export const GalleriesRail: React.FC<{ title: string; filter?: GQL.GalleryFilterType; q?: string }> = ({
  title,
  filter,
  q,
}) => {
  const { data } = GQL.useSiteGalleriesQuery({
    variables: {
      filter: { q, per_page: 16, sort: "date", direction: GQL.SortDirectionEnum.Desc },
      gallery_filter: { ...filter, image_count: { value: 0, modifier: GQL.CriterionModifier.GreaterThan } },
    },
  });
  const list = data?.findGalleries.galleries ?? [];
  if (list.length === 0) return null;
  return (
    <Section title={title}>
      <Rail>
        {list.map((g) => (
          <GalleryTile key={g.id} gallery={g} />
        ))}
      </Rail>
    </Section>
  );
};
