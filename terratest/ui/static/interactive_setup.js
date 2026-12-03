const setupRootEl = document.getElementById('interactiveSetupRoot') || document.body
const byId = id => setupRootEl.querySelector(`#${id}`)
const setupQuery = selector => setupRootEl.querySelector(selector)
const setupQueryAll = selector => Array.from(setupRootEl.querySelectorAll(selector))
const setupData = JSON.parse(byId('setup-data').textContent || '{}')
const token = setupData.token || ''
const embeddedSetup = Boolean(setupData.embedded)
const basePath = String(setupData.basePath || '').replace(/\/+$/, '')
const setupEndpoint = path => `${basePath}${path.startsWith('/') ? path : `/${path}`}`

let setupMode = setupData.mode === 'manual' ? 'manual' : 'auto'
let versions = Array.isArray(setupData.versions) ? setupData.versions : ['']
let agentImages = Array.isArray(setupData.agentImages) ? setupData.agentImages : []
let manualCommands = Array.isArray(setupData.helmCommands) ? setupData.helmCommands : []
let k8sVersions = Array.isArray(setupData.k8sVersions) ? setupData.k8sVersions : []
let installerSHA256s = Array.isArray(setupData.installerSHA256s) ? setupData.installerSHA256s : []
let resolveInstallerSHA = setupData.resolveInstallerSHA !== false
let config = setupData.config || {
  distro: 'auto',
	preferredImageRegistries: [],
  bootstrapPassword: '',
  webhookImage: '',
  preloadImages: false,
  serverCount: 3,
  gpuWorker: {
    enabled: false,
    profile: 'standard',
    instanceType: 'g5.xlarge',
    ami: '',
    subnetId: ''
  },
  tfVars: {}
}
const normalizeDeploymentType = value => {
  const normalized = String(value || '').trim().toLowerCase()
  return normalized === 'hosted-tenant-k3s' || normalized === 'linode-docker-cattle' ? normalized : 'ha-rke2'
}
let deploymentType = normalizeDeploymentType(setupData.deploymentType || config.deploymentType)
const hostedTenantMinInstances = 2
const hostedTenantMaxInstances = 4
const linodeDockerMaxInstances = 6
const downstreamLinodePlanDefaults = Object.freeze({
  enabled: false,
  distribution: 'k3s',
  kubernetesVersion: '',
  region: 'us-ord',
  instanceType: 'g6-standard-2',
  image: 'linode/ubuntu22.04'
})
const normalizeDownstreamLinodePlan = value => {
  const plan = value && typeof value === 'object' ? value : {}
  return {
    enabled: Boolean(plan.enabled),
    distribution: String(plan.distribution || '').trim().toLowerCase() === 'rke2' ? 'rke2' : 'k3s',
    // Blank versions resolve from Rancher after readiness; configured exact versions stay pinned.
    kubernetesVersion: String(plan.kubernetesVersion || '').trim(),
    region: String(plan.region || downstreamLinodePlanDefaults.region).trim() || downstreamLinodePlanDefaults.region,
    instanceType: String(plan.instanceType || downstreamLinodePlanDefaults.instanceType).trim() || downstreamLinodePlanDefaults.instanceType,
    image: String(plan.image || downstreamLinodePlanDefaults.image).trim() || downstreamLinodePlanDefaults.image
  }
}
const cloneDownstreamLinodePlans = plans => plans.map(plan => normalizeDownstreamLinodePlan(plan))
const configuredDownstreamLinodePlans = Array.isArray(config.downstreamLinodePlans)
  ? cloneDownstreamLinodePlans(config.downstreamLinodePlans)
  : []
let downstreamLinodePlans = versions.map((_, index) => normalizeDownstreamLinodePlan(
  deploymentType === 'ha-rke2' ? configuredDownstreamLinodePlans[index] : undefined
))
const deploymentVersionSets = new Map([[deploymentType, versions.slice()]])
const deploymentAgentImageSets = new Map([[deploymentType, agentImages.slice()]])
const deploymentDownstreamLinodePlanSets = new Map([[deploymentType, cloneDownstreamLinodePlans(downstreamLinodePlans)]])
if (deploymentType !== 'ha-rke2' && configuredDownstreamLinodePlans.length) {
  deploymentDownstreamLinodePlanSets.set('ha-rke2', cloneDownstreamLinodePlans(configuredDownstreamLinodePlans))
}
const advancedDetailsOpenByDeployment = new Map([
  ['ha-rke2', false],
  ['hosted-tenant-k3s', false],
  ['linode-docker-cattle', true]
])
let customHostnameEnabled = Boolean(setupData.customHostnameEnabled)
let customHostname = ''
let configImportBusy = false
let pendingConfigImport = null
let configImportSaved = false
let submitting = false
let responseSubmitting = false
let pendingCompletionShouldContinue = true
let systemReadiness = null
let systemReadinessPending = null
let setupStatePollTimer = null
let panelBooting = embeddedSetup
let panelLifecycleBusy = false
let panelLifecycleMessage = ''
let panelLifecycleDetail = {}
let renderedLifecycleKey = ''
let manualValidationResults = []
let manualRKE2Recommendations = []
let planCommandCopies = []
let lastResolverFailure = ''
let invalidSetupTarget = null
let originalSetupDescription = null
let linodeImageSearchResults = []
let linodeImageSearchTag = ''
let linodeImageSearchError = ''
let linodeImageSearchPending = false
let linodeCustomImageLocked = true
let gpuWorkerOverridesUnlocked = false
let gpuWorkerPriceLookup = null
let gpuWorkerPriceLookupPending = false
let gpuWorkerPriceLookupError = ''
let downstreamLinodeCatalog = {
  status: 'idle',
  source: '',
  regions: [],
  types: [],
  images: [],
  error: ''
}
let downstreamLinodeCatalogPromise = null

const rowClass = 'grid gap-3 rounded-xl border border-zinc-200 bg-white p-3 shadow-sm dark:border-white/10 dark:bg-white/[0.03] dark:shadow-none sm:grid-cols-[auto_minmax(0,1fr)_auto] sm:items-center'
const inputClass = 'w-full rounded-lg border border-zinc-200 bg-white px-3.5 py-2.5 font-medium text-zinc-950 outline-none focus:border-emerald-400 dark:border-white/10 dark:bg-zinc-950/50 dark:text-zinc-100'
const removeButtonClass = 'rounded-lg border border-zinc-200 bg-zinc-50 px-3.5 py-2.5 text-sm font-medium text-rose-600 hover:bg-zinc-100 disabled:cursor-default disabled:opacity-60 dark:border-white/10 dark:bg-white/[0.04] dark:text-rose-300 dark:hover:bg-white/[0.08]'
const lockIcon = '<svg xmlns="http://www.w3.org/2000/svg" class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="18" height="11" x="3" y="11" rx="2" ry="2"></rect><path d="M7 11V7a5 5 0 0 1 10 0v4"></path></svg>'
const unlockIcon = '<svg xmlns="http://www.w3.org/2000/svg" class="h-4 w-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="18" height="11" x="3" y="11" rx="2" ry="2"></rect><path d="M7 11V7a5 5 0 0 1 9.9-1"></path></svg>'

const setupFormEl = byId('setupForm')
const modeInputEl = byId('modeInput')
const deploymentTypeInputEl = byId('deploymentTypeInput')
const downstreamLinodePlansInputEl = byId('downstreamLinodePlansInput')
const haRke2DeploymentBtnEl = byId('haRke2DeploymentBtn')
const hostedTenantDeploymentBtnEl = byId('hostedTenantDeploymentBtn')
const linodeDockerDeploymentBtnEl = byId('linodeDockerDeploymentBtn')
const deploymentSummaryEl = byId('deploymentSummary')
const autoModeBtnEl = byId('autoModeBtn')
const manualModeBtnEl = byId('manualModeBtn')
const autoModePanelEl = byId('autoModePanel')
const manualModePanelEl = byId('manualModePanel')
const modeSummaryEl = byId('modeSummary')
const modeValueEl = byId('modeValue')
const autoVersionsTitleEl = byId('autoVersionsTitle')
const autoVersionsHelpEl = byId('autoVersionsHelp')
const rowsEl = byId('rows')
const chooseRancherVersionEl = byId('chooseRancherVersion')
const setupBuildTargetEl = byId('setupBuildTarget')
const manualRowsEl = byId('manualRows')
const manualAddBtnEl = byId('manualAddBtn')
const validateHelmBtnEl = byId('validateHelmBtn')
const recommendRKE2BtnEl = byId('recommendRKE2Btn')
const manualChecksumBoxEl = byId('manualChecksumBox')
const resolveInstallerSHAToggleEl = byId('resolveInstallerSHAToggle')
const manualSHAListEl = byId('manualSHAList')
const manualValidationBoxEl = byId('manualValidationBox')
const manualRKE2RecommendationBoxEl = byId('manualRKE2RecommendationBox')
const totalInstancesValueEl = byId('totalInstancesValue')
const editorErrorBoxEl = byId('editorErrorBox')
const editorStatusBoxEl = byId('editorStatusBox')
const themeToggleEl = byId('themeToggle')
const themeSunIconEl = byId('themeSunIcon')
const themeMoonIconEl = byId('themeMoonIcon')
const themeToggleLabelEl = byId('themeToggleLabel')
const addBtnEl = byId('addBtn')
const continueBtnEl = byId('continueBtn')
const editorCancelBtnEl = byId('editorCancelBtn')
const customHostnameBoxEl = byId('customHostnameBox')
const customHostnameToggleEl = byId('customHostnameToggle')
const customHostnameInputEl = byId('customHostnameInput')
const hostedTenantPanelEl = byId('hostedTenantPanel')
const hostedRdsPasswordInputEl = byId('hostedRdsPasswordInput')
const hostedRdsPasswordGenerateBtnEl = byId('hostedRdsPasswordGenerateBtn')
const hostedRdsPasswordToggleEl = byId('hostedRdsPasswordToggle')
const hostedRdsPasswordLockToggleEl = byId('hostedRdsPasswordLockToggle')
const hostedEc2InstanceTypeInputEl = byId('hostedEc2InstanceTypeInput')
const hostedEc2InstanceTypeLockToggleEl = byId('hostedEc2InstanceTypeLockToggle')
const linodeDockerPanelEl = byId('linodeDockerPanel')
const rancherSettingsPanelEl = byId('rancherSettingsPanel')
const rancherSettingsTitleEl = byId('rancherSettingsTitle')
const rancherSettingsDescriptionEl = byId('rancherSettingsDescription')
const distroFieldEl = byId('distroField')
const preferredImageRegistriesFieldsetEl = byId('preferredImageRegistriesFieldset')
const preferredImageRegistryCheckboxEls = setupQueryAll('input[name="preferredImageRegistries"]')
const linodeDockerHubSelectEl = byId('linodeDockerHubSelect')
const linodeCustomImageInputEl = byId('linodeCustomImageInput')
const linodeCustomImageLockToggleEl = byId('linodeCustomImageLockToggle')
const linodeImageSearchInputEl = byId('linodeImageSearchInput')
const linodeImageSearchBtnEl = byId('linodeImageSearchBtn')
const linodeImageSearchResultsEl = byId('linodeImageSearchResults')
const linodeSshRootPasswordInputEl = byId('linodeSshRootPasswordInput')
const linodeSshRootPasswordGenerateBtnEl = byId('linodeSshRootPasswordGenerateBtn')
const linodeSshRootPasswordToggleEl = byId('linodeSshRootPasswordToggle')
const distroSelectEl = byId('distroSelect')
const bootstrapPasswordInputEl = byId('bootstrapPasswordInput')
const bootstrapPasswordToggleEl = byId('bootstrapPasswordToggle')
const webhookImageFieldEl = byId('webhookImageField')
const webhookImageInputEl = byId('webhookImageInput')
const preloadImagesLabelEl = byId('preloadImagesLabel')
const preloadImagesToggleEl = byId('preloadImagesToggle')
const preloadImagesTextEl = byId('preloadImagesText')
const serverCountInputEl = byId('serverCountInput')
const serverCountButtonEls = setupQueryAll('button[data-server-count]')
const rke2ServerLayoutFieldsetEl = byId('rke2ServerLayoutFieldset')
const serverTopologyHintEl = byId('serverTopologyHint')
const gpuWorkerBoxEl = byId('gpuWorkerBox')
const gpuWorkerToggleEl = byId('gpuWorkerToggle')
const gpuWorkerOptionsEl = byId('gpuWorkerOptions')
const gpuWorkerProfileInputEl = byId('gpuWorkerProfileInput')
const gpuWorkerProfileButtonEls = setupQueryAll('button[data-gpu-profile]')
const gpuWorkerHeaderHintEl = byId('gpuWorkerHeaderHint')
const gpuWorkerPriceBoxEl = byId('gpuWorkerPriceBox')
const gpuWorkerAmiInputEl = byId('gpuWorkerAmiInput')
const gpuWorkerSubnetInputEl = byId('gpuWorkerSubnetInput')
const gpuWorkerAdvancedToggleEl = byId('gpuWorkerAdvancedToggle')
const gpuWorkerAdvancedPanelEl = byId('gpuWorkerAdvancedPanel')
const gpuWorkerAdvancedSummaryEl = byId('gpuWorkerAdvancedSummary')
const gpuWorkerLargeWarningEl = byId('gpuWorkerLargeWarning')
const gpuWorkerPriceLookupBtnEl = byId('gpuWorkerPriceLookupBtn')
const gpuWorkerPriceLookupSummaryEl = byId('gpuWorkerPriceLookupSummary')
const totalInstancesLabelEl = byId('totalInstancesLabel')
const userFirstNameInputEl = byId('userFirstNameInput')
const userLastNameInputEl = byId('userLastNameInput')
const systemReadinessDetailsEl = byId('systemReadinessDetails')
const systemReadinessBadgeEl = byId('systemReadinessBadge')
const systemReadinessSummaryEl = byId('systemReadinessSummary')
const systemReadinessItemsEl = byId('systemReadinessItems')
const systemReadinessRefreshEl = byId('systemReadinessRefresh')
const tfVarInputEls = setupQueryAll('input[data-tf-var]')
const lockedFieldInputEls = setupQueryAll('input[data-locked-field]')
const lockToggleEls = setupQueryAll('button[data-lock-toggle]')
const secretToggleEls = setupQueryAll('button[data-secret-toggle]')
const logPanelEl = byId('logPanel')
const reviewLogPanelEl = byId('reviewLogPanel')
const resolvingSummaryEl = byId('resolvingSummary')
const resolvingErrorBoxEl = byId('resolvingErrorBox')
const planCardsEl = byId('planCards')
const planFallbackEl = byId('planFallback')
const resolvedPlanHeadingEl = byId('resolvedPlanHeading')
const reviewResolverLogSummaryEl = byId('reviewResolverLogSummary')
const reviewErrorBoxEl = byId('reviewErrorBox')
const respondActionsEl = byId('respondActions')
const doneAccentEl = byId('doneAccent')
const doneIconEl = byId('doneIcon')
const doneTitleEl = byId('doneTitle')
const doneBodyEl = byId('doneBody')
const doneDetailEl = byId('doneDetail')
const confirmModalEl = byId('confirmModal')
const confirmModalTitleEl = byId('confirmModalTitle')
const confirmModalBodyEl = byId('confirmModalBody')
const confirmModalConfirmEl = byId('confirmModalConfirm')
const confirmModalCancelEl = byId('confirmModalCancel')
const basicAwsSettingsTitleEl = byId('basicAwsSettingsTitle')
const basicAwsSettingsDescriptionEl = byId('basicAwsSettingsDescription')
const awsPrefixLabelTextEl = byId('awsPrefixLabelText')
const awsPrefixHelpTextEl = byId('awsPrefixHelpText')
const advancedAwsDetailsEl = byId('advancedAwsDetails')
const advancedAwsSettingsTitleEl = byId('advancedAwsSettingsTitle')
const advancedAwsSettingsDescriptionEl = byId('advancedAwsSettingsDescription')
const helmValidationModalEl = byId('helmValidationModal')
const helmValidationModalBadgeEl = byId('helmValidationModalBadge')
const helmValidationModalTitleEl = byId('helmValidationModalTitle')
const helmValidationModalSummaryEl = byId('helmValidationModalSummary')
const helmValidationModalBodyEl = byId('helmValidationModalBody')
const helmValidationModalCloseEl = byId('helmValidationModalClose')

if (confirmModalEl && confirmModalEl.parentElement !== document.body) {
  document.body.appendChild(confirmModalEl)
}

const currentTheme = () => document.documentElement.classList.contains('dark') ? 'dark' : 'light'

const persistTheme = theme => {
  localStorage.setItem('rancherSetupTheme', theme)
  document.cookie = `rancherSetupTheme=${theme}; Path=/; Max-Age=31536000; SameSite=Lax`
}

const setTheme = (theme, persist = true) => {
  document.documentElement.classList.toggle('dark', theme === 'dark')

  if (persist) {
    persistTheme(theme)
  }

  if (themeToggleLabelEl && themeSunIconEl && themeMoonIconEl) {
    themeSunIconEl.classList.toggle('hidden', theme !== 'dark')
    themeMoonIconEl.classList.toggle('hidden', theme !== 'light')
    themeToggleLabelEl.textContent = theme === 'dark' ? 'Light' : 'Dark'
  }

}

const escapeHtml = value => String(value)
  .replaceAll('&', '&amp;')
  .replaceAll('<', '&lt;')
  .replaceAll('>', '&gt;')
  .replaceAll('"', '&quot;')

const sanitizeDisplayValue = value => {
  let next = String(value || '').trim()

  while (next.length >= 2) {
    const first = next[0]
    const last = next[next.length - 1]

    if ((first === '"' && last === '"') || (first === '\'' && last === '\'')) {
      next = next.slice(1, -1).trim()
      continue
    }

    break
  }

  return next
}

customHostname = sanitizeDisplayValue(setupData.customHostname || '')

themeToggleEl?.addEventListener('click', () => {
  setTheme(currentTheme() === 'dark' ? 'light' : 'dark')
})

bindRancherVersionControls()
bindIssueEnvironmentReview()
bindAssistantLaunch()
bindDeploymentControls()
bindConfigFieldControls()
bindReadinessControls()
bindPlanControls()

renderEditableConfig()
if (byId('setupGPUOptions')) byId('setupGPUOptions').open = Boolean(config.gpuWorker?.enabled)
renderDeploymentType()
renderCustomHostname()
renderSetupChecklist()
setPanelBootingState(panelBooting)
setTheme(currentTheme(), false)
loadSystemReadiness()
connectEventStream()
