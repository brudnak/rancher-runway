// Only an affirmative request naming a supported build opens the local launch
// controls. The model's prose is never interpreted as a provisioning command.
export function assistantLaunchRequest(text, previous) {
  const question = String(text || '').trim().toLowerCase().replace(/[`’]/g, c => c === '’' ? "'" : '')
    .replace(/[.!?]+$/, '').replace(/\s+/g, ' ').trim();
  const targetReply = previous && question.match(/^(?:(?:actually[, ]+)?(?:use |on |switch to )?)(aws(?: ha)?|linode(?: docker)?|docker)(?: instead| please)?$/);
  if (targetReply) return {...previous, target:targetReply[1].startsWith('aws') ? 'ha-rke2' : 'linode-docker-cattle'};
  if (previous && /^(?:latest head[, ]+just head|just (?:the )?(?:latest )?head|(?:the )?latest head|head|(?:can you|you can'?t|can'?t you) launch it)$/.test(question)) {
    return {...previous, tag:question.includes('head') ? 'head' : previous.tag};
  }
  const action = /^(?:(?:hey[, ]+)?(?:can|could|would) you )?(?:please )?(?:spin (?:me |us )?up|stand up|bring up|set up|start|launch|deploy|provision|create|run) (?:me |us )?(?:(?:a|an|the) )?/;
  if (!action.test(question)) return null;
  let target = '';
  const request = question.replace(action, '').replace(/ (?:on|using|in|with) (?:an? )?(aws(?: ha)?|linode(?: docker)?|docker)$/, (_, provider) => {
    target = provider.startsWith('aws') ? 'ha-rke2' : 'linode-docker-cattle';
    return '';
  });
  const build = request.replace(/^(?:latest )?rancher(?: (?:environment|env|build|cluster))? (?:with |at |on )?(?:the )?/, '')
    .replace(/ (?:rancher(?: (?:environment|env|build|cluster))?|environment|env|cluster|build)$/, '').replace(/^latest /, '');
  if (!/^(?:v?\d+\.\d+(?:\.\d+)?-)?head$/.test(build)) return null;
  return {tag:build.replace(/^v/, ''), target};
}

export function launchSetupRequest(action, options = {}) {
  const detail = {action, ...options};
  document.getElementById('interactiveSetupRoot')?.dispatchEvent(new CustomEvent('runway:launch-environment', {detail}));
  return detail.result || {error:'Setup is still loading. Try again when the workspace is ready.'};
}

// The turn owns its review so closing Ask or switching providers during
// resolution does not repeat a submission or lose a successful launch.
export async function checkLaunchPlan(review) {
  review.phase = 'resolving';
  review.error = '';
  try {
    for (;;) {
      const state = await launchSetupRequest('state', {reviewId:review.id});
      if (state.expired) {
        Object.assign(review, {phase:'expired', id:'', error:'This plan is no longer available.'});
        return;
      }
      if (state.error) {
        Object.assign(review, {phase:'error', id:'', error:state.error});
        return;
      }
      if (state.phase === 'review' && state.plan) {
        Object.assign(review, {phase:'ready', plan:state.plan});
        return;
      }
      if (state.phase !== 'resolving') throw new Error('Runway could not read the resolved plan.');
      await new Promise(resolve => setTimeout(resolve, 1200));
    }
  } catch (error) {
    Object.assign(review, {phase:'disconnected', error:error.message || 'Could not reach Setup.'});
  }
}

export async function prepareLaunchPlan(request, review, target, acceptedRevision = '') {
  review.error = '';
  const options = {tag:request.tag, target};
  const preview = launchSetupRequest('preview', options);
  review.target = preview.target || target || 'ha-rke2';
  if (preview.error) {
    Object.assign(review, {phase:'error', error:preview.error});
    return;
  }
  if (preview.custom && preview.revision !== acceptedRevision) {
    Object.assign(review, {phase:'custom', count:preview.count, revision:preview.revision});
    return;
  }
  Object.assign(review, {phase:'resolving', settings:null, plan:'', id:''});
  try {
    const result = await launchSetupRequest('resolve', {...options, revision:preview.revision});
    review.settings = result.settings;
    if (!result.reviewId) throw new Error(result.error || 'Runway could not prepare the plan.');
    review.id = result.reviewId;
    await checkLaunchPlan(review);
    if (review.nextTarget && review.phase === 'ready') {
      const next = review.nextTarget;
      review.nextTarget = '';
      await changeLaunchTarget(request, review, next);
    }
  } catch (error) {
    Object.assign(review, {phase:'error', error:error.message || 'Runway could not prepare the plan.'});
  }
}

export async function respondToLaunchPlan(review, action) {
  if (review.phase !== 'ready') return false;
  Object.assign(review, {phase:action === 'start' ? 'starting' : 'discarding', error:''});
  try {
    const result = await launchSetupRequest(action, {reviewId:review.id});
    if (result.expired) {
      Object.assign(review, {phase:'expired', id:'', error:'This plan has been closed or replaced in Setup.'});
      return false;
    }
    if (result.error) throw new Error(result.error);
    if (action === 'start' && !result.runId) throw new Error('Runway has not returned a run ID. Check Runs for the result.');
    Object.assign(review, {phase:action === 'start' ? 'started' : 'discarded', runId:result.runId, id:''});
    return true;
  } catch (error) {
    Object.assign(review, {phase:'ready', error:error.message || 'Runway could not accept the plan.'});
    return false;
  }
}


export async function changeLaunchTarget(request, review, target) {
  if (review.phase === 'resolving') {
    review.nextTarget = target;
    return;
  }
  if (target === review.target || ['started','starting','discarding','disconnected','discarded'].includes(review.phase)) return;
  if (review.phase === 'ready' && !await respondToLaunchPlan(review, 'discard')) return;
  await prepareLaunchPlan(request, review, target);
}
