(function(root){
  function requestId(){return root.crypto&&typeof root.crypto.randomUUID==='function'?root.crypto.randomUUID():'req-'+Date.now()+'-'+Math.random().toString(36).slice(2);}
  class InductionError extends Error { constructor(message,code,status){super(message);this.name='InductionError';this.code=code;this.status=status;} }
  class Induction {
    constructor(o){o=o||{};this.baseURL=o.baseURL||'';this.token=o.token||'';this.timeoutMs=o.timeoutMs||180000;this.events=new EventTarget();}
    on(e,h){this.events.addEventListener(e,h);return ()=>this.events.removeEventListener(e,h);}
    async request(path,body,signal){var ctl=new AbortController(),timer=setTimeout(()=>ctl.abort(),this.timeoutMs);if(signal)signal.addEventListener('abort',()=>ctl.abort(),{once:true});try{var headers={'Content-Type':'application/json'};if(this.token)headers['X-Induction-Playground-Token']=this.token;var r=await fetch(this.baseURL+path,{method:'POST',headers:headers,body:JSON.stringify(body),signal:ctl.signal});var j=await r.json();if(!r.ok)throw new InductionError(j.error&&j.error.message||'request failed',j.error&&j.error.code||'http',r.status);return j;}catch(e){if(e.name==='AbortError')throw new InductionError('request timed out or was aborted','timeout',504);throw e;}finally{clearTimeout(timer);}}
    health(){return fetch(this.baseURL+'/api/v1/health').then(r=>r.json());}
    models(){return fetch(this.baseURL+'/api/v1/models').then(r=>r.json());}
    infer(o){o=o||{};var id=o.requestId||requestId();this.events.dispatchEvent(new CustomEvent('start',{detail:{requestId:id}}));return this.request('/api/v1/inference',Object.assign({},o,{requestId:id} ,{token:undefined}),o.signal).then(x=>{this.events.dispatchEvent(new CustomEvent('complete',{detail:x}));return x;},e=>{this.events.dispatchEvent(new CustomEvent('error',{detail:{requestId:id,error:e}}));throw e;});}
    decide(o){o=o||{};var id=o.requestId||requestId();return this.request('/api/v1/decision',Object.assign({},o,{requestId:id}),o.signal);}
    cancel(requestId){return this.request('/api/v1/inference/cancel',{requestId:requestId});}
  }
  root.Induction=Induction;
})(window);
