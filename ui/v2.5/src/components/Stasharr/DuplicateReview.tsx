import React, { useState } from "react";
import { Badge, Button } from "react-bootstrap";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { useToast } from "src/hooks/Toast";

// Stasharr: performers, studios and tags linked to the same ThePornDB or
// StashDB entry. Merging is always your call.

const PER_PAGE = 20;

const paths: Record<string, string> = {
  performer: "/performers",
  studio: "/studios",
  tag: "/tags",
};

type Dup = GQL.MetadataDuplicatesQuery["metadataDuplicates"]["duplicates"][0];

const Item: React.FC<{ kind: string; item: Dup["keep"]; label: string }> = ({ kind, item, label }) => (
  <span>
    <small className="text-muted">{label} </small>
    <Link to={`${paths[kind] ?? ""}/${item.id}`}>
      <strong>{item.name}</strong>
    </Link>
    {item.detail && <span className="text-muted"> ({item.detail})</span>}
  </span>
);

export const DuplicateReview: React.FC = () => {
  const Toast = useToast();
  const [page, setPage] = useState(1);
  const [busy, setBusy] = useState<string | null>(null);
  const { data, loading, refetch } = GQL.useMetadataDuplicatesQuery({
    variables: { page, per_page: PER_PAGE },
    fetchPolicy: "cache-and-network",
  });
  const [resolve] = GQL.useResolveMetadataDuplicateMutation();
  const [mergePerformers] = GQL.usePerformerMergeMutation();
  const [mergeTags] = GQL.useTagsMergeMutation();

  const list = data?.metadataDuplicates.duplicates ?? [];
  const count = data?.metadataDuplicates.count ?? 0;
  const pages = Math.max(1, Math.ceil(count / PER_PAGE));

  async function merge(d: Dup) {
    setBusy(d.id);
    try {
      if (d.kind === "performer") {
        await mergePerformers({ variables: { input: { source: [d.other.id], destination: d.keep.id } } });
      } else if (d.kind === "tag") {
        await mergeTags({ variables: { source: [d.other.id], destination: d.keep.id } });
      }
      await resolve({ variables: { id: d.id, merged: true } });
      await refetch();
      Toast.success(`Merged ${d.other.name} into ${d.keep.name}.`);
    } catch (e) {
      Toast.error(e);
    } finally {
      setBusy(null);
    }
  }

  async function dismiss(d: Dup) {
    setBusy(d.id);
    try {
      await resolve({ variables: { id: d.id, merged: false } });
      await refetch();
    } catch (e) {
      Toast.error(e);
    } finally {
      setBusy(null);
    }
  }

  if (loading && list.length === 0) return <LoadingIndicator inline small />;
  if (list.length === 0) return <p className="text-muted">No possible duplicates.</p>;

  return (
    <div>
      <ul className="stasharr-movie-links">
        {list.map((d) => (
          <li key={d.id}>
            <div className="stasharr-movie-link-body">
              <div>
                <Badge variant="secondary">{d.kind}</Badge> <Item kind={d.kind} item={d.keep} label="keep" />
              </div>
              <div>
                <Item kind={d.kind} item={d.other} label="and" />
              </div>
              <small className="text-muted">Both are linked to the same {d.database} entry.</small>
            </div>
            <div className="stasharr-movie-link-actions">
              {d.kind !== "studio" ? (
                <Button size="sm" variant="success" disabled={busy === d.id} onClick={() => merge(d)}>
                  Merge
                </Button>
              ) : (
                <Link className="btn btn-sm btn-secondary" to={`/studios/${d.other.id}`}>
                  Open
                </Link>
              )}
              <Button size="sm" variant="secondary" disabled={busy === d.id} onClick={() => dismiss(d)}>
                Not the same
              </Button>
            </div>
          </li>
        ))}
      </ul>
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

export default DuplicateReview;
