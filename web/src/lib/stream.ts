// Plays videos in the format HLS, in which every few seconds of a video come in several qualities.
// This is the engine of Video.js without the features that are not needed here, because it is
// among the first things that learners load. Browsers bring the controls.
import { defineCompositionFactory, effect, flattenFeatures } from '@videojs/spf';
import { DEFAULT_VIDEO_RULES, type SwitchVideoTrackConfig } from '@videojs/spf/behaviors/track-switching';
import { audioFeature } from '@videojs/spf/features/audio';
import { calculateDurationFeature } from '@videojs/spf/features/calculate-duration';
import { currentTimeFeature } from '@videojs/spf/features/current-time';
import { endStallRecoveryFeature } from '@videojs/spf/features/end-stall-recovery';
import { errorFeature } from '@videojs/spf/features/error';
import { hlsLoadingFeature } from '@videojs/spf/features/hls-loading';
import { initialLoadFeature } from '@videojs/spf/features/initial-load';
import { mediaSourceFeature } from '@videojs/spf/features/media-source';
import { monitorPlayerSizeFeature } from '@videojs/spf/features/monitor-player-size';
import { multiCdnFeature } from '@videojs/spf/features/multi-cdn';
import { videoFeature } from '@videojs/spf/features/video';

const { behaviors, defaultConfig, initialState } = flattenFeatures([
  initialLoadFeature,
  hlsLoadingFeature,
  errorFeature,
  // There is one address for everything. But without this, parts that cannot be loaded are not reported.
  multiCdnFeature,
  calculateDurationFeature,
  mediaSourceFeature,
  videoFeature,
  audioFeature,
  currentTimeFeature,
  monitorPlayerSizeFeature,
  endStallRecoveryFeature,
]);
const createEngine = defineCompositionFactory(behaviors, { defaultConfig, initialState });

type Rule = NonNullable<SwitchVideoTrackConfig['videoRules']>[number];

/** How many seconds are loaded after the place that is playing. */
function ahead(video: HTMLVideoElement): number {
  const { buffered, currentTime } = video;
  for (let i = 0; i < buffered.length; i++) {
    if (buffered.start(i) <= currentTime && currentTime < buffered.end(i)) return buffered.end(i) - currentTime;
  }
  return 0;
}

/** Plays the stream at an address in an element, until it cannot go on or the returned function is called. */
export function play(video: HTMLVideoElement, address: string, onfail: () => void): () => void {
  // A change of the quality throws away what is being loaded. When the speed is just between two
  // qualities, this would happen again and again. So there is no change upwards before two parts
  // are ready.
  const start: Rule = (tracks, { state }) => {
    engine.state.bandwidthState.get(); // This is asked again when more is known about the speed.
    const now = tracks.find((track) => track.id === state.selectedVideoTrackId.get());
    return now && ahead(video) < 8 ? tracks.filter((track) => track.bandwidth! <= now.bandwidth!) : tracks;
  };
  // What the browser knows about the connection (Mbit/s; not in Firefox and Safari), or a guess. The
  // first parts then show how fast it is.
  const { downlink } = (navigator as { connection?: { downlink?: number } }).connection ?? {};
  const engine = createEngine({
    initialBandwidth: (downlink || 3) * 1_000_000,
    videoRules: [start, ...DEFAULT_VIDEO_RULES],
    // The time between two attempts doubles, so this goes on for 17 minutes after a connection is lost.
    retry: { maxRetries: 10 },
  });
  engine.context.mediaElement.set(video);
  engine.state.presentation.set({ url: new URL(address, location.href).href });
  const unwatch = effect(() => {
    if (engine.state.errors.get()?.length) onfail();
  });
  return () => {
    unwatch();
    void engine.destroy();
  };
}
