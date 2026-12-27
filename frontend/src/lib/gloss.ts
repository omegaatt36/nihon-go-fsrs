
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
