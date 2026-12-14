// Glosses may carry part-of-speech tags inline: "[名•他動3]統一，總括起來",
// and several senses are joined with "; [副]…". Shown raw they read as noise, so
// the tag is split off and rendered as its own badge.

export interface Sense {
  tags: string;
  text: string;
}

export function parseGloss(raw: string): Sense[] {
  return raw
    .split(/;\s*(?=\[)/)
    .map((part): Sense => {
      const match = /^\[([^\]]*)\]\s*([\s\S]*)$/.exec(part.trim());
      return match ? { tags: match[1].replace(/[•.]/g, '・'), text: match[2].trim() } : { tags: '', text: part.trim() };
    })
    .filter((sense) => sense.text || sense.tags);
}
