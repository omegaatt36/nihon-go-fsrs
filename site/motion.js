// Plays the page's animations and the Copy button. The HTML and CSS already
// show every final state; the .motion class, set in the page head unless the
// visitor asked for reduced motion, is what lets anything start hidden.

for (const button of document.querySelectorAll('[data-copy]')) {
  if (!navigator.clipboard) break;
  const label = button.textContent;
  button.hidden = false;
  button.addEventListener('click', async () => {
    try { await navigator.clipboard.writeText(document.getElementById(button.dataset.copy).textContent); } catch { return; }
    button.textContent = button.dataset.done;
    setTimeout(() => { button.textContent = label; }, 2000);
  });
}

if (document.documentElement.classList.contains('motion')) {
  playCurve(document.querySelector('[data-hero]'));

  // Only what is still below the screen waits, so nothing in view disappears.
  // It starts once half of it shows, or it fills a good part of a small screen.
  const seen = new IntersectionObserver(entries => {
    for (const { intersectionRatio, intersectionRect, target } of entries) {
      if (intersectionRatio < 0.5 && intersectionRect.height < innerHeight * 0.4) continue;
      seen.unobserve(target);
      target.classList.remove('wait');
      if (target.matches('.kana')) setTimeout(() => target.classList.add('seen'), 1800);
    }
  }, { threshold: [0.1, 0.2, 0.3, 0.4, 0.5] });
  for (const target of document.querySelectorAll('.rise, .scene')) {
    if (target.getBoundingClientRect().top < innerHeight) continue;
    target.classList.add('wait');
    seen.observe(target);
  }
}

// Draws the forgetting curve from day 0 while the word's ink fades with the
// chance of recalling it; each review stops the pen, stamps the day and inks
// the word again.
function playCurve(hero) {
  const find = name => hero.querySelector(`[data-${name}]`);
  const [ink, drawn, pen, day, line, replay] = ['ink', 'drawn', 'pen', 'day', 'line', 'replay'].map(find);
  const points = line.getAttribute('d').slice(1).split('L').map(point => point.trim().split(' ').map(Number)).map(([x, y]) => [x / 10, y]);
  const stamps = [...hero.querySelectorAll('[data-stamp]')].map(element => ({ element, at: Number(element.dataset.stamp) }));
  const lastDay = Number(day.textContent.match(/\d+/)[0]);
  const reviewAt = 100 * 10 / 12; // the 90% line on the chart's 100% to 88% scale
  const speed = 13; // percent of the chart per second
  const pause = 900;

  // The height of the curve at x, before the review when one falls exactly there.
  const heightAt = x => {
    const next = points.findIndex(point => point[0] >= x);
    if (next < 1) return points[0][1];
    const [[x0, y0], [x1, y1]] = [points[next - 1], points[next]];
    return x1 === x0 ? y1 : y0 + (y1 - y0) * (x - x0) / (x1 - x0);
  };
  const show = (x, y) => {
    drawn.style.clipPath = `inset(-2rem ${100 - x}% -2rem 0)`;
    pen.style.left = `${x}%`;
    pen.style.top = `${y}%`;
    ink.style.opacity = String(1 - 0.86 * Math.min(1, y / reviewAt));
    day.textContent = day.dataset.format.replace('{n}', String(Math.round(lastDay * (x / 100) ** 2)));
  };

  let frame = 0;
  const finish = () => {
    hero.classList.remove('playing', 'asking');
    hero.classList.add('done');
    for (const element of [drawn, pen, ink]) element.removeAttribute('style');
    replay.hidden = false;
  };
  const start = () => {
    cancelAnimationFrame(frame);
    hero.classList.remove('done', 'asking');
    hero.classList.add('playing');
    for (const { element } of stamps) element.classList.remove('hit');
    let x = 0, next = 0, resumeAt = 0, last = performance.now();
    const step = now => {
      const elapsed = Math.min(Math.max(now - last, 0), 100); // a hidden tab does not skip ahead
      last = now;
      if (resumeAt > 0) {
        resumeAt -= elapsed;
        if (resumeAt <= 0) hero.classList.remove('asking');
      } else {
        x = Math.min(100, x + speed * elapsed / 1000);
        const stamp = stamps[next];
        if (stamp && x >= stamp.at) {
          x = stamp.at;
          next++;
          resumeAt = pause;
          stamp.element.classList.add('hit');
          hero.classList.add('asking');
          show(x, 0);
        } else show(x, heightAt(x));
      }
      if (x < 100) frame = requestAnimationFrame(step);
      else finish();
    };
    show(0, 0);
    frame = requestAnimationFrame(step);
  };
  replay.addEventListener('click', start);
  start();
}
