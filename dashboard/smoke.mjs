import {chromium} from 'playwright-core'
import fs from 'node:fs'
const browser = await chromium.launch({channel:'msedge', headless:true})
try {
  const page = await browser.newPage({viewport:{width:1400,height:900}})
  page.setDefaultTimeout(8000)
  await page.goto(fs.readFileSync('../.runtime/session','utf8').trim())
  await page.getByRole('button',{name:'Create snapshot'}).click()
  await page.getByRole('button',{name:'Download snapshot'}).waitFor()
  await page.screenshot({path:'../.runtime/dashboard.png',fullPage:true})
  console.log('PASS Edge snapshot workflow')
} finally {await browser.close()}
