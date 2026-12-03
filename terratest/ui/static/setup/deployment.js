const isHostedTenantDeployment = () => deploymentType === 'hosted-tenant-k3s'
const isLinodeDockerDeployment = () => deploymentType === 'linode-docker-cattle'
const isDownstreamLinodeEligible = () => deploymentType === 'ha-rke2' && setupMode === 'auto'

const tfVarInput = key => setupQuery(`input[data-tf-var="${key}"]`)
const tfVarField = key => tfVarInput(key)?.closest('label')

const linodeDockerHubSelectValue = value => {
  const normalized = String(value || '').trim().toLowerCase()
  switch (normalized) {
    case '':
    case 'auto':
      return 'auto'
    case 'dockerhub':
    case 'docker.io/rancher/rancher':
    case 'rancher/rancher':
      return 'dockerhub'
    case 'staging':
    case 'stg':
    case 'stgregistry.suse.com/rancher/rancher':
      return 'staging'
    case 'prime':
    case 'registry.rancher.com/rancher/rancher':
      return 'prime'
    case 'suse':
    case 'registry.suse.com/rancher/rancher':
      return 'suse'
    case 'custom':
      return 'custom'
    default:
      return 'custom'
  }
}

const setLinodeCustomImageLocked = locked => {
  if (!linodeCustomImageInputEl || !linodeCustomImageLockToggleEl) {
    return
  }
  linodeCustomImageLocked = locked
  linodeCustomImageInputEl.readOnly = locked
  linodeCustomImageLockToggleEl.innerHTML = locked ? lockIcon : unlockIcon
  linodeCustomImageLockToggleEl.dataset.state = locked ? 'locked' : 'unlocked'
  linodeCustomImageLockToggleEl.title = locked ? 'Unlock custom image source' : 'Lock custom image source'
  linodeCustomImageLockToggleEl.setAttribute('aria-label', linodeCustomImageLockToggleEl.title)
  setLockButtonTone(linodeCustomImageLockToggleEl, locked)
  setLockedInputTone(linodeCustomImageInputEl, locked)
}

const linodeImageSearchSeed = () => {
  const current = String(linodeImageSearchInputEl?.value || '').trim()
  if (current) {
    return current
  }
  const firstVersion = normalizedVersions().find(version => version)
  return firstVersion || ''
}

const renderLinodeImageSearch = () => {
  if (!linodeImageSearchResultsEl || !linodeImageSearchBtnEl) {
    return
  }

  linodeImageSearchBtnEl.disabled = submitting || linodeImageSearchPending
  linodeImageSearchBtnEl.innerHTML = linodeImageSearchPending
    ? '<span class="spinner mr-2 !h-4 !w-4 !border-2"></span>Searching'
    : 'Search'

  if (linodeImageSearchError) {
    linodeImageSearchResultsEl.innerHTML = `<div class="rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-3 text-sm font-medium text-rose-700 dark:border-rose-500/20 dark:bg-rose-500/10 dark:text-rose-200">${escapeHtml(linodeImageSearchError)}</div>`
    return
  }

  if (!linodeImageSearchResults.length) {
    linodeImageSearchResultsEl.innerHTML = '<div class="text-sm text-zinc-500 dark:text-zinc-400">Search checks Rancher image manifests across Docker Hub, SUSE staging, Prime, SUSE registry, and the unlocked custom source when provided.</div>'
    return
  }

  const foundCount = linodeImageSearchResults.filter(result => result.found).length
  const summaryClass = foundCount > 0
    ? 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-500/20 dark:bg-emerald-500/10 dark:text-emerald-200'
    : 'border-amber-200 bg-amber-50 text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200'
  const summary = `<div class="rounded-lg border px-3.5 py-3 text-sm font-medium ${summaryClass}">${foundCount ? `Found ${foundCount} source${foundCount === 1 ? '' : 's'} for ${escapeHtml(linodeImageSearchTag)}.` : `No known source has ${escapeHtml(linodeImageSearchTag)} yet.`}</div>`

  const rows = linodeImageSearchResults.map(result => {
    const found = Boolean(result.found)
    const statusClass = found
      ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
      : result.error
        ? 'bg-rose-100 text-rose-700 dark:bg-rose-500/15 dark:text-rose-300'
        : 'bg-zinc-100 text-zinc-600 dark:bg-white/[0.06] dark:text-zinc-300'
    const statusText = found ? 'Found' : result.error ? 'Lookup error' : 'Missing'
    const action = found
      ? `<button type="button" data-linode-image-source="${escapeHtml(result.key)}" class="rounded-md border border-emerald-200 bg-white px-3 py-1.5 text-xs font-semibold text-emerald-800 hover:bg-emerald-50 dark:border-emerald-500/25 dark:bg-white/[0.06] dark:text-emerald-200 dark:hover:bg-emerald-500/10">Use this source</button>`
      : ''
    const detail = result.error ? result.error : result.image
    return `
      <div class="grid gap-3 rounded-lg border border-zinc-200 bg-zinc-50 px-3.5 py-3 dark:border-white/10 dark:bg-white/[0.03] sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-sm font-semibold text-zinc-950 dark:text-zinc-100">${escapeHtml(result.label || result.repository || 'Image source')}</span>
            <span class="rounded-full px-2.5 py-1 text-xs font-semibold ${statusClass}">${statusText}</span>
          </div>
          <div class="mt-1 break-words text-xs font-medium text-zinc-500 [overflow-wrap:anywhere] dark:text-zinc-400">${escapeHtml(detail || '')}</div>
        </div>
        ${action}
      </div>
    `
  }).join('')

  linodeImageSearchResultsEl.innerHTML = summary + rows
}

const searchLinodeImages = async () => {
  if (linodeImageSearchPending) {
    return
  }
  const version = linodeImageSearchSeed()
  const customImage = String(linodeCustomImageInputEl?.value || '').trim()
  if (!version && !customImage) {
    linodeImageSearchError = 'Enter a Rancher version, image tag, or custom image path to search.'
    linodeImageSearchResults = []
    renderLinodeImageSearch()
    return
  }
  if (linodeImageSearchInputEl) {
    linodeImageSearchInputEl.value = version
  }

  linodeImageSearchPending = true
  linodeImageSearchError = ''
  linodeImageSearchResults = []
  linodeImageSearchTag = ''
  renderLinodeImageSearch()

  try {
    const response = await fetch(setupEndpoint(`/api/linode-image-search?token=${encodeURIComponent(token)}`), {
      method: 'POST',
      cache: 'no-store',
      credentials: 'same-origin',
      headers: {
        'Accept': 'application/json',
        'Content-Type': 'application/json'
      },
      body: JSON.stringify({
        version,
        customImage
      })
    })
    if (!response.ok) {
      throw new Error(await response.text() || 'Image search failed.')
    }
    const payload = await response.json()
    linodeImageSearchTag = payload.tag || ''
    linodeImageSearchResults = Array.isArray(payload.results) ? payload.results : []
  } catch (error) {
    linodeImageSearchError = error instanceof Error ? error.message : 'Image search failed.'
  } finally {
    linodeImageSearchPending = false
    renderLinodeImageSearch()
  }
}

const autoRowLabel = index => isHostedTenantDeployment()
  ? index === 0 ? 'Host' : `Tenant ${index}`
  : isLinodeDockerDeployment()
    ? `Docker Rancher ${index + 1}`
    : `Rancher ${index + 1}`

const activeInstanceLabel = () => isHostedTenantDeployment() || isLinodeDockerDeployment() ? 'Rancher instances' : 'HAs'

const minimumAutoRows = () => isHostedTenantDeployment() ? hostedTenantMinInstances : 1

const maximumAutoRows = () => isHostedTenantDeployment()
  ? hostedTenantMaxInstances
  : isLinodeDockerDeployment()
    ? linodeDockerMaxInstances
    : gpuWorkerEnabled()
      ? 1
      : Number.POSITIVE_INFINITY

const saveDeploymentVersions = () => {
  alignDownstreamLinodePlans()
  deploymentVersionSets.set(deploymentType, versions.slice())
  deploymentAgentImageSets.set(deploymentType, agentImages.slice())
  deploymentDownstreamLinodePlanSets.set(deploymentType, cloneDownstreamLinodePlans(downstreamLinodePlans))
}

const saveAdvancedDetailsState = () => {
  if (advancedAwsDetailsEl) {
    advancedDetailsOpenByDeployment.set(deploymentType, advancedAwsDetailsEl.open)
  }
}

const restoreAdvancedDetailsState = () => {
  if (!advancedAwsDetailsEl) {
    return
  }
  advancedAwsDetailsEl.open = advancedDetailsOpenByDeployment.has(deploymentType)
    ? advancedDetailsOpenByDeployment.get(deploymentType)
    : isLinodeDockerDeployment()
}

const seedVersionsForDeployment = nextDeploymentType => {
  const firstVersion = versions.find(version => String(version || '').trim()) || versions[0] || ''
  if (nextDeploymentType === 'hosted-tenant-k3s') {
    return [firstVersion, '']
  }
  return [firstVersion]
}

const switchDeploymentType = nextDeploymentType => {
  if (submitting || deploymentType === nextDeploymentType) {
    return
  }
  saveDeploymentVersions()
  saveAdvancedDetailsState()
  deploymentType = nextDeploymentType
  versions = (deploymentVersionSets.get(nextDeploymentType) || seedVersionsForDeployment(nextDeploymentType)).slice()
  agentImages = (deploymentAgentImageSets.get(nextDeploymentType) || []).slice()
  downstreamLinodePlans = cloneDownstreamLinodePlans(
    deploymentDownstreamLinodePlanSets.get(nextDeploymentType) || versions.map(() => normalizeDownstreamLinodePlan())
  )
  alignDownstreamLinodePlans()
  clearValidationError()
  renderDeploymentType()
  renderCustomHostname()
}

const ensureDeploymentCompatibleRows = () => {
  const minimumRows = minimumAutoRows()
  while (versions.length < minimumRows) {
    versions.push('')
  }
  if (versions.length > maximumAutoRows()) {
    versions = versions.slice(0, maximumAutoRows())
  }
  if (isHostedTenantDeployment() || isLinodeDockerDeployment()) {
    setupMode = 'auto'
    customHostnameEnabled = false
  }
  alignDownstreamLinodePlans()
  saveDeploymentVersions()
}

const renderEditableConfig = () => {
  distroSelectEl.value = config.distro || 'auto'
	const preferredRegistries = new Set(Array.isArray(config.preferredImageRegistries) ? config.preferredImageRegistries : [])
	preferredImageRegistryCheckboxEls.forEach(checkbox => {
		checkbox.checked = preferredRegistries.has(checkbox.value)
	})
  bootstrapPasswordInputEl.value = config.bootstrapPassword || ''
  if (webhookImageInputEl) {
    webhookImageInputEl.value = config.webhookImage || ''
  }
  preloadImagesToggleEl.checked = Boolean(config.preloadImages)
  if (serverCountInputEl) {
    serverCountInputEl.value = String(normalizeServerCount(config.serverCount))
  }
  if (gpuWorkerToggleEl) {
    gpuWorkerToggleEl.checked = Boolean(config.gpuWorker?.enabled)
  }
  if (gpuWorkerProfileInputEl) {
    gpuWorkerProfileInputEl.value = normalizeGPUWorkerProfile(config.gpuWorker?.profile)
  }
  if (gpuWorkerAmiInputEl) {
    gpuWorkerAmiInputEl.value = config.gpuWorker?.ami || ''
  }
  if (gpuWorkerSubnetInputEl) {
    gpuWorkerSubnetInputEl.value = config.gpuWorker?.subnetId || ''
  }
  gpuWorkerOverridesUnlocked = Boolean(config.gpuWorker?.ami || config.gpuWorker?.subnetId)
  userFirstNameInputEl.value = config.userFirstName || ''
  userLastNameInputEl.value = config.userLastName || ''
  if (hostedRdsPasswordInputEl) {
    hostedRdsPasswordInputEl.value = config.hostedRDSPassword || ''
    hostedRdsPasswordInputEl.type = 'password'
    if (hostedRdsPasswordToggleEl) {
      hostedRdsPasswordToggleEl.textContent = 'Show'
    }
  }
  if (hostedEc2InstanceTypeInputEl) {
    hostedEc2InstanceTypeInputEl.value = config.hostedEC2InstanceType || 'm5.large'
  }
  if (linodeDockerHubSelectEl) {
    linodeDockerHubSelectEl.value = linodeDockerHubSelectValue(config.linodeDockerHub)
  }
  if (linodeCustomImageInputEl) {
    linodeCustomImageInputEl.value = config.linodeCustomImage || (linodeDockerHubSelectEl?.value === 'custom' ? config.linodeDockerHub || '' : '')
    setLinodeCustomImageLocked(!String(linodeCustomImageInputEl.value || '').trim())
  }
  if (linodeImageSearchInputEl && !String(linodeImageSearchInputEl.value || '').trim()) {
    linodeImageSearchInputEl.value = normalizedVersions().find(version => version) || ''
  }
  if (linodeSshRootPasswordInputEl) {
    linodeSshRootPasswordInputEl.value = config.linodeSSHRootPassword || ''
    linodeSshRootPasswordInputEl.type = 'password'
    if (linodeSshRootPasswordToggleEl) {
      linodeSshRootPasswordToggleEl.textContent = 'Show'
    }
  }

  tfVarInputEls.forEach(input => {
    const key = input.getAttribute('data-tf-var')
    input.value = (config.tfVars && config.tfVars[key]) || ''
  })

  lockAllAdvancedAWSFields()
  setHostedRDSPasswordLocked(true)
  setHostedEC2InstanceTypeLocked(true)
  renderHostedRDSPasswordGenerateState()
  renderLinodeSshRootPasswordGenerateState()
  renderLinodeImageSearch()
  renderServerTopology()
  renderGPUWorkerOptions()
}

const renderDeploymentType = () => {
  ensureDeploymentCompatibleRows()
  const hosted = isHostedTenantDeployment()
  const linode = isLinodeDockerDeployment()
  if (deploymentTypeInputEl) {
    deploymentTypeInputEl.value = deploymentType
  }
  haRke2DeploymentBtnEl?.setAttribute('aria-pressed', !hosted && !linode ? 'true' : 'false')
  hostedTenantDeploymentBtnEl?.setAttribute('aria-pressed', hosted ? 'true' : 'false')
  linodeDockerDeploymentBtnEl?.setAttribute('aria-pressed', linode ? 'true' : 'false')
  if (autoVersionsTitleEl) {
    autoVersionsTitleEl.textContent = linode ? 'Rancher versions or image tags' : 'Rancher versions or exact images'
  }
  if (autoVersionsHelpEl) {
    autoVersionsHelpEl.textContent = linode
      ? 'Enter a Rancher version or image tag in each row. To use an exact Docker Hub namespace or custom registry, select Custom image source in the Linode settings below; do not paste a full image reference here.'
      : 'Examples: head, 2.16-head, 2.15.1-head, or bigkevmcd/rancher:v2.16-da0ab2f1dc-head. On Docker Hub, head tracks Community main. A minor selector such as 2.16-head tries the published alias first; if it is missing, Runway verifies that Community head belongs to that release line and pins its matching immutable server/agent tags in Docker Hub. A patch head such as 2.15.1-head selects and pins the newest complete Prime server/agent image pair from SUSE staging, then prefers an exact eligible chart (typically Optimus) when available. Docker Hub shorthand is accepted for custom images. For a custom image, its matching server or agent image is derived automatically, and a version-like tag selects the Rancher line used for Kubernetes compatibility lookup. A leading v on a version selector is stripped when saved; exact image tags are preserved.'
  }
  hostedTenantPanelEl?.classList.toggle('hidden', !hosted)
  linodeDockerPanelEl?.classList.toggle('hidden', !linode)
  customHostnameBoxEl?.classList.toggle('hidden', hosted || linode)
  rke2ServerLayoutFieldsetEl?.classList.toggle('hidden', hosted || linode)
  gpuWorkerBoxEl?.classList.toggle('hidden', hosted || linode)
  byId('setupGPUOptions')?.classList.toggle('hidden', hosted || linode)
  byId('setupImageOptions')?.classList.toggle('hidden', linode)
  distroFieldEl?.classList.toggle('hidden', linode)
	preferredImageRegistriesFieldsetEl?.classList.toggle('hidden', linode || setupMode !== 'auto')
  webhookImageFieldEl?.classList.toggle('hidden', linode)
  preloadImagesLabelEl?.classList.toggle('hidden', linode)
  rancherSettingsPanelEl?.classList.toggle('hidden', false)
  if (rancherSettingsTitleEl) {
    rancherSettingsTitleEl.textContent = linode ? 'Rancher login' : 'Rancher settings'
  }
  if (rancherSettingsDescriptionEl) {
    rancherSettingsDescriptionEl.textContent = linode
      ? 'Set the initial Rancher bootstrap password for the Docker install.'
      : 'Choose the build source and bootstrap behavior for this run.'
  }
  if (linode) {
    if (distroSelectEl) {
      distroSelectEl.value = 'auto'
    }
    if (preloadImagesToggleEl) {
      preloadImagesToggleEl.checked = false
    }
  }
  if (hosted || linode) {
    if (gpuWorkerToggleEl) {
      gpuWorkerToggleEl.checked = false
    }
  }
  userFirstNameInputEl?.closest('label')?.classList.toggle('hidden', linode)
  userLastNameInputEl?.closest('label')?.classList.toggle('hidden', linode)
  tfVarField('aws_prefix')?.classList.toggle('lg:col-span-2', linode)
  tfVarField('aws_pem_key_name')?.classList.toggle('hidden', linode)
  if (basicAwsSettingsTitleEl) {
    basicAwsSettingsTitleEl.textContent = linode ? 'Destination & naming' : 'Destination & access'
  }
  if (basicAwsSettingsDescriptionEl) {
    basicAwsSettingsDescriptionEl.textContent = linode
      ? 'Set the prefix used for Linode labels and Route53 Rancher URLs.'
      : 'These identify the owner and SSH key for the AWS resources.'
  }
  if (awsPrefixLabelTextEl) {
    awsPrefixLabelTextEl.textContent = linode ? 'AWS/Linode prefix' : 'AWS prefix'
  }
  if (awsPrefixHelpTextEl) {
    awsPrefixHelpTextEl.textContent = linode
      ? 'Prefix must be 2 or 3 letters. It is used for Linode server labels and Route53 names.'
      : 'AWS prefix must be 2 or 3 letters, usually your initials.'
  }
  const advancedAwsKeys = ['aws_region', 'aws_vpc', 'aws_subnet_a', 'aws_subnet_b', 'aws_subnet_c', 'aws_ami', 'aws_subnet_id', 'aws_security_group_id']
  advancedAwsKeys.forEach(key => {
    tfVarField(key)?.classList.toggle('hidden', linode)
  })
  tfVarField('aws_route53_fqdn')?.classList.toggle('lg:col-span-2', linode)
  if (advancedAwsSettingsTitleEl) {
    advancedAwsSettingsTitleEl.textContent = linode ? 'Route53 DNS' : 'Network & infrastructure'
  }
  if (advancedAwsSettingsDescriptionEl) {
    advancedAwsSettingsDescriptionEl.textContent = linode
      ? 'Used to create the Rancher URL DNS record for each Linode Docker install.'
      : 'Review the saved region, network, machine image and DNS zone. Unlock an individual field to edit it.'
  }
  restoreAdvancedDetailsState()
  if (manualModeBtnEl) {
    manualModeBtnEl.disabled = submitting || hosted || linode
    manualModeBtnEl.title = hosted ? 'Hosted tenant K3s setup currently resolves through auto mode.' : linode ? 'Linode Docker setup currently resolves through auto mode.' : ''
    manualModeBtnEl.classList.toggle('cursor-not-allowed', hosted || linode)
    manualModeBtnEl.classList.toggle('opacity-50', hosted || linode)
  }
  if (addBtnEl) {
    addBtnEl.textContent = hosted ? 'Add tenant' : 'Add Rancher'
  }
  if (manualAddBtnEl) {
    manualAddBtnEl.textContent = hosted ? 'Add tenant' : 'Add Rancher'
  }
  if (totalInstancesLabelEl) {
    totalInstancesLabelEl.textContent = 'Rancher instances for this run:'
  }
  if (deploymentSummaryEl) {
    deploymentSummaryEl.textContent = hosted
      ? 'Hosted tenant K3s creates one host Rancher first, then one to three tenant Ranchers backed by RDS/Aurora MySQL.'
      : linode
        ? 'Linode Docker creates standalone Rancher Docker installs on Linode with Route53 DNS records. Up to two provisioning runs can proceed at once.'
      : 'Each Rancher runs on its own RKE2 management cluster in AWS. Three servers per cluster is the default; use one for a smaller test.'
  }
  if (preloadImagesTextEl) {
    preloadImagesTextEl.textContent = hosted ? 'Preload K3s images' : linode ? 'No preload needed for Docker Rancher' : 'Preload RKE2 images'
  }
  renderHostedRDSPasswordGenerateState()
  renderLinodeSshRootPasswordGenerateState()
  renderGPUWorkerOptions()
  setResponseActionPending('')
  setPanelLifecycleState(panelLifecycleDetail)
}

const normalizeServerCount = value => {
  const count = Number(value)
  return [1, 3, 5].includes(count) ? count : 3
}

const currentServerCount = () => normalizeServerCount(serverCountInputEl?.value || config.serverCount)

const renderServerTopology = () => {
  const selected = currentServerCount()
  if (serverCountInputEl) {
    serverCountInputEl.value = String(selected)
  }
  serverCountButtonEls.forEach(button => {
    const count = normalizeServerCount(button.dataset.serverCount)
    const active = count === selected
    button.setAttribute('aria-checked', active ? 'true' : 'false')
    button.tabIndex = active ? 0 : -1
    button.classList.toggle('border-emerald-300', active)
    button.classList.toggle('bg-emerald-50', active)
    button.classList.toggle('dark:border-emerald-500/30', active)
    button.classList.toggle('dark:bg-emerald-500/10', active)
    button.classList.toggle('border-zinc-200', !active)
    button.classList.toggle('bg-white', !active)
    button.classList.toggle('dark:border-white/10', !active)
    button.classList.toggle('dark:bg-black/20', !active)
    button.classList.toggle('ring-1', active)
    button.classList.toggle('ring-emerald-300', active)
  })
  if (serverTopologyHintEl) {
    serverTopologyHintEl.textContent = selected === 1
      ? 'Single-server RKE2 is valid for a lightweight Rancher install, but it is not highly available.'
      : selected === 5
        ? 'Five RKE2 servers are useful for larger HA-style testing, with higher EC2 cost and longer setup.'
        : 'Three RKE2 servers are the recommended default for normal HA testing.'
  }
}

const normalizeGPUWorkerProfile = value => {
  const normalized = String(value || '').trim().toLowerCase()
  return normalized === 'large' ? 'large' : 'standard'
}

const gpuWorkerInstanceType = profile => {
  switch (normalizeGPUWorkerProfile(profile)) {
    case 'large':
      return 'p5.4xlarge'
    default:
      return 'g5.xlarge'
  }
}

const gpuWorkerProfileLabel = profile => normalizeGPUWorkerProfile(profile) === 'large'
  ? 'Large p5.4xlarge (1x NVIDIA H100, 80 GB GPU memory)'
  : 'Standard g5.xlarge (1x NVIDIA A10G, 24 GB GPU memory)'

const gpuWorkerModelName = profile => normalizeGPUWorkerProfile(profile) === 'large' ? 'gpt-oss:120b' : 'gpt-oss:20b'

const gpuWorkerEnabled = () => Boolean(gpuWorkerToggleEl?.checked) && !isHostedTenantDeployment() && !isLinodeDockerDeployment()

const singleHARunLocked = () => customHostnameEnabled || gpuWorkerEnabled()

const currentGPUWorkerProfile = () => normalizeGPUWorkerProfile(gpuWorkerProfileInputEl?.value || config.gpuWorker?.profile)

const currentAWSRegion = () => String(tfVarInput('aws_region')?.value || config.tfVars?.aws_region || '').trim()

const formatUSD = value => {
  const amount = Number(value)
  if (!Number.isFinite(amount)) {
    return ''
  }
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: amount >= 10 ? 2 : 4,
    maximumFractionDigits: amount >= 10 ? 2 : 4
  }).format(amount)
}

const renderGPUWorkerPriceLookup = () => {
  const enabled = gpuWorkerEnabled()
  const profile = currentGPUWorkerProfile()
  const instanceType = gpuWorkerInstanceType(profile)
  const region = currentAWSRegion()
  if (gpuWorkerPriceLookupBtnEl) {
    gpuWorkerPriceLookupBtnEl.disabled = submitting || !enabled || gpuWorkerPriceLookupPending
    gpuWorkerPriceLookupBtnEl.innerHTML = gpuWorkerPriceLookupPending
      ? '<span class="spinner mr-2 !h-3 !w-3 !border-[1.5px]"></span>Looking up'
      : 'Lookup AWS price'
    gpuWorkerPriceLookupBtnEl.classList.toggle('opacity-60', !enabled)
    gpuWorkerPriceLookupBtnEl.classList.toggle('cursor-not-allowed', !enabled)
  }
  if (!gpuWorkerPriceLookupSummaryEl) {
    return
  }
  gpuWorkerPriceLookupSummaryEl.className = 'mt-1 text-xs leading-5 text-zinc-500 dark:text-zinc-400'
  if (!enabled) {
    gpuWorkerPriceLookupSummaryEl.textContent = 'Turn GPU on to look up the current Linux on-demand hourly price.'
    return
  }
  if (gpuWorkerPriceLookupPending) {
    gpuWorkerPriceLookupSummaryEl.textContent = `Checking AWS Pricing for ${instanceType} in ${region || 'the configured AWS region'}...`
    return
  }
  if (gpuWorkerPriceLookupError) {
    gpuWorkerPriceLookupSummaryEl.textContent = gpuWorkerPriceLookupError
    gpuWorkerPriceLookupSummaryEl.className = 'mt-1 text-xs font-medium leading-5 text-rose-600 dark:text-rose-300'
    return
  }
  if (gpuWorkerPriceLookup && gpuWorkerPriceLookup.instanceType === instanceType && gpuWorkerPriceLookup.region === region) {
    gpuWorkerPriceLookupSummaryEl.textContent = `${formatUSD(gpuWorkerPriceLookup.hourlyUSD)}/hr on-demand Linux in ${region}. About ${formatUSD(gpuWorkerPriceLookup.fourHourUSD)} for 4h or ${formatUSD(gpuWorkerPriceLookup.dayUSD)} for 24h, before EBS and other resources.`
    return
  }
  gpuWorkerPriceLookupSummaryEl.textContent = `Use ${region || 'the configured AWS region'} to look up the current ${instanceType} Linux on-demand hourly price.`
}

const lookupGPUWorkerPrice = async () => {
  if (gpuWorkerPriceLookupPending || !gpuWorkerEnabled()) {
    return
  }
  const instanceType = gpuWorkerInstanceType(currentGPUWorkerProfile())
  const region = currentAWSRegion()
  if (!region) {
    gpuWorkerPriceLookupError = 'Set AWS region before looking up GPU pricing.'
    renderGPUWorkerPriceLookup()
    return
  }

  gpuWorkerPriceLookupPending = true
  gpuWorkerPriceLookupError = ''
  renderGPUWorkerPriceLookup()

  try {
    const response = await fetch(setupEndpoint(`/api/gpu-price?token=${encodeURIComponent(token)}`), {
      method: 'POST',
      cache: 'no-store',
      credentials: 'same-origin',
      headers: {
        'Accept': 'application/json',
        'Content-Type': 'application/json'
      },
      body: JSON.stringify({
        instanceType,
        region
      })
    })
    if (!response.ok) {
      throw new Error(await response.text() || 'GPU price lookup failed.')
    }
    gpuWorkerPriceLookup = await response.json()
    editorStatusBoxEl.textContent = `AWS price lookup returned ${formatUSD(gpuWorkerPriceLookup.hourlyUSD)}/hr for ${gpuWorkerPriceLookup.instanceType} in ${gpuWorkerPriceLookup.region}.`
  } catch (error) {
    gpuWorkerPriceLookup = null
    gpuWorkerPriceLookupError = error instanceof Error ? error.message : 'GPU price lookup failed.'
  } finally {
    gpuWorkerPriceLookupPending = false
    renderGPUWorkerPriceLookup()
  }
}

const enforceSingleHAForGPU = () => {
  if (!gpuWorkerEnabled()) {
    return
  }
  if (versions.length > 1) {
    versions = [versions[0] || '']
    saveDeploymentVersions()
  }
  if (manualCommands.length > 1) {
    manualCommands = [manualCommands[0] || buildSeedHelmCommand(0)]
    k8sVersions = [k8sVersions[0] || defaultK8SVersion(0)]
    installerSHA256s = [installerSHA256s[0] || '']
    manualValidationResults = []
    manualRKE2Recommendations = []
  }
}

const renderGPUWorkerOptions = () => {
  const hidden = isHostedTenantDeployment() || isLinodeDockerDeployment()
  gpuWorkerBoxEl?.classList.toggle('hidden', hidden)
  if (hidden) {
    if (gpuWorkerToggleEl) {
      gpuWorkerToggleEl.checked = false
    }
    return
  }

  const enabled = gpuWorkerEnabled()
  const profile = currentGPUWorkerProfile()
  const large = profile === 'large'
  const overridesLocked = !gpuWorkerOverridesUnlocked || !enabled
  gpuWorkerBoxEl?.classList.toggle('border-rose-300', enabled && large)
  gpuWorkerBoxEl?.classList.toggle('border-amber-300', enabled && !large)
  gpuWorkerBoxEl?.classList.toggle('border-zinc-200', !enabled)
  gpuWorkerBoxEl?.classList.toggle('bg-rose-50/60', enabled && large)
  gpuWorkerBoxEl?.classList.toggle('bg-amber-50/70', enabled && !large)
  gpuWorkerBoxEl?.classList.toggle('bg-white', !enabled)
  gpuWorkerBoxEl?.classList.toggle('dark:border-rose-500/30', enabled && large)
  gpuWorkerBoxEl?.classList.toggle('dark:border-amber-500/25', enabled && !large)
  gpuWorkerBoxEl?.classList.toggle('dark:border-white/10', !enabled)
  gpuWorkerBoxEl?.classList.toggle('dark:bg-rose-500/10', enabled && large)
  gpuWorkerBoxEl?.classList.toggle('dark:bg-amber-500/10', enabled && !large)
  gpuWorkerBoxEl?.classList.toggle('dark:bg-black/20', !enabled)
  if (gpuWorkerOptionsEl) {
    gpuWorkerOptionsEl.classList.toggle('hidden', !enabled)
  }
  gpuWorkerProfileButtonEls.forEach(button => {
    const buttonProfile = normalizeGPUWorkerProfile(button.dataset.gpuProfile)
    const active = buttonProfile === profile
    const activeLarge = active && buttonProfile === 'large'
    const activeStandard = active && buttonProfile === 'standard'
    button.setAttribute('aria-checked', active ? 'true' : 'false')
    button.classList.toggle('border-emerald-300', activeStandard)
    button.classList.toggle('bg-emerald-50', activeStandard)
    button.classList.toggle('dark:border-emerald-500/30', activeStandard)
    button.classList.toggle('dark:bg-emerald-500/15', activeStandard)
    button.classList.toggle('border-rose-300', activeLarge)
    button.classList.toggle('bg-rose-50', activeLarge)
    button.classList.toggle('dark:border-rose-500/30', activeLarge)
    button.classList.toggle('dark:bg-rose-500/15', activeLarge)
    button.classList.toggle('border-zinc-200', !active)
    button.classList.toggle('bg-white', !active)
    button.classList.toggle('dark:border-white/10', !active)
    button.classList.toggle('dark:bg-black/20', !active)
    button.disabled = submitting || !enabled
  })
  if (gpuWorkerHeaderHintEl) {
    gpuWorkerHeaderHintEl.textContent = enabled
      ? `Enabled: this slot is limited to one HA and will add one ${gpuWorkerInstanceType(profile)} RKE2 agent/worker node. Destroy promptly when testing is done.`
      : 'Off by default. When enabled, this run slot is limited to one Rancher HA and gets one worker-only GPU node for local Ollama/Liz testing.'
  }
  gpuWorkerLargeWarningEl?.classList.toggle('hidden', !enabled || !large)
  if (gpuWorkerAdvancedToggleEl) {
    gpuWorkerAdvancedToggleEl.disabled = submitting || !enabled
    gpuWorkerAdvancedToggleEl.textContent = gpuWorkerOverridesUnlocked && enabled ? 'Lock overrides' : 'Unlock overrides'
    gpuWorkerAdvancedToggleEl.classList.toggle('opacity-60', !enabled)
    gpuWorkerAdvancedToggleEl.classList.toggle('cursor-not-allowed', !enabled)
  }
  if (gpuWorkerAdvancedPanelEl) {
    gpuWorkerAdvancedPanelEl.classList.toggle('opacity-60', overridesLocked)
  }
  if (gpuWorkerAdvancedSummaryEl) {
    const ami = String(gpuWorkerAmiInputEl?.value || '').trim()
    const subnet = String(gpuWorkerSubnetInputEl?.value || '').trim()
    gpuWorkerAdvancedSummaryEl.textContent = overridesLocked
      ? 'Auto-chosen unless you unlock: latest GPU-ready Ubuntu 22.04 AMI and automatic subnet placement.'
      : ami || subnet
        ? 'Overrides are unlocked. These values replace the auto-selected GPU AMI or subnet.'
        : 'Overrides are unlocked, but blank fields still use the auto-selected AMI and subnet.'
  }
  if (gpuWorkerPriceBoxEl) {
    gpuWorkerPriceBoxEl.textContent = enabled
      ? large
        ? `High spend warning: this creates one ${gpuWorkerProfileLabel(profile)} worker plus EBS for ${gpuWorkerModelName(profile)} testing. p5 capacity is expensive and quota-sensitive; destroy this run as soon as the test is done.`
        : `Cost warning: this creates one ${gpuWorkerProfileLabel(profile)} worker plus EBS for ${gpuWorkerModelName(profile)} testing. Leave it running only while you are actively testing GPU workloads.`
      : 'GPU is off. Turn it on only when you are actively testing Liz/Ollama workloads.'
    gpuWorkerPriceBoxEl.className = enabled
      ? large
        ? 'rounded-lg border border-rose-300 bg-rose-50 px-3 py-2 text-xs font-semibold leading-5 text-rose-900 dark:border-rose-500/30 dark:bg-rose-500/10 dark:text-rose-100'
        : 'rounded-lg border border-amber-200 bg-white/70 px-3 py-2 text-xs leading-5 text-amber-900 dark:border-amber-500/20 dark:bg-black/20 dark:text-amber-100/80'
      : 'rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2 text-xs leading-5 text-zinc-600 dark:border-white/10 dark:bg-white/[0.03] dark:text-zinc-400'
  }
  if (gpuWorkerAmiInputEl) {
    gpuWorkerAmiInputEl.disabled = submitting || !enabled
    gpuWorkerAmiInputEl.readOnly = overridesLocked
    setLockedInputTone(gpuWorkerAmiInputEl, overridesLocked)
  }
  if (gpuWorkerSubnetInputEl) {
    gpuWorkerSubnetInputEl.disabled = submitting || !enabled
    gpuWorkerSubnetInputEl.readOnly = overridesLocked
    setLockedInputTone(gpuWorkerSubnetInputEl, overridesLocked)
  }
  renderGPUWorkerPriceLookup()
}

const renderCustomHostname = () => {
  if (isHostedTenantDeployment()) {
    customHostnameEnabled = false
  }
  customHostnameBoxEl.dataset.enabled = customHostnameEnabled ? 'true' : 'false'
  customHostnameToggleEl.checked = customHostnameEnabled
  customHostnameInputEl.value = customHostname
  renderMode()
}

const bindDeploymentControls = () => {
  haRke2DeploymentBtnEl?.addEventListener('click', () => {
    switchDeploymentType('ha-rke2')
  })

  hostedTenantDeploymentBtnEl?.addEventListener('click', () => {
    switchDeploymentType('hosted-tenant-k3s')
  })

  linodeDockerDeploymentBtnEl?.addEventListener('click', () => {
    switchDeploymentType('linode-docker-cattle')
  })

  advancedAwsDetailsEl?.addEventListener('toggle', saveAdvancedDetailsState)

  serverCountButtonEls.forEach((button, index) => {
    button.addEventListener('keydown', event => {
      if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
      event.preventDefault()
      const next = event.key === 'Home' ? 0 : event.key === 'End' ? serverCountButtonEls.length - 1 : (index + (['ArrowLeft', 'ArrowUp'].includes(event.key) ? -1 : 1) + serverCountButtonEls.length) % serverCountButtonEls.length
      const target = serverCountButtonEls[next]
      if (!target.disabled) { target.focus(); target.click() }
    })
    button.addEventListener('click', () => {
      if (button.disabled || !serverCountInputEl) {
        return
      }
      serverCountInputEl.value = String(normalizeServerCount(button.dataset.serverCount))
      clearValidationError()
      renderServerTopology()
    })
  })

  gpuWorkerToggleEl?.addEventListener('change', () => {
    clearValidationError()
    if (gpuWorkerEnabled()) {
      enforceSingleHAForGPU()
      renderRows()
      renderManualRows()
      showNoticeModal({
        title: 'GPU runs use one HA',
        body: 'This run slot is now limited to one Rancher HA so setup creates only one GPU worker node. Turn GPU off if you want multiple HAs in this slot.',
        confirmText: 'Got it'
      })
    } else {
      gpuWorkerOverridesUnlocked = Boolean(String(gpuWorkerAmiInputEl?.value || '').trim() || String(gpuWorkerSubnetInputEl?.value || '').trim())
    }
    renderGPUWorkerOptions()
  })

  gpuWorkerProfileButtonEls.forEach(button => {
    button.addEventListener('click', () => {
      if (button.disabled || !gpuWorkerProfileInputEl) {
        return
      }
      gpuWorkerProfileInputEl.value = normalizeGPUWorkerProfile(button.dataset.gpuProfile)
      gpuWorkerPriceLookup = null
      gpuWorkerPriceLookupError = ''
      clearValidationError()
      if (normalizeGPUWorkerProfile(button.dataset.gpuProfile) === 'large') {
        showNoticeModal({
          title: 'Large GPU is high spend',
          body: 'p5.4xlarge uses H100 capacity for gpt-oss:120b testing. It is materially more expensive than the standard g5.xlarge option and may fail if AWS quota or regional capacity is unavailable.',
          confirmText: 'I understand'
        })
      }
      renderGPUWorkerOptions()
    })
  })

  gpuWorkerAdvancedToggleEl?.addEventListener('click', () => {
    if (submitting || !gpuWorkerEnabled()) {
      return
    }
    gpuWorkerOverridesUnlocked = !gpuWorkerOverridesUnlocked
    renderGPUWorkerOptions()
  })

  gpuWorkerPriceLookupBtnEl?.addEventListener('click', lookupGPUWorkerPrice)

  gpuWorkerAmiInputEl?.addEventListener('input', () => {
    clearValidationError()
    renderGPUWorkerOptions()
  })

  gpuWorkerSubnetInputEl?.addEventListener('input', () => {
    clearValidationError()
    renderGPUWorkerOptions()
  })

  linodeDockerHubSelectEl?.addEventListener('change', () => {
    if (linodeDockerHubSelectEl.value === 'custom') {
      setLinodeCustomImageLocked(false)
      linodeCustomImageInputEl?.focus()
    } else if (linodeCustomImageInputEl) {
      linodeCustomImageInputEl.value = ''
      setLinodeCustomImageLocked(true)
    }
    clearValidationError()
  })
  linodeCustomImageLockToggleEl?.addEventListener('click', () => {
    setLinodeCustomImageLocked(!linodeCustomImageLocked)
    if (!linodeCustomImageLocked) {
      linodeDockerHubSelectEl.value = 'custom'
      linodeCustomImageInputEl?.focus()
    }
  })
  linodeCustomImageInputEl?.addEventListener('input', () => {
    if (String(linodeCustomImageInputEl.value || '').trim()) {
      linodeDockerHubSelectEl.value = 'custom'
    }
    linodeImageSearchError = ''
    linodeImageSearchResults = []
    linodeImageSearchTag = ''
    renderLinodeImageSearch()
    clearValidationError()
  })
  linodeImageSearchInputEl?.addEventListener('input', () => {
    linodeImageSearchError = ''
    linodeImageSearchResults = []
    linodeImageSearchTag = ''
    renderLinodeImageSearch()
    clearValidationError()
  })
  linodeImageSearchInputEl?.addEventListener('keydown', event => {
    if (event.key === 'Enter') {
      event.preventDefault()
      searchLinodeImages()
    }
  })
  linodeImageSearchBtnEl?.addEventListener('click', searchLinodeImages)
  linodeImageSearchResultsEl?.addEventListener('click', event => {
    const button = event.target.closest('button[data-linode-image-source]')
    if (!button || !linodeDockerHubSelectEl) {
      return
    }
    const source = button.getAttribute('data-linode-image-source')
    const row = button.closest('div.grid')
    const selectedResult = linodeImageSearchResults.find(result => result.key === source)
    linodeDockerHubSelectEl.value = linodeDockerHubSelectValue(source)
    if (source === 'custom' && selectedResult && linodeCustomImageInputEl) {
      linodeCustomImageInputEl.value = selectedResult.repository || ''
      setLinodeCustomImageLocked(false)
    } else if (source !== 'custom' && linodeCustomImageInputEl) {
      linodeCustomImageInputEl.value = ''
      setLinodeCustomImageLocked(true)
    }
    editorStatusBoxEl.textContent = `Selected ${row?.querySelector('.text-sm')?.textContent || 'image source'} for Linode Docker.`
    clearValidationError()
  })

  customHostnameToggleEl.addEventListener('change', event => {
    if (submitting) {
      return
    }

    customHostnameEnabled = event.target.checked
    clearValidationError()
    renderCustomHostname()
  })

  customHostnameInputEl.addEventListener('input', event => {
  	  customHostname = event.target.value
  	  clearValidationError()
  })

  webhookImageInputEl?.addEventListener('input', clearValidationError)
  preferredImageRegistryCheckboxEls.forEach(checkbox => checkbox.addEventListener('change', clearValidationError))
}
