import React, { useEffect, useState } from "react";
import { Button, Form, Modal, ProgressBar } from "react-bootstrap";
import { faDownload } from "@fortawesome/free-solid-svg-icons";
import * as GQL from "src/core/generated-graphql";
import { getPlatformURL } from "src/core/createClient";
import { Icon } from "src/components/Shared/Icon";
import { useToast } from "src/hooks/Toast";

// Stasharr: one ZIP of all a studio's generated previews: thumbnail sheets,
// video previews, GIFs and animated previews. Packed in the background,
// then downloaded with one click.

function size(bytes: number): string {
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  if (bytes >= 1e6) return `${Math.round(bytes / 1e6)} MB`;
  return `${Math.max(1, Math.round(bytes / 1e3))} KB`;
}

export const StudioPreviewsButton: React.FC<{
  studio: { id: string; name: string };
}> = ({ studio }) => {
  const Toast = useToast();
  const [show, setShow] = useState(false);
  const [sprites, setSprites] = useState(true);
  const [videos, setVideos] = useState(true);
  const [gifs, setGifs] = useState(true);
  const [webps, setWebps] = useState(false);
  const [subStudios, setSubStudios] = useState(true);

  const { data, refetch, startPolling, stopPolling } =
    GQL.useStudioPreviewsZipQuery({
      variables: { studio_id: studio.id },
      skip: !show,
      fetchPolicy: "network-only",
    });
  const [start, { loading: starting }] = GQL.useStudioPreviewsZipStartMutation();

  const state = data?.studioPreviewsZip ?? null;
  const running = state?.status === "running";

  useEffect(() => {
    if (running) startPolling(2000);
    else stopPolling();
    return () => stopPolling();
  }, [running, startPolling, stopPolling]);

  async function onStart() {
    try {
      await start({
        variables: {
          input: {
            studio_id: studio.id,
            sprites,
            videos,
            gifs,
            webps,
            sub_studios: subStudios,
          },
        },
      });
      await refetch();
    } catch (e) {
      Toast.error(e);
    }
  }

  const url = state?.url ? getPlatformURL(state.url.replace(/^\//, "")).toString() : null;

  return (
    <>
      <Button
        variant="secondary"
        className="minimal"
        title="Download all the previews"
        onClick={() => setShow(true)}
      >
        <Icon icon={faDownload} />
      </Button>
      <Modal show={show} onHide={() => setShow(false)}>
        <Modal.Header closeButton>
          <Modal.Title>Download the previews of {studio.name}</Modal.Title>
        </Modal.Header>
        <Modal.Body>
          {running && state ? (
            <>
              <p>
                Packing scene {state.done} of {state.total}…
                {gifs && " GIFs are made as it goes, so this can take a while."}
              </p>
              <ProgressBar
                now={state.total ? (state.done / state.total) * 100 : 0}
                animated
              />
              <p className="text-muted small mt-2">
                You can close this window: it carries on in the background
                (see Tasks), and the download will be here when you come back.
              </p>
            </>
          ) : (
            <>
              {state?.status === "done" && url && (
                <div className="mb-3 p-2 border rounded">
                  <div>
                    <strong>Ready:</strong> {state.files} files, {size(state.size)}
                    {state.missing > 0 &&
                      ` (${state.missing} scene${state.missing === 1 ? "" : "s"} not generated yet, listed in the ZIP)`}
                  </div>
                  <a className="btn btn-primary mt-2" href={url}>
                    <Icon icon={faDownload} /> Download ZIP
                  </a>
                  <div className="text-muted small mt-1">
                    Kept for a day. Make it again below after generating more.
                  </div>
                </div>
              )}
              {state?.status === "failed" && (
                <p className="text-danger">{state.error}</p>
              )}
              <p>Every scene of the studio, in one ZIP with a folder for each:</p>
              <Form.Check
                id="sp-sprites"
                checked={sprites}
                onChange={() => setSprites(!sprites)}
                label="Thumbnail sheets (JPG)"
              />
              <Form.Check
                id="sp-videos"
                checked={videos}
                onChange={() => setVideos(!videos)}
                label="Video previews (MP4)"
              />
              <Form.Check
                id="sp-gifs"
                checked={gifs}
                onChange={() => setGifs(!gifs)}
                label="GIFs (made from the video previews)"
              />
              <Form.Check
                id="sp-webps"
                checked={webps}
                onChange={() => setWebps(!webps)}
                label="Animated previews (WebP)"
              />
              <hr />
              <Form.Check
                id="sp-sub"
                checked={subStudios}
                onChange={() => setSubStudios(!subStudios)}
                label="Include sub-studios"
              />
              <p className="text-muted small mt-2">
                Only previews that have been generated are included; the
                others are listed in the ZIP.
              </p>
            </>
          )}
        </Modal.Body>
        {!running && (
          <Modal.Footer>
            <Button variant="secondary" onClick={() => setShow(false)}>
              Close
            </Button>
            <Button
              disabled={starting || !(sprites || videos || gifs || webps)}
              onClick={onStart}
            >
              {state?.status === "done" ? "Make it again" : "Make the ZIP"}
            </Button>
          </Modal.Footer>
        )}
      </Modal>
    </>
  );
};

export default StudioPreviewsButton;
