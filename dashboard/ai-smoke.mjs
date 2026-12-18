import {chromium} from 'playwright-core'
import fs from 'node:fs'
const browser=await chromium.launch({channel:'msedge',headless:true})
try{
 const p=await browser.newPage({viewport:{width:1410,height:930}})
 await p.goto(fs.readFileSync('../.runtime/session','utf8').trim())
 await p.getByRole('button',{name:'AI plan'}).click()
 await p.locator('textarea').fill('Get a snapshot of brief.txt')
 await p.getByRole('button',{name:'Plan task'}).click()
 await p.getByText('Dashboard · Get a snapshot of brief.txt').first().waitFor()
 await p.getByRole('button',{name:'Download snapshot'}).waitFor({timeout:115000})
 await p.screenshot({path:'../.runtime/dashboard.png',fullPage:true})
 console.log('PASS AI dashboard to verified snapshot')
}finally{await browser.close()}
