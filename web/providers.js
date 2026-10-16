'use strict';
const providerDetails = {
 betrelay: {name:'BetRelay', docs:'https://betrelay.com.ng/api-docs', note:'Booking and conversion API. A public catalogue is available; protected calls require an account-issued key.'},
 betloy: {name:'Betloy', docs:'https://betloy.com/api', note:'Conversion and code decoding API. Catalogue and usage calls require your provider key.'},
 mybetcode: {name:'MyBetCode', docs:'https://mybetcode.com/developers', note:'Code retrieval and same-bookmaker operations. Its documentation currently excludes cross-bookmaker fixture resolution.'}
};
const providerErrorMessages = {
 PROVIDER_KEY_REQUIRED:'Add your account-issued API key privately on the server.',
 PROVIDER_AUTH_FAILED:'The provider rejected the key, key mode, or allowed domain. Check your provider dashboard.',
 PROVIDER_CONFIGURATION_INVALID:'The saved environment and private key configuration do not match, or the app origin is invalid.',
 PROVIDER_QUOTA_EXHAUSTED:'The provider account has no available quota. Check its plan and usage.',
 PROVIDER_RATE_LIMITED:'The provider is limiting requests. Wait before checking again.',
 PROVIDER_UNAVAILABLE:'The provider could not be reached. Try again later.',
 PROVIDER_INVALID_RESPONSE:'The provider response did not match its documented format.',
 PROVIDER_ENDPOINT_UNAVAILABLE:'The documented endpoint is unavailable. Check the provider documentation.',
 PROVIDER_REQUEST_REJECTED:'The provider rejected this request. Check your account permissions.',
 PROVIDER_PERMISSION_REQUIRED:'Provider write permission has not been recorded.',
 PROVIDER_OUTCOME_UNKNOWN:'The provider outcome could not be established. Do not repeat a write blindly.'
};
function providerCheckMarkup(report) {
 if(!report) return '<p class="help">No connection check saved yet. Testing reads the catalogue and account usage; it does not create a booking code or use a SmartConvert conversion credit.</p>';
 const probe=(name,result)=>`<div class="provider-probe"><span>${name}</span>${tag(result.ok?'Passed':'Needs attention',result.ok?'':'warning')}<p>${result.ok?(name==='Catalogue'?`${Number(result.records||0)} regional catalogue entries returned.`:'The provider accepted the account usage request.'):esc(providerErrorMessages[result.error]||'The check could not be completed.')}</p></div>`;
 return `<div class="provider-check" role="status"><div class="row"><strong>Last connection check</strong><span class="help">${esc(report.environment)} · ${esc(date(report.checked_at))}</span></div><div class="provider-probes">${probe('Catalogue',report.catalogue)}${probe('Authentication',report.authentication)}</div>${Object.keys(report.usage||{}).length?`<dl class="provider-quotas">${Object.entries(report.usage).map(([name,value])=>`<div><dt>${esc(name.replaceAll('_',' '))}</dt><dd>${Number(value).toLocaleString()}</dd></div>`).join('')}</dl>`:''}<p class="help">This is a connection snapshot. Live bookmaker conversion still requires separate verification.</p></div>`;
}
function providerAccessMarkup(config,runtime,superAdmin) {
 const details=providerDetails[config.id],locked=superAdmin?'':'disabled';
 if(!details) return '';
 return `<article class="item provider-card" data-provider="${esc(config.id)}"><div class="row"><div><p class="eyebrow">API connection</p><h3>${details.name}</h3></div>${tag(runtime?.configured?'Key configured':'API key required',runtime?.configured?'':'warning')}</div><p>${details.note}</p><a class="provider-docs" href="${details.docs}" target="_blank" rel="noopener noreferrer">Provider documentation ↗</a><details class="provider-setup"><summary>Set up your API key</summary><ol><li>Create your own provider account and generate a key in its dashboard.</li><li>Run this command in the SmartConvert folder. The key is entered privately:</li></ol><code>.venv/bin/python scripts/configure-provider.py --provider ${esc(config.id)} --environment ${esc(config.environment)}</code><p class="help">For a domain-restricted key, add <code>--origin https://your-app-domain</code>. Restart SmartConvert after saving the key, choose the same environment below, and test the connection.</p></details><div class="provider-controls"><label class="check"><input class="provider-enabled" type="checkbox" ${config.enabled?'checked':''} ${locked}><span>Enable catalogue discovery</span></label><label>Provider environment<select class="provider-environment" ${locked}><option value="sandbox" ${config.environment==='sandbox'?'selected':''}>Sandbox</option><option value="live" ${config.environment==='live'?'selected':''}>Live</option></select></label></div><div class="actions"><button class="small save-provider" ${locked}>Save provider settings</button><button class="small check-provider" ${locked}>Test API connection</button><button class="small discover-provider" ${!config.enabled||!superAdmin?'disabled':''}>Refresh provider catalogue</button></div><div class="provider-check-result">${providerCheckMarkup(config.last_check)}</div></article>`;
}
function bindProviderChecks() {
 document.querySelectorAll('.check-provider').forEach(button=>button.addEventListener('click',async()=>{
  const row=button.closest('[data-provider]'),output=$('.provider-check-result',row);
  button.disabled=true;output.innerHTML='<p role="status">Checking the catalogue and account usage…</p>';
  try {
   const report=await api(`/api/admin/providers/${row.dataset.provider}/check`,{method:'POST',body:'{}'});
   output.innerHTML=providerCheckMarkup(report);
  } catch(err) {output.textContent=providerErrorMessages[err.code]||err.message;}
  finally {button.disabled=false;}
 }));
}
