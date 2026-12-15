// Launched by the local proxy with cwd set to the installed Gemini Web MCP.
import {chrome,ask} from './browser.mjs';
import {readFileSync} from 'node:fs';
const prompt=readFileSync(0,'utf8');
try {
  const result=await chrome(async (page,{ready},google)=>{
    if(!ready) throw Error('not-ready');
    return ask(page,prompt,google);
  });
  process.stdout.write(JSON.stringify(result));
} catch(error) {
  process.exitCode = ['cdp-unavailable','not-ready'].includes(error.message) ? 2 : 1;
}
