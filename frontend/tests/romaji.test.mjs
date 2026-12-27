import { romajiToKana } from "../src/lib/romaji.ts";

const kana = [
  { h: "あ", k: "ア", r: "a" }, { h: "い", k: "イ", r: "i" },
  { h: "う", k: "ウ", r: "u" }, { h: "え", k: "エ", r: "e" },
  { h: "お", k: "オ", r: "o" },
  { h: "か", k: "カ", r: "ka" }, { h: "き", k: "キ", r: "ki" },
  { h: "く", k: "ク", r: "ku" }, { h: "け", k: "ケ", r: "ke" },
  { h: "こ", k: "コ", r: "ko" },
  { h: "さ", k: "サ", r: "sa" }, { h: "し", k: "シ", r: "shi" },
  { h: "す", k: "ス", r: "su" }, { h: "せ", k: "セ", r: "se" },
  { h: "そ", k: "ソ", r: "so" },
  { h: "た", k: "タ", r: "ta" }, { h: "ち", k: "チ", r: "chi" },
  { h: "つ", k: "ツ", r: "tsu" }, { h: "て", k: "テ", r: "te" },
  { h: "と", k: "ト", r: "to" },
  { h: "な", k: "ナ", r: "na" }, { h: "に", k: "ニ", r: "ni" },
  { h: "ぬ", k: "ヌ", r: "nu" }, { h: "ね", k: "ネ", r: "ne" },
  { h: "の", k: "ノ", r: "no" },
  { h: "は", k: "ハ", r: "ha" }, { h: "ひ", k: "ヒ", r: "hi" },
  { h: "ふ", k: "フ", r: "fu" }, { h: "へ", k: "ヘ", r: "he" },
  { h: "ほ", k: "ホ", r: "ho" },
  { h: "ま", k: "マ", r: "ma" }, { h: "み", k: "ミ", r: "mi" },
  { h: "む", k: "ム", r: "mu" }, { h: "め", k: "メ", r: "me" },
  { h: "も", k: "モ", r: "mo" },
  { h: "や", k: "ヤ", r: "ya" }, { h: "ゆ", k: "ユ", r: "yu" },
  { h: "よ", k: "ヨ", r: "yo" },
  { h: "ら", k: "ラ", r: "ra" }, { h: "り", k: "リ", r: "ri" },
  { h: "る", k: "ル", r: "ru" }, { h: "れ", k: "レ", r: "re" },
  { h: "ろ", k: "ロ", r: "ro" },
  { h: "わ", k: "ワ", r: "wa" }, { h: "を", k: "ヲ", r: "wo" },
  { h: "ん", k: "ン", r: "n" },
  { h: "きゃ", k: "キャ", r: "kya" }, { h: "しゃ", k: "シャ", r: "sha" },
  { h: "ちゃ", k: "チャ", r: "cha" }, { h: "にゃ", k: "ニャ", r: "nya" },
  { h: "ひゃ", k: "ヒャ", r: "hya" }, { h: "みゃ", k: "ミャ", r: "mya" },
  { h: "りゃ", k: "リャ", r: "rya" }, { h: "ぎゃ", k: "ギャ", r: "gya" },
  { h: "ぢ", k: "ヂ", r: "ji" }, { h: "づ", k: "ヅ", r: "zu" },
  { h: "しゃ", k: "シャ", r: "sha" },
];

const cases = [
  ["hiragana", "a", "あ"],
  ["hiragana", "i", "い"],
  ["hiragana", "ka", "か"],
  ["hiragana", "sha", "しゃ"],
  ["hiragana", "kya", "きゃ"],
  ["hiragana", "ko", "こ"],
  ["katakana", "ko", "コ"],
  ["katakana", "sha", "シャ"],

  ["hiragana", "kon", "こん"],
  ["hiragana", "konichi", "こにち"],
  ["hiragana", "konnichi", "こんにち"],
  ["hiragana", "konnnichiwa", "こんにちわ"],
  ["hiragana", "konnnnichi", "こんんにち"],
  ["hiragana", "nihon", "にほん"],
  ["hiragana", "kin'ya", "きんや"],
  ["hiragana", "kinya", "きにゃ"],

  ["hiragana", "katte", "かって"],
  ["hiragana", "katta", "かった"],
  ["katakana", "katta", "カッタ"],
  ["hiragana", "tte", "って"],
  ["hiragana", "sshi", "っし"],

  ["hiragana", "a ", "あ "],
  ["hiragana", "a.", "あ."],

  ["katakana", "ko-", "コー"],
  ["hiragana", "ko-", "こ-"],
];

let failures = 0;
for (const [mode, input, want] of cases) {
  const got = romajiToKana(input, mode, kana);
  if (got !== want) {
    console.error(`FAIL: romajiToKana(${JSON.stringify(input)}, ${mode}) = ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
    failures++;
  }
}

if (failures > 0) {
  console.error(`\n${failures} romaji→kana converter test(s) failed`);
  process.exit(1);
}
console.log(`ok — ${cases.length} romaji→kana cases pass`);