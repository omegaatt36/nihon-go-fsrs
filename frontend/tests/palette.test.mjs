import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8');
const colors = (css, selector) => {
  const start = css.indexOf(selector);
  assert.ok(start >= 0, `${selector} not found`);
  return Object.fromEntries([...css.slice(start, css.indexOf('}', start)).matchAll(/--([\w-]+): (#[0-9a-f]{6});/g)].map(match => match.slice(1)));
};
const luminance = hex => [1, 3, 5].map(at => parseInt(hex.slice(at, at + 2), 16) / 255)
  .map(value => value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4)
  .reduce((sum, value, channel) => sum + value * [0.2126, 0.7152, 0.0722][channel], 0);
const contrast = (a, b) => {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (light + 0.05) / (dark + 0.05);
};

const app = read('../src/lib/style.css');
const site = read('../../site/style.css');
const themes = {
  light: { app: colors(app, ':root {'), site: colors(site, ':root {') },
  dark: { app: colors(app, ':root.dark {'), site: colors(site.slice(site.indexOf('prefers-color-scheme: dark')), ':root {') },
};
const surfaces = ['bg', 'surface', 'surface-2'];
const text = [
  ...['ink', 'ink-2', 'accent', 'good', 'bad'].flatMap(color => surfaces.map(surface => [color, surface])),
  ...['accent', 'good', 'bad'].flatMap(color => [[color, `${color}-soft`], ['ink', `${color}-soft`]]),
  ['ink-2', 'accent-soft'], ['accent-ink', 'accent'],
];

for (const [name, theme] of Object.entries(themes)) {
  test(`${name} text is at least 4.5:1 and control borders 3:1`, () => {
    for (const [color, surface] of text) {
      const ratio = contrast(theme.app[color], theme.app[surface]);
      assert.ok(ratio >= 4.5, `--${color} on --${surface} is ${ratio.toFixed(2)}:1`);
    }
    for (const surface of surfaces) {
      const ratio = contrast(theme.app['line-strong'], theme.app[surface]);
      assert.ok(ratio >= 3, `--line-strong on --${surface} is ${ratio.toFixed(2)}:1`);
    }
    for (const [color, surface] of [['field-ink', 'field'], ['field-ink-2', 'field'], ['bad-ink', 'bad']]) {
      const ratio = contrast(theme.site[color], theme.site[surface]);
      assert.ok(ratio >= 4.5, `website --${color} on --${surface} is ${ratio.toFixed(2)}:1`);
    }
  });

  test(`the website has the app's ${name} colors`, () => {
    const shared = Object.keys(theme.site).filter(color => color in theme.app);
    assert.ok(shared.length >= 12);
    for (const color of shared) assert.equal(theme.site[color], theme.app[color], `--${color}`);
  });
}
