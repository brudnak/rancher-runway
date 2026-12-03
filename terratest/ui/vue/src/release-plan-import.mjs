import { confluencePlanText } from './release-plan-text.mjs';

export async function readPlanFile(file) {
  const extension = file.name.split('.').pop().toLowerCase();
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
    case 'pdf': {
      const { readPDF } = await import('./release-plan-pdf.mjs');
      return readPDF(file);
    }
    default:
      throw new Error('Choose a Confluence Word export, DOCX, PDF, or text file.');
  }
}
