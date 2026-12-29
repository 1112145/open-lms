<script lang="ts">
  import { untrack } from 'svelte';
  import { api, type FileInfo, type Subtitles } from './api.ts';
  import { i18n, languageName, t } from './i18n.svelte.ts';

  let { file, subtitles, onended }: { file: FileInfo; subtitles: Subtitles[]; onended?: () => void } = $props();

  let src = $derived(`/api/files/${file.id}`);
  let view = $state(untrack(() => file.view));
  let video = $state<HTMLVideoElement>();
  /** What this browser could not play: the versions for every connection, and the file itself. */
  let failed = $state({ stream: false, file: false });
  let streaming = $derived(view === 'hls' && !failed.stream);
  /** How to go on with the file itself, when the versions stop working on the way. */
  let resume = { at: 0, playing: false };
  // Safari has its own player for streams. That of other browsers loads far too much.
  const builtIn = 'WebKitPlaybackTargetAvailabilityEvent' in window || !('MediaSource' in window);
  const language = localStorage.getItem('subtitles') ?? i18n.locale;

  $effect(() => {
    if (!streaming || builtIn || !video) return;
    const element = video;
    let stop: (() => void) | undefined;
    let gone = false;
    const giveUp = () => element === video && fail();
    import('./stream.ts').then(({ play }) => {
      if (!gone) stop = play(element, `${src}/hls/master.m3u8`, giveUp);
    }, giveUp);
    // The first requests are for a few kilobytes. If nothing comes, the file itself may still work.
    const timer = setTimeout(() => element.readyState || giveUp(), 15_000);
    return () => {
      gone = true;
      clearTimeout(timer);
      stop?.();
    };
  });

  // Files that only the server can read are shown as soon as there is a stream.
  $effect(() => {
    if (view !== 'waiting' || !failed.file) return;
    const timer = setInterval(async () => {
      view = (await api<FileInfo>('GET', `${src}/info`).catch(() => file)).view;
    }, 10_000);
    return () => clearInterval(timer);
  });

  // The choice of the learner counts for all videos on this device.
  $effect(() => {
    const tracks = video?.textTracks;
    const remember = () => {
      const shown = [...tracks!].find((track) => track.mode === 'showing')?.language ?? '';
      // Browsers also report that they show the default ones.
      if (shown !== (localStorage.getItem('subtitles') ?? i18n.locale)) localStorage.setItem('subtitles', shown);
    };
    tracks?.addEventListener('change', remember);
    return () => tracks?.removeEventListener('change', remember);
  });

  /** Goes from the versions to the file itself, and from there to a message. */
  function fail() {
    if (streaming && video) resume = { at: video.currentTime, playing: !video.paused };
    failed[streaming ? 'stream' : 'file'] = true;
  }

  function onloadedmetadata() {
    // Some browsers play only the sound of a video that they do not know.
    if (view === 'waiting' && !video!.videoWidth) failed.file = true;
    if (streaming) return;
    if (resume.at) video!.currentTime = resume.at;
    if (resume.playing) video!.play().catch(() => {}); // Safari may want a click.
  }
</script>

{#if streaming || !failed.file}
  {#key streaming}
    <!-- svelte-ignore a11y_media_has_caption (authors can add subtitles) -->
    <video
      class="max-h-[70dvh] w-full rounded-xl bg-black"
      controls
      playsinline
      preload="metadata"
      poster={streaming ? `${src}/hls/cover.jpg` : undefined}
      src={!streaming ? src : builtIn ? `${src}/hls/master.m3u8` : undefined}
      bind:this={video}
      {onended}
      {onloadedmetadata}
      onerror={(event) => event.currentTarget === video && fail()}
    >
      {#each subtitles as text (text.file_id)}
        <track
          kind="subtitles"
          src="/api/files/{text.file_id}/subtitles"
          srclang={text.language}
          label={languageName(text.language, text.language)}
          default={text.language === language}
        />
      {/each}
    </video>
  {/key}
{:else}
  <p class="mb-2 text-stone-700" role="status">{t(view === 'waiting' ? 'video_waiting' : 'video_failed')}</p>
  <p><a class="link wrap-anywhere" href={src} target="_blank">{t('download')}: {file.name}</a></p>
{/if}
