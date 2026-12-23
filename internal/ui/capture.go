package ui

import (
	"encoding/json"
	"strings"
)

// captureScript is injected into every page of a sign-in window. It waits for
// the page the flow ends on and hands that page's address and text to the Go
// function bound as binding.
//
// The window also shows pages the store doesn't control (captchas, "sign in
// with..." providers, embedded frames), and the binding is injected into those
// too. So the binding has a random name, and this script takes it off window
// before any page script runs: other pages can neither see nor guess it, which
// stops them from submitting their own authorization code.
func captureScript(binding string, sa signIn) string {
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	paths := sa.fetchPaths
	if paths == nil {
		paths = []string{}
	}
	return `(function(){var n=` + js(binding) + `,cap=window[n];try{delete window[n]}catch(e){}
if(!cap||window.top!==window.self)return;
var p=` + js(sa.capturePrefix) + `,x=` + js(sa.captureExcl) + `,fp=` + js(paths) + `,done=false,busy=false,tries=0;
function hide(){try{document.documentElement.style.visibility='hidden'}catch(e){}}
function chk(){var h=location.href;if(done||busy||h.indexOf(p)!==0||(x&&h.indexOf(x)>=0))return;
if(!fp.length){done=true;hide();cap(h,(document.documentElement&&document.documentElement.innerText)||'');return}
busy=true;
Promise.all(fp.map(function(u){return fetch(u,{credentials:'include'}).then(function(r){return r.text().then(function(t){return 'HTTP '+r.status+'\n'+t})}).catch(function(){return 'HTTP 0\n'})})).then(function(a){
busy=false;tries++;var ok=a.some(function(t){return t.indexOf('HTTP 200')===0});
if(ok||tries>=25){done=true;hide();cap(h,JSON.stringify(a))}})}
if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',chk);else chk();
if(fp.length)setInterval(chk,1000)})();`
}

// captureAllowed re-checks on the Go side that a captured address is the page
// the store's flow ends on.
func captureAllowed(sa signIn, href string) bool {
	return strings.HasPrefix(href, sa.capturePrefix) && (sa.captureExcl == "" || !strings.Contains(href, sa.captureExcl))
}
