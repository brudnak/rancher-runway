const setPhase = phase => {
  if (phase === 'done') {
    renderCompletion(pendingCompletionShouldContinue)
  }

  const previousPhase = setupRootEl.dataset.phase
  setupRootEl.dataset.phase = phase
  if (phase !== previousPhase) {
    const heading = setupQuery(`section[data-section="${phase}"] h1`)
    if (heading && heading.getClientRects().length) {
      heading.tabIndex = -1
      heading.focus({ preventScroll: true })
      heading.scrollIntoView({ block: 'start', behavior: 'auto' })
    }
  }
  const phases = ['editor', 'resolving', 'review']
  const activeIndex = phase === 'done' ? 3 : phases.indexOf(phase)
  setupQueryAll('[data-setup-stage]').forEach((stage, index) => {
    stage.toggleAttribute('data-complete', index < activeIndex)
    if (index === activeIndex) stage.setAttribute('aria-current', 'step')
    else stage.removeAttribute('aria-current')
  })
}

const copyTextToClipboard = async text => {
  if (typeof window.runtime?.ClipboardSetText === 'function') {
    await window.runtime.ClipboardSetText(text)
    return
  }
  if (typeof navigator.clipboard?.writeText !== 'function') {
    throw new Error('Clipboard access is unavailable in this browser.')
  }
  await navigator.clipboard.writeText(text)
}

const parseResolvedPlanText = planText => {
  const lines = String(planText || '').split(/\r?\n/)
  const cards = []
  let current = null
  let activeCommand = null

  const finishCurrent = () => {
    if (!current) {
      return
    }

    current.commands = current.commands
      .map(command => ({
        ...command,
        text: command.lines.join('\n').trim()
      }))
      .filter(command => command.text)
    delete current.lines
    cards.push(current)
  }

  lines.forEach(rawLine => {
    const line = String(rawLine || '').replace(/\s+$/, '')
    const trimmed = line.trim()
    const haMatch = trimmed.match(/^(HA|Tenant|Docker Rancher)\s+(\d+)$/)

    if (haMatch) {
      finishCurrent()
      current = {
        title: `${haMatch[1]} ${haMatch[2]}`,
        details: [],
        commands: []
      }
      activeCommand = null
      return
    }

    if (trimmed === 'Host') {
      finishCurrent()
      current = {
        title: 'Host',
        details: [],
        commands: []
      }
      activeCommand = null
      return
    }

    if (!current || trimmed === 'Continue with this Rancher plan?') {
      return
    }

    const commandMatch = trimmed.match(/^Helm command\s+(\d+):$/)
    if (commandMatch) {
      activeCommand = {
        label: `Helm command ${commandMatch[1]}`,
        lines: []
      }
      current.commands.push(activeCommand)
      return
    }

    if (activeCommand) {
      activeCommand.lines.push(line)
      return
    }

    const chartWarning = trimmed.match(/^System chart preflight:\s*Warning:\s*(.+)$/)
    if (chartWarning) {
      current.chartWarning = chartWarning[1]
      return
    }

    const detailMatch = line.match(/^([^:]+):\s*(.*)$/)
    if (detailMatch) {
      current.details.push({
        label: detailMatch[1].trim(),
        value: detailMatch[2].trim()
      })
    }
  })

  finishCurrent()
  return cards
}

let displayedReviewID = ''
const renderPlanCards = (planText, reviewID = '') => {
  displayedReviewID = reviewID
  if (!planCardsEl || !planFallbackEl) {
    return
  }

  const text = String(planText || '').trim()
  const cards = parseResolvedPlanText(text)
  const hosted = text.includes('Resolved K3s/K8s:') || cards.some(card => card.title === 'Host' || card.title.startsWith('Tenant '))
  const linode = isLinodeDockerDeployment() || cards.some(card => card.title.startsWith('Docker Rancher '))

  if (resolvedPlanHeadingEl) {
    resolvedPlanHeadingEl.textContent = linode ? 'Resolved Linode Docker install plan' : hosted ? 'Resolved hosted tenant install plan' : 'Resolved HA install plan'
  }
  if (reviewResolverLogSummaryEl) {
    reviewResolverLogSummaryEl.textContent = linode
      ? 'Version, Docker image source, and registry manifest resolution output.'
      : hosted
      ? 'Version, chart, K3s, and installer resolution output.'
      : 'Version, chart, RKE2, and installer resolution output.'
  }

  if (!text) {
    planCardsEl.innerHTML = ''
    planFallbackEl.classList.add('hidden')
    planFallbackEl.textContent = ''
    return
  }

  if (!cards.length) {
    planCardsEl.innerHTML = ''
    planFallbackEl.classList.remove('hidden')
    planFallbackEl.textContent = text
    return
  }

  planFallbackEl.classList.add('hidden')
  planFallbackEl.textContent = ''
  planCommandCopies = []
  const emptyLabel = linode ? 'Docker Rancher' : hosted ? 'hosted tenant instance' : 'HA'
  const renderCodeLines = commandText => String(commandText || '').split('\n').map((line, index) => `
    <div class="setup-code-line">
      <span class="setup-code-line-number">${index + 1}</span>
      <code class="setup-code-line-code">${escapeHtml(line || ' ')}</code>
    </div>
  `).join('')
	const renderDetailValue = detail => {
		const value = String(detail.value || '')
		if (detail.label === 'Image source commit' && /^https:\/\/github\.com\/[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+\/commit\/[0-9a-fA-F]{40}$/.test(value)) {
			return `<a class="text-emerald-700 underline decoration-emerald-400 underline-offset-2 hover:text-emerald-600 dark:text-emerald-300" href="${escapeHtml(value)}" target="_blank" rel="noopener noreferrer" title="${escapeHtml(value)}">${escapeHtml(value)}</a>`
		}
		return escapeHtml(value || '-')
	}

  planCardsEl.innerHTML = cards.map(card => {
    const details = card.details.length
      ? card.details.map(detail => `
        <div class="rounded-lg border border-zinc-200 bg-zinc-50 px-3.5 py-3 dark:border-white/10 dark:bg-zinc-950/30">
          <div class="text-xs font-semibold uppercase tracking-wide text-zinc-600 dark:text-zinc-300">${escapeHtml(detail.label)}</div>
          <div class="mt-1 break-words text-sm font-semibold text-zinc-950 dark:text-zinc-100">${renderDetailValue(detail)}</div>
        </div>
      `).join('')
      : `<div class="text-sm text-zinc-500 dark:text-zinc-400">No resolved metadata was emitted for this ${emptyLabel}.</div>`

    const commands = card.commands.length
      ? card.commands.map(command => {
        const copyIndex = planCommandCopies.push(command.text) - 1
        return `
        <div class="setup-code-editor">
          <div class="setup-code-editor-header">
            <div class="setup-code-editor-title">${escapeHtml(command.label)}</div>
            <div class="setup-code-editor-actions">
              <div class="setup-code-editor-lang">shell</div>
              <button type="button" data-copy-plan-command="${copyIndex}" class="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800">Copy Helm install command</button>
            </div>
          </div>
          <div class="setup-code-lines" role="region" aria-label="${escapeHtml(command.label)} shell command">
            ${renderCodeLines(command.text)}
          </div>
        </div>
      `
      }).join('')
      : linode
        ? '<div class="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800 dark:border-emerald-500/20 dark:bg-emerald-500/10 dark:text-emerald-200">Docker setup will run through Terraform after approval.</div>'
        : '<div class="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200">No Helm command was emitted for this HA.</div>'

    return `
      <details class="setup-ha-card" open>
        <summary class="setup-ha-summary">
          <div>
            <div class="flex flex-wrap items-center gap-3">
              <h3 class="text-lg font-semibold text-zinc-950 dark:text-zinc-50">${escapeHtml(card.title)}</h3>
              <span class="rounded-full bg-zinc-100 px-2.5 py-1 text-xs font-semibold text-zinc-700 dark:bg-white/[0.06] dark:text-zinc-200">Ready for approval</span>
            </div>
            <p class="mt-1 text-sm text-zinc-500 dark:text-zinc-400">${linode ? 'Resolved Docker image details for review before Linode setup starts.' : hosted ? 'Resolved hosted tenant install details for review before setup starts.' : 'Resolved install details for review before setup starts.'}</p>
          </div>
          <span class="inline-flex shrink-0 items-center gap-2 rounded-full border border-zinc-200 bg-zinc-50 px-3 py-1.5 text-xs font-semibold text-zinc-700 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-200">
            Details
            <svg xmlns="http://www.w3.org/2000/svg" class="setup-disclosure-icon h-3.5 w-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="m6 9 6 6 6-6"></path>
            </svg>
          </span>
        </summary>
        <div class="setup-ha-card-body">
          ${card.chartWarning ? `
            <div data-chart-warning role="status" class="mb-4 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 break-words dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200">
              <strong class="block">System chart warning</strong>
              ${escapeHtml(card.chartWarning)}
            </div>` : ''}
          <div class="grid gap-3 lg:grid-cols-3">${details}</div>
          <div class="mt-4 grid gap-3">${commands}</div>
        </div>
      </details>
    `
  }).join('')
}

const completionCopy = shouldContinue => shouldContinue
  ? {
      title: isLinodeDockerDeployment() ? 'Linode setup started' : 'Setup started',
      body: 'Follow provisioning in Runs. Your other workspaces remain available.',
      detail: 'Terraform state and run records are being tracked under a dedicated run slot.',
      accentClass: 'flex h-11 w-11 items-center justify-center rounded-full bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300',
      icon: '<path d="M20 6 9 17l-5-5"></path>'
    }
  : {
      title: 'Setup canceled',
      body: 'You can close this tab. The local test run will stop with a canceled setup message.',
      detail: 'No Rancher Runway plan was approved from this browser session.',
      accentClass: 'flex h-11 w-11 items-center justify-center rounded-full bg-rose-100 text-rose-700 dark:bg-rose-500/15 dark:text-rose-300',
      icon: '<path d="M18 6 6 18"></path><path d="m6 6 12 12"></path>'
    }

const renderCompletion = shouldContinue => {
  const copy = completionCopy(shouldContinue)

  doneAccentEl.className = copy.accentClass
  doneIconEl.innerHTML = copy.icon
  doneTitleEl.textContent = copy.title
  doneBodyEl.textContent = copy.body
  doneDetailEl.textContent = copy.detail
}

const resetEmbeddedSetupFlow = () => {
  pendingCompletionShouldContinue = true
  responseSubmitting = false
  setResponseButtonsDisabled(false)
  setResponseActionPending('')
  setSubmittingState(false)
  stopSetupStatePolling()
  renderResolverLogs([])
  renderPlanCards('')
  resolvingErrorBoxEl.textContent = ''
  reviewErrorBoxEl.textContent = ''
  editorErrorBoxEl.textContent = ''
  editorStatusBoxEl.textContent = ''
  setPhase('editor')
}

const setupActionLockReason = () => {
  if (panelBooting) return 'Startup safety check is still loading panel state.'
  if (panelLifecycleBusy) return panelLifecycleMessage || 'A lifecycle operation is running.'
  if (submitting) return 'Resolving the current plan.'
  if (configImportBusy) return 'Configuration import is in progress.'
  if (configImportSaved) return 'Reload Setup to use the imported configuration.'
  return ''
}

const setSubmittingState = nextSubmitting => {
  submitting = nextSubmitting
  const disabledTitle = setupActionLockReason()
  const actionDisabled = Boolean(disabledTitle)
  chooseRancherVersionEl.disabled = actionDisabled
  setupBuildTargetEl.disabled = actionDisabled
  rowsEl.querySelectorAll('button[data-find-build]').forEach(button => { button.disabled = actionDisabled })
  if (actionDisabled && byId('setupBuildPicker')?.open) byId('setupBuildPicker').close()
  for (const id of ['importConfigButton', 'applyConfigImport']) {
    const button = byId(id)
    if (button) button.disabled = actionDisabled
  }
  updateRowAddControls()
  continueBtnEl.disabled = actionDisabled
  editorCancelBtnEl.disabled = actionDisabled
  continueBtnEl.title = disabledTitle
  editorCancelBtnEl.title = disabledTitle
  continueBtnEl.innerHTML = panelBooting
    ? '<span class="spinner mr-2 !h-4 !w-4 !border-2"></span>Checking state'
    : panelLifecycleBusy
      ? '<span class="spinner mr-2 !h-4 !w-4 !border-2"></span>Lifecycle running'
      : nextSubmitting
        ? '<span class="spinner mr-2 !h-4 !w-4 !border-2"></span>Resolving plan'
        : 'Resolve &amp; review plan <span aria-hidden="true">→</span>'
  ;[continueBtnEl, editorCancelBtnEl].forEach(button => {
    if (!button) {
      return
    }
    button.classList.toggle('cursor-not-allowed', actionDisabled)
    button.classList.toggle('opacity-60', actionDisabled)
    button.classList.toggle('grayscale', actionDisabled)
  })
  ;[validateHelmBtnEl, recommendRKE2BtnEl, autoModeBtnEl, manualModeBtnEl, haRke2DeploymentBtnEl, hostedTenantDeploymentBtnEl, linodeDockerDeploymentBtnEl, hostedRdsPasswordGenerateBtnEl, hostedRdsPasswordLockToggleEl, hostedEc2InstanceTypeLockToggleEl, linodeSshRootPasswordGenerateBtnEl, linodeSshRootPasswordToggleEl].forEach(button => {
    if (!button) {
      return
    }
    const deploymentButton = button === haRke2DeploymentBtnEl || button === hostedTenantDeploymentBtnEl || button === linodeDockerDeploymentBtnEl
    const disabled = deploymentButton
      ? nextSubmitting || panelBooting
      : actionDisabled || (button === manualModeBtnEl && (isHostedTenantDeployment() || isLinodeDockerDeployment()))
    button.disabled = disabled
    button.classList.toggle('cursor-not-allowed', disabled)
    button.classList.toggle('opacity-60', disabled)
    button.classList.toggle('grayscale', disabled)
  })
  customHostnameToggleEl.disabled = nextSubmitting || isHostedTenantDeployment() || isLinodeDockerDeployment()
  customHostnameInputEl.disabled = nextSubmitting || isHostedTenantDeployment() || isLinodeDockerDeployment()
  if (hostedRdsPasswordInputEl) {
    hostedRdsPasswordInputEl.disabled = nextSubmitting || panelBooting || panelLifecycleBusy
  }
  if (hostedRdsPasswordToggleEl) {
    hostedRdsPasswordToggleEl.disabled = nextSubmitting
  }
  if (hostedEc2InstanceTypeInputEl) {
    hostedEc2InstanceTypeInputEl.disabled = nextSubmitting || panelBooting || panelLifecycleBusy
  }
  if (linodeSshRootPasswordInputEl) {
    linodeSshRootPasswordInputEl.disabled = nextSubmitting || panelBooting || panelLifecycleBusy
  }
  renderHostedRDSPasswordGenerateState()
  renderLinodeSshRootPasswordGenerateState()
  resolveInstallerSHAToggleEl.disabled = nextSubmitting
  distroSelectEl.disabled = nextSubmitting
	preferredImageRegistryCheckboxEls.forEach(checkbox => {
		checkbox.disabled = nextSubmitting || isLinodeDockerDeployment() || setupMode !== 'auto'
	})
  bootstrapPasswordInputEl.disabled = nextSubmitting
  bootstrapPasswordToggleEl.disabled = nextSubmitting
  if (webhookImageInputEl) {
    webhookImageInputEl.disabled = nextSubmitting
  }
  preloadImagesToggleEl.disabled = nextSubmitting
  if (gpuWorkerToggleEl) {
    gpuWorkerToggleEl.disabled = nextSubmitting || isHostedTenantDeployment() || isLinodeDockerDeployment()
  }
  if (gpuWorkerAdvancedToggleEl) {
    gpuWorkerAdvancedToggleEl.disabled = nextSubmitting || !gpuWorkerEnabled()
  }
  serverCountButtonEls.forEach(button => {
    button.disabled = nextSubmitting || isHostedTenantDeployment() || isLinodeDockerDeployment()
    button.classList.toggle('cursor-not-allowed', nextSubmitting || isHostedTenantDeployment() || isLinodeDockerDeployment())
    button.classList.toggle('opacity-60', nextSubmitting || isHostedTenantDeployment() || isLinodeDockerDeployment())
  })
  userFirstNameInputEl.disabled = nextSubmitting
  userLastNameInputEl.disabled = nextSubmitting
  renderGPUWorkerOptions()

  tfVarInputEls.forEach(input => {
    input.disabled = nextSubmitting
  })

  lockToggleEls.forEach(button => {
    button.disabled = nextSubmitting
  })

  secretToggleEls.forEach(button => {
    button.disabled = nextSubmitting
  })

  rowsEl.querySelectorAll('input, select, button[data-remove-index]').forEach(element => {
    element.disabled = nextSubmitting || (panelBooting && element.hasAttribute('data-remove-index')) ||
      (element.hasAttribute('data-remove-index') && (singleHARunLocked() || versions.length <= minimumAutoRows()))
  })
  manualRowsEl.querySelectorAll('textarea, input, button').forEach(element => {
    element.disabled = nextSubmitting || panelBooting || panelLifecycleBusy ||
      (element.hasAttribute('data-manual-remove-index') && (singleHARunLocked() || manualCommands.length <= 1))
  })
}

const setPanelBootingState = booting => {
  panelBooting = Boolean(booting)
  if (panelBooting && editorStatusBoxEl && !submitting) {
    editorStatusBoxEl.textContent = 'Checking local state before setup actions are enabled...'
  } else if (!panelBooting && editorStatusBoxEl.textContent === 'Checking local state before setup actions are enabled...' && !panelLifecycleBusy) {
    editorStatusBoxEl.textContent = ''
  }
  setSubmittingState(submitting)
  setResponseButtonsDisabled(responseSubmitting)
}

const deploymentLifecycleBusy = detail => {
  const busyByDeployment = detail?.busyByDeployment || {}
  if (Object.prototype.hasOwnProperty.call(busyByDeployment, deploymentType)) {
    return Boolean(busyByDeployment[deploymentType])
  }
  return Boolean(detail?.busy)
}

const setPanelLifecycleState = detail => {
  // Unchanged polls must not rewrite buttons and fields in the native webview.
  // Include the selected deployment so switching lanes still applies its locks.
  const renderKey = JSON.stringify([deploymentType, detail || {}])
  if (renderKey === renderedLifecycleKey) return
  renderedLifecycleKey = renderKey
  const previousMessage = panelLifecycleMessage
  panelLifecycleDetail = detail || {}
  panelLifecycleBusy = deploymentLifecycleBusy(panelLifecycleDetail)
  panelLifecycleMessage = panelLifecycleBusy
    ? panelLifecycleDetail.message || 'A lifecycle operation is running. New setup actions are locked until it finishes.'
    : ''
  if (panelLifecycleBusy && editorStatusBoxEl && !submitting) {
    editorStatusBoxEl.textContent = panelLifecycleMessage
  } else if (!panelLifecycleBusy && editorStatusBoxEl.textContent === previousMessage) {
    editorStatusBoxEl.textContent = ''
  }
  if (panelLifecycleBusy && setupRootEl.dataset.phase === 'review') {
    reviewErrorBoxEl.textContent = panelLifecycleMessage
  } else if (!panelLifecycleBusy && reviewErrorBoxEl.textContent === previousMessage) {
    reviewErrorBoxEl.textContent = ''
  }
  setSubmittingState(submitting)
  setResponseButtonsDisabled(responseSubmitting)
}

const submitSetupFormWithoutHTMX = async formData => {
  const response = await fetch(setupFormEl.action, {
    method: 'POST',
    cache: 'no-store',
    credentials: 'same-origin',
    headers: {
      'Accept': 'application/json',
      'Content-Type': 'application/x-www-form-urlencoded; charset=UTF-8'
    },
    body: new URLSearchParams(formData).toString()
  })

  if (!response.ok) {
    throw new Error(await response.text() || 'Setup submit failed.')
  }
  return response.json()
}

const beginResolutionUI = () => {
  lastResolverFailure = ''
  if (resolvingSummaryEl) {
    resolvingSummaryEl.textContent = isHostedTenantDeployment()
      ? 'No AWS resources are being created yet. This step fetches Helm repos, SUSE support data, K3s patch releases, and installer SHA256 hashes, then shows the final hosted tenant plan for approval.'
      : isLinodeDockerDeployment()
        ? 'No Linode instances are being created yet. This step checks Rancher Docker image manifests across the selected registry sources, then shows the final Docker plan for approval.'
        : 'No AWS resources are being created yet. This step fetches Helm repos, SUSE support data, RKE2 patch releases, and installer SHA256 hashes, then shows the final plan for approval.'
  }
  logPanelEl.innerHTML = '<span class="text-zinc-400 dark:text-zinc-500">Waiting for resolver output...</span>'
  if (reviewLogPanelEl) {
    reviewLogPanelEl.innerHTML = '<span class="text-zinc-400 dark:text-zinc-500">Waiting for resolver output...</span>'
  }
  renderPlanCards('')
  resolvingErrorBoxEl.textContent = ''
  reviewErrorBoxEl.textContent = ''
  setPhase('resolving')
  setSubmittingState(true)
}

let confirmingSetup = false
const prepareSetupSubmit = async event => {
  if (event) {
    event.preventDefault()
    event.stopPropagation()
  }
  if (confirmingSetup) return
  confirmingSetup = true
  try {
    await confirmAndResolveSetup()
  } finally {
    confirmingSetup = false
  }
}

const confirmAndResolveSetup = async () => {
  const originalHost = setupRootEl.parentElement
  if (submitting || configImportBusy || configImportSaved) {
    return
  }

  if (panelBooting) {
    editorStatusBoxEl.textContent = 'Still checking local state. Setup actions will unlock after the panel reads the first state snapshot.'
    return
  }

  if (panelLifecycleBusy) {
    editorStatusBoxEl.textContent = panelLifecycleMessage || 'A lifecycle operation is running. Setup actions will unlock after it finishes.'
    return
  }

  const validationError = validateSetup()

  if (validationError) {
    showValidationError(validationError.message, validationError.target)
    if (validationError.notice) {
      await showNoticeModal({
        title: 'EC2 key pair name required',
        body: 'Add an existing EC2 key pair name before resolving the plan. It must exist in the selected AWS account and region; do not enter a local .pem file path.'
      })
    }
    return
  }

  if (!systemReadiness || systemReadiness.ready !== true) {
    await loadSystemReadiness()
  }
  if (setupRootEl.parentElement !== originalHost) return

  if (!systemReadiness || systemReadiness.ready !== true) {
    systemReadinessDetailsEl.open = true
    const message = systemReadiness?.summary || 'System readiness checks must pass before resolving the plan.'
    showValidationError(message, systemReadinessDetailsEl)
    await showNoticeModal({
      title: 'System readiness needs attention',
      body: 'Fix the missing required system checks before resolving the Rancher plan. Warnings are okay, but errors block continuing.'
    })
    return
  }

  clearValidationError()

  if (setupMode === 'manual') {
    try {
      await validateManualHelmCommands()
    } catch (error) {
      showValidationError(error instanceof Error ? error.message : 'Helm validation failed.', manualValidationBoxEl)
      await showNoticeModal({
        title: 'Helm validation failed',
        body: 'Fix the manual Helm command validation errors before resolving the plan.'
      })
      return
    }
  }

  const tfVars = collectTFVars()

  const prefixConfirmed = await showConfirmModal({
    title: 'Confirm run prefix',
    body: isLinodeDockerDeployment()
      ? `Run prefix is "${tfVars.aws_prefix}". This should be your initials and will be used for Linode labels and Route53 names.`
      : `AWS prefix is "${tfVars.aws_prefix}". This should be your initials and will be used to label AWS resources.`,
    confirmText: 'Use this prefix'
  })

  if (!prefixConfirmed || setupRootEl.parentElement !== originalHost) {
    return
  }

  const pemConfirmed = isLinodeDockerDeployment()
    ? true
    : await showConfirmModal({
        title: 'Confirm EC2 key pair name',
        body: `AWS EC2 key pair name is "${tfVars.aws_pem_key_name}". This must exist in ${currentAWSRegion() || 'us-east-2'} for the AWS account used by this run.`,
        confirmText: 'Use this key'
      })

  if (!pemConfirmed || setupRootEl.parentElement !== originalHost) {
    return
  }

  if (gpuWorkerEnabled()) {
    const profile = currentGPUWorkerProfile()
    const large = profile === 'large'
    const instanceType = gpuWorkerInstanceType(profile)
    const region = currentAWSRegion()
    const priceLine = gpuWorkerPriceLookup && gpuWorkerPriceLookup.instanceType === instanceType && gpuWorkerPriceLookup.region === region
      ? ` Latest lookup: ${formatUSD(gpuWorkerPriceLookup.hourlyUSD)}/hr on-demand Linux in ${region}, before EBS and other resources.`
      : ' Use "Lookup AWS price" in the GPU section if you want the current on-demand rate before continuing.'
    const gpuConfirmed = await showConfirmModal({
      title: large ? 'Confirm H100 GPU spend' : 'Confirm GPU worker spend',
      body: large
        ? `This will add one ${gpuWorkerProfileLabel(profile)} worker node to this single HA RKE2 run for Liz AI assistant testing. p5.4xlarge H100 capacity has materially higher on-demand cost and may require AWS quota or regional capacity. Destroy this run as soon as GPU testing is done.${priceLine}`
        : `This will add one ${gpuWorkerProfileLabel(profile)} worker node to this single HA RKE2 run for Liz AI assistant testing. GPU instances can get expensive quickly. Destroy this run as soon as GPU testing is done.${priceLine}`,
      confirmText: large ? 'Use H100 GPU' : 'Add GPU worker',
      cancelText: 'Go back'
    })

    if (!gpuConfirmed) {
      return
    }
  }

  if (isHostedTenantDeployment()) {
    const hostedTenantConfirmed = await showConfirmModal({
      title: 'Confirm hosted tenant setup',
      body: 'Hosted tenant K3s setup takes longer than HA RKE2 because each Rancher instance uses a two-node K3s cluster backed by an Aurora MySQL/RDS datastore. The database resources can take a while to become ready; expect roughly 17 minutes before the run is fully set up.',
      confirmText: 'Create hosted tenant',
      cancelText: 'Go back'
    })

    if (!hostedTenantConfirmed) {
      return
    }
  }

  syncDownstreamLinodePlansInput()
  const formData = new FormData(setupFormEl)
  editorStatusBoxEl.textContent = 'Saving config and kicking off plan resolution...'
  beginResolutionUI()

  try {
    await submitSetupFormWithoutHTMX(formData)
    // Wait for the server to accept the form before polling. Otherwise an older
    // editor snapshot can re-enable submission while configuration is saving.
    startSetupStatePolling()
  } catch (error) {
    setPhase('editor')
    showValidationError(error instanceof Error ? error.message : 'Setup submit failed.')
    setSubmittingState(false)
    stopSetupStatePolling()
  }
}

const cancelEditor = () => {
  if (submitting) {
    return
  }

  sendResponse('cancel')
}

const responseErrorBox = () => setupRootEl.dataset.phase === 'review' ? reviewErrorBoxEl : editorErrorBoxEl

const setResponseButtonsDisabled = disabled => {
  if (!respondActionsEl) {
    return
  }

  const actionDisabled = disabled || panelBooting || panelLifecycleBusy
  const disabledTitle = panelBooting
    ? 'Startup safety check is still loading panel state.'
    : panelLifecycleBusy
      ? panelLifecycleMessage || 'A lifecycle operation is running.'
      : ''
  respondActionsEl.querySelectorAll('button[data-response-action]').forEach(button => {
    button.disabled = actionDisabled
    if (disabledTitle) {
      button.title = disabledTitle
    } else {
      button.removeAttribute('title')
    }
    button.classList.toggle('cursor-not-allowed', actionDisabled)
    button.classList.toggle('opacity-60', actionDisabled)
    button.classList.toggle('grayscale', actionDisabled)
  })
}

const setResponseActionPending = action => {
  if (!respondActionsEl) {
    return
  }

  const startLabel = isLinodeDockerDeployment() ? 'Approve & start Linode setup' : isHostedTenantDeployment() ? 'Approve & start hosted tenant setup' : 'Approve & start AWS setup'
  const pendingLabel = isLinodeDockerDeployment() ? 'Starting Linode setup...' : isHostedTenantDeployment() ? 'Starting hosted tenant setup...' : 'Starting AWS setup...'
  respondActionsEl.querySelectorAll('button[data-response-action]').forEach(button => {
    const buttonAction = button.getAttribute('data-response-action')
    if (action && buttonAction === action) {
      button.innerHTML = `<span class="spinner mr-2 !h-4 !w-4 !border-2"></span>${action === 'continue' ? pendingLabel : 'Canceling...'}`
    } else if (!action) {
      button.textContent = buttonAction === 'continue' ? startLabel : (embeddedSetup ? 'Back to configuration' : 'Cancel')
    }
  })
}

const sendResponse = async (action, reviewID = displayedReviewID) => {
  if (responseSubmitting) {
    return {error:'A response is already in progress.'}
  }

  const shouldContinue = action === 'continue'
  if (shouldContinue && panelBooting) {
    responseErrorBox().textContent = 'Still checking local state. Setup actions will unlock after the panel reads the first state snapshot.'
    return {error:responseErrorBox().textContent}
  }
  if (shouldContinue && panelLifecycleBusy) {
    responseErrorBox().textContent = panelLifecycleMessage || 'A lifecycle operation is running. Setup actions will unlock after it finishes.'
    return {error:responseErrorBox().textContent}
  }

  responseSubmitting = true
  pendingCompletionShouldContinue = shouldContinue
  const body = new URLSearchParams()
  body.set('token', token)
  body.set('action', action)
  if (reviewID) body.set('reviewId', reviewID)

  setResponseButtonsDisabled(true)
  setResponseActionPending(action)
  reviewErrorBoxEl.textContent = ''
  editorErrorBoxEl.textContent = ''

  try {
    const response = await fetch(setupEndpoint('/respond'), {
      method: 'POST',
      cache: 'no-store',
      credentials: 'same-origin',
      headers: {
        'Accept': 'application/json',
        'Content-Type': 'application/x-www-form-urlencoded; charset=UTF-8'
      },
      body: body.toString()
    })

    if (!response.ok) {
      responseErrorBox().textContent = await response.text()
      responseSubmitting = false
      setResponseButtonsDisabled(false)
      setResponseActionPending('')
      return {expired:response.headers.get('X-Runway-Review-Expired') === 'true', error:responseErrorBox().textContent || 'Runway could not accept this plan.'}
    }

    if (embeddedSetup) {
      const result = await response.json();
      resetEmbeddedSetupFlow()
      if (shouldContinue) {
        window.dispatchEvent(new CustomEvent('rancher-setup-started', { detail: result }))
      }
      return result
    }
    renderCompletion(shouldContinue)
    setPhase('done')
  } catch (error) {
    responseErrorBox().textContent = error instanceof Error ? error.message : 'Failed to send setup response.'
    responseSubmitting = false
    setResponseButtonsDisabled(false)
    setResponseActionPending('')
    return {error:responseErrorBox().textContent}
  }
}

const appendLogLine = line => {
  const appendToPanel = panel => {
    if (!panel) {
      return
    }
    const empty = panel.querySelector('span')

    if (empty && (empty.textContent.includes('Waiting for resolver output') || empty.textContent.includes('Resolver output will appear'))) {
      empty.remove()
    }

    const span = document.createElement('span')
    span.className = 'block'
    span.textContent = line
    panel.appendChild(span)
    panel.scrollTop = panel.scrollHeight
  }

  appendToPanel(logPanelEl)
  appendToPanel(reviewLogPanelEl)
}

const renderResolverLogs = logs => {
  const lines = Array.isArray(logs) ? logs : []
  const renderPanel = (panel, emptyText) => {
    if (!panel) {
      return
    }
    if (!lines.length) {
      panel.innerHTML = `<span class="text-zinc-400 dark:text-zinc-500">${escapeHtml(emptyText)}</span>`
      return
    }
    panel.textContent = lines.join('\n')
    panel.scrollTop = panel.scrollHeight
  }

  renderPanel(logPanelEl, 'Waiting for resolver output...')
  renderPanel(reviewLogPanelEl, 'Resolver output will appear here.')
}

const applySetupSnapshot = snapshot => {
  if (!snapshot || typeof snapshot !== 'object') {
    return
  }

  renderResolverLogs(snapshot.logs)
  if (typeof snapshot.plan === 'string' && snapshot.plan) {
    renderPlanCards(snapshot.plan, snapshot.reviewId)
  }
  const error = typeof snapshot.error === 'string' ? snapshot.error : ''
  editorErrorBoxEl.textContent = error
  resolvingErrorBoxEl.textContent = error
  reviewErrorBoxEl.textContent = error

  if (snapshot.phase && snapshot.phase !== setupRootEl.dataset.phase) {
    setPhase(snapshot.phase)
  }
  if (snapshot.phase === 'review' || snapshot.phase === 'done' || snapshot.phase === 'editor') {
    setSubmittingState(false)
  }
  if (snapshot.phase === 'editor' && error) {
    showResolverFailure(error)
    stopSetupStatePolling()
  }
}

const fetchSetupSnapshot = async () => {
  const response = await fetch(setupEndpoint(`/state?token=${encodeURIComponent(token)}`), {
    cache: 'no-store',
    headers: { 'Accept': 'application/json' }
  })
  if (!response.ok) throw new Error('Runway could not read the current plan.')
  return response.json()
}

const pollSetupState = async () => {
  try {
    const snapshot = await fetchSetupSnapshot()
    applySetupSnapshot(snapshot)
    if (snapshot.phase === 'review' || snapshot.phase === 'done') {
      stopSetupStatePolling()
    }
  } catch (_) {}
}

const startSetupStatePolling = () => {
  if (setupStatePollTimer) {
    return
  }
  pollSetupState()
  setupStatePollTimer = window.setInterval(pollSetupState, 1000)
}

const stopSetupStatePolling = () => {
  if (!setupStatePollTimer) {
    return
  }
  window.clearInterval(setupStatePollTimer)
  setupStatePollTimer = null
}

const connectEventStream = () => {
  const source = new EventSource(setupEndpoint(`/events?token=${encodeURIComponent(token)}`))

  source.onmessage = event => {
    let payload

    try {
      payload = JSON.parse(event.data)
    } catch (_) {
      return
    }

    switch (payload.type) {
      case 'phase':
        setPhase(payload.phase)
        if (payload.phase === 'review' || payload.phase === 'editor') {
          setSubmittingState(false)
          stopSetupStatePolling()
        }
        if (payload.phase === 'done') {
          stopSetupStatePolling()
          source.close()
        }
        break
      case 'log':
        appendLogLine(payload.line)
        break
      case 'plan':
        renderPlanCards(payload.plan, payload.reviewId)
        break
      case 'error':
        showResolverFailure(payload.error)
        resolvingErrorBoxEl.textContent = payload.error
        reviewErrorBoxEl.textContent = payload.error
        break
    }
  }

  source.onerror = () => {}
}

const bindPlanControls = () => {
  editorCancelBtnEl.addEventListener('click', cancelEditor)
  setupFormEl.addEventListener('submit', prepareSetupSubmit)
  continueBtnEl.addEventListener('click', prepareSetupSubmit)

  if (respondActionsEl) {
    respondActionsEl.querySelectorAll('button[data-response-action]').forEach(button => {
      button.addEventListener('click', () => {
        sendResponse(button.getAttribute('data-response-action'))
      })
    })
  }

  planCardsEl?.addEventListener('click', async event => {
    const button = event.target.closest('button[data-copy-plan-command]')
    if (!button) {
      return
    }
    const index = Number(button.getAttribute('data-copy-plan-command'))
    const command = planCommandCopies[index] || ''
    if (!command) {
      editorStatusBoxEl.textContent = 'No Helm command is available to copy.'
      return
    }
    const originalText = button.textContent
    try {
      await copyTextToClipboard(command)
      button.textContent = 'Copied'
      editorStatusBoxEl.textContent = 'Copied Helm install command to clipboard.'
      window.setTimeout(() => {
        button.textContent = originalText
      }, 1600)
    } catch (error) {
      editorStatusBoxEl.textContent = error instanceof Error ? error.message : 'Failed to copy Helm install command.'
    }
  })

  setupRootEl.addEventListener('htmx:afterRequest', event => {
    const requestEl = event.detail.elt

    if (requestEl !== setupFormEl && !setupFormEl.contains(requestEl)) {
      return
    }

    if (event.detail.successful) {
      return
    }

    showValidationError(event.detail.xhr.responseText || 'Setup submit failed.')
    setSubmittingState(false)
    stopSetupStatePolling()
  })

  setupRootEl.addEventListener('rancher-control-panel-booting', event => {
    setPanelBootingState(Boolean(event.detail?.booting))
  })

  setupRootEl.addEventListener('rancher-control-panel-lifecycle', event => {
    setPanelLifecycleState(event.detail || {})
  })
}
