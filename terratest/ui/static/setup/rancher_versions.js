const renderBuildPickerTargets = () => {
  const selected = setupBuildTargetEl.value
  setupBuildTargetEl.innerHTML = versions.map((_, index) => `<option value="${index}">${escapeHtml(autoRowLabel(index))}</option>`).join('')
  setupBuildTargetEl.value = Number(selected) < versions.length ? selected || '0' : '0'
  byId('setupBuildTargetLabel').hidden = versions.length < 2
  byId('setupBuildPickerHint').textContent = setupMode === 'manual'
    ? 'Selecting a build switches to From a version. Your Helm commands stay available.'
    : 'Browse recent builds by release line, or inspect an exact image.'
}

const openBuildPicker = async (index, button) => {
  if (!button || button.disabled || !Number.isInteger(index) || index < 0 || index >= versions.length) return
  const dialog = byId('setupBuildPicker')
  const deployment = deploymentType
  const revision = setupRootEl.dataset.buildRevision
  const docker = isLinodeDockerDeployment()
  const label = autoRowLabel(index)
  const params = new URLSearchParams({ token })
  byId('setupBuildPickerError').textContent = ''
  try {
    const { pickRancherBuild } = await import(setupEndpoint(`/static/setup_build_picker.js?${params}`))
    if (!button.isConnected || button.disabled || dialog.open || deploymentType !== deployment || setupRootEl.dataset.buildRevision !== revision) return
    const reference = await pickRancherBuild(dialog, {
      endpoint: setupEndpoint('/api/rancher-builds'), token, docker, label, version: versions[index], escapeHtml
    })
    if (!reference || !button.isConnected || button.disabled || setupRootEl.dataset.phase !== 'editor' || deploymentType !== deployment || setupRootEl.dataset.buildRevision !== revision) return
    if (docker) {
      const separator = reference.lastIndexOf(':')
      versions[index] = reference.slice(separator + 1)
      linodeDockerHubSelectEl.value = linodeDockerHubSelectValue(reference.slice(0, separator))
      linodeDockerHubSelectEl.dispatchEvent(new Event('change', { bubbles: true }))
      linodeImageSearchResults = []
      linodeImageSearchError = ''
      linodeImageSearchTag = ''
      renderLinodeImageSearch()
    } else {
      versions[index] = reference
      // Let the resolver derive the verified match, even if this row had an older agent pin.
      agentImages[index] = ''
    }
    setupMode = 'auto'
    saveDeploymentVersions()
    clearValidationError()
    renderMode()
    renderSetupChecklist()
    byId('setupSectionRelease').scrollIntoView({ behavior: 'smooth', block: 'start' })
    rowsEl.querySelector(`button[data-find-build="${index}"]`)?.focus()
  } catch (error) {
    byId('setupBuildPickerError').textContent = `Could not open Rancher build lookup. ${error.message}`
  }
}

const updateRowAddControls = () => {
  const singleHAReason = gpuWorkerEnabled()
    ? 'GPU worker runs are limited to one HA per run slot.'
    : customHostnameEnabled ? 'Custom Rancher URL is limited to one HA.' : ''
  let autoReason = singleHAReason
  if (!autoReason && versions.length >= maximumAutoRows()) {
    autoReason = isHostedTenantDeployment()
      ? 'Hosted tenant K3s supports up to 4 total Rancher instances: 1 host plus 3 tenants.'
      : 'Linode Docker setup supports up to 6 Rancher instances per run.'
  }
  const manualSupported = !isHostedTenantDeployment() && !isLinodeDockerDeployment()
  const manualReason = singleHAReason || (manualSupported ? '' : 'This deployment uses From a version.')
  const locked = setupActionLockReason()
  for (const [button, reason] of [[addBtnEl, autoReason], [manualAddBtnEl, manualReason]]) {
    const disabled = Boolean(locked || reason)
    button.disabled = disabled
    button.setAttribute('aria-disabled', String(disabled))
    button.title = locked || reason
    button.classList.toggle('cursor-not-allowed', disabled)
    button.classList.toggle('opacity-50', disabled)
  }
}

const renderRows = () => {
	ensureDeploymentCompatibleRows()
  if (singleHARunLocked() && versions.length !== 1) {
    versions = [versions[0] || '']
    saveDeploymentVersions()
  }
  renderBuildPickerTargets()

	while (agentImages.length < versions.length) agentImages.push('')
	if (agentImages.length > versions.length) agentImages = agentImages.slice(0, versions.length)
	rowsEl.innerHTML = versions.map((version, index) => {
		const removeDisabled = singleHARunLocked() || versions.length <= minimumAutoRows() ? ' disabled' : ''
		const label = autoRowLabel(index)
		const agentImage = String(agentImages[index] || '')
		const derivesAgent = !agentImage.trim()
		const versionPlaceholder = isLinodeDockerDeployment()
			? '2.16-da0ab2f1dc-head'
			: '2.15.1-rcs-c936 or bigkevmcd/rancher:v2.16-da0ab2f1dc-head'
		const agentControls = isLinodeDockerDeployment() ? '' : [
			`<label class="flex items-center gap-2 text-xs font-medium text-zinc-600 dark:text-zinc-400"><input type="checkbox" data-agent-derive-index="${index}"${derivesAgent ? ' checked' : ''} /> Derive matching rancher-agent image</label>`,
			`<input type="hidden" name="agentImages" value="${escapeHtml(agentImage)}" data-agent-hidden-index="${index}" />`,
			`<input class="${inputClass}${derivesAgent ? ' hidden' : ''}" type="text" aria-label="${escapeHtml(label)} agent image override" value="${escapeHtml(agentImage)}" data-agent-index="${index}" placeholder="docker.io/user/rancher-agent:tag" />`
		].join('')
		const downstreamLinodeControls = downstreamLinodePlanHTML(index)

		return [
			`<div class="${rowClass}">`,
			`<div class="inline-flex w-fit rounded-md bg-zinc-100 px-2.5 py-1 text-sm font-medium text-zinc-600 dark:bg-white/[0.06] dark:text-zinc-300">${escapeHtml(label)}</div>`,
			'<div class="grid gap-2">',
			`<input class="${inputClass}" type="text" name="versions" aria-label="${escapeHtml(label)} version or image" autocapitalize="off" autocorrect="off" spellcheck="false" value="${escapeHtml(version)}" data-index="${index}" placeholder="${versionPlaceholder}" />`,
			`<button class="setup-find-build" type="button" data-find-build="${index}" aria-haspopup="dialog" aria-label="Find builds for ${escapeHtml(label)}">Find builds <span aria-hidden="true">→</span></button>`,
			agentControls,
			downstreamLinodeControls,
			'</div>',
			`<div><button class="${removeButtonClass}" type="button" data-remove-index="${index}" aria-label="Remove ${escapeHtml(label)}"${removeDisabled}>Remove</button></div>`,
      '</div>'
    ].join('')
  }).join('')

  totalInstancesValueEl.textContent = String(versions.length)
  updateRowAddControls()

  rowsEl.querySelectorAll('input[data-index]').forEach(input => {
    input.addEventListener('input', event => {
      versions[Number(event.target.getAttribute('data-index'))] = event.target.value
      saveDeploymentVersions()
      linodeImageSearchResults = []
      linodeImageSearchError = ''
      linodeImageSearchTag = ''
      renderLinodeImageSearch()
      clearValidationError()
	  })
  })

  rowsEl.querySelectorAll('input[data-agent-derive-index]').forEach(toggle => {
	  toggle.addEventListener('change', event => {
		  const index = Number(event.target.getAttribute('data-agent-derive-index'))
		  agentImages[index] = event.target.checked ? '' : deriveAgentImage(versions[index])
		  saveDeploymentVersions()
		  renderRows()
	  })
  })

  rowsEl.querySelectorAll('input[data-agent-index]').forEach(input => {
	  input.addEventListener('input', event => {
		  const index = Number(event.target.getAttribute('data-agent-index'))
		  agentImages[index] = event.target.value
		  saveDeploymentVersions()
		  const hidden = rowsEl.querySelector(`input[data-agent-hidden-index="${index}"]`)
		  if (hidden) hidden.value = event.target.value
		  clearValidationError()
	  })
  })

  rowsEl.querySelectorAll('input[data-downstream-linode-enabled-index]').forEach(toggle => {
    toggle.addEventListener('change', event => {
      const index = Number(event.target.getAttribute('data-downstream-linode-enabled-index'))
      const plan = downstreamLinodePlans[index]
      if (!plan) {
        return
      }
      plan.enabled = event.target.checked
      const controls = rowsEl.querySelector(`[data-downstream-linode-controls-index="${index}"]`)
      controls?.classList.toggle('hidden', !plan.enabled)
      event.target.setAttribute('aria-expanded', plan.enabled ? 'true' : 'false')
      syncDownstreamLinodePlansInput()
      clearValidationError()
      if (plan.enabled) {
        void loadDownstreamLinodeCatalog()
      }
    })
  })

  rowsEl.querySelectorAll('select[data-downstream-linode-plan-field]').forEach(select => {
    select.addEventListener('change', event => {
      const index = Number(event.target.getAttribute('data-downstream-linode-plan-index'))
      const field = event.target.getAttribute('data-downstream-linode-plan-field')
      const plan = downstreamLinodePlans[index]
      if (!plan || !['distribution', 'region', 'instanceType', 'image'].includes(field)) {
        return
      }
      plan[field] = event.target.value
      const summary = rowsEl.querySelector(`[data-downstream-linode-summary-index="${index}"]`)
      if (summary) {
        summary.textContent = downstreamLinodePlanSummary(plan)
      }
      refreshDownstreamLinodeKubernetesVersionControls(index)
      syncDownstreamLinodePlansInput()
      clearValidationError()
    })
  })

  rowsEl.querySelectorAll('button[data-downstream-linode-use-default-index]').forEach(button => {
    button.addEventListener('click', event => {
      const index = Number(event.currentTarget.getAttribute('data-downstream-linode-use-default-index'))
      const plan = downstreamLinodePlans[index]
      if (!plan || !plan.kubernetesVersion) {
        return
      }
      plan.kubernetesVersion = ''
      const summary = rowsEl.querySelector(`[data-downstream-linode-summary-index="${index}"]`)
      if (summary) {
        summary.textContent = downstreamLinodePlanSummary(plan)
      }
      refreshDownstreamLinodeKubernetesVersionControls(index)
      syncDownstreamLinodePlansInput()
      clearValidationError()
    })
  })

  rowsEl.querySelectorAll('button[data-remove-index]').forEach(button => {
    button.addEventListener('click', () => {
      if (versions.length <= minimumAutoRows() || submitting || singleHARunLocked()) {
        return
      }

		const index = Number(button.getAttribute('data-remove-index'))
		versions.splice(index, 1)
		agentImages.splice(index, 1)
      downstreamLinodePlans.splice(index, 1)
      saveDeploymentVersions()
      renderRows()
    })
  })
  if (isDownstreamLinodeEligible() && downstreamLinodePlans.some(plan => plan.enabled)) {
    void loadDownstreamLinodeCatalog()
  }
}

const renderMode = () => {
  if (isHostedTenantDeployment() || isLinodeDockerDeployment()) {
    setupMode = 'auto'
  }
  setupMode = setupMode === 'manual' ? 'manual' : 'auto'
  if (modeInputEl) {
    modeInputEl.value = setupMode
  }
  syncDownstreamLinodePlansInput()
  autoModeBtnEl?.setAttribute('aria-pressed', setupMode === 'auto' ? 'true' : 'false')
  manualModeBtnEl?.setAttribute('aria-pressed', setupMode === 'manual' ? 'true' : 'false')
  autoModePanelEl?.classList.toggle('hidden', setupMode !== 'auto')
  manualModePanelEl?.classList.toggle('hidden', setupMode !== 'manual')
  if (modeValueEl) {
    modeValueEl.textContent = setupMode
  }
  if (modeSummaryEl) {
    modeSummaryEl.textContent = isHostedTenantDeployment()
      ? 'Hosted tenant K3s uses auto mode so the host and tenant Rancher plans can resolve before the AWS run starts.'
      : isLinodeDockerDeployment()
        ? 'Linode Docker uses auto mode to map each Rancher version to one Docker install on its own Linode.'
      : setupMode === 'manual'
      ? 'Bring one Helm command and an exact RKE2 version per Rancher. Runway validates the rendered chart before provisioning.'
      : 'Start with a version or exact server image. Runway finds the chart, matching agent image, compatible Kubernetes version and installer checksum.'
  }
  if (setupMode === 'manual') {
    ensureManualRows()
    renderManualRows()
    renderBuildPickerTargets()
  } else {
    renderRows()
  }
	preferredImageRegistriesFieldsetEl?.classList.toggle('hidden', isLinodeDockerDeployment() || setupMode !== 'auto')
  totalInstancesValueEl.textContent = String(activeHACount())
  setSubmittingState(submitting)
}

const manualValidationResultsHTML = ({ modal = false } = {}) => {
  if (!manualValidationResults.length) {
    return '<div class="rounded-lg border border-zinc-200 bg-zinc-50 px-3.5 py-3 text-sm text-zinc-500 dark:border-white/10 dark:bg-white/[0.03] dark:text-zinc-400">Helm validation has not run for these commands yet.</div>'
  }

  return manualValidationResults.map(result => {
    const ok = Boolean(result.ok)
    const tone = ok
      ? 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-200'
      : 'border-rose-200 bg-rose-50 text-rose-800 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-200'
    const detailClass = modal
      ? 'mt-3 max-h-[56vh] overflow-auto whitespace-pre-wrap break-words rounded-lg bg-white/55 p-3 font-mono text-xs leading-5 opacity-90 dark:bg-black/20'
      : 'mt-2 max-h-36 overflow-auto whitespace-pre-wrap break-words font-mono text-xs leading-5 opacity-90'
    return `
      <div class="rounded-lg border px-3.5 py-3 text-sm ${tone}">
        <div class="font-semibold">HA ${Number(result.index || 0) + 1}: ${escapeHtml(result.summary || (ok ? 'OK' : 'Validation failed'))}</div>
        ${result.detail ? `<pre class="${detailClass}">${escapeHtml(result.detail)}</pre>` : ''}
      </div>
    `
  }).join('')
}

const renderManualValidation = () => {
  if (!manualValidationBoxEl) {
    return
  }
  manualValidationBoxEl.innerHTML = manualValidationResultsHTML()
}

const renderManualRKE2Recommendations = () => {
  if (!manualRKE2RecommendationBoxEl) {
    return
  }
  if (!manualRKE2Recommendations.length) {
    manualRKE2RecommendationBoxEl.innerHTML = ''
    return
  }
  const okResults = manualRKE2Recommendations.filter(result => result.ok && result.recommendedRKE2Version)
  const applyButton = okResults.length
    ? '<button type="button" data-apply-rke2-recommendations class="w-fit rounded-lg bg-emerald-500 px-3.5 py-2 text-sm font-semibold text-white shadow-sm shadow-emerald-500/20 hover:bg-emerald-400">Apply recommendations</button>'
    : ''
  manualRKE2RecommendationBoxEl.innerHTML = `
    <div class="rounded-xl border border-zinc-200 bg-zinc-50 p-4 dark:border-white/10 dark:bg-white/[0.03]">
      <div class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
        <div>
          <h3 class="text-sm font-semibold text-zinc-950 dark:text-zinc-100">RKE2 recommendation</h3>
          <p class="mt-1 text-sm leading-6 text-zinc-600 dark:text-zinc-400">Uses the Rancher chart version in each Helm command to select the latest RKE2 patch from the supported Kubernetes line.</p>
        </div>
        ${applyButton}
      </div>
      <div class="mt-3 grid gap-2">
        ${manualRKE2Recommendations.map(result => {
          const ok = Boolean(result.ok)
          const tone = ok
            ? 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-500/25 dark:bg-emerald-500/10 dark:text-emerald-200'
            : 'border-rose-200 bg-rose-50 text-rose-800 dark:border-rose-500/25 dark:bg-rose-500/10 dark:text-rose-200'
          const pieces = []
          if (result.rancherVersion) pieces.push(`Rancher ${result.rancherVersion}`)
          if (result.compatibilityBaseline && result.compatibilityBaseline !== result.rancherVersion) pieces.push(`baseline ${result.compatibilityBaseline}`)
          if (result.kubernetesVersion) pieces.push(`Kubernetes ${result.kubernetesVersion}`)
          return `
            <div class="rounded-lg border px-3.5 py-3 text-sm ${tone}">
              <div class="font-semibold">HA ${Number(result.index || 0) + 1}: ${escapeHtml(ok ? result.recommendedRKE2Version : result.summary || 'Recommendation failed')}</div>
              ${pieces.length ? `<div class="mt-1 opacity-85">${escapeHtml(pieces.join(' • '))}</div>` : ''}
              ${result.detail ? `<div class="mt-1 opacity-85">${escapeHtml(result.detail)}</div>` : ''}
            </div>
          `
        }).join('')}
      </div>
    </div>
  `
}

const closeHelmValidationModal = () => {
  if (!helmValidationModalEl) {
    return
  }
  helmValidationModalEl.classList.add('hidden')
  helmValidationModalEl.classList.remove('flex')
  document.body.classList.remove('overflow-hidden')
}

const openHelmValidationModal = () => {
  if (!helmValidationModalEl || !helmValidationModalBodyEl) {
    return
  }
  const failedCount = manualValidationResults.filter(result => !result.ok).length
  const totalCount = manualValidationResults.length
  const ok = totalCount > 0 && failedCount === 0
  helmValidationModalTitleEl.textContent = ok ? 'Helm validation passed' : 'Helm validation needs attention'
  helmValidationModalSummaryEl.textContent = ok
    ? `${totalCount} Helm command${totalCount === 1 ? '' : 's'} rendered successfully.`
    : `${failedCount} of ${totalCount} Helm command${totalCount === 1 ? '' : 's'} failed validation.`
  helmValidationModalBadgeEl.className = ok
    ? 'mb-2 inline-flex rounded-full bg-emerald-100 px-2.5 py-1 text-xs font-semibold text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
    : 'mb-2 inline-flex rounded-full bg-rose-100 px-2.5 py-1 text-xs font-semibold text-rose-700 dark:bg-rose-500/15 dark:text-rose-300'
  helmValidationModalBadgeEl.textContent = ok ? 'Rendered successfully' : 'Validation failed'
  helmValidationModalBodyEl.innerHTML = manualValidationResultsHTML({ modal: true })
  helmValidationModalEl.classList.remove('hidden')
  helmValidationModalEl.classList.add('flex')
  helmValidationModalEl.scrollTop = 0
  document.body.classList.add('overflow-hidden')
  helmValidationModalCloseEl?.focus()
}

const renderManualRows = () => {
  ensureManualRows()
  if (gpuWorkerEnabled() && manualCommands.length > 1) {
    enforceSingleHAForGPU()
  }
  manualRowsEl.innerHTML = manualCommands.map((command, index) => {
    const removeDisabled = singleHARunLocked() || manualCommands.length <= 1 ? ' disabled' : ''
    return `
      <div class="rounded-xl border border-zinc-200 bg-white p-3 shadow-sm dark:border-white/10 dark:bg-white/[0.03] dark:shadow-none">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
          <div class="inline-flex w-fit rounded-md bg-zinc-100 px-2.5 py-1 text-sm font-medium text-zinc-600 dark:bg-white/[0.06] dark:text-zinc-300">Rancher ${index + 1}</div>
          <div class="flex flex-wrap gap-2">
            <button class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2 text-sm font-medium text-zinc-700 hover:bg-zinc-100 disabled:cursor-default disabled:opacity-60 dark:border-white/10 dark:bg-white/[0.04] dark:text-zinc-200 dark:hover:bg-white/[0.08]" type="button" data-seed-index="${index}">Rebuild base</button>
            <button class="${removeButtonClass}" type="button" data-manual-remove-index="${index}"${removeDisabled}>Remove</button>
          </div>
        </div>
        <div class="grid gap-3 lg:grid-cols-[minmax(0,1fr)_16rem]">
          <label class="grid gap-2 text-sm font-medium text-zinc-600 dark:text-zinc-400">
            Helm command
            <textarea class="manual-code-area w-full rounded-lg border border-slate-300 bg-slate-50 px-3.5 py-3 font-mono text-xs leading-6 text-slate-950 outline-none focus:border-emerald-400 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100" name="helmCommands" data-manual-command-index="${index}" spellcheck="false">${escapeHtml(command)}</textarea>
          </label>
          <div class="grid content-start gap-3">
            <label class="grid gap-2 text-sm font-medium text-zinc-600 dark:text-zinc-400">
              RKE2 version
              <input class="${inputClass}" type="text" name="k8sVersions" value="${escapeHtml(k8sVersions[index] || '')}" data-k8s-index="${index}" placeholder="v1.34.6+rke2r1" />
            </label>
            <label class="manual-sha-field grid gap-2 text-sm font-medium text-zinc-600 dark:text-zinc-400">
              Installer SHA256
              <input class="${inputClass}" type="text" name="installerSHA256s" value="${escapeHtml(installerSHA256s[index] || '')}" data-sha-index="${index}" placeholder="64-character hex checksum" />
            </label>
          </div>
        </div>
      </div>
    `
  }).join('')

  resolveInstallerSHAToggleEl.checked = resolveInstallerSHA
  manualChecksumBoxEl.dataset.autoSha = resolveInstallerSHA ? 'true' : 'false'
  manualSHAListEl.innerHTML = ''
  manualRowsEl.querySelectorAll('.manual-sha-field').forEach(field => {
    field.classList.toggle('hidden', resolveInstallerSHA)
  })
  manualRowsEl.querySelectorAll('textarea[data-manual-command-index]').forEach(textarea => {
    textarea.addEventListener('input', event => {
      manualCommands[Number(event.target.getAttribute('data-manual-command-index'))] = event.target.value
      manualValidationResults = []
      manualRKE2Recommendations = []
      renderManualValidation()
      renderManualRKE2Recommendations()
      clearValidationError()
    })
  })
  manualRowsEl.querySelectorAll('input[data-k8s-index]').forEach(input => {
    input.addEventListener('input', event => {
      k8sVersions[Number(event.target.getAttribute('data-k8s-index'))] = event.target.value
      manualValidationResults = []
      renderManualValidation()
      clearValidationError()
    })
  })
  manualRowsEl.querySelectorAll('input[data-sha-index]').forEach(input => {
    input.addEventListener('input', event => {
      const index = Number(event.target.getAttribute('data-sha-index'))
      installerSHA256s[index] = event.target.value
      clearValidationError()
    })
  })
  manualRowsEl.querySelectorAll('button[data-seed-index]').forEach(button => {
    button.addEventListener('click', () => {
      if (submitting) {
        return
      }
      const index = Number(button.getAttribute('data-seed-index'))
      manualCommands[index] = buildSeedHelmCommand(index)
      manualValidationResults = []
      manualRKE2Recommendations = []
      renderManualRows()
      renderManualValidation()
      renderManualRKE2Recommendations()
    })
  })
  manualRowsEl.querySelectorAll('button[data-manual-remove-index]').forEach(button => {
    button.addEventListener('click', () => {
      if (manualCommands.length <= 1 || submitting || singleHARunLocked()) {
        return
      }
      const index = Number(button.getAttribute('data-manual-remove-index'))
      manualCommands.splice(index, 1)
      k8sVersions.splice(index, 1)
      installerSHA256s.splice(index, 1)
      manualValidationResults = []
      manualRKE2Recommendations = []
      renderManualRows()
      renderManualValidation()
      renderManualRKE2Recommendations()
      totalInstancesValueEl.textContent = String(activeHACount())
    })
  })
  renderManualValidation()
  renderManualRKE2Recommendations()
}

const normalizeVersion = value => {
  const normalized = String(value || '').trim()
  if (normalized.includes('/')) return normalized
  const version = normalized.replace(/^[vV]/, '')
  return version.toLowerCase() === 'head' ? 'head' : version
}
const looksLikeExactImageReference = value => {
  const normalized = String(value || '').trim()
  const lastSlash = normalized.lastIndexOf('/')
  return lastSlash >= 0 && (normalized.lastIndexOf(':') > lastSlash || normalized.lastIndexOf('@') > lastSlash)
}
const rcsRancherVersionPattern = /^\d+\.\d+\.\d+-rcs-[0-9A-Za-z]+(?:\.\d+)?$/

const normalizedVersions = () => versions.map(version => normalizeVersion(version))

const activeHACount = () => setupMode === 'manual' ? manualCommands.length : versions.length

const defaultK8SVersion = index => k8sVersions[index] || k8sVersions[0] || 'v1.34.6+rke2r1'

const manualChartAliasForVersion = version => {
  const distro = String(distroSelectEl?.value || config.distro || 'auto').toLowerCase()
  if (distro === 'prime') {
    return 'rancher-prime'
  }
  if (String(version || '').includes('alpha')) {
    return 'rancher-alpha'
  }
  return 'rancher-latest'
}

const manualImageTagForVersion = version => {
  const normalized = normalizeVersion(version)
  if (!normalized) {
    return 'v2.14.0'
  }
  return normalized === 'head' ? 'head' : `v${normalized}`
}

const manualHelmSetValue = (command, key) => {
  const normalized = String(command || '').replace(/\\\r?\n/g, ' ')
  const pattern = /--set(?:-string|-json)?(?:=|\s+)(?:"([^"]*)"|'([^']*)'|([^\s\\]+))/g
  let match
  while ((match = pattern.exec(normalized)) !== null) {
    const value = match[1] || match[2] || match[3] || ''
    const parts = value.split(',')
    for (const part of parts) {
      const [name, ...rawValueParts] = part.split('=')
      if (String(name || '').trim() === key && rawValueParts.length) {
        return rawValueParts.join('=').trim().replace(/^['"]|['"]$/g, '')
      }
    }
  }
  return ''
}

const buildSeedHelmCommand = index => {
  const version = normalizeVersion(versions[index] || versions[0] || '2.14.0')
  const chartAlias = manualChartAliasForVersion(version)
  const chartVersion = version && version !== 'head' ? version : '2.14.0'
  const password = String(bootstrapPasswordInputEl?.value || config.bootstrapPassword || 'change-me').replaceAll('\\', '\\\\').replaceAll("'", "'\\''")
  const imageTag = manualImageTagForVersion(version)
  const rcsBuild = rcsRancherVersionPattern.test(version)
  const lines = [
    `helm install rancher ${chartAlias}/rancher \\`,
    '  --namespace cattle-system \\',
    `  --version ${chartVersion} \\`,
    '  --set hostname=placeholder \\',
    `  --set-string 'bootstrapPassword=${password}' \\`,
    '  --set tls=external \\',
    '  --set global.cattle.psp.enabled=false \\',
    `  --set image.tag=${imageTag} \\`,
    ...(rcsBuild ? [
      '  --set image.registry=stgregistry.suse.com \\',
      '  --set image.repository=rancher/rancher \\',
      "  --set 'extraEnv[0].name=CATTLE_AGENT_IMAGE' \\",
      `  --set 'extraEnv[0].value=stgregistry.suse.com/rancher/rancher-agent:${imageTag}' \\`
    ] : []),
    ...(currentServerCount() === 1 ? ['  --set replicas=1 \\'] : []),
    '  --set agentTLSMode=system-store'
  ]
  return lines.join('\n')
}

const deriveAgentImage = value => {
	const image = String(value || '').trim()
	if (/\/rancher-agent:[^/]+$/.test(image)) return image
	// A pinned server needs a separately verified agent digest.
	if (image.includes('@')) return ''
	const agent = image.replace(/\/rancher(?:-server)?:([^/]+)$/, '/rancher-agent:$1')
	if (agent !== image) return agent
	const version = normalizeVersion(image)
	if (rcsRancherVersionPattern.test(version)) {
		return `stgregistry.suse.com/rancher/rancher-agent:v${version}`
	}
	return ''
}

const ensureManualRows = () => {
  if (!manualCommands.length) {
    manualCommands = [buildSeedHelmCommand(0)]
  }
  if (singleHARunLocked() && manualCommands.length !== 1) {
    manualCommands = [manualCommands[0] || buildSeedHelmCommand(0)]
    k8sVersions = [k8sVersions[0] || defaultK8SVersion(0)]
    installerSHA256s = [installerSHA256s[0] || '']
  }
  while (k8sVersions.length < manualCommands.length) {
    k8sVersions.push(defaultK8SVersion(k8sVersions.length))
  }
  while (installerSHA256s.length < manualCommands.length) {
    installerSHA256s.push('')
  }
  if (k8sVersions.length > manualCommands.length) {
    k8sVersions = k8sVersions.slice(0, manualCommands.length)
  }
  if (installerSHA256s.length > manualCommands.length) {
    installerSHA256s = installerSHA256s.slice(0, manualCommands.length)
  }
}

const normalizedManualCommands = () => manualCommands.map(command => String(command || '').trim())

const normalizedK8SVersions = () => k8sVersions.map(version => String(version || '').trim())

const validRKE2Version = value => /^v?1\.\d+\.\d+\+rke2r\d+$/.test(String(value || '').trim())

const validateManualHelmCommands = async ({ showModal = false } = {}) => {
  manualValidationResults = []
  renderManualValidation()
  editorStatusBoxEl.textContent = 'Validating Helm commands with helm template...'
  const response = await fetch(setupEndpoint(`/api/validate-helm?token=${encodeURIComponent(token)}`), {
    method: 'POST',
    cache: 'no-store',
    credentials: 'same-origin',
    headers: {
      'Accept': 'application/json',
      'Content-Type': 'application/json'
    },
    body: JSON.stringify({
      helmCommands: normalizedManualCommands(),
      k8sVersions: normalizedK8SVersions()
    })
  })
  if (!response.ok) {
    throw new Error(await response.text() || 'Helm validation failed.')
  }
  const payload = await response.json()
  manualValidationResults = Array.isArray(payload.results) ? payload.results : []
  renderManualValidation()
  const failed = manualValidationResults.find(result => !result.ok)
  if (showModal) {
    openHelmValidationModal()
  }
  if (failed) {
    throw new Error(`HA ${Number(failed.index || 0) + 1}: ${failed.summary || 'Helm validation failed'}`)
  }
  editorStatusBoxEl.textContent = 'Helm commands rendered successfully.'
}

const recommendManualRKE2Versions = async () => {
  manualRKE2Recommendations = []
  renderManualRKE2Recommendations()
  editorStatusBoxEl.textContent = 'Finding supported RKE2 versions for the manual Helm commands...'
  const response = await fetch(setupEndpoint(`/api/recommend-rke2?token=${encodeURIComponent(token)}`), {
    method: 'POST',
    cache: 'no-store',
    credentials: 'same-origin',
    headers: {
      'Accept': 'application/json',
      'Content-Type': 'application/json'
    },
    body: JSON.stringify({
      helmCommands: normalizedManualCommands()
    })
  })
  if (!response.ok) {
    throw new Error(await response.text() || 'RKE2 recommendation failed.')
  }
  const payload = await response.json()
  manualRKE2Recommendations = Array.isArray(payload.results) ? payload.results : []
  renderManualRKE2Recommendations()
  const failed = manualRKE2Recommendations.find(result => !result.ok)
  if (failed) {
    throw new Error(`HA ${Number(failed.index || 0) + 1}: ${failed.summary || 'RKE2 recommendation failed'}`)
  }
  editorStatusBoxEl.textContent = 'RKE2 recommendations are ready.'
}

const bindRancherVersionControls = () => {
  chooseRancherVersionEl.addEventListener('click', () => openBuildPicker(Number(setupBuildTargetEl.value), chooseRancherVersionEl))
  rowsEl.addEventListener('click', event => {
    const button = event.target.closest('button[data-find-build]')
    if (button) openBuildPicker(Number(button.dataset.findBuild), button)
  })

  addBtnEl.addEventListener('click', () => {
    if (addBtnEl.disabled) return

  	versions.push('')
  	agentImages.push('')
    downstreamLinodePlans.push(normalizeDownstreamLinodePlan())
    saveDeploymentVersions()
    renderDeploymentType()
    renderRows()
    rowsEl.querySelector(`input[data-index="${versions.length - 1}"]`)?.focus()
  })

  manualAddBtnEl.addEventListener('click', () => {
    if (manualAddBtnEl.disabled) return
    const index = manualCommands.length
    manualCommands.push(buildSeedHelmCommand(index))
    k8sVersions.push(defaultK8SVersion(index))
    installerSHA256s.push('')
    manualValidationResults = []
    manualRKE2Recommendations = []
    renderManualRows()
    renderManualRKE2Recommendations()
    totalInstancesValueEl.textContent = String(activeHACount())
  })

  validateHelmBtnEl.addEventListener('click', async () => {
    if (submitting) {
      return
    }
    try {
      await validateManualHelmCommands({ showModal: true })
    } catch (error) {
      const message = error instanceof Error ? error.message : 'Helm validation failed.'
      if (helmValidationModalEl && !helmValidationModalEl.classList.contains('hidden')) {
        editorErrorBoxEl.textContent = message
        editorStatusBoxEl.textContent = ''
        return
      }
      showValidationError(message, manualValidationBoxEl)
    }
  })

  recommendRKE2BtnEl?.addEventListener('click', async () => {
    if (submitting) {
      return
    }
    try {
      await recommendManualRKE2Versions()
    } catch (error) {
      showValidationError(error instanceof Error ? error.message : 'RKE2 recommendation failed.', manualRKE2RecommendationBoxEl)
    }
  })

  manualRKE2RecommendationBoxEl?.addEventListener('click', event => {
    const button = event.target.closest('button[data-apply-rke2-recommendations]')
    if (!button || submitting) {
      return
    }
    manualRKE2Recommendations.forEach(result => {
      if (result.ok && result.recommendedRKE2Version) {
        k8sVersions[Number(result.index || 0)] = result.recommendedRKE2Version
      }
    })
    manualValidationResults = []
    renderManualRows()
    renderManualValidation()
    renderManualRKE2Recommendations()
    clearValidationError()
    editorStatusBoxEl.textContent = 'Applied recommended RKE2 versions.'
  })

  helmValidationModalCloseEl?.addEventListener('click', closeHelmValidationModal)
  helmValidationModalEl?.addEventListener('click', event => {
    if (event.target === helmValidationModalEl) {
      closeHelmValidationModal()
    }
  })
  document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && helmValidationModalEl && !helmValidationModalEl.classList.contains('hidden')) {
      closeHelmValidationModal()
    }
  })

  autoModeBtnEl.addEventListener('click', () => {
    if (submitting || setupMode === 'auto') {
      return
    }
    setupMode = 'auto'
    clearValidationError()
    renderMode()
  })

  manualModeBtnEl.addEventListener('click', () => {
    if (submitting || setupMode === 'manual') {
      return
    }
    if (isHostedTenantDeployment() || isLinodeDockerDeployment()) {
      showNoticeModal({
        title: isLinodeDockerDeployment() ? 'Linode Docker uses auto mode' : 'Hosted tenant uses auto mode',
        body: isLinodeDockerDeployment()
          ? 'Linode Docker maps each Rancher version to one Docker install, so this path currently stays in auto mode.'
          : 'Hosted tenant K3s needs the resolver to build the host and tenant plans before setup, so this path currently stays in auto mode.',
        confirmText: 'Got it'
      })
      return
    }
    setupMode = 'manual'
    clearValidationError()
    ensureManualRows()
    renderMode()
  })

  resolveInstallerSHAToggleEl.addEventListener('change', event => {
    if (submitting) {
      return
    }
    resolveInstallerSHA = event.target.checked
    clearValidationError()
    renderManualRows()
  })
}
