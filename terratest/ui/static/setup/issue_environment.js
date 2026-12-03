const invalidateSetupBuildPicker = () => {
  setupRootEl.dataset.buildRevision = String(Number(setupRootEl.dataset.buildRevision || 0) + 1)
  const picker = byId('setupBuildPicker')
  if (picker?.open) picker.close()
  byId('setupBuildPickerError').textContent = ''
}

// Ask uses the same configuration, resolver and approval as Setup. Only
// display fields are returned to the chat. Credentials stay with the form.
let assistantResolving = false
const submitAssistantLaunch = async () => {
  const invalid = validateSetup()
  if (invalid) return {error:invalid.message}
  syncDownstreamLinodePlansInput()
  const form = new FormData(setupFormEl)
  assistantResolving = true
  beginResolutionUI()
  try {
    const receipt = await submitSetupFormWithoutHTMX(form)
    if (!receipt.reviewId || receipt.status !== 'resolving') {
      assistantResolving = false
      startSetupStatePolling()
      return {error:'Another plan is already open in Setup.'}
    }
    return {reviewId:receipt.reviewId}
  } catch (error) {
    assistantResolving = false
    setPhase('editor')
    setSubmittingState(false)
    return {error:error.message || 'Runway could not prepare the plan.'}
  }
}

const bindAssistantLaunch = () => {
  if (!embeddedSetup) return
  setupRootEl.addEventListener('runway:launch-environment', event => {
    const request = event.detail
    if (!request) return
    if (request.action === 'state') {
      request.result = fetchSetupSnapshot().then(snapshot => {
        if (snapshot.reviewId !== request.reviewId) return {expired:true}
        applySetupSnapshot(snapshot)
        if (snapshot.phase !== 'resolving') assistantResolving = false
        return {phase:snapshot.phase, plan:snapshot.plan, error:snapshot.error}
      })
      return
    }
    if (request.action === 'start' || request.action === 'discard') {
      if (!request.reviewId || setupRootEl.dataset.phase !== 'review' || displayedReviewID !== request.reviewId) {
        request.result = {expired:true}
      } else {
        request.result = sendResponse(request.action === 'start' ? 'continue' : 'cancel', request.reviewId)
      }
      return
    }
    if (!['preview', 'resolve'].includes(request.action)) return
    const target = request.target || (isLinodeDockerDeployment() ? deploymentType : 'ha-rke2')
    if (!['ha-rke2', 'linode-docker-cattle'].includes(target) || !/^(?:\d+\.\d+(?:\.\d+)?-)?head$/.test(request.tag)) return
    const locked = setupActionLockReason() || (confirmingSetup && 'A plan is being prepared in Setup.') ||
      (setupRootEl.dataset.phase !== 'editor' && 'Finish the current Setup review first.')
    if (locked) { request.result = {target, error:locked}; return }
    if (target !== deploymentType && panelLifecycleDetail?.busyByDeployment?.[target]) {
      request.result = {target, error:panelLifecycleDetail.message || 'This deployment is currently busy.'}
      return
    }
    const rows = target === deploymentType ? versions : deploymentVersionSets.get(target) || seedVersionsForDeployment(target)
    const agents = target === deploymentType ? agentImages : deploymentAgentImageSets.get(target) || []
    const downstream = target === deploymentType ? downstreamLinodePlans : deploymentDownstreamLinodePlanSets.get(target) || []
    const custom = rows.length > 1 || rows.some(looksLikeExactImageReference) || agents.some(Boolean) ||
      downstream.some(plan => plan.enabled) || gpuWorkerToggleEl.checked || setupMode === 'manual'
    const revision = JSON.stringify([target, deploymentType, setupMode, rows, agents, custom, setupRootEl.dataset.buildRevision])
    if (request.action === 'preview') {
      request.result = {target, custom, count:rows.length, revision}
      return
    }
    if (request.revision !== revision) {
      request.result = {error:'The Setup draft changed. Check the plan again.'}
      return
    }
    invalidateSetupBuildPicker()
    switchDeploymentType(target)
    setupMode = 'auto'
    versions = [request.tag]
    agentImages = ['']
    downstreamLinodePlans = [normalizeDownstreamLinodePlan()]
    gpuWorkerToggleEl.checked = false
    saveDeploymentVersions()
    clearValidationError()
    renderDeploymentType()
    renderMode()
    renderSetupChecklist()
    const docker = isLinodeDockerDeployment()
    const settings = {region:docker ? setupData.linodeRegion : currentAWSRegion(), servers:docker ? 0 : currentServerCount(),
      instance:docker ? setupData.linodeType : '', hostname:customHostnameEnabled ? customHostname : '',
      prefix:normalizedAWSPrefix(), key:docker ? '' : tfVarInput('aws_pem_key_name')?.value.trim()}
    request.result = submitAssistantLaunch().then(result => ({...result, settings}))
  })
}

const bindIssueEnvironmentReview = () => {
  if (!embeddedSetup) return
  setupRootEl.addEventListener('runway:issue-environment', event => {
    const request = event.detail
    if (!request || !['targets', 'apply'].includes(request.action)) return
    const fail = error => { request.result = {error} }
    const locked = setupActionLockReason()
    if (locked || setupRootEl.dataset.phase !== 'editor') {
      return fail(locked || 'Finish or reopen the current Setup review before preparing another environment.')
    }
    const targetVersions = deploymentType === 'ha-rke2' ? versions
      : deploymentVersionSets.get('ha-rke2') || seedVersionsForDeployment('ha-rke2')
    const targetAgents = deploymentType === 'ha-rke2' ? agentImages : deploymentAgentImageSets.get('ha-rke2') || []
    const targets = targetVersions.map((value, index) => ({label: `HA ${index + 1}`, value, index}))
    const revision = JSON.stringify([deploymentType, setupMode, targetVersions, targetAgents])
    if (request.action === 'targets') {
      request.result = {targets, revision, deployment: deploymentType, mode: setupMode}
      return
    }
    if (request.revision !== revision || !Number.isInteger(request.index) || !targets[request.index]) {
      return fail('Setup changed since this preview. Refresh the target and review it again.')
    }
    const pattern = /^(docker\.io|stgregistry\.suse\.com|registry\.(?:suse|rancher)\.com)\/rancher\/(rancher(?:-server|-agent)?):([\w][\w.-]{0,127})@sha256:[0-9a-f]{64}$/
    const server = pattern.exec(request.server), agent = pattern.exec(request.agent)
    if (!server || !agent || server[2] === 'rancher-agent' || agent[2] !== 'rancher-agent' || server[1] !== agent[1] || server[3] !== agent[3]) {
      return fail('Both Rancher images need a matching registry and tag with separate verified digests.')
    }
    // A pending manual picker cannot replace the pins after the user accepts this preview.
    invalidateSetupBuildPicker()
    if (deploymentType !== 'ha-rke2') switchDeploymentType('ha-rke2')
    versions[request.index] = request.server
    agentImages[request.index] = request.agent
    setupMode = 'auto'
    saveDeploymentVersions()
    clearValidationError()
    renderMode()
    renderSetupChecklist()
    request.result = {applied:true}
  })
}
