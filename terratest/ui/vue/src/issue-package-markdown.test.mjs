import test from 'node:test';import assert from 'node:assert/strict';
import {packageMarkdownBlocks,packageMarkdownInline} from './issue-package-markdown.mjs';
test('generated report punctuation stays literal and escaped pipes stay in one table cell',()=>{const [table]=packageMarkdownBlocks('| Case | Outcome |\n| --- | --- |\n| left \\| right | Passed |');assert.equal(table.rows[0].length,2);assert.equal(packageMarkdownInline(table.rows[0][0]),'left | right');assert.equal(packageMarkdownInline('CATTLE\\_CONFIG \\*literal\\*'),'CATTLE_CONFIG *literal*');});
test('report entities and HTML remain inert without showing doubled escapes',()=>{const value=packageMarkdownInline('&lt;script&gt;alert(1)&lt;/script&gt; &amp;lt;');assert.equal(value,'&lt;script&gt;alert(1)&lt;/script&gt; &amp;lt;');assert.ok(!packageMarkdownInline('[click](javascript:alert)').includes('<a'));assert.ok(!packageMarkdownInline('![remote](https://example.test/pixel)').includes('<img'));});
test('generated issue URLs containing escaped underscores remain correct',()=>{const rendered=packageMarkdownInline('https://github.com/test\\_owner/repo/issues/1');assert.ok(rendered.includes('href="https://github.com/test_owner/repo/issues/1"'));});

test('assistant replies link explicit web URLs and keep relative suggestions as text',()=>{
  const html=packageMarkdownInline('[guide](docs/test.md) and [website](https://example.test/guide)', true);
  assert.equal((html.match(/<a /g)||[]).length,1);
  assert.ok(html.includes('href="https://example.test/guide"'));
  assert.ok(!html.includes('github.com/rancher/tests'));
});
