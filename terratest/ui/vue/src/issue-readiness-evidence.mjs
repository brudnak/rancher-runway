export const matchVerdict = match => match?.verdict?.replaceAll('_', ' ') || 'unknown';

export function imageLookupStatus(image) {
  if (image?.error) return `Lookup failed: ${image.error}`;
  if (image?.found) return '';
  if (image?.found === false && image.reference) return 'Image not found';
  return 'Image observation unavailable';
}

function imageEvidence(role, image) {
  const lines = [`${role} image: ${image?.reference || 'Reference unavailable'}`];
  const status = imageLookupStatus(image);
  if (status) lines.push(`  ${status}`);

  lines.push(`  Platform digest: ${image?.platformDigest || 'Unavailable'}`);
  if (image?.digest && image.digest !== image.platformDigest) {
    lines.push(`  Registry digest: ${image.digest}`);
  }
  return lines;
}

export function buildReadinessEvidence(report, build) {
  const lines = [
    'Runway registry build evidence',
    `Issue: ${report.issue?.html_url || report.issue?.title || 'Unavailable'}`,
    `Registry: ${build.registry || build.label || 'Unavailable'}`,
    `Tag: ${build.tag || 'Unavailable'}`,
    `Scan started: ${report.checkedAt || 'Unavailable'}`,
    `Platform: ${report.platform || 'Unavailable'}`,
    `Build availability: ${build.ready === true ? 'Proven' : 'Unconfirmed'}`,
  ];
  if (Number.isInteger(build.includedFixes) && Number.isInteger(build.requiredFixes)) {
    lines.push(`Required fixes proven: ${build.includedFixes} / ${build.requiredFixes}`);
  }
  if (report.complete === false) lines.push('Overall issue scan: Incomplete');
  lines.push('', ...imageEvidence('Server', build.server), ...imageEvidence('Agent', build.agent));

  lines.push('', 'PR evidence');
  if (!build.matches?.length) lines.push('No PR comparisons recorded.');
  for (const match of build.matches || []) {
    lines.push(match.pr || 'PR unavailable');
    for (const [role, result] of [['Server', match.server], ['Agent', match.agent]]) {
      lines.push(`  ${role}: ${matchVerdict(result)}${result?.reason ? ' — ' + result.reason : ''}`);
      if (result?.componentImage) lines.push(`    Component image: ${result.componentImage}`);
      if (result?.componentDigest) lines.push(`    Component platform digest: ${result.componentDigest}`);
      for (const url of [result?.evidenceUrl, result?.chartUrl, result?.compareUrl || result?.commitUrl]) {
        if (url) lines.push(`    ${url}`);
      }
    }
  }
  return lines.join('\n');
}
