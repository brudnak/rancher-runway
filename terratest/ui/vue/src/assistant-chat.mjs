export const assistantModes = [
  {id:'local', label:'Runway guide'},
  {id:'chatgpt', label:'ChatGPT'},
  {id:'openai', label:'OpenAI API'},
  {id:'anthropic', label:'Claude (Anthropic API)'},
  {id:'gemini', label:'Gemini API'},
];

const bytes = text => new TextEncoder().encode(text).length;

// Only completed turns in this provider's conversation can become chat history.
export function assistantMessages(turns, question) {
  if (bytes(question) > 16 * 1024) throw new Error('Shorten the question to 16 KB or less.');
  const messages = [{role:'user', content:question}];
  let size = bytes(question);
  for (let i = turns.length - 1; i >= 0 && messages.length + 2 <= 24; i--) {
    const turn = turns[i];
    const answerSize = bytes(turn.answer);
    const pairSize = bytes(turn.question) + answerSize;
    if (answerSize > 16 * 1024 || size + pairSize > 32 * 1024) break;
    messages.unshift({role:'user', content:turn.question}, {role:'assistant', content:turn.answer});
    size += pairSize;
  }
  return messages;
}

// A workspace name must consume the whole command. Informational questions and
// requests about a particular resource continue through the usual chat flow.
const navigationCommand = /^(?:(?:can|could|would) you )?(?:(?:please|pls) )?(?:open|go to|take me to|navigate to|switch to|jump to|show me) (?:the )?(.+?)\s*[.!?]*$/i;
const workspaceAliases = {
  build:['images','pr-builds'], builds:['images','pr-builds'],
  'build finder':['images'], 'image search':['images'], 'pr checker':['pr-builds'],
  'test cases':['packages'], 'test plans':['packages'], bundles:['packages'],
  'test runner':['tests'], 'run history':['runs'], 'cluster history':['history'],
  'aws resources':['aws'], 'linode inventory':['linode'], preferences:['settings'],
};
export function assistantNavigationTargets(text, tools) {
  const match = String(text).trim().replace(/\s+/g,' ').match(navigationCommand);
  if (!match) return [];
  const cleaned = match[1].toLowerCase().replace(/[, ]+(?:(?:for me|please|pls)\s*)+$/, '')
    .replace(/\s+(?:workspace|page|panel|screen|tab)$/, '').replace(/[-_]/g,' ').trim();
  const registry = [{id:'home',label:'Home'}, ...tools];
  const direct = registry.find(tool => tool.label.toLowerCase() === cleaned || tool.id.replaceAll('-', ' ') === cleaned);
  if (direct) return [direct];
  const ids = Object.hasOwn(workspaceAliases, cleaned) ? workspaceAliases[cleaned] : [];
  return registry.filter(tool => ids.includes(tool.id));
}
