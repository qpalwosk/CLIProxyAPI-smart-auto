import test from 'node:test';
import assert from 'node:assert/strict';
import {ask,conversation,home} from './browser.mjs';
const id='1234567890abcdef';
const url=`${home}/${id}`;
test('only allow a canonical Google chat',()=>{
 assert.equal(conversation(url),id);
 assert.equal(conversation(home),'');
 for(const value of [url+'/other',home+'/bad','https://accounts.google.com/app/'+id,url.replace('https:','http:')])assert.equal(conversation(value),null);
});
test('reject redirected or empty conversations before filling the editor',async()=>{
 for(const [location,n] of [[home,1],[url,0],[url.replace(id,'0000000000000000'),1]]){
  const page={url:()=>location,locator:()=>({count:async()=>n})};
  await assert.rejects(ask(page,'test',()=>true,id),/wrong-chat/);
 }
});
test('ignore previous answer while waiting for the new turn',async()=>{
 let ticks=0;
 const locator={count:async()=>ticks<7?1:2,first:()=>locator,last:()=>locator,isVisible:async()=>false,
  fill:async()=>{},click:async()=>{},evaluate:async()=>({text:ticks<7?'old':'new',sources:[]})};
 const page={url:()=>url,locator:()=>locator,waitForTimeout:async()=>{ticks++}};
 assert.equal((await ask(page,'test',()=>true,id)).text,'new');
});

import {safePrompt} from './safety.mjs';
test('reject obvious secrets before opening the browser',()=>{
 for(const value of ['密碼：example','Bearer example','cookie=example','API_KEY: example','-----BEGIN PRIVATE KEY-----'])assert.equal(safePrompt(value),false);
 assert.equal(safePrompt('什麼是光合作用？'),true);
});
