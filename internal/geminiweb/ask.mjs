// Launched by the local proxy with cwd set to the installed Gemini Web MCP.
import {chrome,ask,conversation} from './browser.mjs';
import {readFileSync} from 'node:fs';
const {prompt,chatID}=JSON.parse(readFileSync(0,'utf8'));
try {
  const result=await chrome(async (page,{ready,guest},google)=>{
    if(!ready || guest) throw Error('not-ready');
    const answer=await ask(page,prompt,google,chatID);
    return {...answer,chatID:conversation(page.url())};
  },chatID);
  process.stdout.write(JSON.stringify(result));
} catch(error) {
  process.exitCode = error.message==='wrong-chat' ? 3 : ['cdp-unavailable','not-ready'].includes(error.message) ? 2 : 1;
}
