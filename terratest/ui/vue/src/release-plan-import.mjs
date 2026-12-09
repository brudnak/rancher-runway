import { confluencePlanText } from './release-plan-text.mjs';

export async function readPlanFile(file) {
  const extension = file.name.split('.').pop().toLowerCase();
  const exportHint = 'Download the Tentative Release Planning document from Confluence as a Word export and upload it here.';
  if (extension === 'pdf' || file.type.split(';')[0] === 'application/pdf' ||
      /^\s*%PDF-/.test(await file.slice(0, 1024).text())) {
    throw new Error('PDF files are unsupported. ' + exportHint);
  }
  switch (extension) {
    case 'txt':
    case 'md':
      return file.text();
    case 'doc':
    case 'html':
    case 'htm':
    case 'mht':
    case 'mhtml':
      return confluencePlanText(await file.text());
    case 'docx': {
      const { readDOCX } = await import('./release-plan-docx.mjs');
      return readDOCX(file);
    }
    default:
      throw new Error(exportHint);
  }
}
