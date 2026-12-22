import React, { useEffect, useMemo, useState } from "react";
import { Button, Form, InputGroup } from "react-bootstrap";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { useToast } from "src/hooks/Toast";
import TextUtils from "src/utils/text";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";

// Stasharr: several scenes inside one file. A long video (a compilation or a
// full movie) is split into parts; each part becomes a scene of its own
// that shares the file, so nothing is copied.

const MIN_PART = 5;

interface IRow {
  key: number;
  title: string;
  start: string;
  end: string;
  // found by looking at the video, with no clear break before it
  maybe?: boolean;
}

interface IProps {
  scene: GQL.SceneDataFragment;
  // where the player is now, in the scene's own time
  getPosition: () => number | undefined;
  onSeek: (seconds: number) => void;
  isVisible: boolean;
}

const fmt = (s: number) => TextUtils.secondsToTimestamp(Math.round(s));

const parse = (v: string) => {
  const n = TextUtils.timestampToSeconds(v.trim());
  return n === null || Number.isNaN(n) ? null : n;
};

let nextKey = 1;

export const ScenePartsPanel: React.FC<IProps> = ({
  scene,
  getPosition,
  onSeek,
  isVisible,
}) => {
  const Toast = useToast();
  const { data, loading, refetch } = GQL.useSceneFileScenesQuery({
    variables: { id: scene.id },
    skip: !isVisible,
    fetchPolicy: "cache-and-network",
  });
  const [split] = GQL.useSceneSplitMutation();
  const [setPart] = GQL.useSceneSetPartMutation();
  const [findParts] = GQL.useSceneFindPartsMutation();

  // looking for the scenes in the video
  const [looking, setLooking] = useState(false);
  const finding = GQL.useScenePartSuggestionsQuery({
    variables: { id: scene.id },
    skip: !isVisible || !looking,
    pollInterval: looking ? 2000 : 0,
    fetchPolicy: "network-only",
  });

  const length = scene.files[0]?.duration ?? 0;
  const part = scene.part ?? null;
  const others = data?.findScene?.file_scenes ?? [];

  const [rows, setRows] = useState<IRow[]>([]);
  const [copyMeta, setCopyMeta] = useState(true);
  const [copyMarkers, setCopyMarkers] = useState(true);
  const [busy, setBusy] = useState(false);

  // editing where this part is, in the file's own time
  const [partStart, setPartStart] = useState(part ? fmt(part.start) : "");
  const [partEnd, setPartEnd] = useState(part ? fmt(part.end) : "");

  const found = finding.data?.scenePartSuggestions;
  useEffect(() => {
    if (!looking || !found) return;
    if (found.status === "done") {
      setLooking(false);
      const list = found.parts.map((p) => ({
        key: nextKey++,
        title: "",
        start: fmt(p.start),
        end: fmt(p.end),
        maybe: !p.sure,
      }));
      if (list.length <= 1) {
        Toast.success("It looks like one scene: no breaks found.");
      } else {
        Toast.success(
          `Found ${list.length} scenes. Check them, then make the parts.`
        );
      }
      setRows(list.length > 1 ? list : []);
    } else if (found.status === "failed") {
      setLooking(false);
      Toast.error(found.error || "Could not look at the video.");
    }
  }, [found, looking, Toast]);

  async function onFind() {
    try {
      await findParts({ variables: { id: scene.id } });
      setLooking(true);
    } catch (e) {
      Toast.error(e);
    }
  }

  function now() {
    return Math.max(0, Math.min(getPosition() ?? 0, length));
  }

  function addRow(start?: number) {
    const last = rows[rows.length - 1];
    const from = start ?? (last ? parse(last.end) ?? 0 : 0);
    const to = Math.min(length, from + Math.max(MIN_PART, 60));
    setRows([
      ...rows,
      { key: nextKey++, title: "", start: fmt(from), end: fmt(to) },
    ]);
  }

  function update(key: number, change: Partial<IRow>) {
    setRows(rows.map((r) => (r.key === key ? { ...r, ...change } : r)));
  }

  function fromMarkers() {
    const times = [...scene.scene_markers]
      .map((m) => ({ start: m.seconds, title: m.title || m.primary_tag.name }))
      .sort((a, b) => a.start - b.start);
    if (times.length === 0) {
      Toast.error("This scene has no markers yet.");
      return;
    }
    const list: IRow[] = [];
    times.forEach((t, i) => {
      const end = i + 1 < times.length ? times[i + 1].start : length;
      if (end - t.start >= MIN_PART) {
        list.push({
          key: nextKey++,
          title: t.title,
          start: fmt(t.start),
          end: fmt(end),
        });
      }
    });
    setRows(list);
  }

  const problems = useMemo(() => {
    return rows.map((r) => {
      const a = parse(r.start);
      const b = parse(r.end);
      if (a === null || b === null) return "Use times like 1:23:45";
      if (b > length + 1) return `Ends after the video (${fmt(length)})`;
      if (b - a < MIN_PART) return `At least ${MIN_PART} seconds`;
      return "";
    });
  }, [rows, length]);

  async function onSplit() {
    if (rows.length === 0 || problems.some((p) => p)) return;
    setBusy(true);
    try {
      const res = await split({
        variables: {
          input: {
            scene_id: scene.id,
            copy_metadata: copyMeta,
            copy_markers: copyMarkers,
            parts: rows.map((r) => ({
              title: r.title.trim() || undefined,
              start: parse(r.start)!,
              end: Math.min(parse(r.end)!, length),
            })),
          },
        },
      });
      const n = res.data?.sceneSplit.length ?? 0;
      Toast.success(
        `Made ${n} part${n === 1 ? "" : "s"}. Their covers and previews are being made.`
      );
      setRows([]);
      await refetch();
    } catch (e) {
      Toast.error(e);
    } finally {
      setBusy(false);
    }
  }

  async function onSavePart(whole: boolean) {
    setBusy(true);
    try {
      if (whole) {
        await setPart({ variables: { id: scene.id } });
        Toast.success("This scene is the whole video again.");
      } else {
        const a = parse(partStart);
        const b = parse(partEnd);
        if (a === null || b === null) {
          Toast.error("Use times like 1:23:45");
          return;
        }
        await setPart({ variables: { id: scene.id, start: a, end: b } });
        Toast.success("Saved. The cover and preview are being made again.");
      }
      // the player and lengths change: load the scene again
      window.location.reload();
    } catch (e) {
      Toast.error(e);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="stasharr-parts">
      {part ? (
        <section className="mb-4">
          <h5>Part of a longer video</h5>
          <p className="text-muted">
            This scene is the part from <strong>{fmt(part.start)}</strong> to{" "}
            <strong>{fmt(part.end)}</strong> of its file. Times below are in
            the whole file.
          </p>
          <div className="d-flex flex-wrap align-items-end" style={{ gap: 8 }}>
            <Form.Group className="mb-0">
              <Form.Label>Starts at</Form.Label>
              <Form.Control
                className="text-input"
                value={partStart}
                onChange={(e) => setPartStart(e.currentTarget.value)}
                style={{ width: 120 }}
              />
            </Form.Group>
            <Form.Group className="mb-0">
              <Form.Label>Ends at</Form.Label>
              <Form.Control
                className="text-input"
                value={partEnd}
                onChange={(e) => setPartEnd(e.currentTarget.value)}
                style={{ width: 120 }}
              />
            </Form.Group>
            <Button disabled={busy} onClick={() => onSavePart(false)}>
              Save
            </Button>
            <Button
              variant="secondary"
              disabled={busy}
              onClick={() => onSavePart(true)}
            >
              Make it the whole video again
            </Button>
          </div>
        </section>
      ) : null}

      <section className="mb-4">
        <h5>{part ? "Also in this file" : "Parts of this video"}</h5>
        {loading && !data ? (
          <LoadingIndicator inline small />
        ) : others.length === 0 ? (
          <p className="text-muted">
            {part
              ? "Nothing else uses this file."
              : "This video is not split into parts yet."}
          </p>
        ) : (
          <ul className="list-unstyled">
            {others.map((o) => (
              <li key={o.id} className="d-flex align-items-center mb-2">
                {o.paths.screenshot && (
                  <img
                    src={o.paths.screenshot}
                    alt=""
                    style={{
                      width: 96,
                      height: 54,
                      objectFit: "cover",
                      borderRadius: 4,
                      marginRight: 10,
                    }}
                  />
                )}
                <div>
                  <Link to={`/scenes/${o.id}`}>{o.title || `Scene ${o.id}`}</Link>
                  <div className="text-muted small">
                    {o.part
                      ? `${fmt(o.part.start)} – ${fmt(o.part.end)}`
                      : `Whole video, ${fmt(o.files[0]?.duration ?? 0)}`}
                  </div>
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section>
        <h5>Split into parts</h5>
        <p className="text-muted">
          Mark where each scene starts and ends
          {part ? " in this part" : ""}. Each part becomes a scene of its own
          with its own cover, preview and markers, sharing this file: nothing
          is copied.
        </p>

        {rows.map((r, i) => (
          <div key={r.key} className="stasharr-part-row mb-2">
            <div className="d-flex flex-wrap align-items-center" style={{ gap: 6 }}>
              <span className="text-muted" style={{ width: 24 }}>
                {i + 1}.
              </span>
              <Form.Control
                className="text-input"
                placeholder={`${scene.title || "Scene"} - Part ${i + 1}`}
                value={r.title}
                onChange={(e) => update(r.key, { title: e.currentTarget.value })}
                style={{ flex: "1 1 200px", minWidth: 160 }}
              />
              {(["start", "end"] as const).map((k) => (
                <InputGroup key={k} style={{ width: 190 }}>
                  <Form.Control
                    className="text-input"
                    value={r[k]}
                    aria-label={k === "start" ? "Starts at" : "Ends at"}
                    onChange={(e) => update(r.key, { [k]: e.currentTarget.value })}
                  />
                  <InputGroup.Append>
                    <Button
                      variant="secondary"
                      title="Use where the player is now"
                      onClick={() => update(r.key, { [k]: fmt(now()) })}
                    >
                      Now
                    </Button>
                    <Button
                      variant="secondary"
                      title="Go there in the player"
                      onClick={() => {
                        const s = parse(r[k]);
                        if (s !== null) onSeek(s);
                      }}
                    >
                      ▶
                    </Button>
                  </InputGroup.Append>
                </InputGroup>
              ))}
              <Button
                variant="link"
                className="text-danger"
                onClick={() => setRows(rows.filter((x) => x.key !== r.key))}
              >
                Remove
              </Button>
            </div>
            {r.maybe && !problems[i] && (
              <div className="text-warning small" style={{ marginLeft: 30 }}>
                Maybe: no clear break before this one. Check where it starts.
              </div>
            )}
            {problems[i] && (
              <div className="text-danger small" style={{ marginLeft: 30 }}>
                {problems[i]}
              </div>
            )}
          </div>
        ))}

        <div className="d-flex flex-wrap mb-3" style={{ gap: 8 }}>
          <Button variant="primary" disabled={looking} onClick={onFind}>
            {looking
              ? `Looking at the video… ${Math.round(
                  (found?.progress ?? 0) * 100
                )}%`
              : "Find the scenes for me"}
          </Button>
          <Button variant="secondary" onClick={() => addRow()}>
            Add a part
          </Button>
          <Button variant="secondary" onClick={() => addRow(now())}>
            Add a part from here
          </Button>
          {scene.scene_markers.length > 0 && (
            <Button variant="secondary" onClick={fromMarkers}>
              One part per marker
            </Button>
          )}
        </div>

        {rows.length > 0 && (
          <>
            <Form.Check
              id="parts-copy-meta"
              checked={copyMeta}
              onChange={() => setCopyMeta(!copyMeta)}
              label="Give the parts this scene's studio, performers, tags, date and movies (numbered in order)"
            />
            <Form.Check
              id="parts-copy-markers"
              checked={copyMarkers}
              onChange={() => setCopyMarkers(!copyMarkers)}
              label="Copy the markers inside each part to it"
            />
            <Button
              className="mt-3"
              disabled={busy || problems.some((p) => p)}
              onClick={onSplit}
            >
              Make {rows.length} part{rows.length === 1 ? "" : "s"}
            </Button>
          </>
        )}
      </section>
    </div>
  );
};

export default ScenePartsPanel;
