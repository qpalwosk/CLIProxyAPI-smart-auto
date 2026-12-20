import {prepare,extract,format} from './format.mjs';
import { chromium } from 'playwright-core';
import { mkdir } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
export const profile=join(homedir(),'Library/Application Support/T3 Gemini Web/Chrome');
export const home='https://gemini.google.com/app';
const editor='.ql-editor[contenteditable="true"]:visible';
const turn='model-response, [data-message-author-role="model"]';
const busy='.send-button.stop, button[data-test-id="stop-button"], button[aria-label*="Stop generating" i], button[aria-label*="停止生成"], button[aria-label*="停止回覆"]';
export const mode=process.env.GEMINI_WEB_BROWSER ?? 'isolated';
async function shared(fn,chatID){
 const browser=await chromium.connectOverCDP('http://127.0.0.1:9222',{noDefaults:true,timeout:6000})
   .catch(()=>{throw Error('cdp-unavailable')});
 let session,targetId;
 try{
  const ctx=browser.contexts()[0];
  const existing=new Set(ctx.pages());
  session=await browser.newBrowserCDPSession();
  ({targetId}=await session.send('Target.createTarget',{url:'about:blank',background:true}));
  const deadline=Date.now()+5000;
  while(Date.now()<deadline){
   for(const page of ctx.pages()){
    if(existing.has(page))continue;
    existing.add(page);
    const probe=await ctx.newCDPSession(page);
    const {targetInfo}=await probe.send('Target.getTargetInfo').finally(()=>probe.detach());
    if(targetInfo.targetId===targetId)return await visit(page,fn,chatID);
   }
   await new Promise(resolve=>setTimeout(resolve,50));
  }
  throw Error('target-unavailable');
 }finally{
  try{if(targetId)await session.send('Target.closeTarget',{targetId})}
  finally{await browser.close()} // connectOverCDP disconnects the client only.
 }
}
export async function chrome(fn,chatID=''){
 if(chatID && !/^[a-f0-9]{16}$/.test(chatID))throw Error('wrong-chat');
 if(mode==='shared')return shared(fn,chatID);
 if(mode!=='isolated')throw Error('invalid-mode');
 await mkdir(profile,{recursive:true,mode:0o700});
 const ctx=await chromium.launchPersistentContext(profile,{channel:'chrome',headless:true,chromiumSandbox:true,timeout:15000});
 try{return await visit(await ctx.newPage(),fn,chatID)}finally{await ctx.close()}
}
async function visit(page,fn,chatID){
 await page.goto(chatID ? `${home}/${chatID}` : home,{waitUntil:'domcontentloaded',timeout:25000});
 await page.locator(editor).first().waitFor({timeout:12000}).catch(()=>{});
 const google=()=>new URL(page.url()).origin==='https://gemini.google.com';
 const ready=google() && await page.locator(editor).count()===1;
 await page.waitForTimeout(2500);
 const guest=await page.locator('a[href*="accounts.google.com/ServiceLogin"], a[href*="accounts.google.com/signin"]').count()>0;
 if(chatID){
  if(!ready || guest || conversation(page.url())!==chatID)throw Error('wrong-chat');
  await page.locator(turn).last().waitFor({state:'visible',timeout:10000}).catch(()=>{throw Error('wrong-chat')});
 }
 return await fn(page,{ready,guest},google);

}
export function conversation(url){
 const {origin,pathname}=new URL(url);
 if(origin!=='https://gemini.google.com')return null;
 return /^\/app(?:\/([a-f0-9]{16}))?\/?$/.exec(pathname)?.[1] ?? (pathname==='/app'||pathname==='/app/'?'':null);
}
export async function ask(page,prompt,google,chatID=''){
 const turns=page.locator(turn);
 const before=await turns.count();
 const valid=async()=>google() && conversation(page.url())===chatID &&
  (chatID ? before>0 : before===0) && await turns.count()===before && !await page.locator(busy).first().isVisible();
 if(!await valid())throw Error('wrong-chat');
 const box=page.locator(editor);
 const request=prepare(prompt);
 await box.fill(request.prompt,{timeout:5000});
 if(!await valid())throw Error('wrong-chat');
 const send=page.locator('.send-button:not(.stop) button:visible, button.send-button:not(.stop):visible, button[data-test-id="send-button"]:visible, button[aria-label="Send message" i]:visible, button[aria-label="送出訊息"]:visible').first();
 await send.click({timeout:6000});
 const deadline=Date.now()+70000;
 let last='',stable=0;
 while(Date.now()<deadline){
 await page.waitForTimeout(750);
 if(!google())throw Error('origin');
 const current=conversation(page.url());
 if(current===null || (chatID && current!==chatID))throw Error('origin');
 const answer=turns.last();
 if(await turns.count()<=before||await page.locator(busy).first().isVisible()){stable=0;continue}
 const result=await answer.evaluate(extract);
 if(result.text && result.text===last)stable++;else stable=0;
 last=result.text;
 if(stable>=4 && current===conversation(page.url()))return format(result,request);
 }
 throw Error('timeout');
}
