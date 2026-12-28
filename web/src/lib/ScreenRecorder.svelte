<script lang="ts">
  import { onDestroy } from 'svelte';
  import { t } from './i18n.svelte.ts';

  let { disabled, attach, busy = $bindable(false) }: {
    disabled: boolean; attach: (file: File) => Promise<boolean>; busy?: boolean;
  } = $props();
  const available = typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getDisplayMedia;
  let recorder = $state<MediaRecorder>();
  let preview = $state('');
  let file = $state<File>();
  let error = $state(false);
  let gone = false;
  let seconds = $state(0);
  let timer: ReturnType<typeof setInterval>;

  function discard() {
    if (preview) URL.revokeObjectURL(preview);
    preview = '';
    file = undefined;
    busy = false;
  }

  function stop() {
    clearInterval(timer);
    if (recorder?.state === 'recording') recorder.stop();
    recorder?.stream.getTracks().forEach((track) => track.stop());
    recorder = undefined;
  }

  onDestroy(() => {
    gone = true;
    stop();
    discard();
  });

  async function start() {
    busy = true;
    error = false;
    let stream: MediaStream | undefined;
    try {
      stream = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: true });
      if (gone) {
        stream.getTracks().forEach((track) => track.stop());
        return;
      }
      const rec = new MediaRecorder(stream);
      const parts: Blob[] = [];
      let size = 0;
      rec.ondataavailable = ({ data }) => {
        if (data.size) parts.push(data);
        size += data.size;
        // Keep a recording held for review within a reasonable memory budget.
        if (size >= 256 * 1024 * 1024) stop();
      };
      rec.onerror = () => { error = true; stop(); };
      rec.onstop = () => {
        stop();
        if (gone || error || !size) {
          busy = false;
          error = true;
          return;
        }
        const type = rec.mimeType.split(';')[0] || 'video/webm';
        file = new File(parts, 'screen-' + Date.now() + (type === 'video/mp4' ? '.mp4' : '.webm'), { type });
        preview = URL.createObjectURL(file);
      };
      stream.getVideoTracks()[0]!.onended = stop;
      recorder = rec;
      rec.start(1000);
      seconds = 0;
      timer = setInterval(() => seconds++, 1000);
    } catch (e) {
      stream?.getTracks().forEach((track) => track.stop());
      stop();
      busy = false;
      error = !(e instanceof DOMException && e.name === 'NotAllowedError');
    }
  }
</script>

{#if available}
  {#if recorder}
    <button type="button" class="button-plain" onclick={stop}><span class="text-red-700">●</span> {t('stop_recording')} · {Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, '0')}</button>
  {:else if preview && file}
    <!-- svelte-ignore a11y_media_has_caption (private preview before attaching the recording) -->
    <video class="mb-3 max-h-[50dvh] w-full rounded bg-black" controls src={preview} playsinline></video>
    <button type="button" class="button" {disabled} onclick={async () => { if (file && await attach(file)) discard(); }}>{t('use_recording')}</button>
    <button type="button" class="button-plain" {disabled} onclick={discard}>{t('discard_recording')}</button>
  {:else}
    <button type="button" class="button-plain" disabled={disabled || busy} onclick={start}>{t('record_screen')}</button>
  {/if}
  {#if error}<p role="alert" class="mt-2 text-red-700">{t('recording_error')}</p>{/if}
{/if}
