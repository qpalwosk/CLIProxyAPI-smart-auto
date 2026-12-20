import * as OpenCC from 'opencc-js';

const convert = OpenCC.Converter({from:'cn', to:'twp'});
const cities = /(?:基隆|臺北|新北|桃園|新竹|苗栗|臺中|彰化|南投|雲林|嘉義|臺南|高雄|屏東|宜蘭|花蓮|臺東|澎湖|金門|連江)[縣市]?/g;
const normalize = text => text.replaceAll('台','臺');

export function prepare(prompt, now = new Date()) {
  const question = normalize(convert(prompt));
  const weather = /天氣|氣溫|下雨|降雨|降水|幾度|氣象/.test(question);
  const places = weather ? [...new Set(question.match(cities) ?? [])] : [];
  const table = /表格|列表呈現|製表|\btable\b/i.test(question);
  const rules = [];
  if (!prompt.includes('請用繁體中文（台灣）')) rules.push('請用台灣繁體中文簡明回答。');
  if (weather) {
    const date = new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Taipei'}).format(now);
    rules.push(`台灣今天是 ${date}。逐地查詢，直接寫出預報與日期，不要天氣卡。`);
    if (places.length) rules.push(`須包含${places.join('、')}，缺資料標「未取得」，不猜測。`);
  }
  if (table) rules.push('用有欄名的表格呈現，每個對象各列一行，不要程式碼區塊。');
  return {prompt: [prompt, rules.join('')].filter(Boolean).join('\n'), places, table};
}

// Executed inside the response tab. Read the DOM without altering the page.
export function extract(el) {
  const parts = [...el.querySelectorAll('message-content')];
  const roots = parts.length ? parts : [el.querySelector('.markdown') || el];
  const skip = 'button,script,style,[hidden],[aria-hidden="true"],weather-card,weather-widget,[class*="weather-card"],[data-test-id*="weather"]';
  function render(node) {
    if (node.nodeType === 3) return node.textContent;
    if (node.nodeType !== 1 || node.matches(skip)) return '';
    if (node.matches('table')) {
      const rows = [...node.rows].map(row => [...row.cells].map(cell =>
        cell.innerText.trim().replace(/\s+/g,' ').replaceAll('|','\\|'))).filter(row => row.length);
      if (!rows.length) return '';
      const width = Math.max(...rows.map(row => row.length));
      rows.splice(1,0,Array(width).fill('---'));
      return '\n\n' + rows.map(row => '| ' + row.concat(Array(width-row.length).fill('')).join(' | ') + ' |').join('\n') + '\n\n';
    }
    if (node.matches('pre')) return '\n```\n'+node.innerText+'\n```\n';
    if (!node.querySelector(`table,pre,${skip}`)) return node.innerText || '';
    return [...node.childNodes].map(render).filter(Boolean).join('\n');
  }
  const text = roots.map(render).join('\n').trim();
  const sources = [...new Set(roots.flatMap(root => [...root.querySelectorAll('a[href]')])
    .filter(a => !a.closest(skip) && ['http:','https:'].includes(a.protocol) && a.hostname !== 'gemini.google.com')
    .map(a=>a.href))].slice(0,40);
  return {text,sources};
}

export function format(result, request) {
  // Preserve literal code and URL paths through script conversion.
  let text = result.text.split(/(```[\s\S]*?```|`[^`\n]*`|https?:\/\/[^\s<>]+)/g)
    .map((part,i) => i%2 ? part : convert(part)).join('');
  text = text.replace(/[ \t]*點選即可開啟側邊面板，檢視更多資訊[ \t]*(?=（)/g,'')
    .replace(/點選即可開啟側邊面板，檢視更多資訊/g,'');
  const lines = text.split('\n');
  const header = lines.findIndex(line => /^\s*\|?\s*:?-{3,}:?\s*\|/.test(line));
  if (request.table && request.places.length && header > 0) {
    const cells = line => line.trim().replace(/^\||\|$/g,'').split(/(?<!\\)\|/).map(s=>s.trim());
    const columns = cells(lines[header-1]);
    const location = columns.findIndex(s => /地區|地點|縣市|城市|區域|位置|地名|地區名稱|city|location/i.test(s));
    let end = header+1;
    while (end < lines.length && lines[end].includes('|')) end++;
    const rows = lines.slice(header+1,end);
    for (const place of request.places) {
      if (rows.some(row => normalize(location < 0 ? row : cells(row)[location] ?? '').includes(place))) continue;
      const empty = columns.map((_,i) => i===Math.max(0,location) ? place : '未取得');
      rows.push('| '+empty.join(' | ')+' |');
    }
    text = [lines[header-1],lines[header],...rows].join('\n');
  } else if (request.table && request.places.length) {
    // Never pass a flattened weather widget off as a complete forecast.
    text = ['| 地區 | 預報 |','| --- | --- |',...request.places.map(place => {
      const line = lines.find(line => line.includes(place) && /下雨|降雨|陰天|晴|多雲|短暫雨|%/.test(line) && !request.places.some(p => p!==place && line.includes(p)));
      return `| ${place} | ${line?.replaceAll('|','\\|') || '未取得獨立預報'} |`;
    })].join('\n');
  }
  return {...result,text};
}
