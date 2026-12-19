import videojs, { VideoJsPlayer } from "video.js";

// Stasharr: a scene that is one part of a longer file plays only that part.
// The player sees a video that starts at 0 and is as long as the part; this
// layer adds the part's start to every time it passes to the file, and stops
// playback at the part's end as if the video ended there.
//
// It must come before the live transcode layer (live.ts imports this file
// first), so that layer works in the file's own time.

export interface IClipSource extends videojs.Tech.SourceObject {
  offset?: boolean;
  duration?: number;
  // where the part starts and ends in its file, in seconds
  clipStart?: number;
  clipEnd?: number;
  // read by the live transcode layer: where its stream starts
  startAt?: number;
}

// how close to the end counts as the end
const endSlack = 0.08;

function clipMiddleware(player: VideoJsPlayer) {
  // biome-ignore lint/suspicious/noExplicitAny: allow access to private tech methods
  let tech: any;
  let start: number | undefined;
  let end = 0;
  let atEnd = false;
  // a live transcode already starts at the part
  let live = false;

  function length() {
    return end - (start ?? 0);
  }

  function onLoaded() {
    if (start === undefined || live || !tech) return;
    // a new source starts at the beginning of the file: go to the part
    if (tech.currentTime() < start - 0.5) {
      tech.setCurrentTime(start);
    }
  }

  function onTimeUpdate() {
    if (start === undefined || !tech) return;
    // the player's time, through this layer: 0 to the part's length
    const t = player.currentTime();
    if (t >= length() - endSlack) {
      if (atEnd) return;
      atEnd = true;
      if (player.loop()) {
        atEnd = false;
        player.currentTime(0);
        return;
      }
      player.pause();
      player.trigger("ended");
    } else {
      atEnd = false;
    }
  }

  return {
    setTech(newTech: videojs.Tech) {
      if (tech) {
        tech.off("loadedmetadata", onLoaded);
        tech.off("timeupdate", onTimeUpdate);
      }
      tech = newTech;
      tech.on("loadedmetadata", onLoaded);
      tech.on("timeupdate", onTimeUpdate);
    },
    setSource(
      srcObj: IClipSource,
      next: (err: unknown, src: videojs.Tech.SourceObject) => void
    ) {
      atEnd = false;
      const { clipStart, clipEnd } = srcObj;
      if (
        clipStart === undefined ||
        clipEnd === undefined ||
        !(clipEnd > clipStart)
      ) {
        start = undefined;
        next(null, srcObj);
        return;
      }
      start = clipStart;
      end = clipEnd;
      live = !!srcObj.offset;
      if (srcObj.offset) {
        // a live transcode: start the stream at the part
        const url = new URL(srcObj.src);
        url.searchParams.set("start", clipStart.toString());
        const live: IClipSource = {
          ...srcObj,
          src: url.toString(),
          startAt: clipStart,
        };
        next(null, live);
        return;
      }
      next(null, srcObj);
    },
    duration(seconds: number) {
      return start === undefined ? seconds : length();
    },
    currentTime(seconds: number) {
      if (start === undefined) return seconds;
      return Math.min(Math.max(seconds - start, 0), length());
    },
    setCurrentTime(seconds: number) {
      if (start === undefined) return seconds;
      atEnd = false;
      return Math.min(Math.max(seconds, 0), length()) + start;
    },
    ended(ended: boolean) {
      return ended || (start !== undefined && atEnd);
    },
    buffered(buffers: TimeRanges) {
      if (start === undefined) return buffers;
      const ranges: number[][] = [];
      for (let i = 0; i < buffers.length; i++) {
        const a = Math.max(buffers.start(i) - start, 0);
        const b = Math.min(buffers.end(i) - start, length());
        if (b > a) ranges.push([a, b]);
      }
      // types for createTimeRanges are incorrect, should be number[][] not TimeRange[]
      // biome-ignore lint/suspicious/noExplicitAny: intentional
      return videojs.createTimeRanges(ranges as any);
    },
    callPlay() {
      // play again after the part ended: from its start
      if (start !== undefined && atEnd) {
        atEnd = false;
        player.currentTime(0);
      }
    },
  };
}

videojs.use("*", clipMiddleware);
