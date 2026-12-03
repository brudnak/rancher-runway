import mammoth from 'mammoth/mammoth.browser.js';

export async function readDOCX(file) {
  const result = await mammoth.extractRawText({ arrayBuffer: await file.arrayBuffer() });
  if (!result.value.trim()) {
    throw new Error('No text found in this document. Paste the planner text instead.');
  }
  return result.value;
}
