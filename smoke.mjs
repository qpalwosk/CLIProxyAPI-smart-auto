import {Client} from '@modelcontextprotocol/sdk/client/index.js';
import {StdioClientTransport} from '@modelcontextprotocol/sdk/client/stdio.js';
import {fileURLToPath} from 'node:url';
import assert from 'node:assert/strict';
const client=new Client({name:'check',version:'1'});
try{
await client.connect(new StdioClientTransport({command:process.execPath,env:{GEMINI_WEB_BROWSER:process.env.GEMINI_WEB_BROWSER??'isolated'},args:[fileURLToPath(new URL('./server.mjs',import.meta.url))]}));
console.log((await client.listTools()).tools.map(t=>t.name));
const prompt=process.argv[2];
const result=await client.callTool({name:prompt?'gemini_web_ask':'gemini_web_status',arguments:prompt?{prompt}:{}},undefined,{timeout:95000});
console.log(result.content[0].text.slice(0,640));assert(!result.isError);
}finally{await client.close()}
