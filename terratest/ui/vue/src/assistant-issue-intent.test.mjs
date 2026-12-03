import assert from 'node:assert/strict';
import test from 'node:test';
import {isFixEnvironmentRequest, requestMatchesFixes, requestMatchesIssue} from './assistant-fix-environment.mjs';

test('the operator can ask naturally for a fix environment without turning explanations into scans', () => {
  for (const question of ['spin up an env that has that fix', 'Spin me up a Rancher with that patch', 'Build an environment for this issue', 'Can you provision an HA with the fix?']) {
    assert.equal(isFixEnvironmentRequest(question),true,question);
  }
  for (const question of ['Don’t spin up an env with this fix', 'I do not want you to launch an environment for this bug', 'Does this build have the fix?', 'How do I spin up an environment for an issue?', 'Why did my environment fail to start after the fix?']) {
    assert.equal(isFixEnvironmentRequest(question),false,question);
  }
});

test('explicit issue and pull references keep their repository and role', () => {
  const url='https://github.com/rancher/rancher/issues/42', proof=['https://github.com/rancher/webhook/pull/417'];
  for (const question of ['for issue 42', 'with PR #417', 'for rancher/rancher#42']) assert.equal(requestMatchesIssue(question,url),true,question);
  for (const question of ['for issue 7','for rancher/webhook#42','for https://github.com/rancher/webhook/issues/42']) assert.equal(requestMatchesIssue(question,url),false,question);
  for (const question of ['with PR #417','for pull request rancher/webhook#417','with https://github.com/rancher/webhook/pull/417']) assert.equal(requestMatchesFixes(question,proof),true,question);
  for (const question of ['with PR #42','for pull request rancher/rancher#417','with https://github.com/rancher/rancher/pull/417']) assert.equal(requestMatchesFixes(question,proof),false,question);
});
