import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [
    tailwindcss(),
    // The Go server sends index.html for every page and serves the .br and .gz files.
    sveltekit({ adapter: adapter({ fallback: 'index.html', precompress: true }) }),
  ],
  server: { proxy: { '/api': 'http://localhost:8080' } },
});
