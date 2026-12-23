import { createHash } from 'node:crypto';
import { readFileSync, readdirSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

const root = fileURLToPath(new URL('.', import.meta.url));
const files = ['package.json', 'package-lock.json', 'vite.config.ts', 'tsconfig.json', ...['src', 'static'].flatMap((dir) => readdirSync(resolve(root, dir), { recursive: true, withFileTypes: true })).filter((entry) => entry.isFile()).map((entry) => resolve(entry.parentPath, entry.name))].sort();
const hash = createHash('sha256');
for (const file of files) {
  const path = resolve(root, file);
  hash.update(path.slice(root.length));
  hash.update(readFileSync(path));
}

export default defineConfig({
  plugins: [
    sveltekit({
      preprocess: vitePreprocess(),
      version: { name: hash.digest('hex').slice(0, 16) },
      adapter: adapter({ pages: '../internal/app/webapp/frontend', assets: '../internal/app/webapp/frontend', fallback: 'index.html' }),
      paths: { base: '/ui' },
      serviceWorker: { register: false }
    })
  ],
  server: { proxy: { '/ui/api': 'http://localhost:7003', '/ui/static': 'http://localhost:7003' } }
});
