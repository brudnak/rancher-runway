const ignored = new Set(('a about all am an and any are as at be by can could did do does for from give have how i in is it keep ' +
  'list me my note notes of on or our personal please recall remember save saved show something tell that the there ' +
  'these this to use was we what when where which with would you').split(' '));

function words(value) {
  return new Set((String(value || '').toLowerCase().match(/[\p{L}\p{N}][\p{L}\p{N}_.-]*/gu) || [])
    .map(word => word.replace(/[._-]+$/g, '')).filter(word => word.length > 1 && !ignored.has(word)));
}

export function requestedNoteDraft(query) {
  const command = String(query || '').trim();
  const match = /^(?:please\s+)?(?:save\s+(?:a\s+|this\s+)?note\s*:\s*|remember\s+that\s+)([\s\S]+)$/i.exec(command);
  if (!match) return '';
  const text = match[1].trim();
  if (!/[\p{L}\p{N}]/u.test(text)) return '';
  if (/^(?:please\s+)?remember\b/i.test(command) && (
    text.endsWith('?') || /^(?:this|that|it|for later|for next time)[.!]?$/i.test(text)
  )) return '';
  return text;
}

// An explicit request to see personal memory opens the local editor in any
// provider mode. A question about how memory works stays in the usual chat.
export function requestedNoteSearch(query) {
  const text = String(query || '').trim().replace(/[?!.]+$/, '').trim();
  if (/^what (?:do you (?:remember|know)|have you (?:saved|remembered)) about me$/i.test(text)) return '';
  const match = /^(?:please\s+)?(?:what (?:have i saved|do i have saved|did i save)|(?:open|list|show(?: me)?|search|find) my (?:saved |personal )?notes|what are my (?:saved |personal )?notes)(?: (?:for|on|about) (.+))?$/i.exec(text);
  return match ? (match[1] || '').trim() : null;
}

export function similarSavedNotes(notes, draft) {
  const terms = [...words(draft)];
  if (terms.length < 2) return [];
  const ranked = [];
  for (const note of notes) {
    const contents = words(note.text);
    const shared = terms.filter(term => contents.has(term)).length;
    const similarity = 2 * shared / (terms.length + contents.size);
    if (shared >= 2 && similarity >= 0.6) ranked.push({note, similarity});
  }
  return ranked.sort((a, b) => b.similarity - a.similarity).slice(0, 3).map(row => row.note);
}

export function matchingSavedNotes(notes, query) {
  const text = String(query || '').trim();
  if (!text) return [];
  const terms = [...words(text)];
  if (!terms.length) {
    return /\b(?:my (?:saved |personal )?notes|saved notes|what (?:did i|have i) (?:save|saved))\b/i.test(text)
      ? notes.slice(0, 3) : [];
  }
  return notes.map(note => {
    const contents = words(note.text);
    const matches = terms.filter(term => contents.has(term)).length;
    return {note, matches};
  }).filter(row => row.matches >= Math.ceil(terms.length / 3))
    .sort((a,b) => b.matches - a.matches).slice(0, 3).map(row => row.note);
}

export function savedNoteContext(note) {
  return 'Saved note [' + note.id + ']\n' + note.text;
}
