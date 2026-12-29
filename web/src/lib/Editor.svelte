<script lang="ts">
  import { Editor } from '@tiptap/core';
  import Image from '@tiptap/extension-image';
  import StarterKit from '@tiptap/starter-kit';
  import { untrack } from 'svelte';
  import { errorText, upload } from './api.ts';
  import { t } from './i18n.svelte.ts';
  import type { MessageKey } from './messages.ts';

  let { html = $bindable(), label }: { html: string; label: string } = $props();

  let editor = $state.raw<Editor>();
  // The editor changes in place, so this counter tells the toolbar to look again.
  let version = $state(0);
  let linking = $state(false);
  let address = $state('');
  let status = $state('');
  let error = $state('');
  let picker: HTMLInputElement;

  // Untracked, because typing changes html and must not start a new editor.
  const mount = (element: HTMLElement) => untrack(() => {
    const created = new Editor({
      element,
      extensions: [
        // Without inline styles, because the page's security policy and the server refuse them.
        StarterKit.configure({ heading: { levels: [2, 3] }, link: { openOnClick: false, defaultProtocol: 'https' } }),
        Image,
      ],
      content: html,
      editorProps: {
        attributes: { class: 'prose min-h-60 p-4 outline-none', role: 'textbox', 'aria-multiline': 'true', 'aria-label': label },
      },
      onTransaction: () => version++,
      onUpdate: ({ editor }) => (html = editor.isEmpty ? '' : editor.getHTML()),
    });
    editor = created;
    return () => created.destroy();
  });

  type Tool = { label: MessageKey; text: string; active?: boolean; run: (e: Editor) => void };
  let tools = $derived.by((): Tool[] => {
    void version;
    const is = (name: string, attrs = {}) => !!editor?.isActive(name, attrs);
    return [
      { label: 'bold', text: 'B', active: is('bold'), run: (e) => e.chain().focus().toggleBold().run() },
      { label: 'italic', text: 'I', active: is('italic'), run: (e) => e.chain().focus().toggleItalic().run() },
      { label: 'heading', text: 'H', active: is('heading', { level: 2 }), run: (e) => e.chain().focus().toggleHeading({ level: 2 }).run() },
      { label: 'bullet_list', text: '• –', active: is('bulletList'), run: (e) => e.chain().focus().toggleBulletList().run() },
      { label: 'numbered_list', text: '1. –', active: is('orderedList'), run: (e) => e.chain().focus().toggleOrderedList().run() },
      { label: 'quote', text: '”', active: is('blockquote'), run: (e) => e.chain().focus().toggleBlockquote().run() },
      { label: 'link', text: t('link'), active: is('link'), run: openLink },
      { label: 'image', text: t('image'), run: () => picker.click() },
      { label: 'undo', text: '↶', run: (e) => e.chain().focus().undo().run() },
      { label: 'redo', text: '↷', run: (e) => e.chain().focus().redo().run() },
    ];
  });

  function openLink(e: Editor) {
    address = e.getAttributes('link').href ?? 'https://';
    linking = !linking;
  }

  function setLink() {
    const chain = editor!.chain().focus().extendMarkRange('link');
    if (address && address !== 'https://') chain.setLink({ href: address }).run();
    else chain.unsetLink().run();
    linking = false;
  }

  async function addImage() {
    const file = picker.files?.[0];
    if (!file) return;
    error = '';
    try {
      const saved = await upload(file, (part) => (status = t('uploading', { percent: Math.round(part * 100) })));
      editor?.chain().focus().setImage({ src: `/api/files/${saved.id}`, alt: '' }).run();
    } catch (err) {
      error = errorText(err);
    } finally {
      status = '';
      picker.value = '';
    }
  }
</script>

<div class="mt-1.5 rounded-xl border border-stone-400 bg-white">
  <div class="flex flex-wrap gap-1 border-b border-stone-200 p-1.5" role="toolbar" aria-label={label}>
    {#each tools as tool (tool.label)}
      <button
        type="button"
        class="min-h-9 min-w-9 rounded-lg px-2 py-1 hover:bg-stone-100 {tool.active ? 'bg-brand-soft text-brand-dark' : ''} {tool.label ===
        'bold'
          ? 'font-bold'
          : tool.label === 'italic'
            ? 'italic'
            : ''}"
        title={t(tool.label)}
        aria-label={t(tool.label)}
        aria-pressed={tool.active}
        onclick={() => editor && tool.run(editor)}>{tool.text}</button
      >
    {/each}
  </div>
  {#if linking}
    <div class="flex flex-wrap items-end gap-2 border-b border-stone-200 p-3">
      <label class="grow">{t('link_address')}
        <input class="field" type="url" bind:value={address} onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), setLink())} />
      </label>
      <button type="button" class="button" onclick={setLink}>{t('save')}</button>
      <button type="button" class="button-plain" onclick={() => ((address = ''), setLink())}>{t('remove_link')}</button>
    </div>
  {/if}
  <div {@attach mount}></div>
</div>
<input class="hidden" type="file" accept="image/png,image/jpeg,image/gif,image/webp" bind:this={picker} onchange={addImage} />
{#if status}<p class="mt-1 text-sm" role="status">{status}</p>{/if}
{#if error}<p class="mt-1 text-red-700" role="alert">{error}</p>{/if}
