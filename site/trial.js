// One round of the app's on'yomi drill: a few guesses, then the rules behind
// them, then other kanji. It runs in the page alone and keeps nothing.

const guesses = 2; // for each rule, before it is shown
const answers = 3; // for each rule, afterwards

function shuffled(list, random) {
  const out = [...list];
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

// Draws the questions asked before and after the rules. No kanji comes twice,
// and neither do two that share a reading before the rules are shown, since the
// first would answer the second.
export function draw(rules, random = Math.random) {
  const before = [], after = [];
  for (const rule of rules) {
    const first = [], rest = [];
    for (const kanji of shuffled(rule.kanji, random)) {
      const fresh = first.length < guesses && !first.some(other => other.answer === kanji.options[0]);
      (fresh ? first : rest).push({ ...kanji, rule: rule.id, answer: kanji.options[0], options: shuffled(kanji.options, random) });
    }
    before.push(...first);
    after.push(...rest.slice(0, answers));
  }
  return { before: shuffled(before, random), after: shuffled(after, random) };
}

const right = questions => questions.filter(question => question.picked === question.answer).length;

// Which of the three endings a round gets: the rules helped, there was nothing
// left to improve, or neither.
export function outcome(before, after) {
  const share = questions => right(questions) / questions.length;
  if (share(after) > share(before)) return 'better';
  return share(after) === 1 ? 'perfect' : 'same';
}

const filled = (format, values) => format.replace(/\{(\w+)\}/g, (_, name) => values[name]);

function start(main) {
  const rules = JSON.parse(main.querySelector('#trial-rules').textContent);
  const at = name => main.querySelector(`[data-${name}]`);
  const stages = [...main.querySelectorAll('[data-stage]')];
  const fill = (name, values) => { at(name).textContent = filled(at(name).dataset.format, values); };
  let round, asked, turn;

  // The focus follows to what is new, so that a keyboard or a screen reader goes on from there.
  function show(name, focus = true) {
    for (const stage of stages) stage.hidden = stage.dataset.stage !== name;
    if (!focus) return;
    const shown = stages.find(stage => !stage.hidden);
    shown.querySelector('h2').focus({ preventScroll: true });
    shown.scrollIntoView({ block: 'nearest' });
  }

  function ask(focus) {
    const question = round[asked][turn];
    at('count').textContent = filled(at('count').dataset[asked], { n: turn + 1, total: round[asked].length });
    at('kanji').textContent = question.char;
    at('traditional').textContent = question.traditional ? filled(at('traditional').dataset.format, { form: question.traditional }) : '';
    at('sound').textContent = question.sound;
    at('question').textContent = at('question').dataset[asked];
    at('verdict').textContent = at('why').textContent = '';
    // Room for the verdict and the button is kept from the start, so the page stays put when they come.
    at('next').hidden = at('verdict').parentElement.hidden = asked === 'before';
    at('next').disabled = true;
    at('options').replaceChildren(...question.options.map(reading => {
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = reading;
      button.addEventListener('click', () => pick(question, reading));
      return button;
    }));
    show('ask', focus);
  }

  function pick(question, reading) {
    question.picked = reading;
    // Before the rules, saying which guess was right would already give them away.
    if (asked === 'before') { advance(); return; }
    for (const button of at('options').children) {
      button.disabled = true;
      button.classList.toggle('right', button.textContent === question.answer);
      button.classList.toggle('missed', button.textContent === reading && reading !== question.answer);
    }
    const correct = reading === question.answer;
    at('verdict').textContent = filled(at('verdict').dataset[correct ? 'right' : 'wrong'], question);
    const rule = rules.find(rule => rule.id === question.rule);
    fill('why', { ...question, from: rule.from, to: rule.to });
    at('next').disabled = false;
    at('next').focus({ preventScroll: true });
    at('next').scrollIntoView({ block: 'nearest' });
  }

  function advance() {
    turn++;
    if (turn < round[asked].length) ask(true);
    else if (asked === 'before') teach();
    else finish();
  }

  function teach() {
    fill('guessed', { right: right(round.before), total: round.before.length });
    at('guesses').replaceChildren(...round.before.map(question => {
      const item = document.createElement('li');
      const reading = document.createElement('span');
      const correct = question.picked === question.answer;
      reading.lang = 'ja';
      reading.textContent = `${question.char} ${question.answer}`;
      item.className = correct ? 'right' : 'missed';
      item.append(reading);
      if (!correct) {
        const wrong = document.createElement('del');
        wrong.lang = 'ja';
        wrong.textContent = question.picked;
        item.append(' ', wrong);
      }
      return item;
    }));
    show('rules');
  }

  function finish() {
    at('result').textContent = at('result').dataset[outcome(round.before, round.after)];
    for (const part of ['before', 'after']) fill(`score-${part}`, { right: right(round[part]), total: round[part].length });
    show('done');
  }

  function begin(focus) {
    round = draw(rules);
    asked = 'before';
    turn = 0;
    ask(focus);
  }

  at('next').addEventListener('click', advance);
  at('learned').addEventListener('click', () => { asked = 'after'; turn = 0; ask(true); });
  at('again').addEventListener('click', () => begin(true));
  begin(false);
}

if (typeof document !== 'undefined') start(document.querySelector('.trial'));
