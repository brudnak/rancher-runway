import {shallowRef} from 'vue';

export const assistantPlanTarget = shallowRef(null);
let receiveTitles;

export function registerAssistantPlanTarget(target, receive) {
  assistantPlanTarget.value = target;
  receiveTitles = receive;
  return () => {
    if (assistantPlanTarget.value !== target) return;
    assistantPlanTarget.value = null;
    receiveTitles = undefined;
  };
}

export function sendAssistantCaseTitles(packageId, text) {
  if (!packageId || assistantPlanTarget.value?.id !== packageId || !receiveTitles) {
    return {ok:false, error:'Reopen the original test plan before sending these titles.'};
  }
  return receiveTitles(text);
}
