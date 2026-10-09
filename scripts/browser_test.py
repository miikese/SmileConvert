#!/usr/bin/env python3
"""Runs the real local UI against isolated services using installed Chrome."""
import os,secrets,uuid
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
from integration import Services,ROOT

with Services() as s, sync_playwright() as p:
 browser=p.chromium.launch(executable_path=os.getenv('BROWSER_PATH','/usr/bin/google-chrome'),headless=True)
 context=browser.new_context(viewport={'width':1440,'height':1050},permissions=['clipboard-read','clipboard-write'])
 page=context.new_page();errors=[]
 page.on('pageerror',lambda e:errors.append(str(e)))
 page.goto(s.url);expect(page.get_by_role('heading',name='Different bookmaker. Same meaning.')).to_be_visible()
 expect(page.get_by_role('link',name='Sign up',exact=True)).to_be_visible()
 page.keyboard.press('Tab');assert page.evaluate('document.activeElement.classList.contains("skip")')
 page.evaluate('document.activeElement.blur()')
 (ROOT/'docs').mkdir(exist_ok=True)
 page.screenshot(path=str(ROOT/'docs/preview.png'),full_page=True)
 page.get_by_label('Search bookmaker names').fill('Stake');expect(page.locator('#bookmaker-directory')).to_contain_text('Stake.com');page.get_by_label('Search bookmaker names').fill('');
 page.get_by_role('button',name='Change color theme').click();theme=page.evaluate('document.documentElement.dataset.theme');page.reload();assert page.evaluate('document.documentElement.dataset.theme')==theme
 page.get_by_role('link',name='Create an account',exact=True).first.click()
 page.get_by_label('Your name').fill('Browser test member')
 page.get_by_label('Email address').fill('browser-'+uuid.uuid4().hex+'@example.test')
 page.get_by_label('Password',exact=True).fill(secrets.token_urlsafe(20))
 page.get_by_label('I am 18 or older').check()
 page.get_by_role('button',name='Create account',exact=True).click()
 expect(page.get_by_role('heading',name='Start with your original slip.')).to_be_visible(timeout=15000)
 page.get_by_role('button',name='Use example code').click()
 page.get_by_label('Convert to all supported bookmakers').check()
 page.get_by_role('button',name='Convert').click()
 expect(page.get_by_role('heading',name='Check the meaning before export.')).to_be_visible(timeout=15000)
 assert page.locator('[name=selected][data-destination=demo-west][value=sel-2]').is_disabled()
 assert page.locator('[name=selected][data-destination=demo-south][value=sel-3]').is_checked()==False
 page.locator('[name=selected][data-destination=demo-south][value=sel-3]').check()
 page.get_by_role('button',name='Confirm & export').click()
 expect(page.locator('#review-form .error')).to_contain_text('Review the selected items')
 page.locator('[name=reviewed][data-destination=demo-south][value=sel-3]').check()
 page.locator('[name=partial]').check()
 page.get_by_role('button',name='Confirm & export').click()
 expect(page.get_by_role('heading',name='Your export receipt.')).to_be_visible(timeout=15000)
 expect(page.locator('#code-demo-south')).to_contain_text('DEMO-SOUTH-')
 expect(page.get_by_role('heading',name='Matched selections',exact=True)).to_be_visible()
 assert page.locator('#code-demo-view').count()==0
 page.locator('[data-id=demo-south].copy').click()
 expect(page.locator('#toast')).to_have_text('Demo code copied.')
 page.get_by_role('link',name='View history').click()
 expect(page.get_by_role('heading',name='A record of every decision.')).to_be_visible()
 expect(page.get_by_role('button',name='Open receipt')).to_have_count(1)
 page.get_by_label('Search by status').fill('does-not-exist')
 expect(page.get_by_role('button',name='Open receipt')).to_have_count(0)
 page.get_by_label('Search by status').fill('complete')
 expect(page.get_by_role('button',name='Open receipt')).to_have_count(1)
 page.get_by_role('link',name='Updates',exact=True).click()
 expect(page.get_by_role('heading',name='Conversion finished')).to_be_visible()
 page.goto(s.url+'/admin');expect(page.get_by_role('heading',name='Access restricted.')).to_be_visible()
 page.get_by_role('link',name='Sign out').click();page.get_by_role('link',name='Sign in',exact=True).click()
 page.get_by_label('Email address').fill(s.owner_email);page.get_by_label('Password',exact=True).fill(s.owner_password)
 page.get_by_role('button',name='Sign in',exact=True).click()
 expect(page.get_by_role('heading',name='Operate with a clear record.')).to_be_visible(timeout=15000)
 expect(page.get_by_role('heading',name='Operate with a clear record.')).to_be_visible()
 page.get_by_label('Free conversions for new accounts').fill('5');page.get_by_role('button',name='Save usage settings').click();expect(page.locator('#toast')).to_have_text('Usage settings saved.',timeout=15000);expect(page.get_by_label('Free conversions for new accounts')).to_have_value('5',timeout=15000)
 expect(page.get_by_role('heading',name='Provider access')).to_be_visible()
 page.get_by_label('Find a registered bookmaker').fill('SportyBet');expect(page.locator('#registry-list')).to_contain_text('SportyBet')
 page.get_by_label('Plan name').fill('Browser fixture plan');page.get_by_label('NGN price in kobo').fill('100000');page.get_by_label('USD price in cents').fill('500');page.get_by_label('Plan terms').fill('Test fixture, not a real offering.')
 page.get_by_role('button',name='Save draft').click()
 expect(page.get_by_role('heading',name='Browser fixture plan')).to_be_visible(timeout=15000)
 page.locator('.publish-enabled').check();page.get_by_role('button',name='Publish new price version').click()
 expect(page.locator('[data-plan] .tag')).to_have_text('Published',timeout=15000)
 page.get_by_role('link',name='Pricing',exact=True).click();expect(page.get_by_role('heading',name='Browser fixture plan')).to_be_visible()
 page.get_by_role('button',name='$ USD').click();expect(page.get_by_text('$5.00',exact=True)).to_be_visible()
 mobile=browser.new_context(viewport={'width':390,'height':844},is_mobile=True,has_touch=True,reduced_motion='reduce')
 mobile_page=mobile.new_page();mobile_page.goto(s.url);expect(mobile_page.get_by_role('heading',name='Different bookmaker. Same meaning.')).to_be_visible()
 assert mobile_page.evaluate('document.documentElement.scrollWidth <= window.innerWidth'), 'Mobile page overflows viewport'
 mobile_page.screenshot(path=str(ROOT/'docs/mobile-preview.png'),full_page=True)
 assert not errors,errors
 mobile.close();context.close();browser.close()
print('Browser checks passed: keyboard entry, theme persistence, signup, reviews, meaning lock, partial export, code copy, history search, notifications, admin controls, currencies, mobile layout.')
