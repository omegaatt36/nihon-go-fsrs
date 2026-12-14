import type { Segment } from './models.ts';
export function parseRuby(value: string): Segment[] {
  const chars=[...value]; const segments: Segment[]=[]; let textStart=0;
  for(let i=0;i<chars.length;i++) {
    if(chars[i] !== '[') continue;
    const close=chars.indexOf(']',i+1); if(close<0) break;
    let wordStart=i;
    while(wordStart>textStart && chars[wordStart-1] !== ' ') wordStart--;
    if(wordStart>textStart) {
      let end=wordStart; while(end>textStart && chars[end-1]===' ') end--;
      segments.push({Text:chars.slice(textStart,end).join(''),Reading:''});
    }
    segments.push({Text:chars.slice(wordStart,i).join(''),Reading:chars.slice(i+1,close).join('')});
    i=close; textStart=close+1;
  }
  if(textStart<chars.length) segments.push({Text:chars.slice(textStart).join(''),Reading:''});
  return segments;
}
