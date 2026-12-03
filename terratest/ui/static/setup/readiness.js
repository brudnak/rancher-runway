const clearValidationError = () => {
  editorErrorBoxEl.textContent = ''
  lastResolverFailure = ''
  byId('setupFieldError')?.remove()
  if (invalidSetupTarget) {
    invalidSetupTarget.removeAttribute('aria-invalid')
    if (originalSetupDescription === null) invalidSetupTarget.removeAttribute('aria-describedby')
    else invalidSetupTarget.setAttribute('aria-describedby', originalSetupDescription)
  }
  invalidSetupTarget = null
  originalSetupDescription = null
}

const showValidationError = (message, target) => {
  clearValidationError()
  editorErrorBoxEl.textContent = message
  editorStatusBoxEl.textContent = ''
  if (target) {
    invalidSetupTarget = target
    originalSetupDescription = target.getAttribute('aria-describedby')
    target.setAttribute('aria-invalid', 'true')
    target.setAttribute('aria-describedby', [originalSetupDescription, 'setupFieldError'].filter(Boolean).join(' '))
    const hint = document.createElement('p')
    hint.id = 'setupFieldError'
    hint.className = 'setup-field-error'
    hint.textContent = message
    target.insertAdjacentElement('afterend', hint)
    focusSetupField(target)
  } else {
    editorErrorBoxEl.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'center' })
  }
}

const showConfirmModal = ({ title, body, confirmText = 'Continue', cancelText = 'Go back', showCancel = true }) => new Promise(resolve => {
  if (!confirmModalEl || !confirmModalTitleEl || !confirmModalBodyEl || !confirmModalConfirmEl || !confirmModalCancelEl) {
    resolve(true)
    return
  }

  let settled = false
  const previousBodyOverflow = document.body.style.overflow
  const previouslyFocused = document.activeElement instanceof HTMLElement ? document.activeElement : null

  const settle = result => {
    if (settled) {
      return
    }

    settled = true
    confirmModalEl.classList.add('hidden')
    confirmModalEl.classList.remove('flex')
    confirmModalConfirmEl.removeEventListener('click', confirm)
    confirmModalCancelEl.removeEventListener('click', cancel)
    confirmModalEl.removeEventListener('click', backdropCancel)
    document.removeEventListener('keydown', escapeCancel)
    document.body.style.overflow = previousBodyOverflow
    previouslyFocused?.focus({ preventScroll: true })
    resolve(result)
  }

  const confirm = () => settle(true)
  const cancel = () => settle(false)
  const backdropCancel = event => {
    if (event.target === confirmModalEl) {
      cancel()
    }
  }
  const escapeCancel = event => {
    if (event.key === 'Escape') {
      cancel()
      return
    }
    if (event.key === 'Tab') {
      const focusable = [confirmModalCancelEl, confirmModalConfirmEl].filter(element => !element.classList.contains('hidden') && !element.disabled)
      if (!focusable.length) {
        event.preventDefault()
        return
      }
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }
  }

  confirmModalTitleEl.textContent = title
  confirmModalBodyEl.textContent = body
  confirmModalConfirmEl.textContent = confirmText
  confirmModalCancelEl.textContent = cancelText
  confirmModalCancelEl.classList.toggle('hidden', !showCancel)
  confirmModalEl.classList.remove('hidden')
  confirmModalEl.classList.add('flex')
  document.body.style.overflow = 'hidden'
  confirmModalConfirmEl.addEventListener('click', confirm)
  confirmModalCancelEl.addEventListener('click', cancel)
  confirmModalEl.addEventListener('click', backdropCancel)
  document.addEventListener('keydown', escapeCancel)
  confirmModalConfirmEl.focus()
})

const showNoticeModal = ({ title, body, confirmText = 'Got it' }) => showConfirmModal({
  title,
  body,
  confirmText,
  showCancel: false
})

const showResolverFailure = message => {
  const normalized = String(message || '').trim()
  if (!normalized) {
    return
  }
  editorErrorBoxEl.textContent = normalized
  editorStatusBoxEl.textContent = ''
  setSubmittingState(false)
  if (lastResolverFailure === normalized) {
    return
  }
  lastResolverFailure = normalized
  if (assistantResolving && document.querySelector('#runway-assistant-dialog[open]')) return
  const preferredRegistryFailure = /preferred registr|verify preferred Rancher images/i.test(normalized)
  showNoticeModal({
    title: preferredRegistryFailure ? 'Preferred Rancher image unavailable' : 'Rancher plan resolution failed',
    body: normalized,
    confirmText: preferredRegistryFailure ? 'Review version and registries' : 'Review setup'
  })
}

const readinessStyles = status => {
  const styles = {
    ok: {
      icon: '<path d="M20 6 9 17l-5-5"></path>',
      iconClass: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300',
      badgeClass: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
    },
    warning: {
      icon: '<path d="M12 9v4"></path><path d="M12 17h.01"></path><path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z"></path>',
      iconClass: 'bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300',
      badgeClass: 'bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
    },
    error: {
      icon: '<path d="M18 6 6 18"></path><path d="m6 6 12 12"></path>',
      iconClass: 'bg-rose-100 text-rose-700 dark:bg-rose-500/15 dark:text-rose-300',
      badgeClass: 'bg-rose-100 text-rose-700 dark:bg-rose-500/15 dark:text-rose-300'
    },
    checking: {
      icon: '',
      iconClass: 'bg-sky-100 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300',
      badgeClass: 'bg-sky-100 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300'
    }
  }

  return styles[status] || styles.checking
}

const renderSystemReadiness = readiness => {
  systemReadiness = readiness
  const items = Array.isArray(readiness?.items) ? readiness.items : []
  const hasError = items.some(item => item.status === 'error')
  const hasWarning = items.some(item => item.status === 'warning')
  const status = hasError ? 'error' : hasWarning ? 'warning' : readiness?.ready ? 'ok' : 'checking'
  const style = readinessStyles(status)
  const label = status === 'ok' ? 'Ready' : status === 'warning' ? 'Ready with warnings' : status === 'error' ? 'Action needed' : 'Checking'

  systemReadinessBadgeEl.className = `inline-flex items-center rounded-full px-2.5 py-1 text-xs font-semibold ${style.badgeClass}`
  systemReadinessBadgeEl.textContent = status === 'ok' ? 'Ready' : label
  systemReadinessSummaryEl.textContent = readiness?.summary || 'Checking local tools, config, and required environment.'

  if (!items.length) {
    systemReadinessItemsEl.innerHTML = '<div class="rounded-lg border border-zinc-200 bg-white px-3.5 py-3 text-sm text-zinc-500 dark:border-white/10 dark:bg-zinc-950/30 dark:text-zinc-400">Checking system readiness...</div>'
    return
  }

  systemReadinessItemsEl.innerHTML = items.map(item => {
    const itemStyle = readinessStyles(item.status)
    const version = item.version ? `<span class="text-zinc-500 dark:text-zinc-400">${escapeHtml(item.version)}</span>` : ''
    const baseline = item.recommended ? `<div class="mt-1 text-xs text-zinc-500 dark:text-zinc-500">Recommended ${escapeHtml(item.recommended)}${item.minimum ? ` • minimum ${escapeHtml(item.minimum)}` : ''}</div>` : ''

    return `
      <div class="grid gap-3 rounded-lg border border-zinc-200 bg-white px-3.5 py-3 dark:border-white/10 dark:bg-zinc-950/30 sm:grid-cols-[auto_minmax(0,1fr)]">
        <div class="flex h-8 w-8 items-center justify-center rounded-full ${itemStyle.iconClass}">
          ${item.status === 'checking' ? '<span class="spinner !h-4 !w-4 !border-2"></span>' : `<svg xmlns="http://www.w3.org/2000/svg" class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${itemStyle.icon}</svg>`}
        </div>
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <div class="font-semibold text-zinc-950 dark:text-zinc-100">${escapeHtml(item.name || 'Check')}</div>
            ${version}
          </div>
          <div class="mt-1 text-sm leading-6 text-zinc-600 dark:text-zinc-400">${escapeHtml(item.detail || '')}</div>
          ${baseline}
        </div>
      </div>
    `
  }).join('')
}

const loadSystemReadiness = () => {
  if (!systemReadinessPending) {
    systemReadinessPending = checkSystemReadiness().finally(() => { systemReadinessPending = null })
  }
  return systemReadinessPending
}

const checkSystemReadiness = async () => {
  if (systemReadinessRefreshEl) {
    systemReadinessRefreshEl.disabled = true
    systemReadinessRefreshEl.textContent = 'Checking…'
  }
  const controller = new AbortController()
  const timer = window.setTimeout(() => controller.abort(), 30000)
  renderSystemReadiness({
    ready: false,
    summary: 'Checking local tools, config, and required environment.',
    items: []
  })

  try {
    const response = await fetch(setupEndpoint(`/api/readiness?token=${encodeURIComponent(token)}`), {
      cache: 'no-store',
      signal: controller.signal,
      headers: { 'Accept': 'application/json' }
    })
    if (!response.ok) {
      throw new Error(await response.text() || 'System readiness check failed.')
    }
    renderSystemReadiness(await response.json())
  } catch (error) {
    renderSystemReadiness({
      ready: false,
      summary: 'System readiness check failed',
      items: [{
        name: 'System readiness',
        status: 'error',
        detail: controller.signal.aborted
          ? 'System readiness did not respond within 30 seconds. Click Refresh checks to retry.'
          : error instanceof Error ? error.message : 'System readiness check failed.'
      }]
    })
  } finally {
    window.clearTimeout(timer)
    if (systemReadinessRefreshEl) {
      systemReadinessRefreshEl.disabled = false
      systemReadinessRefreshEl.textContent = 'Refresh checks'
    }
    renderSetupChecklist()
  }
}

const requiredSetupFields = () => {
  const fields = [
    { label: 'Bootstrap password', target: bootstrapPasswordInputEl },
    { label: 'Run prefix', target: setupQuery('[data-tf-var="aws_prefix"]') },
    { label: 'Route53 domain', target: setupQuery('[data-tf-var="aws_route53_fqdn"]') }
  ]
  if (!isLinodeDockerDeployment()) {
    fields.push({ label: 'AWS region', target: setupQuery('[data-tf-var="aws_region"]') })
    fields.push({ label: 'First name', target: userFirstNameInputEl }, { label: 'Last name', target: userLastNameInputEl })
    for (const [key, label] of [
      ['aws_vpc', 'VPC'], ['aws_subnet_a', 'Subnet A'], ['aws_subnet_b', 'Subnet B'],
      ['aws_subnet_c', 'Subnet C'], ['aws_ami', 'Machine image (AMI)'], ['aws_subnet_id', 'Instance subnet'],
      ['aws_security_group_id', 'Security group'], ['aws_pem_key_name', 'EC2 key pair']
    ]) fields.push({ label, target: setupQuery(`[data-tf-var="${key}"]`) })
  }
  if (isHostedTenantDeployment()) fields.push({ label: 'RDS password', target: hostedRdsPasswordInputEl })
  if (isLinodeDockerDeployment()) fields.push({ label: 'Root SSH password', target: linodeSshRootPasswordInputEl })
  return fields
}

const missingSetupFields = () => requiredSetupFields().filter(field => !String(field.target?.value || '').trim())

const validateSetup = () => {
  const trimmed = normalizedVersions()
  const manualTrimmed = normalizedManualCommands()
  const missing = missingSetupFields()[0]
  if (missing) return { message: `${missing.label} is required.`, target: missing.target }

  if (setupMode === 'auto' && trimmed.length < 1) {
    return { message: 'At least one HA version is required.', target: rowsEl.querySelector('input[data-index]') }
  }

  if (isHostedTenantDeployment()) {
    if (setupMode !== 'auto') {
      return { message: 'Hosted tenant K3s setup currently supports auto mode only.', target: autoModeBtnEl }
    }
    if (trimmed.length < 2) {
      return { message: 'Hosted tenant K3s needs one host and at least one tenant.', target: rowsEl.querySelector('input[data-index]') }
    }
    if (trimmed.length > hostedTenantMaxInstances) {
      return { message: 'Hosted tenant K3s supports up to 4 total Rancher instances: 1 host plus 3 tenants.', target: rowsEl }
    }
    const passwordMessage = hostedRDSPasswordValidationMessage(hostedRdsPasswordInputEl?.value || '')
    if (passwordMessage) {
      return { message: passwordMessage, target: hostedRdsPasswordInputEl }
    }
  }

  if (isLinodeDockerDeployment()) {
    if (setupMode !== 'auto') {
      return { message: 'Linode Docker setup currently supports auto mode only.', target: autoModeBtnEl }
    }
    const exactImageIndex = trimmed.findIndex(looksLikeExactImageReference)
    if (exactImageIndex >= 0) {
      return {
        message: 'Use a version or image tag in each Linode row, then select the exact repository under Custom image source below.',
        target: rowsEl.querySelector(`input[data-index="${exactImageIndex}"]`)
      }
    }
    if (linodeDockerHubSelectEl?.value === 'custom' && !String(linodeCustomImageInputEl?.value || '').trim()) {
      return { message: 'Custom image source is selected, but no image path is set.', target: linodeCustomImageInputEl }
    }
    const passwordMessage = linodeRootPasswordValidationMessage(linodeSshRootPasswordInputEl?.value || '')
    if (passwordMessage) {
      return { message: passwordMessage, target: linodeSshRootPasswordInputEl }
    }
  }

  if (setupMode === 'auto') {
    for (let i = 0; i < trimmed.length; i += 1) {
      if (!trimmed[i]) {
        return {
          message: `Version for ${autoRowLabel(i)} cannot be empty.`,
          target: rowsEl.querySelector(`input[data-index="${i}"]`)
        }
      }
    }
    const downstreamValidationError = validateEnabledDownstreamLinodePlans()
    if (downstreamValidationError) {
      return downstreamValidationError
    }
  }

  if (setupMode === 'manual') {
    if (manualTrimmed.length < 1) {
      return { message: 'At least one manual Helm command is required.', target: manualRowsEl }
    }
    for (let i = 0; i < manualTrimmed.length; i += 1) {
      if (!manualTrimmed[i]) {
        return { message: `Helm command for HA ${i + 1} cannot be empty.`, target: manualRowsEl.querySelector(`textarea[data-manual-command-index="${i}"]`) }
      }
      if (!String(k8sVersions[i] || '').trim()) {
        return { message: `RKE2 version for HA ${i + 1} cannot be empty.`, target: manualRowsEl.querySelector(`input[data-k8s-index="${i}"]`) }
      }
      if (!validRKE2Version(k8sVersions[i])) {
        return { message: `RKE2 version for HA ${i + 1} must look like v1.34.6+rke2r1.`, target: manualRowsEl.querySelector(`input[data-k8s-index="${i}"]`) }
      }
      if (!resolveInstallerSHA && !/^[a-fA-F0-9]{64}$/.test(String(installerSHA256s[i] || '').trim())) {
        return { message: `Installer SHA256 for HA ${i + 1} must be a 64-character hex checksum.`, target: manualRowsEl.querySelector(`input[data-sha-index="${i}"]`) }
      }
      const manualReplicas = manualHelmSetValue(manualTrimmed[i], 'replicas')
      if (currentServerCount() === 1 && manualReplicas && manualReplicas !== '1') {
        return {
          message: `Single-server layout needs Rancher replicas=1 for HA ${i + 1}. Change replicas or choose the 3/5 server layout.`,
          target: manualRowsEl.querySelector(`textarea[data-manual-command-index="${i}"]`)
        }
      }
    }
  }

  if (customHostnameEnabled) {
    if (activeHACount() !== 1) {
      return { message: 'Custom Rancher URL can only be used with one HA.', target: customHostnameToggleEl }
    }

    if (!String(customHostname || '').trim()) {
      return { message: 'Enter a custom Rancher URL label.', target: customHostnameInputEl }
    }
  }

  if (gpuWorkerEnabled() && activeHACount() !== 1) {
    return { message: 'GPU worker runs are limited to one Rancher HA per run slot.', target: gpuWorkerToggleEl }
  }

  const prefixInput = setupQuery('input[data-tf-var="aws_prefix"]')
  const prefix = normalizedAWSPrefix()

  if (!isLinodeDockerDeployment() && !String(userFirstNameInputEl.value || '').trim()) {
    return {
      message: 'First name is required for AWS Owner tags.',
      target: userFirstNameInputEl
    }
  }

  if (!isLinodeDockerDeployment() && !String(userLastNameInputEl.value || '').trim()) {
    return {
      message: 'Last name is required for AWS Owner tags.',
      target: userLastNameInputEl
    }
  }

  if (!/^[a-z]{2,3}$/.test(prefix)) {
    return {
      message: isLinodeDockerDeployment() ? 'AWS/Linode prefix must be 2 or 3 letters.' : 'AWS prefix must be 2 or 3 letters, usually your initials.',
      target: prefixInput
    }
  }

  const pemKeyInput = setupQuery('input[data-tf-var="aws_pem_key_name"]')

  if (!isLinodeDockerDeployment() && !String((pemKeyInput && pemKeyInput.value) || '').trim()) {
    return {
      message: 'An AWS EC2 key pair name is required.',
      target: pemKeyInput,
      notice: true
    }
  }

  if (gpuWorkerEnabled()) {
    const ami = String(gpuWorkerAmiInputEl?.value || '').trim()
    const subnet = String(gpuWorkerSubnetInputEl?.value || '').trim()
    if (ami && !/^ami-[a-zA-Z0-9]+$/.test(ami)) {
      return { message: 'GPU AMI override must look like ami-xxxxxxxx, or be left blank for auto-discovery.', target: gpuWorkerAmiInputEl }
    }
    if (subnet && !/^subnet-[a-zA-Z0-9]+$/.test(subnet)) {
      return { message: 'GPU subnet override must look like subnet-xxxxxxxx, or be left blank for automatic placement.', target: gpuWorkerSubnetInputEl }
    }
  }

  if (!bootstrapPasswordInputEl.value.trim()) {
    return {
      message: 'Bootstrap password cannot be empty.',
      target: bootstrapPasswordInputEl
    }
  }

  return null
}

const focusSetupField = target => {
  if (!target) return
  for (let parent = target.parentElement; parent && parent !== setupRootEl; parent = parent.parentElement) {
    if (parent.tagName === 'DETAILS') parent.open = true
  }
  if (target.readOnly) {
    const key = target.getAttribute('data-tf-var')
    if (key) setFieldLocked(key, false)
    else if (target === hostedRdsPasswordInputEl) setHostedRDSPasswordLocked(false)
  }
  target.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'center' })
  target.focus({ preventScroll: true })
}

const renderSetupChecklist = () => {
  const items = byId('setupChecklistItems')
  if (!items) return
  const missing = missingSetupFields()
  if (setupMode === 'auto') {
    normalizedVersions().forEach((version, index) => {
      if (!version) missing.unshift({ label: `Rancher version ${index + 1}`, target: rowsEl.querySelector(`input[data-index="${index}"]`) })
    })
  } else {
    normalizedManualCommands().forEach((command, index) => {
      if (!command) missing.unshift({ label: `Helm command ${index + 1}`, target: manualRowsEl.querySelector(`textarea[data-manual-command-index="${index}"]`) })
      if (!String(k8sVersions[index] || '').trim()) missing.push({ label: `RKE2 version ${index + 1}`, target: manualRowsEl.querySelector(`input[data-k8s-index="${index}"]`) })
    })
  }
  const validation = missing.length ? null : validateSetup()
  if (validation) missing.push({ label: validation.message, target: validation.target })
  const hosted = isHostedTenantDeployment(), linode = isLinodeDockerDeployment()
  const count = activeHACount()
  byId('setupBriefTitle').textContent = hosted ? 'Host + tenant Rancher' : linode ? 'Rancher in Docker' : 'Rancher on RKE2'
  byId('setupBriefDescription').textContent = hosted ? 'A host environment with separate tenant instances.' : linode ? 'Standalone Rancher containers on Linode.' : 'Dedicated management clusters on AWS.'
  byId('setupBriefInstances').textContent = hosted ? `1 host + ${Math.max(0, count - 1)} tenant${count === 2 ? '' : 's'}` : String(count)
  byId('setupBriefNodes').textContent = linode ? `${count} Linode instance${count === 1 ? '' : 's'}` : hosted ? `${count * 2} K3s nodes + MySQL` : `${count * Number(serverCountInputEl?.value || 3)} RKE2 server${count * Number(serverCountInputEl?.value || 3) === 1 ? '' : 's'}${gpuWorkerEnabled() ? ' + 1 GPU worker' : ''}`
  byId('setupBriefRegion').textContent = linode ? 'Linode + Route53' : `AWS · ${tfVarInputEls.find(input => input.dataset.tfVar === 'aws_region')?.value.trim() || 'region needed'}`
  byId('setupBriefMode').textContent = setupMode === 'manual' ? 'Your Helm commands' : 'Version / image selector'
  const chips = byId('setupBriefVersions'); chips.replaceChildren()
  const selectedVersions = setupMode === 'auto' ? normalizedVersions() : k8sVersions.map(value => String(value || '').trim())
  for (const value of selectedVersions) {
    const chip = document.createElement('span'); chip.textContent = value || (setupMode === 'auto' ? 'Version needed' : 'RKE2 version needed'); chip.title = chip.textContent; chips.append(chip)
  }
  byId('setupActionTitle').textContent = missing.length ? `${missing.length} detail${missing.length === 1 ? '' : 's'} to complete` : 'Ready to resolve the details?'
  byId('setupActionHint').textContent = missing.length ? 'Resolve highlights the next field that needs attention.' : 'Saves your settings. Creates a plan for review.'
  byId('setupChecklistSummary').textContent = missing.length ? `${missing.length} setup value${missing.length === 1 ? ' needs' : 's need'} attention` : 'Configuration filled in — review your plan next'
  items.replaceChildren()
  for (const field of missing) {
    const button = document.createElement('button')
    button.type = 'button'
    button.className = 'rounded-lg border border-zinc-200 px-3 py-2 text-left text-xs font-medium text-zinc-700 hover:border-emerald-400 dark:border-white/10 dark:text-zinc-300'
    button.textContent = field.label
    button.addEventListener('click', () => focusSetupField(field.target))
    items.append(button)
  }
  const tools = byId('setupChecklistTools')
  tools.textContent = systemReadiness ? `Tools & credentials: ${systemReadiness.summary}` : 'Check tools & credentials'
}

const showConfigImportStatus = message => {
  byId('configImportMessage').textContent = message
  byId('configImportStatus').classList.remove('hidden')
}

const requestConfigImport = async payload => {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 30000)
  try {
    const response = await fetch(`${setupEndpoint('/api/import-config')}?token=${encodeURIComponent(token)}`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, cache: 'no-store',
      body: JSON.stringify(payload), signal: controller.signal
    })
    if (!response.ok) throw new Error(await response.text())
    return await response.json()
  } catch (error) {
    if (controller.signal.aborted) throw new Error(payload.apply
      ? 'The import response timed out. Reload Setup to check whether it saved before trying again.'
      : 'The import preview timed out. Please choose the file again.')
    throw error
  } finally { clearTimeout(timer) }
}

const bindReadinessControls = () => {
  byId('importConfigButton')?.addEventListener('click', () => byId('importConfigFile').click())
  byId('importConfigFile')?.addEventListener('change', async event => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file || submitting || panelBooting || panelLifecycleBusy || configImportBusy || configImportSaved) return
    pendingConfigImport = null
    byId('configImportPreview').classList.add('hidden')
    configImportBusy = true
    setSubmittingState(submitting)
    showConfigImportStatus('Reading configuration…')
    try {
      if (!/\.ya?ml$/i.test(file.name) || !file.size || file.size > 1048576) throw new Error('Choose a non-empty .yml or .yaml file smaller than 1 MB.')
      const yaml = await file.text()
      const preview = await requestConfigImport({ yaml })
      pendingConfigImport = { yaml, revision: preview.revision }
      byId('configImportSummary').textContent = `${file.name} · Detected sections: ${preview.sections.join(', ')}.`
      byId('configImportStatus').classList.add('hidden')
      byId('configImportPreview').classList.remove('hidden')
      byId('applyConfigImport').focus()
    } catch (error) {
      showConfigImportStatus(error instanceof Error ? error.message : 'Could not read this config file.')
    } finally {
      configImportBusy = false
      setSubmittingState(submitting)
    }
  })
  byId('cancelConfigImport')?.addEventListener('click', () => {
    if (configImportBusy) return
    pendingConfigImport = null
    byId('configImportPreview').classList.add('hidden')
  })
  byId('applyConfigImport')?.addEventListener('click', async () => {
    if (!pendingConfigImport || submitting || panelBooting || panelLifecycleBusy || configImportBusy || configImportSaved) return
    configImportBusy = true
    setSubmittingState(submitting)
    showConfigImportStatus('Backing up and importing configuration…')
    try {
      const result = await requestConfigImport({ ...pendingConfigImport, apply: true })
      configImportSaved = true
      pendingConfigImport = null
      byId('configImportPreview').classList.add('hidden')
      showConfigImportStatus(`Configuration imported. Backup saved beside tool-config.yml as ${result.backup}. Continue to load your settings and rerun the checks.`)
      byId('reloadImportedConfig').classList.remove('hidden')
      byId('reloadImportedConfig').focus()
    } catch (error) {
      showConfigImportStatus(error instanceof Error ? error.message : 'Could not import configuration.')
    } finally {
      configImportBusy = false
      setSubmittingState(submitting)
    }
  })
  byId('reloadImportedConfig')?.addEventListener('click', () => window.location.reload())
  setupQueryAll('[data-setup-jump]').forEach(button => button.addEventListener('click', () => focusSetupField(byId(button.dataset.setupJump))))
  byId('setupChecklistTools')?.addEventListener('click', () => {
    systemReadinessDetailsEl.open = true
    focusSetupField(systemReadinessDetailsEl)
    void loadSystemReadiness()
  })
  for (const eventName of ['input', 'change', 'click']) {
    setupFormEl.addEventListener(eventName, () => queueMicrotask(renderSetupChecklist))
  }

  systemReadinessRefreshEl?.addEventListener('click', () => { void loadSystemReadiness() })
  setupRootEl.addEventListener('rancher-control-panel-refresh-readiness', () => { void loadSystemReadiness() })
}
