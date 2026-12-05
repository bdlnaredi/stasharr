import React, { useState } from "react";
import { Badge, Button, ButtonGroup } from "react-bootstrap";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { useToast } from "src/hooks/Toast";

// Stasharr: review the movies Stasharr suggests, undo the ones it linked
// on its own, and see the rejected ones.

type Tab = "suggested" | "linked" | "rejected";

const PER_PAGE = 20;

const tabs: { id: Tab; label: string; empty: string }[] = [
  { id: "suggested", label: "Suggestions", empty: "No suggestions waiting." },
  { id: "linked", label: "Linked automatically", empty: "Nothing linked automatically yet." },
  { id: "rejected", label: "Rejected", empty: "Nothing rejected." },
];

function sceneName(s: GQL.MovieLinksQuery["movieLinks"]["links"][0]["scene"]): string {
  if (!s) return "Deleted scene";
  if (s.title) return s.title;
  const path = s.files[0]?.path ?? "";
  return path.split(/[\\/]/).pop() || `Scene ${s.id}`;
}

export const MovieReview: React.FC = () => {
  const Toast = useToast();
  const [tab, setTab] = useState<Tab>("suggested");
  const [page, setPage] = useState(1);
  const [busy, setBusy] = useState<string | null>(null);
  const { data, loading, refetch } = GQL.useMovieLinksQuery({
    variables: { status: tab, page, per_page: PER_PAGE },
    fetchPolicy: "cache-and-network",
  });
  const waiting = GQL.useMovieLinksQuery({ variables: { status: "suggested", page: 1, per_page: 1 } });
  const [review] = GQL.useReviewMovieLinkMutation();
  const [undo] = GQL.useUndoMovieLinkMutation();

  const links = data?.movieLinks.links ?? [];
  const count = data?.movieLinks.count ?? 0;
  const pages = Math.max(1, Math.ceil(count / PER_PAGE));
  const waitingCount = waiting.data?.movieLinks.count ?? 0;

  async function act(id: string, what: "approve" | "reject" | "undo") {
    setBusy(id);
    try {
      if (what === "undo") await undo({ variables: { id } });
      else await review({ variables: { id, approve: what === "approve" } });
      await Promise.all([refetch(), waiting.refetch()]);
      Toast.success(what === "approve" ? "Linked." : what === "reject" ? "Rejected; it won't be suggested again." : "Undone; it won't be linked again.");
    } catch (e) {
      Toast.error(e);
    } finally {
      setBusy(null);
    }
  }

  return (
    <div className="stasharr-movie-review">
      <ButtonGroup className="mb-2">
        {tabs.map((t) => (
          <Button
            key={t.id}
            size="sm"
            variant={tab === t.id ? "primary" : "secondary"}
            onClick={() => {
              setTab(t.id);
              setPage(1);
            }}
          >
            {t.label}
            {t.id === "suggested" && waitingCount > 0 && (
              <Badge variant="light" className="ml-1">
                {waitingCount}
              </Badge>
            )}
          </Button>
        ))}
      </ButtonGroup>

      {loading && links.length === 0 ? (
        <LoadingIndicator inline small />
      ) : links.length === 0 ? (
        <p className="text-muted">{tabs.find((t) => t.id === tab)?.empty}</p>
      ) : (
        <ul className="stasharr-movie-links">
          {links.map((l) => (
            <li key={l.id}>
              <div className="stasharr-movie-link-scene">
                {l.scene?.paths.screenshot && <img src={l.scene.paths.screenshot} alt="" loading="lazy" />}
              </div>
              <div className="stasharr-movie-link-body">
                <div>
                  {l.scene ? <Link to={`/scenes/${l.scene.id}`}>{sceneName(l.scene)}</Link> : sceneName(l.scene)}
                  {l.scene?.studio && <span className="text-muted"> · {l.scene.studio.name}</span>}
                </div>
                <div>
                  <span className="text-muted">in </span>
                  {l.group ? (
                    <Link to={`/groups/${l.group.id}`}>
                      <strong>{l.group.name}</strong>
                    </Link>
                  ) : (
                    <strong>{l.group_name}</strong>
                  )}
                  {l.scene_index ? <span className="text-muted"> · scene {l.scene_index}</span> : null}
                  {!l.group && tab === "suggested" && <span className="text-muted"> · not in your library yet</span>}
                </div>
                <small className="text-muted">
                  <Badge variant="secondary">{l.source}</Badge> {l.reason}
                </small>
              </div>
              <div className="stasharr-movie-link-actions">
                {tab === "suggested" && (
                  <>
                    <Button size="sm" variant="success" disabled={busy === l.id} onClick={() => act(l.id, "approve")}>
                      Link
                    </Button>
                    <Button size="sm" variant="secondary" disabled={busy === l.id} onClick={() => act(l.id, "reject")}>
                      Reject
                    </Button>
                  </>
                )}
                {tab === "linked" && (
                  <Button size="sm" variant="secondary" disabled={busy === l.id} onClick={() => act(l.id, "undo")}>
                    Undo
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}

      {pages > 1 && (
        <div className="d-flex align-items-center" style={{ gap: "0.5rem" }}>
          <Button size="sm" variant="secondary" disabled={page <= 1} onClick={() => setPage(page - 1)}>
            ‹
          </Button>
          <span className="text-muted">
            {page} / {pages}
          </span>
          <Button size="sm" variant="secondary" disabled={page >= pages} onClick={() => setPage(page + 1)}>
            ›
          </Button>
        </div>
      )}
    </div>
  );
};

export default MovieReview;
