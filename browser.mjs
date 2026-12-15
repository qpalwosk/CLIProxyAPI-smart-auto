import { chromium } from 'playwright-core';
import { mkdir } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
export const profile=join(homedir(),'Library/Application Support/T3 Gemini Web/Chrome');
export const home='https://gemini.google.com/app';
const editor='.ql-editor[contenteditable="true"]:visible';
const turn='model-response, [data-message-author-role="model"]';
const busy='.send-button.stop, button[data-test-id="stop-button"], button[aria-label*="Stop generating" i], button[aria-label*="停止生成"], button[aria-label*="停止回覆"]';
export async function chrome(fn){
 await mkdir(profile,{recursive:true,mode:0o700});
 const ctx=await chromium.launchPersistentContext(profile,{channel:'chrome',headless:true,chromiumSandbox:true,timeout:15000});
 try{
 const page=await ctx.newPage();
 await page.goto(home,{waitUntil:'domcontentloaded',timeout:25000});
 await page.locator(editor).first().waitFor({timeout:12000}).catch(()=>{});
 const google=()=>new URL(page.url()).origin==='https://gemini.google.com';
 const ready=google() && await page.locator(editor).count()===1;
 await page.waitForTimeout(2500);
 const guest=await page.locator('a[href*="accounts.google.com/ServiceLogin"], a[href*="accounts.google.com/signin"]').count()>0;
 return await fn(page,{ready,guest},google);
 } finally{await ctx.close()}
}
export async function ask(page,prompt,google){
 if(!google()||await page.locator(turn).count())throw Error('not-new');
 const box=page.locator(editor);
 await box.fill(prompt,{timeout:5000});
 if(!google()) throw Error('origin');
 const send=page.locator('.send-button:not(.stop) button:visible, button.send-button:not(.stop):visible, button[data-test-id="send-button"]:visible, button[aria-label="Send message" i]:visible, button[aria-label="送出訊息"]:visible').first();
 await send.click({timeout:6000});
 const deadline=Date.now()+42000;
 let last='',stable=0;
 while(Date.now()<deadline){
 await page.waitForTimeout(750);
 if(!google())throw Error('origin');
 const answer=page.locator(turn).last();
 if(!await answer.count()||await page.locator(busy).first().isVisible()){stable=0;continue}
 const result=await answer.evaluate(el=>{
 const parts=[...el.querySelectorAll('message-content')];
 const text=(parts.length?parts:[el.querySelector('.markdown')||el]).map(n=>n.innerText).join('\n').trim();
 const sources=[...new Set([...el.querySelectorAll('a[href]')].filter(a=>['http:','https:'].includes(a.protocol)&&a.hostname!=='gemini.google.com').map(a=>a.href))].slice(0,40);
 return {text,sources};
 });
 if(result.text && result.text===last)stable++;else stable=0;
 last=result.text;
 if(stable>=4)return result;
 }
 throw Error('timeout');
}
