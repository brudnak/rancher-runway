const hostedRDSPasswordValidationMessage = value => {
  const password = String(value || '').trim()
  if (password.length < 8) {
    return 'Hosted tenant RDS password must be at least 8 characters.'
  }
  if (password.length > 41) {
    return 'Hosted tenant RDS password must be 41 characters or fewer for RDS MySQL/Aurora.'
  }
  if (/[/'"@ ]/.test(password)) {
    return 'Hosted tenant RDS password cannot contain /, \', ", @, or spaces.'
  }
  for (let i = 0; i < password.length; i += 1) {
    const code = password.charCodeAt(i)
    if (code < 32 || code > 126) {
      return 'Hosted tenant RDS password must contain printable ASCII characters only.'
    }
  }
  return ''
}

const hostedRDSPasswordAlphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!#$%&()*+,-.:;<=>?[]^_{|}~'

const generateHostedRDSPassword = () => {
  const length = 32
  const chars = new Uint32Array(length)
  if (window.crypto?.getRandomValues) {
    window.crypto.getRandomValues(chars)
  } else {
    for (let i = 0; i < chars.length; i += 1) {
      chars[i] = Math.floor(Math.random() * hostedRDSPasswordAlphabet.length)
    }
  }
  return Array.from(chars, value => hostedRDSPasswordAlphabet[value % hostedRDSPasswordAlphabet.length]).join('')
}

const linodeRootPasswordGroups = [
  'ABCDEFGHJKLMNPQRSTUVWXYZ',
  'abcdefghijkmnopqrstuvwxyz',
  '23456789',
  '!#$%&()*+,-.:;<=>?[]^_{|}~'
]
const linodeRootPasswordAlphabet = linodeRootPasswordGroups.join('')

const randomAlphabetChar = alphabet => {
  const chars = new Uint32Array(1)
  if (window.crypto?.getRandomValues) {
    window.crypto.getRandomValues(chars)
  } else {
    chars[0] = Math.floor(Math.random() * alphabet.length)
  }
  return alphabet[chars[0] % alphabet.length]
}

const shufflePasswordChars = chars => {
  for (let i = chars.length - 1; i > 0; i -= 1) {
    const random = new Uint32Array(1)
    if (window.crypto?.getRandomValues) {
      window.crypto.getRandomValues(random)
    } else {
      random[0] = Math.floor(Math.random() * (i + 1))
    }
    const j = random[0] % (i + 1)
    ;[chars[i], chars[j]] = [chars[j], chars[i]]
  }
  return chars
}

const generateLinodeRootPassword = () => {
  const length = 32
  const chars = linodeRootPasswordGroups.map(group => randomAlphabetChar(group))
  while (chars.length < length) {
    chars.push(randomAlphabetChar(linodeRootPasswordAlphabet))
  }
  return shufflePasswordChars(chars).join('')
}

const linodeRootPasswordValidationMessage = value => {
  const password = String(value || '').trim()
  if (password.length < 7) {
    return 'Linode root SSH password must be at least 7 characters.'
  }
  if (password.length > 128) {
    return 'Linode root SSH password must be 128 characters or fewer.'
  }
  let upper = false
  let lower = false
  let digit = false
  let punct = false
  for (let i = 0; i < password.length; i += 1) {
    const code = password.charCodeAt(i)
    const char = password[i]
    if (/[A-Z]/.test(char)) {
      upper = true
    } else if (/[a-z]/.test(char)) {
      lower = true
    } else if (/[0-9]/.test(char)) {
      digit = true
    } else if (code === 9 || (code >= 32 && code <= 47) || (code >= 58 && code <= 64) || (code >= 91 && code <= 96) || (code >= 123 && code <= 126)) {
      punct = true
    } else {
      return 'Linode root SSH password must use alphanumeric, punctuation, space, or tab characters only.'
    }
  }
  if ([upper, lower, digit, punct].filter(Boolean).length < 2) {
    return 'Linode root SSH password must contain at least two of uppercase letters, lowercase letters, digits, and punctuation.'
  }
  return ''
}

const normalizedAWSPrefix = () => {
  const input = setupQuery('input[data-tf-var="aws_prefix"]')
  return String((input && input.value) || '').trim().toLowerCase()
}

const collectTFVars = () => {
  const tfVars = {}

  tfVarInputEls.forEach(input => {
    const key = input.getAttribute('data-tf-var')
    tfVars[key] = String(input.value || '').trim()
  })

  tfVars.aws_prefix = normalizedAWSPrefix()

  const prefixInput = setupQuery('input[data-tf-var="aws_prefix"]')
  if (prefixInput) {
    prefixInput.value = tfVars.aws_prefix
  }

  return tfVars
}

const setFieldLocked = (key, locked) => {
  const input = setupQuery(`input[data-tf-var="${key}"]`)
  const button = setupQuery(`button[data-lock-toggle="${key}"]`)

  if (!input || !button) {
    return
  }

  input.readOnly = locked
  button.innerHTML = locked ? lockIcon : unlockIcon
  button.dataset.state = locked ? 'locked' : 'unlocked'
  button.title = `${locked ? 'Unlock' : 'Lock'} ${input.closest('label')?.firstChild?.textContent.trim() || 'field'}`
  button.setAttribute('aria-label', button.title)

  button.classList.toggle('text-emerald-600', !locked)
  button.classList.toggle('dark:text-emerald-400', !locked)
  button.classList.toggle('text-zinc-500', locked)
  button.classList.toggle('dark:text-zinc-400', locked)
  input.classList.toggle('text-zinc-950', !locked)
  input.classList.toggle('dark:text-zinc-100', !locked)
  input.classList.toggle('text-zinc-500', locked)
  input.classList.toggle('dark:text-zinc-500', locked)
  input.classList.toggle('bg-white', !locked)
  input.classList.toggle('dark:bg-zinc-950/50', !locked)
  input.classList.toggle('bg-zinc-100', locked)
  input.classList.toggle('dark:bg-zinc-950/30', locked)
}

const lockAllAdvancedAWSFields = () => {
  lockedFieldInputEls.forEach(input => {
    setFieldLocked(input.getAttribute('data-tf-var'), true)
  })
}

const setLockedInputTone = (input, locked) => {
  input.classList.toggle('text-zinc-950', !locked)
  input.classList.toggle('dark:text-zinc-100', !locked)
  input.classList.toggle('text-zinc-500', locked)
  input.classList.toggle('dark:text-zinc-500', locked)
  input.classList.toggle('bg-white', !locked)
  input.classList.toggle('dark:bg-zinc-950/50', !locked)
  input.classList.toggle('bg-zinc-100', locked)
  input.classList.toggle('dark:bg-zinc-950/30', locked)
}

const setLockButtonTone = (button, locked) => {
  button.classList.toggle('text-emerald-600', !locked)
  button.classList.toggle('dark:text-emerald-400', !locked)
  button.classList.toggle('text-zinc-500', locked)
  button.classList.toggle('dark:text-zinc-400', locked)
}

const setHostedRDSPasswordLocked = locked => {
  if (!hostedRdsPasswordInputEl || !hostedRdsPasswordLockToggleEl) {
    return
  }

  hostedRdsPasswordInputEl.readOnly = locked
  hostedRdsPasswordLockToggleEl.innerHTML = locked ? lockIcon : unlockIcon
  hostedRdsPasswordLockToggleEl.dataset.state = locked ? 'locked' : 'unlocked'
  hostedRdsPasswordLockToggleEl.title = locked ? 'Unlock RDS MySQL password' : 'Lock RDS MySQL password'
  hostedRdsPasswordLockToggleEl.setAttribute('aria-label', hostedRdsPasswordLockToggleEl.title)
  setLockButtonTone(hostedRdsPasswordLockToggleEl, locked)
  setLockedInputTone(hostedRdsPasswordInputEl, locked)
}

const renderHostedRDSPasswordGenerateState = () => {
  if (!hostedRdsPasswordGenerateBtnEl || !hostedRdsPasswordInputEl) {
    return
  }
  const empty = !String(hostedRdsPasswordInputEl.value || '').trim()
  hostedRdsPasswordGenerateBtnEl.disabled = submitting || !empty
  hostedRdsPasswordGenerateBtnEl.classList.toggle('cursor-not-allowed', !empty)
  hostedRdsPasswordGenerateBtnEl.classList.toggle('opacity-50', !empty)
  hostedRdsPasswordGenerateBtnEl.title = empty ? '' : 'Clear the RDS password before generating a new one.'
}

const renderLinodeSshRootPasswordGenerateState = () => {
  if (!linodeSshRootPasswordGenerateBtnEl || !linodeSshRootPasswordInputEl) {
    return
  }
  const empty = !String(linodeSshRootPasswordInputEl.value || '').trim()
  linodeSshRootPasswordGenerateBtnEl.disabled = submitting || !empty
  linodeSshRootPasswordGenerateBtnEl.classList.toggle('cursor-not-allowed', !empty)
  linodeSshRootPasswordGenerateBtnEl.classList.toggle('opacity-50', !empty)
  linodeSshRootPasswordGenerateBtnEl.title = empty ? '' : 'Clear the root SSH password before generating a new one.'
}

const toggleLinodeSshRootPasswordVisibility = () => {
  if (!linodeSshRootPasswordInputEl || !linodeSshRootPasswordToggleEl) {
    return
  }
  const showing = linodeSshRootPasswordInputEl.type === 'text'
  linodeSshRootPasswordInputEl.type = showing ? 'password' : 'text'
  linodeSshRootPasswordToggleEl.textContent = showing ? 'Show' : 'Hide'
}

const setHostedEC2InstanceTypeLocked = locked => {
  if (!hostedEc2InstanceTypeInputEl || !hostedEc2InstanceTypeLockToggleEl) {
    return
  }

  hostedEc2InstanceTypeInputEl.readOnly = locked
  hostedEc2InstanceTypeLockToggleEl.innerHTML = locked ? lockIcon : unlockIcon
  hostedEc2InstanceTypeLockToggleEl.dataset.state = locked ? 'locked' : 'unlocked'
  hostedEc2InstanceTypeLockToggleEl.title = locked ? 'Unlock hosted tenant EC2 type' : 'Lock hosted tenant EC2 type'
  hostedEc2InstanceTypeLockToggleEl.setAttribute('aria-label', hostedEc2InstanceTypeLockToggleEl.title)

  setLockButtonTone(hostedEc2InstanceTypeLockToggleEl, locked)
  setLockedInputTone(hostedEc2InstanceTypeInputEl, locked)
}

const toggleBootstrapPasswordVisibility = () => {
  const showing = bootstrapPasswordInputEl.type === 'text'
  bootstrapPasswordInputEl.type = showing ? 'password' : 'text'
  bootstrapPasswordToggleEl.textContent = showing ? 'Show' : 'Hide'
}

const toggleSecretFieldVisibility = key => {
  const input = setupQuery(`input[data-tf-var="${key}"]`)
  const button = setupQuery(`button[data-secret-toggle="${key}"]`)

  if (!input || !button) {
    return
  }

  const showing = input.type === 'text'
  input.type = showing ? 'password' : 'text'
  button.textContent = showing ? 'Show' : 'Hide'
}

const bindConfigFieldControls = () => {
  bootstrapPasswordToggleEl.addEventListener('click', toggleBootstrapPasswordVisibility)
  hostedRdsPasswordToggleEl?.addEventListener('click', () => {
    if (!hostedRdsPasswordInputEl || !hostedRdsPasswordToggleEl) {
      return
    }
    const showing = hostedRdsPasswordInputEl.type === 'text'
    hostedRdsPasswordInputEl.type = showing ? 'password' : 'text'
    hostedRdsPasswordToggleEl.textContent = showing ? 'Show' : 'Hide'
  })

  hostedRdsPasswordInputEl?.addEventListener('input', clearValidationError)
  hostedRdsPasswordInputEl?.addEventListener('input', renderHostedRDSPasswordGenerateState)
  hostedRdsPasswordInputEl?.addEventListener('blur', () => {
    if (submitting) {
      return
    }
    setHostedRDSPasswordLocked(true)
  })
  hostedEc2InstanceTypeInputEl?.addEventListener('input', clearValidationError)
  hostedEc2InstanceTypeInputEl?.addEventListener('blur', () => {
    if (submitting) {
      return
    }
    setHostedEC2InstanceTypeLocked(true)
  })
  hostedRdsPasswordGenerateBtnEl?.addEventListener('click', () => {
    if (submitting || !hostedRdsPasswordInputEl) {
      return
    }
    if (String(hostedRdsPasswordInputEl.value || '').trim()) {
      renderHostedRDSPasswordGenerateState()
      return
    }
    hostedRdsPasswordInputEl.value = generateHostedRDSPassword()
    hostedRdsPasswordInputEl.type = 'password'
    if (hostedRdsPasswordToggleEl) {
      hostedRdsPasswordToggleEl.textContent = 'Show'
    }
    setHostedRDSPasswordLocked(true)
    renderHostedRDSPasswordGenerateState()
    clearValidationError()
    editorStatusBoxEl.textContent = 'Generated an RDS MySQL password that fits AWS character and length rules.'
  })
  linodeSshRootPasswordInputEl?.addEventListener('input', clearValidationError)
  linodeSshRootPasswordInputEl?.addEventListener('input', renderLinodeSshRootPasswordGenerateState)

  linodeSshRootPasswordToggleEl?.addEventListener('click', toggleLinodeSshRootPasswordVisibility)
  linodeSshRootPasswordGenerateBtnEl?.addEventListener('click', () => {
    if (submitting || !linodeSshRootPasswordInputEl) {
      return
    }
    if (String(linodeSshRootPasswordInputEl.value || '').trim()) {
      renderLinodeSshRootPasswordGenerateState()
      return
    }
    linodeSshRootPasswordInputEl.value = generateLinodeRootPassword()
    linodeSshRootPasswordInputEl.type = 'password'
    if (linodeSshRootPasswordToggleEl) {
      linodeSshRootPasswordToggleEl.textContent = 'Show'
    }
    renderLinodeSshRootPasswordGenerateState()
    clearValidationError()
    editorStatusBoxEl.textContent = 'Generated a Linode root SSH password that fits Linode length and character-class rules.'
  })
  hostedRdsPasswordLockToggleEl?.addEventListener('mousedown', event => {
    event.preventDefault()
  })
  hostedRdsPasswordLockToggleEl?.addEventListener('click', () => {
    if (submitting || !hostedRdsPasswordInputEl) {
      return
    }
    const willUnlock = hostedRdsPasswordInputEl.readOnly
    setHostedRDSPasswordLocked(!willUnlock)
    if (willUnlock) {
      hostedRdsPasswordInputEl.focus()
      hostedRdsPasswordInputEl.select()
    }
  })
  hostedEc2InstanceTypeLockToggleEl?.addEventListener('mousedown', event => {
    event.preventDefault()
  })
  hostedEc2InstanceTypeLockToggleEl?.addEventListener('click', () => {
    if (submitting || !hostedEc2InstanceTypeInputEl) {
      return
    }
    const willUnlock = hostedEc2InstanceTypeInputEl.readOnly
    setHostedEC2InstanceTypeLocked(!willUnlock)
    if (willUnlock) {
      hostedEc2InstanceTypeInputEl.focus()
      hostedEc2InstanceTypeInputEl.select()
    }
  })

  lockToggleEls.forEach(button => {
    button.addEventListener('mousedown', event => {
      event.preventDefault()
    })

    button.addEventListener('click', () => {
      if (submitting) {
        return
      }

      const key = button.getAttribute('data-lock-toggle')
      const input = setupQuery(`input[data-tf-var="${key}"]`)

      if (!input) {
        return
      }

      const willUnlock = input.readOnly
      setFieldLocked(key, !willUnlock)

      if (willUnlock) {
        input.focus()
        input.select()
      }
    })
  })

  lockedFieldInputEls.forEach(input => {
    input.addEventListener('input', () => {
      clearValidationError()
      if (input.getAttribute('data-tf-var') === 'aws_region') {
        gpuWorkerPriceLookup = null
        gpuWorkerPriceLookupError = ''
        renderGPUWorkerPriceLookup()
      }
    })

    input.addEventListener('blur', () => {
      if (submitting) {
        return
      }

      setFieldLocked(input.getAttribute('data-tf-var'), true)
    })
  })

  secretToggleEls.forEach(button => {
    button.addEventListener('click', () => {
      if (submitting) {
        return
      }

      toggleSecretFieldVisibility(button.getAttribute('data-secret-toggle'))
    })
  })
}
