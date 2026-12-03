import * as pdfjs from 'pdfjs-dist/legacy/build/pdf.mjs';
import pdfWorkerSource from 'pdfjs-dist/legacy/build/pdf.worker.min.mjs?raw';

function pageText(items) {
  // In planning tables, nearby baselines are one row even if the PDF stores columns separately.
  const lines = [];
  for (const item of items) {
    if (!('str' in item) || !item.str.trim()) continue;
    const y = item.transform[5];
    let line = lines.find(row => Math.abs(row.y - y) < 3);
    if (!line) {
      line = { y, items: [] };
      lines.push(line);
    }
    line.items.push(item);
  }
  return lines.sort((a, b) => b.y - a.y).map(line =>
    line.items.sort((a, b) => a.transform[4] - b.transform[4]).map(item => item.str).join(' ')
  ).join('\n');
}

async function extractText(task) {
  const document = await task.promise;
  if (document.numPages > 100) {
    throw new Error('This plan has more than 100 pages. Export just the release-planning pages.');
  }
  const pages = [];
  for (let number = 1; number <= document.numPages; number++) {
    const page = await document.getPage(number);
    try {
      const content = await page.getTextContent();
      pages.push(pageText(content.items));
    } finally {
      page.cleanup();
    }
  }
  const text = pages.join('\n');
  if (!text.trim()) {
    throw new Error('This PDF has no selectable text. OCR is not available; paste the planner text or import a DOCX export.');
  }
  return text;
}

export async function readPDF(file) {
  const data = new Uint8Array(await file.arrayBuffer());
  const workerURL = URL.createObjectURL(new Blob([pdfWorkerSource], { type: 'text/javascript' }));
  let task;
  let timer;
  try {
    pdfjs.GlobalWorkerOptions.workerSrc = workerURL;
    task = pdfjs.getDocument({ data, isEvalSupported: false, useSystemFonts: false });
    const interrupted = new Promise((_, reject) => {
      task.onPassword = () => reject(new Error('This PDF requires a password. Import an unlocked copy or paste the planner text.'));
      timer = setTimeout(() => reject(new Error('PDF extraction timed out. Try a smaller export or paste the planner text.')), 30000);
    });
    return await Promise.race([extractText(task), interrupted]);
  } finally {
    clearTimeout(timer);
    try {
      await task?.destroy();
    } finally {
      URL.revokeObjectURL(workerURL);
    }
  }
}
