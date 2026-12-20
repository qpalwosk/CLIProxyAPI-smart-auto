import test from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright-core';
import { prepare, extract, format } from './format.mjs';

const req = prepare('明天新竹跟桃園會不會下雨，給我表格',new Date('2026-12-19T16:10:00Z'));
test('Taiwan date and all requested places',()=>{
  assert.match(req.prompt,/2026-12-20/);
  assert.match(req.prompt,/繁體中文/);
  assert.deepEqual(req.places,['新竹','桃園']);
  assert.deepEqual(prepare('台北市和台中市的天气表格').places,['臺北市','臺中市']);
});
test('convert text but preserve code and links',()=>{
  const text = '软件 `软件` https://example.org/软件';
  assert.equal(format({text},prepare('測試')).text,'軟體 `软件` https://example.org/软件');
});
test('extract a real HTML table without card fields',async()=>{
  const browser = await chromium.launch({channel:'chrome',headless:true,chromiumSandbox:true});
  try {
    const page = await browser.newPage();
    await page.setContent(`<model-response><message-content><weather-card>风速 5 mph</weather-card>
      <table><thead><tr><th>地区</th><th>天气</th></tr></thead>
      <tbody><tr><td>新竹</td><td>阴天<br>降雨概率 5%</td></tr>
      <tr><td>桃园</td><td>晴 | 多云</td></tr></tbody></table></message-content></model-response>`);
    const data = await page.locator('model-response').evaluate(extract);
    assert.equal(format(data,req).text,'| 地區 | 天氣 |\n| --- | --- |\n| 新竹 | 陰天 降雨機率 5% |\n| 桃園 | 晴 \\| 多雲 |');
  }finally{await browser.close()}
});
test('no invented forecast for a missing city',()=>{
  const data = {text:'| 地區 | 天氣 |\n| --- | --- |\n| 新竹 | 晴 |'};
  assert.match(format(data,req).text,/\| 桃園 \| 未取得 \|/);
  assert.match(format({text:'新竹 晴'},req).text,/桃園 \| 未取得獨立預報/);
});
test('drop Google panel instructions inside a location cell',()=>{
  const text = '| 地區 | 天氣 |\n| --- | --- |\n| 新竹 點選即可開啟側邊面板，檢視更多資訊 （北區） | 晴 |\n| 桃園 | 陰 |';
  assert.match(format({text},req).text,/\| 新竹（北區） \| 晴 \|/);
});
